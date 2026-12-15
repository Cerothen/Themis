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
import java.net.NetworkInterface
import kotlin.concurrent.thread
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/**
 * Path A of device onboarding (docs/spec/device-onboarding.md): with Wireless debugging on, the
 * app finds the pairing and connect ports over mDNS, pairs with the code the user types into a
 * notification reply (so Settings can stay open), connects to its own ADB daemon and runs the
 * promotion commands.
 *
 * The ADB side (TLS pairing with SPAKE2, then the ADB protocol) is [LocalAdb].
 */
object SelfPromotion {
    const val PAIRING_SERVICE = "_adb-tls-pairing._tcp"
    const val CONNECT_SERVICE = "_adb-tls-connect._tcp"
    private const val NOTIFY_ID = 10

    /** What the setup screen shows. */
    data class State(val host: String? = null, val pairingPort: Int? = null, val connectPort: Int? = null, val step: String = "Not started")

    private val _state = MutableStateFlow(State())
    val state: StateFlow<State> = _state

    /** A setup command from shared/guides/device-owner.json with the package filled in. */
    data class SetupCommand(val label: String, val command: String, val required: Boolean)

    /** Commands run in the device's own ADB shell, in order (shared with the web UI). */
    fun commands(ctx: Context): List<SetupCommand> {
        val text = ctx.assets.open("device-owner.json").bufferedReader().use { it.readText() }
        val root = Json.parseToJsonElement(text).jsonObject
        return root["commands"]!!.jsonArray.map { e ->
            val o = e.jsonObject
            SetupCommand(
                o["label"]!!.jsonPrimitive.content,
                o["command"]!!.jsonPrimitive.content.replace("{{package}}", ctx.packageName),
                o["required"]!!.jsonPrimitive.boolean,
            )
        }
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
                            // Other devices on the Wi-Fi advertise too; keep only this device's own daemon.
                            if (i.host?.hostAddress !in localAddresses()) return
                            _state.value = if (type == PAIRING_SERVICE) {
                                showPairingPrompt(ctx)
                                _state.value.copy(host = i.host.hostAddress, pairingPort = i.port, step = "Type the pairing code in the notification")
                            } else {
                                _state.value.copy(host = _state.value.host ?: i.host.hostAddress, connectPort = i.port)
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

    private fun localAddresses(): Set<String> =
        NetworkInterface.getNetworkInterfaces().toList().flatMap { it.inetAddresses.toList() }
            .mapNotNullTo(mutableSetOf()) { it.hostAddress?.substringBefore('%') }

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
        if (s.pairingPort == null || s.host == null) {
            _state.value = s.copy(step = "Pairing port not found; reopen \"Pair device with pairing code\"")
            return
        }
        _state.value = s.copy(step = "Pairing…")
        thread(name = "self-promotion") { run(ctx.applicationContext, s.host, s.pairingPort, code) }
    }

    private fun run(ctx: Context, host: String, pairingPort: Int, code: String) {
        fun step(text: String) { _state.value = _state.value.copy(step = text) }
        try {
            LocalAdb(ctx).use { adb ->
                if (!adb.pair(host, pairingPort, code)) { step("Pairing failed. Check the code and try again."); return }
                step("Paired. Connecting…")
                val port = _state.value.connectPort
                val connected = if (port != null) adb.connect(host, port) else adb.connectTls(ctx, 15_000)
                if (!connected) { step("Paired, but couldn't connect. Keep Wireless debugging on and try again."); return }
                val failures = mutableListOf<String>()
                val skipped = mutableListOf<String>()
                val failed = Regex("(?i)\\b(error|exception|failure|not allowed|unknown command|unknown permission|not found)\\b")
                // Already the device owner (running again to turn on the extras): skip that step.
                val owner = AgentApp.from(ctx).enforcer.isDeviceOwner
                for (cmd in commands(ctx).filter { !(owner && it.command.startsWith("dpm set-device-owner")) }) {
                    step("${cmd.label}…")
                    val out = runCatching { adb.shell(cmd.command) }.getOrElse { it.message ?: "error" }
                    // Optional steps may be refused by some brands, Android versions or devices without a SIM.
                    if (failed.containsMatchIn(out)) { if (cmd.required) failures += "${cmd.command}\n$out" else skipped += cmd.label }
                }
                // Turn Wireless debugging off again; nothing else should be able to use it.
                runCatching { adb.shell("settings put global adb_wifi_enabled 0") }
                val e = AgentApp.from(ctx).enforcer
                step(
                    when {
                        e.isDeviceOwner && failures.isEmpty() -> "Full control is set up. Wireless debugging is off again; you can re-add accounts now." +
                            (if (skipped.isEmpty()) "" else "\n\nNot turned on here (Admin mode has a button for each, where this device supports it):\n" + skipped.joinToString("\n") { "• $it" })
                        e.isDeviceOwner -> "Full control is set up, but some steps failed:\n" + failures.joinToString("\n")
                        else -> "Couldn't take full control:\n" + failures.joinToString("\n").ifBlank { "unknown reason" } +
                            "\nRemove every account from Settings > Accounts and try again."
                    },
                )
                AgentService.poke(ctx)
            }
        } catch (e: Exception) {
            step("Setup failed: ${e.message ?: e.javaClass.simpleName}")
        } finally {
            stop(ctx)
        }
    }
}
