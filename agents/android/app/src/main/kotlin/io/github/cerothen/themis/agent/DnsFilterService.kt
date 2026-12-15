package io.github.cerothen.themis.agent

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.UserManager
import android.util.Log
import io.github.cerothen.themis.domain.DnsMessage
import io.github.cerothen.themis.domain.DnsPacket
import io.github.cerothen.themis.domain.DomainFilter
import io.github.cerothen.themis.domain.NetworkSettings
import java.io.FileInputStream
import java.io.FileOutputStream
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetSocketAddress
import java.time.LocalDate
import java.util.concurrent.Executors

/**
 * The DNS filter: a local VPN that carries only DNS. The system sends every lookup to the
 * filter's address; blocked names get 0.0.0.0 (or NXDOMAIN), the rest go to the network's own DNS
 * servers. This app is left out of the VPN, so its server connection never passes through it.
 */
class DnsFilterService : VpnService() {
    private var tun: ParcelFileDescriptor? = null
    private var reader: Thread? = null
    private val pool = Executors.newFixedThreadPool(4)
    private var cached: Triple<Long, String?, DomainFilter>? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            close()
            stopSelf()
            return START_NOT_STICKY
        }
        if (tun == null) runCatching { open() }.onFailure { Log.w(TAG, "could not start the DNS filter", it) }
        return START_STICKY
    }

    override fun onRevoke() {
        close()
        super.onRevoke()
    }

    override fun onDestroy() {
        close()
        pool.shutdownNow()
        super.onDestroy()
    }

    private fun open() {
        val b = Builder()
            .setSession("DNS filter")
            .addAddress(CLIENT_V4, 32)
            .addRoute(FILTER_V4, 32)
            .addDnsServer(FILTER_V4)
            .setBlocking(true)
        runCatching { b.addAddress(CLIENT_V6, 128).addRoute(FILTER_V6, 128).addDnsServer(FILTER_V6) }
        b.addDisallowedApplication(packageName)
        if (Build.VERSION.SDK_INT >= 29) b.setMetered(false)
        val fd = b.establish() ?: run { Log.w(TAG, "VPN not prepared"); return }
        tun = fd
        running = true
        reader = Thread({ loop(fd) }, "dns-filter").also { it.start() }
    }

    private fun close() {
        running = false
        reader?.interrupt()
        reader = null
        runCatching { tun?.close() }
        tun = null
    }

    private fun loop(fd: ParcelFileDescriptor) {
        val input = FileInputStream(fd.fileDescriptor)
        val output = FileOutputStream(fd.fileDescriptor)
        val buf = ByteArray(32767)
        while (!Thread.currentThread().isInterrupted) {
            val n = try { input.read(buf) } catch (e: Exception) { break }
            if (n <= 0) continue
            val q = DnsPacket.parse(buf, n) ?: continue
            pool.execute {
                val reply = runCatching { answer(q.payload) }.getOrNull() ?: return@execute
                runCatching { synchronized(output) { output.write(DnsPacket.reply(q, reply)) } }
            }
        }
    }

    /** The reply for one DNS query: refused here when blocked, otherwise from the network's DNS. */
    private fun answer(query: ByteArray): ByteArray? {
        val q = DnsMessage.question(query) ?: return forward(query)
        val app = AgentApp.from(this)
        val policy = app.enforcer.policy()
        val child = policy?.child
        val blocked = policy != null && !policy.paused && filter(policy.bundle, child).blocks(q.name)
        app.dnsLog.record(LocalDate.now().toString(), child?.id, q.name, blocked)
        return if (blocked) DnsMessage.blockedReply(query, q) else forward(query)
    }

    private fun filter(bundle: io.github.cerothen.themis.domain.RulesBundle, child: io.github.cerothen.themis.domain.ChildRules?): DomainFilter {
        val c = cached
        if (c != null && c.first == bundle.revision && c.second == child?.id) return c.third
        return DomainFilter.forChild(bundle, child).also { cached = Triple(bundle.revision, child?.id, it) }
    }

    /** Sends the query to the underlying network's DNS servers (this app bypasses the VPN). */
    private fun forward(query: ByteArray): ByteArray? {
        val cm = getSystemService(ConnectivityManager::class.java)
        val servers = cm.activeNetwork?.let { cm.getLinkProperties(it)?.dnsServers }.orEmpty()
            .filterNot { it.hostAddress == FILTER_V4 || it.hostAddress?.startsWith("fd00:7e:5") == true }
        for (server in servers.take(2)) {
            try {
                DatagramSocket().use { s ->
                    s.soTimeout = 4000
                    s.send(DatagramPacket(query, query.size, InetSocketAddress(server, 53)))
                    val buf = ByteArray(4096)
                    val p = DatagramPacket(buf, buf.size)
                    s.receive(p)
                    return buf.copyOf(p.length)
                }
            } catch (e: Exception) {
                Log.d(TAG, "DNS via $server failed: ${e.message}")
            }
        }
        return null
    }

    companion object {
        private const val TAG = "DnsFilter"
        private const val ACTION_STOP = "stop"
        const val FILTER_V4 = "10.111.222.1"
        const val CLIENT_V4 = "10.111.222.2"
        const val FILTER_V6 = "fd00:7e:5::1"
        const val CLIENT_V6 = "fd00:7e:5::2"

        @Volatile var running = false
            private set

        /** Whether Android still needs the person to allow the VPN (no Device Owner always-on). */
        fun needsConsent(ctx: Context) = prepare(ctx) != null

        /**
         * Applies a device's network settings: as Device Owner, always-on (with optional lockdown),
         * Private DNS kept off the filter's path and Chrome's secure DNS turned off.
         */
        fun apply(ctx: Context, n: NetworkSettings) {
            val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
            val admin = ComponentName(ctx, AdminReceiver::class.java)
            val owner = dpm.isDeviceOwnerApp(ctx.packageName)
            if (owner) runCatching {
                val mine = dpm.getAlwaysOnVpnPackage(admin) == ctx.packageName
                if (n.dnsFilter) dpm.setAlwaysOnVpnPackage(admin, ctx.packageName, n.lockdown)
                else if (mine) dpm.setAlwaysOnVpnPackage(admin, null, false)
                if (Build.VERSION.SDK_INT >= 29) {
                    if (n.dnsFilter) {
                        dpm.setGlobalPrivateDnsModeOpportunistic(admin)
                        dpm.addUserRestriction(admin, UserManager.DISALLOW_CONFIG_PRIVATE_DNS)
                    } else {
                        dpm.clearUserRestriction(admin, UserManager.DISALLOW_CONFIG_PRIVATE_DNS)
                    }
                }
                for (browser in CHROMIUM) {
                    dpm.setApplicationRestrictions(admin, browser, if (n.dnsFilter) Bundle().apply { putString("DnsOverHttpsMode", "off") } else Bundle())
                }
            }.onFailure { Log.w(TAG, "network policy", it) }
            if (n.dnsFilter && !needsConsent(ctx)) ctx.startService(Intent(ctx, DnsFilterService::class.java))
            if (!n.dnsFilter && running) ctx.startService(Intent(ctx, DnsFilterService::class.java).setAction(ACTION_STOP))
        }

        /** Browsers that read the Chrome DnsOverHttpsMode managed setting. */
        private val CHROMIUM = listOf("com.android.chrome", "com.microsoft.emmx", "com.brave.browser")
    }
}
