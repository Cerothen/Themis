package io.github.cerothen.themis.agent

import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import androidx.core.app.NotificationCompat
import androidx.core.app.RemoteInput
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/**
 * Path A of device onboarding (docs/spec/device-onboarding.md): with Wireless debugging on, the
 * app finds the pairing and connect ports over mDNS, pairs with the code the user types into a
 * notification reply (so Settings can stay open), connects to its own ADB daemon and runs the
 * promotion commands.
 *
 * This file holds discovery, the pairing-code notification and the command list. The ADB
 * transport (TLS pairing with SPAKE2, then the ADB protocol) is the [AdbTransport] seam.
 */
object SelfPromotion {
    const val PAIRING_SERVICE = "_adb-tls-pairing._tcp"
    const val CONNECT_SERVICE = "_adb-tls-connect._tcp"
    private const val NOTIFY_ID = 10

    /** What the setup screen shows. */
    data class State(val pairingPort: Int? = null, val connectPort: Int? = null, val step: String = "Not started")

    private val _state = MutableStateFlow(State())
    val state: StateFlow<State> = _state

    /** Commands run in the device's own ADB shell, in order. */
    fun commands(ctx: Context): List<String> {
        val pkg = ctx.packageName
        return listOf(
            "dpm set-device-owner $pkg/${AdminReceiver::class.java.name}",
            "settings put secure enabled_accessibility_services $pkg/${BlockerAccessibilityService::class.java.name}",
            "settings put secure accessibility_enabled 1",
            "appops set $pkg GET_USAGE_STATS allow",
            "pm grant $pkg android.permission.WRITE_SECURE_SETTINGS",
        )
    }

    private var listeners = mutableListOf<NsdManager.DiscoveryListener>()

    /** Starts watching for the wireless debugging ports. Call [stop] when setup leaves this step. */
    fun start(ctx: Context) {
        stop(ctx)
        val nsd = ctx.getSystemService(NsdManager::class.java)
        for (type in listOf(PAIRING_SERVICE, CONNECT_SERVICE)) {
            val l = object : NsdManager.DiscoveryListener {
                override fun onServiceFound(info: NsdServiceInfo) {
                    @Suppress("DEPRECATION")
                    nsd.resolveService(info, object : NsdManager.ResolveListener {
                        override fun onResolveFailed(i: NsdServiceInfo, code: Int) {}
                        override fun onServiceResolved(i: NsdServiceInfo) {
                            // Only our own daemon: the advert names this device's own address.
                            _state.value = if (type == PAIRING_SERVICE) {
                                showPairingPrompt(ctx)
                                _state.value.copy(pairingPort = i.port, step = "Type the pairing code in the notification")
                            } else {
                                _state.value.copy(connectPort = i.port)
                            }
                        }
                    })
                }
                override fun onServiceLost(info: NsdServiceInfo) {}
                override fun onDiscoveryStarted(t: String) {}
                override fun onDiscoveryStopped(t: String) {}
                override fun onStartDiscoveryFailed(t: String, code: Int) {}
                override fun onStopDiscoveryFailed(t: String, code: Int) {}
            }
            nsd.discoverServices(type, NsdManager.PROTOCOL_DNS_SD, l)
            listeners += l
        }
        _state.value = State(step = "Turn on Wireless debugging, then tap \"Pair device with pairing code\"")
    }

    fun stop(ctx: Context) {
        val nsd = ctx.getSystemService(NsdManager::class.java)
        listeners.forEach { runCatching { nsd.stopServiceDiscovery(it) } }
        listeners.clear()
    }

    private fun showPairingPrompt(ctx: Context) {
        val input = RemoteInput.Builder(PairingCodeReceiver.KEY_CODE).setLabel("6-digit code").build()
        val pi = PendingIntent.getBroadcast(
            ctx, 0, Intent(ctx, PairingCodeReceiver::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
        )
        val action = NotificationCompat.Action.Builder(R.drawable.ic_shield, "Enter code", pi).addRemoteInput(input).build()
        val n = NotificationCompat.Builder(ctx, AgentApp.CH_SETUP)
            .setSmallIcon(R.drawable.ic_shield)
            .setContentTitle("Enter the Wi-Fi pairing code")
            .setContentText("Type the 6-digit code shown in Wireless debugging")
            .addAction(action)
            .build()
        ctx.getSystemService(NotificationManager::class.java).notify(NOTIFY_ID, n)
    }

    fun onPairingCode(ctx: Context, code: String) {
        ctx.getSystemService(NotificationManager::class.java).cancel(NOTIFY_ID)
        val s = _state.value
        val t = transport
        _state.value = when {
            s.pairingPort == null -> s.copy(step = "Pairing port not found; reopen the pairing dialog")
            t == null -> s.copy(step = "Automatic promotion isn't in this build yet. Use the manual commands below.")
            else -> s.copy(step = "Pairing…").also { t.pairAndRun(ctx, s.pairingPort, s.connectPort, code, commands(ctx)) }
        }
    }

    /** Pairs with the local ADB daemon and runs shell commands. Supplied by the ADB library build. */
    interface AdbTransport {
        fun pairAndRun(ctx: Context, pairingPort: Int, connectPort: Int?, code: String, commands: List<String>)
    }

    var transport: AdbTransport? = null
}
