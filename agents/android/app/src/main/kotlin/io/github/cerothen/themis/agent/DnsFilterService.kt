package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import io.github.cerothen.themis.domain.DnsMessage
import io.github.cerothen.themis.domain.DnsPacket
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.DomainFilter
import io.github.cerothen.themis.domain.SafeSearch
import java.io.FileInputStream
import java.io.FileOutputStream
import java.net.DatagramPacket
import java.net.DatagramSocket
import android.system.OsConstants
import java.net.InetAddress
import java.net.InetSocketAddress
import java.time.LocalDate
import java.util.concurrent.Executors

/**
 * The DNS filter: a local VPN that carries only DNS. The system sends every lookup to the
 * filter's address; blocked names get 0.0.0.0 (or NXDOMAIN), the rest go to the network's own DNS
 * servers. This app is left out of the VPN, so its server connection never passes through it, and so
 * is the push app that wakes the device ([NetworkControl.leftOut]).
 */
class DnsFilterService : VpnService() {
    private var tun: ParcelFileDescriptor? = null
    private var leftOut: String? = null
    private var reader: Thread? = null
    private val pool = Executors.newFixedThreadPool(4)
    @Volatile private var cached: Triple<ChildRules, Int, DomainFilter>? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            close()
            stopSelf()
            return START_NOT_STICKY
        }
        // Android's always-on starts this service with no action: bring up whichever VPN is wanted.
        if (intent?.action != ACTION_START && NetworkControl.modeNow(this) != NetworkControl.Mode.DNS) {
            Thread { NetworkControl.reapply(applicationContext) }.start()
            if (tun == null) stopSelf()
            return START_NOT_STICKY
        }
        DebugLog.d(TAG) { "start (${intent?.action ?: "always-on"}), open already: ${tun != null}" }
        if (tun != null && leftOut != NetworkControl.leftOut(this)) close() // open again without the push app
        if (tun == null) runCatching { open() }.onFailure { DebugLog.w(TAG, "could not start the DNS filter", it) }
        return START_STICKY
    }

    override fun onRevoke() {
        DebugLog.w(TAG, "the VPN was taken away by Android or another VPN app")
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
            .setSession(getString(R.string.vpn_session))
            .addAddress(CLIENT_V4, 32)
            .addRoute(FILTER_V4, 32)
            .addDnsServer(FILTER_V4)
            .setBlocking(true)
        runCatching { b.addAddress(CLIENT_V6, 128).addRoute(FILTER_V6, 128).addDnsServer(FILTER_V6) }
        b.addDisallowedApplication(packageName)
        leftOut = NetworkControl.leftOut(this)
        leftOut?.let { p -> runCatching { b.addDisallowedApplication(p) }.onFailure { DebugLog.w(TAG, "$p stays in the filter", it) } }
        if (Build.VERSION.SDK_INT >= 29) b.setMetered(false)
        val fd = b.establish() ?: run { DebugLog.w(TAG, "VPN not prepared"); return }
        tun = fd
        running = true
        DebugLog.i(TAG, "DNS filter on")
        reader = Thread({ loop(fd) }, "dns-filter").also { it.start() }
    }

    private fun close() {
        if (tun != null) DebugLog.i(TAG, "DNS filter off")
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
                val reply = runCatching { answer(q.payload, owner(q)) }.getOrNull() ?: return@execute
                runCatching { synchronized(output) { output.write(DnsPacket.reply(q, reply)) } }
            }
        }
    }

    /** The reply for one DNS query: refused here when blocked, otherwise from the network's DNS. */
    private fun answer(query: ByteArray, owner: String?): ByteArray? {
        val q = DnsMessage.question(query) ?: return forward(query)
        val app = AgentApp.from(this)
        val rules = app.enforcer.rulesNow()?.takeUnless { app.enforcer.pausedNow() }
        val name = q.name.lowercase().trimEnd('.')
        val blocked = rules != null && filter(rules).blocks(name)
        if (blocked) DebugLog.d(TAG) { "blocked $name (${owner ?: "unknown app"})" }
        app.dnsLog.record(LocalDate.now().toString(), app.enforcer.childId(), name, blocked, owner)
        if (blocked) return DnsMessage.blockedReply(query, q)
        val safe = rules?.let { SafeSearch.target(name, it.flag("web.safe_search"), it.text("web.youtube", "off")) } ?: return forward(query)
        // The safe name's addresses under the name that was asked for; no answer beats the unfiltered one.
        val answer = forward(DnsMessage.queryFor(query, q, safe)) ?: return null
        return DnsMessage.reply(query, q, DnsMessage.addresses(answer, q.type))
    }

    /**
     * The app that asked, on Android 10 and later. The system resolver sends each lookup from a
     * socket owned by the app it resolves for, so the owner of the query's UDP socket is that app.
     * Null when Android can't say (older versions, or the socket already closed).
     */
    private fun owner(q: DnsPacket.Query): String? {
        if (Build.VERSION.SDK_INT < 29) return null
        return runCatching {
            val cm = getSystemService(ConnectivityManager::class.java)
            val uid = cm.getConnectionOwnerUid(
                OsConstants.IPPROTO_UDP,
                InetSocketAddress(InetAddress.getByAddress(q.src), q.srcPort),
                InetSocketAddress(InetAddress.getByAddress(q.dst), q.dstPort),
            )
            if (uid < 0) return null
            owners.getOrPut(uid) { packageManager.getPackagesForUid(uid)?.minOrNull() ?: packageManager.getNameForUid(uid) ?: "uid:$uid" }
        }.getOrNull()
    }

    private val owners = java.util.concurrent.ConcurrentHashMap<Int, String>()

    private fun filter(rules: ChildRules): DomainFilter {
        val c = cached
        val lists = listsVersion
        if (c != null && c.first === rules && c.second == lists) return c.third
        return DomainFilter.of(rules) { DomainLists.load(this, it) }.also { cached = Triple(rules, lists, it) }
    }

    /** Sends the query to the underlying network's DNS servers (this app bypasses the VPN). */
    private fun forward(query: ByteArray): ByteArray? {
        val cm = getSystemService(ConnectivityManager::class.java)
        val servers = cm.activeNetwork?.let { cm.getLinkProperties(it)?.dnsServers }.orEmpty()
            .filterNot { it.hostAddress == FILTER_V4 || it.hostAddress?.startsWith("fd00:7e:5") == true }
        for (server in servers.take(2)) {
            try {
                DatagramSocket().use { s ->
                    s.connect(InetSocketAddress(server, 53)) // takes answers from nobody else
                    s.send(DatagramPacket(query, query.size))
                    val buf = ByteArray(4096)
                    val until = SystemClock.elapsedRealtime() + 4000
                    while (true) {
                        s.soTimeout = (until - SystemClock.elapsedRealtime()).toInt().coerceAtLeast(1)
                        val p = DatagramPacket(buf, buf.size)
                        s.receive(p)
                        // An answer carries the question's number; anything else is a guess of somebody on the network.
                        if (p.length > 12 && buf[0] == query[0] && buf[1] == query[1]) return buf.copyOf(p.length)
                    }
                }
            } catch (e: Exception) {
                DebugLog.d(TAG) { "DNS via $server failed: ${e.message}" }
            }
        }
        return null
    }

    companion object {
        private const val TAG = "DnsFilter"
        private const val ACTION_STOP = "stop"
        private const val ACTION_START = "start"
        const val FILTER_V4 = "10.111.222.1"
        const val CLIENT_V4 = "10.111.222.2"
        const val FILTER_V6 = "fd00:7e:5::1"
        const val CLIENT_V6 = "fd00:7e:5::2"

        /** Goes up when a downloaded domain list arrives, so the filter is rebuilt. */
        @Volatile var listsVersion = 0

        @Volatile var running = false
            private set

        fun start(ctx: Context) {
            ctx.startService(Intent(ctx, DnsFilterService::class.java).setAction(ACTION_START))
        }

        fun stop(ctx: Context) {
            if (running) ctx.startService(Intent(ctx, DnsFilterService::class.java).setAction(ACTION_STOP))
        }
    }
}
