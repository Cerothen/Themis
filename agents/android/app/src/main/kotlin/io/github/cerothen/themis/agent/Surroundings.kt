package io.github.cerothen.themis.agent

import android.Manifest
import android.annotation.SuppressLint
import android.bluetooth.BluetoothAdapter
import android.bluetooth.BluetoothDevice
import android.bluetooth.BluetoothManager
import android.bluetooth.le.ScanCallback
import android.bluetooth.le.ScanResult
import android.bluetooth.le.ScanSettings
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.location.LocationManager
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.wifi.SupplicantState
import android.net.wifi.WifiManager
import android.os.BatteryManager
import android.os.Build
import android.os.SystemClock
import androidx.core.content.ContextCompat
import androidx.core.content.IntentCompat
import androidx.core.location.LocationManagerCompat
import io.github.cerothen.themis.domain.Facts
import io.github.cerothen.themis.domain.Nearby
import io.github.cerothen.themis.domain.Trigger
import io.github.cerothen.themis.domain.TriggerClock
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.delay
import kotlinx.coroutines.withTimeoutOrNull
import java.util.concurrent.ConcurrentHashMap

/** What is around this device: Bluetooth, Wi-Fi, power and internet, for policies with triggers ([TriggerWatch]). */
@SuppressLint("MissingPermission") // each use is behind mayConnect or mayScan
class Surroundings(private val ctx: Context) {
    private val adapter: BluetoothAdapter? get() = ctx.getSystemService(BluetoothManager::class.java)?.adapter
    private val on get() = runCatching { adapter?.isEnabled == true }.getOrDefault(false)

    private fun has(permission: String) = ContextCompat.checkSelfPermission(ctx, permission) == PackageManager.PERMISSION_GRANTED
    private val located get() = has(Manifest.permission.ACCESS_FINE_LOCATION) &&
        LocationManagerCompat.isLocationEnabled(ctx.getSystemService(LocationManager::class.java))
    private val locatesAlways get() = has(Manifest.permission.ACCESS_FINE_LOCATION) && (Build.VERSION.SDK_INT < 29 || has(Manifest.permission.ACCESS_BACKGROUND_LOCATION))
    private val mayConnect get() = Build.VERSION.SDK_INT < 31 || has(Manifest.permission.BLUETOOTH_CONNECT)
    private val mayScan get() = (Build.VERSION.SDK_INT < 31 || has(Manifest.permission.BLUETOOTH_SCAN)) && located

    /** Why triggers of [kind] can't be noticed now, or null. For parents, so in English like every capability. */
    fun missing(kind: String): String? = when (kind) {
        Trigger.CONNECTED, Trigger.SEEN -> when {
            !ctx.packageManager.hasSystemFeature(PackageManager.FEATURE_BLUETOOTH) -> "this device doesn't have Bluetooth"
            !mayConnect -> "needs the Nearby devices permission (granted by Device Owner or allowed in Admin info)"
            kind == Trigger.SEEN && !locatesAlways -> LOCATION
            else -> null
        }
        Trigger.WIFI -> if (locatesAlways) null else LOCATION
        else -> null
    }

    // --- Without searching ----------------------------------------------------------------------

    /** Devices this app is calling to see whether they are there. The short connection that makes isn't one of the person's. */
    private val called = ConcurrentHashMap<String, Long>()
    private fun isCalled(address: String) = called[address]?.let { SystemClock.elapsedRealtime() < it } == true

    private var offlineSince: Long? = null

    /** How long until a lost connection counts as no internet; null when it already does, or there is one. */
    fun settlesIn(): Long? = offlineSince?.let { it + TriggerClock.OFFLINE_MS - SystemClock.elapsedRealtime() }?.takeIf { it > 0 }

    fun facts(): Facts {
        val offline = !online()
        offlineSince = if (offline) offlineSince ?: SystemClock.elapsedRealtime() else null
        val power = ctx.registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))
        return Facts(
            connected = paired().filter { it.connected && !isCalled(it.address) },
            wifi = wifi(),
            charging = (power?.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) ?: 0) != 0,
            offline = offline && settlesIn() == null,
        )
    }

    private fun online(): Boolean {
        val cm = ctx.getSystemService(ConnectivityManager::class.java)
        return cm.getNetworkCapabilities(cm.activeNetwork)?.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) == true
    }

    private fun nearby(d: BluetoothDevice, name: String? = null, connected: Boolean = false) =
        Nearby(name ?: runCatching { d.name }.getOrNull().orEmpty(), d.address, d.bondState == BluetoothDevice.BOND_BONDED, connected)

    /** Everything paired with this device. */
    private fun paired(): List<Nearby> = if (!mayConnect || !on) emptyList() else runCatching {
        adapter!!.bondedDevices.orEmpty().map { nearby(it, connected = isConnected(it)) }
    }.getOrElse { DebugLog.w(TAG, "paired devices", it); emptyList() }

    /** Android has this for every kind of device at once, but only since 8 and not in its documentation. */
    private fun isConnected(d: BluetoothDevice): Boolean = d.address in linked ||
        runCatching { BluetoothDevice::class.java.getMethod("isConnected").invoke(d) as Boolean }.getOrDefault(false)

    /** The Wi-Fi this device is on. Android tells its name only with location allowed and on. */
    @Suppress("DEPRECATION") // its replacement only tells the name inside a callback made for it
    fun wifi(): Nearby? {
        val info = ctx.applicationContext.getSystemService(WifiManager::class.java)?.connectionInfo ?: return null
        if (info.supplicantState != SupplicantState.COMPLETED) return null
        val name = info.ssid?.removeSurrounding("\"").orEmpty()
        if (name.isEmpty() || name == WifiManager.UNKNOWN_SSID) return null
        return Nearby(name, info.bssid.orEmpty().takeUnless { it == HIDDEN_ADDRESS }.orEmpty().uppercase(), connected = true)
    }

    // --- Events -----------------------------------------------------------------------------------

    /** Paired devices that said they connected, where [isConnected] can't be asked. */
    private val linked: MutableSet<String> = ConcurrentHashMap.newKeySet()
    /** Told when a device that is being called answers. */
    @Volatile private var answered: (String) -> Unit = {}
    private var listener: BroadcastReceiver? = null

    /** Calls [changed] with every event that may meet or end a trigger, until [ignore]. */
    @Synchronized
    fun listen(changed: () -> Unit) {
        if (listener != null) return
        val r = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) {
                val d = IntentCompat.getParcelableExtra(intent, BluetoothDevice.EXTRA_DEVICE, BluetoothDevice::class.java)
                when (intent.action) {
                    BluetoothDevice.ACTION_ACL_CONNECTED -> if (d != null) {
                        answered(d.address)
                        if (isCalled(d.address)) return
                        linked += d.address
                    }
                    BluetoothDevice.ACTION_ACL_DISCONNECTED -> if (d != null) {
                        linked -= d.address
                        if (isCalled(d.address)) return
                    }
                    BluetoothAdapter.ACTION_STATE_CHANGED -> linked.clear()
                }
                changed()
            }
        }
        // Only the system sends these. Exported, because on some versions Bluetooth isn't part of the system process.
        ContextCompat.registerReceiver(ctx, r, IntentFilter().apply {
            addAction(BluetoothDevice.ACTION_ACL_CONNECTED)
            addAction(BluetoothDevice.ACTION_ACL_DISCONNECTED)
            addAction(BluetoothAdapter.ACTION_STATE_CHANGED)
            addAction(Intent.ACTION_POWER_CONNECTED)
            addAction(Intent.ACTION_POWER_DISCONNECTED)
        }, ContextCompat.RECEIVER_EXPORTED)
        listener = r
    }

    @Synchronized
    fun ignore() {
        listener?.let { runCatching { ctx.unregisterReceiver(it) } }
        listener = null
        linked.clear()
    }

    // --- Searching ----------------------------------------------------------------------------------

    /**
     * Looks for the devices [wanted] names, for a few seconds or until one of them is found. Bluetooth
     * LE devices announce themselves. A car or speaker does so only while it waits to be paired, but
     * one whose address is known answers a call, paired or not.
     */
    suspend fun search(wanted: List<Trigger>): List<Nearby> {
        val a = adapter ?: return emptyList()
        if (!on || !mayConnect) return emptyList()
        val found = ConcurrentHashMap<String, Nearby>()
        val enough = CompletableDeferred<Unit>()
        val see = { n: Nearby -> if (wanted.any { it.fits(n) }) { found[n.address] = n; enough.complete(Unit) } }
        val known = paired()
        val calls = wanted.flatMap { w -> listOf(w.address).filter(BluetoothAdapter::checkBluetoothAddress) + known.filter(w::fits).map { it.address } }.toSet()
        val names = wanted.associate { it.address to it.name }
        val until = SystemClock.elapsedRealtime() + SEARCH_MS + SETTLE_MS
        called.values.removeAll { it < SystemClock.elapsedRealtime() }
        for (c in calls) called[c] = until
        answered = { address -> if (address in calls) see(Nearby(names[address].orEmpty(), address)) }
        val scan = if (mayScan) scan(a, see) else null
        try {
            for (c in calls) runCatching { a.getRemoteDevice(c).fetchUuidsWithSdp() }.onFailure { DebugLog.w(TAG, "could not call $c", it) }
            withTimeoutOrNull(SEARCH_MS) { enough.await() }
        } finally {
            scan?.invoke()
            answered = {}
        }
        DebugLog.d(TAG) { "searched for ${wanted.size}: ${found.values.joinToString { it.name.ifEmpty { it.address } }.ifEmpty { "nothing" }}" }
        return found.values.toList()
    }

    /** Starts listening for Bluetooth LE devices; the answer stops it. */
    private fun scan(a: BluetoothAdapter, see: (Nearby) -> Unit): (() -> Unit)? {
        val s = a.bluetoothLeScanner ?: return null
        val cb = object : ScanCallback() {
            override fun onScanResult(type: Int, r: ScanResult) = see(nearby(r.device, r.scanRecord?.deviceName))
            override fun onScanFailed(code: Int) = DebugLog.w(TAG, "Bluetooth search failed: $code")
        }
        return runCatching {
            s.startScan(null, ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build(), cb)
            fun() { runCatching { s.stopScan(cb) } }
        }.onFailure { DebugLog.w(TAG, "Bluetooth search", it) }.getOrNull()
    }

    /** Everything around, for a parent who chooses a trigger: paired devices, and what a longer search of both kinds finds. */
    suspend fun everything(): List<Nearby> {
        val a = adapter ?: throw IllegalStateException("This device doesn't have Bluetooth")
        missing(Trigger.SEEN)?.let { throw IllegalStateException("Can't search: $it") }
        if (!on) throw IllegalStateException("Bluetooth is off")
        if (!located) throw IllegalStateException("Location is off, and Android finds nothing without it")
        val found = ConcurrentHashMap<String, Nearby>()
        fun see(n: Nearby) = found.merge(n.address, n) { x, y -> x.copy(name = x.name.ifEmpty { y.name }) }
        paired().forEach(::see)
        val r = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) {
                IntentCompat.getParcelableExtra(intent, BluetoothDevice.EXTRA_DEVICE, BluetoothDevice::class.java)
                    ?.let { see(nearby(it, intent.getStringExtra(BluetoothDevice.EXTRA_NAME))) }
            }
        }
        ContextCompat.registerReceiver(ctx, r, IntentFilter(BluetoothDevice.ACTION_FOUND), ContextCompat.RECEIVER_EXPORTED)
        val stop = scan(a, ::see)
        try {
            a.startDiscovery()
            delay(EVERYTHING_MS)
        } finally {
            runCatching { a.cancelDiscovery() }
            stop?.invoke()
            ctx.unregisterReceiver(r)
        }
        return found.values.sortedWith(compareBy({ !it.connected }, { !it.paired }, { it.name.isEmpty() }, { it.name })).take(60)
    }

    /** What the app needs itself on a device it controls. Location stays on only while [need] says so. */
    fun allow(e: Enforcer, need: Set<String>) {
        if (e.ownsUser && Build.VERSION.SDK_INT >= 31) for (p in PERMISSIONS) runCatching { e.grantSelf(p) }.onFailure { DebugLog.w(TAG, "could not grant $p", it) }
        if (!e.isDeviceOwner || Build.VERSION.SDK_INT < 30 || need.none { it == Trigger.SEEN || it == Trigger.WIFI }) return
        if (LocationManagerCompat.isLocationEnabled(ctx.getSystemService(LocationManager::class.java))) return
        runCatching { e.locationOn() }.onSuccess { DebugLog.i(TAG, "location turned on for the triggers of a policy") }.onFailure { DebugLog.w(TAG, "location stays off", it) }
    }

    companion object {
        private const val TAG = "Surroundings"
        private const val LOCATION = "needs the Location permission, allowed all the time"
        private const val SEARCH_MS = 6_000L // a call to a device that isn't there takes a good 5 seconds
        private const val SETTLE_MS = 10_000L
        private const val EVERYTHING_MS = 13_000L
        private const val HIDDEN_ADDRESS = "02:00:00:00:00:00"
        val PERMISSIONS = if (Build.VERSION.SDK_INT >= 31) listOf(Manifest.permission.BLUETOOTH_SCAN, Manifest.permission.BLUETOOTH_CONNECT) else emptyList()
    }
}
