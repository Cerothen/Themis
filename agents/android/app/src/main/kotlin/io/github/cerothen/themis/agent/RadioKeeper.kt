package io.github.cerothen.themis.agent

import android.annotation.SuppressLint
import android.bluetooth.BluetoothAdapter
import android.bluetooth.BluetoothManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import io.github.cerothen.themis.domain.Radios

/**
 * Turns Wi-Fi and Bluetooth back on when the rules want them on and somebody turned them off, also
 * with the screen off. The locks that Android has for this are in [DeviceRules]; only a Device Owner
 * may do either.
 */
class RadioKeeper(private val ctx: Context, private val enforcer: Enforcer) {
    private val wifi = ctx.applicationContext.getSystemService(WifiManager::class.java)
    private val bluetooth = ctx.getSystemService(BluetoothManager::class.java)?.adapter
    private val main = Handler(Looper.getMainLooper())
    private val again = Runnable(::check)

    /** What holds now. */
    @Volatile var wanted = Radios.FREE
        private set

    private val changed = object : BroadcastReceiver() {
        // A radio that is still going off refuses to go on, and two that disagree must not race.
        override fun onReceive(context: Context, intent: Intent) { main.removeCallbacks(again); main.postDelayed(again, SETTLE_MS) }
    }

    fun start() {
        val changes = IntentFilter(WifiManager.WIFI_STATE_CHANGED_ACTION).apply { addAction(BluetoothAdapter.ACTION_STATE_CHANGED) }
        if (Build.VERSION.SDK_INT >= 33) ctx.registerReceiver(changed, changes, Context.RECEIVER_EXPORTED) else ctx.registerReceiver(changed, changes)
    }

    fun stop() {
        runCatching { ctx.unregisterReceiver(changed) }
        main.removeCallbacks(again)
        wanted = Radios.FREE
    }

    fun set(radios: Radios) {
        val now = if (enforcer.isDeviceOwner) radios else Radios.FREE
        if (now != wanted) DebugLog.i(TAG, "Wi-Fi ${if (now.wifiOn) "stays on" else "is free"}, Bluetooth ${when (now.bluetooth) { true -> "stays on"; false -> "stays off"; null -> "is free" }}")
        wanted = now
        check()
    }

    @SuppressLint("MissingPermission")
    @Suppress("DEPRECATION") // still work for a device owner
    private fun check() {
        val now = wanted
        if (now.wifiOn && wifi != null && wifi.wifiState == WifiManager.WIFI_STATE_DISABLED) turnOn("Wi-Fi") { wifi.setWifiEnabled(true) }
        if (now.bluetooth == true && bluetooth != null) turnOn("Bluetooth") {
            if (Build.VERSION.SDK_INT >= 31) enforcer.grantSelf(android.Manifest.permission.BLUETOOTH_CONNECT)
            if (bluetooth.state != BluetoothAdapter.STATE_OFF) return
            bluetooth.enable()
        }
    }

    private inline fun turnOn(what: String, block: () -> Boolean) {
        runCatching(block).onSuccess { DebugLog.i(TAG, "$what back on, accepted: $it") }.onFailure { DebugLog.w(TAG, "$what can't be turned on", it) }
    }

    private companion object {
        const val TAG = "Radios"
        const val SETTLE_MS = 1_000L
    }
}
