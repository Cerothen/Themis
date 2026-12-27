package io.github.cerothen.themis.agent

import android.annotation.SuppressLint
import android.app.admin.DevicePolicyManager
import android.app.admin.WifiSsidPolicy
import android.content.ComponentName
import android.content.Context
import android.net.wifi.WifiConfiguration
import android.net.wifi.WifiManager
import android.net.wifi.WifiSsid
import android.os.Build
import android.os.UserManager
import android.provider.Settings
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.Radios
import io.github.cerothen.themis.domain.WifiDecision

/**
 * The parts of the rules that Device Owner sets on the whole device: lockdowns, hardware and
 * Wi-Fi networks. Re-applied when the rules, or who uses the device, change.
 */
class DeviceRules(private val ctx: Context, private val store: Store) {
    private val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
    private val admin = ComponentName(ctx, AdminReceiver::class.java)
    private var restrictions: Set<String>? = null
    private var cameraOff: Boolean? = null
    private var captureOff: Boolean? = null
    /** Screenshots and live views going on. */
    private val captures = java.util.concurrent.atomic.AtomicInteger()
    private var autoTime: Boolean? = null
    /** This app uses the device's own adb; [debuggingBlocked] is what the rules want meanwhile. */
    private var debuggingFree = false
    private var debuggingBlocked = false
    private var wifi: Any? = null
    private var screenTimeout: Int? = null
    /** A push app a parent is removing: not protected again meanwhile. */
    private var leaving: String? = null

    /** Sets a restriction whose constant is newer than some supported Android versions. */
    private class Limit(val key: String, val minSdk: Int = 26)

    private val noScreenTimeout = Limit("no_config_screen_timeout", 28)

    private val lockdowns = mapOf(
        "android.block_safe_boot" to listOf(Limit(UserManager.DISALLOW_SAFE_BOOT)),
        "android.block_factory_reset" to listOf(Limit(UserManager.DISALLOW_FACTORY_RESET)),
        "android.block_add_user" to listOf(Limit(UserManager.DISALLOW_ADD_USER)),
        "android.block_accounts" to listOf(Limit(UserManager.DISALLOW_MODIFY_ACCOUNTS)),
        "android.auto_time" to listOf(Limit("no_config_date_time", 28)),
        "android.block_unknown_sources" to listOf(Limit(UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES), Limit("no_install_unknown_sources_globally", 29)),
        "android.block_usb_debugging" to listOf(Limit(UserManager.DISALLOW_DEBUGGING_FEATURES)),
    )

    /** Hardware features (shared/hardware/features.yaml) that are user restrictions. */
    private val hardware = mapOf(
        "microphone" to Limit(UserManager.DISALLOW_UNMUTE_MICROPHONE),
        "bluetooth" to Limit("no_bluetooth"),
        "wifi_config" to Limit(UserManager.DISALLOW_CONFIG_WIFI),
        "mobile_data" to Limit(UserManager.DISALLOW_CONFIG_MOBILE_NETWORKS),
        "nfc" to Limit("no_near_field_communication_radio", 35),
        "usb_file_transfer" to Limit(UserManager.DISALLOW_USB_FILE_TRANSFER),
        "external_storage" to Limit(UserManager.DISALLOW_MOUNT_PHYSICAL_MEDIA),
        "tethering" to Limit(UserManager.DISALLOW_CONFIG_TETHERING),
        "airplane_mode" to Limit("no_airplane_mode", 28),
    )

    /** Locks the Wi-Fi switch; before Android 13 only [RadioKeeper] keeps Wi-Fi on. */
    private val wifiSwitch = Limit("no_change_wifi_state", 33)

    /** The rest is for the whole device: only the main user's rules set it. */
    private val forAccount = setOf(UserManager.DISALLOW_MODIFY_ACCOUNTS, UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES, UserManager.DISALLOW_DEBUGGING_FEATURES, UserManager.DISALLOW_INSTALL_APPS)

    private val wholeDevice get() = dpm.isDeviceOwnerApp(ctx.packageName)
    private val managed: Set<String> get() = if (wholeDevice) all else all intersect forAccount
    private val all: Set<String> = (lockdowns.values.flatten() + hardware.values + wifiSwitch).filter { Build.VERSION.SDK_INT >= it.minSdk }.mapTo(mutableSetOf()) { it.key } +
        UserManager.DISALLOW_INSTALL_APPS + (if (Build.VERSION.SDK_INT >= noScreenTimeout.minSdk) setOf(noScreenTimeout.key) else emptySet())

    /**
     * Applies [rules]. [paused] lifts everything, but [holdClock] keeps the clock automatic even
     * then: the pause is over by a clock nobody can change. [inCall] frees the microphone, so an emergency call is always heard; [holdInstalls] refuses new apps until a parent
     * approves one. [wakeApp] is the push app to protect. [full] sets everything again instead of
     * only what changed.
     */
    @Synchronized
    fun apply(rules: ChildRules, paused: Boolean, holdClock: Boolean, inCall: Boolean, holdInstalls: Boolean, wakeApp: String?, full: Boolean) {
        if (full) leaving = null
        guard(wakeApp.takeIf { it != leaving }, full)
        if (full) { restrictions = null; cameraOff = null; captureOff = null; autoTime = null; wifi = null; screenTimeout = null }
        fun blocked(feature: String) = !paused && rules.hardwareBlocked(feature)
        val timeout = if (paused) 0 else rules.int("device.screen_timeout_seconds")
        val wanted = buildSet {
            for ((setting, limits) in lockdowns) if (rules.flag(setting) && (!paused || holdClock && setting == "android.auto_time")) limits.forEach { add(it.key) }
            for ((feature, limit) in hardware) if (blocked(feature) && !(feature == "microphone" && inCall)) add(limit.key)
            val radios = if (paused) Radios.FREE else Radios.of(rules)
            if (radios.wifiOn) add(wifiSwitch.key)
            if (radios.noAirplane) add(hardware.getValue("airplane_mode").key)
            if (radios.bluetooth == false) add(hardware.getValue("bluetooth").key)
            if (holdInstalls) add(UserManager.DISALLOW_INSTALL_APPS)
            if (timeout > 0) add(noScreenTimeout.key)
        } intersect managed
        debuggingBlocked = UserManager.DISALLOW_DEBUGGING_FEATURES in wanted
        val want = if (debuggingFree) wanted - UserManager.DISALLOW_DEBUGGING_FEATURES else wanted
        val before = restrictions
        for (key in managed) {
            if (before != null && (key in before) == (key in want)) continue
            attempt(key) { if (key in want) dpm.addUserRestriction(admin, key) else dpm.clearUserRestriction(admin, key) }
        }
        if (before != want) DebugLog.i(TAG, "restrictions: ${want.sorted().joinToString().ifEmpty { "none" }}${if (paused) " (paused)" else ""}${if (inCall) " (in a call)" else ""}")
        restrictions = want
        blocked("camera").let { if (it != cameraOff) { attempt("camera") { dpm.setCameraDisabled(admin, it) }; cameraOff = it } }
        blocked("screen_capture").let { if (it != captureOff) { attempt("screen capture") { dpm.setScreenCaptureDisabled(admin, it && captures.get() == 0) }; captureOff = it } }
        if (!wholeDevice) return
        // During a pause the clock stays as it is and can be changed.
        val clockFree = paused && !holdClock
        if (clockFree) {
            if (Build.VERSION.SDK_INT < 30 && autoTime != null) attempt("automatic time") { @Suppress("DEPRECATION") dpm.setAutoTimeRequired(admin, false) }
            autoTime = null
        } else rules.flag("android.auto_time").let { on ->
            if (on != autoTime) attempt("automatic time") {
                if (Build.VERSION.SDK_INT >= 30) { dpm.setAutoTimeEnabled(admin, on); dpm.setAutoTimeZoneEnabled(admin, on) }
                else @Suppress("DEPRECATION") dpm.setAutoTimeRequired(admin, on)
            }
            autoTime = on
        }
        // During a pause it stays as it is and can be changed.
        if (paused) screenTimeout = null
        else if (timeout != screenTimeout) { attempt("screen timeout") { keepScreenTimeout(timeout) }; screenTimeout = timeout }
        val nets = Triple(rules.wifi, rules.text("wifi.unmatched"), paused)
        if (nets != wifi) { attempt("Wi-Fi") { applyWifi(if (paused) emptyList() else rules.wifi, !paused && nets.second == "block", rules.wifi) }; wifi = nets }
    }

    /** Sets the screen timeout, or for 0 [seconds] what it was before the rules did. */
    private fun keepScreenTimeout(seconds: Int) {
        if (Build.VERSION.SDK_INT < noScreenTimeout.minSdk) return
        val key = Settings.System.SCREEN_OFF_TIMEOUT
        val before = store.screenTimeoutBefore
        if (seconds > 0) {
            if (before == null) store.screenTimeoutBefore = Settings.System.getString(ctx.contentResolver, key)
            dpm.setSystemSetting(admin, key, (seconds * 1000L).toString())
        } else if (before != null) {
            dpm.setSystemSetting(admin, key, before)
            store.screenTimeoutBefore = null
        } else return
        DebugLog.i(TAG, "screen timeout: ${if (seconds > 0) "$seconds s" else "as before the rules"}")
    }

    /**
     * Keeps the child from uninstalling the push app that wakes this device and, on Android 11 and
     * later, from force-stopping it, clearing its data or turning it off.
     */
    private fun guard(pkg: String?, full: Boolean) {
        val before = store.wakeGuarded
        if (pkg == before && !(full && pkg != null)) return
        if (before != null && before != pkg) attempt("uninstalling $before") { dpm.setUninstallBlocked(admin, before, false) }
        if (pkg != null) attempt("uninstalling $pkg") { dpm.setUninstallBlocked(admin, pkg, true) }
        if (Build.VERSION.SDK_INT >= 30) attempt("stopping the push app") { dpm.setUserControlDisabledPackages(admin, listOfNotNull(pkg)) }
        if (pkg != before) DebugLog.i(TAG, "protected push app: ${pkg ?: "none"} (was ${before ?: "none"})")
        store.wakeGuarded = pkg
    }

    /** A parent removes [pkg]: Android must let it go. */
    fun letGo(pkg: String) {
        if (store.wakeGuarded != pkg) return
        leaving = pkg
        guard(null, false)
    }

    /** Runs [block] with screen capture allowed, for pictures a parent asked for. */
    suspend fun <T> capturing(block: suspend () -> T): T {
        if (captures.getAndIncrement() == 0 && captureOff == true) attempt("screen capture") { dpm.setScreenCaptureDisabled(admin, false) }
        try { return block() } finally {
            if (captures.decrementAndGet() == 0 && captureOff == true) attempt("screen capture") { dpm.setScreenCaptureDisabled(admin, true) }
        }
    }

    /** Runs [block] with installs allowed, for this app's own update. */
    fun <T> installing(block: () -> T): T = without(UserManager.DISALLOW_INSTALL_APPS, block)

    /** Runs [block] with new user accounts allowed; Android forbids them by itself once there is a Device Owner. */
    fun <T> addingUser(block: () -> T): T = without(UserManager.DISALLOW_ADD_USER, block)

    /**
     * Lifts only the block of debugging while [free], and puts it back after. Android ends every adb
     * connection as soon as that block is set, so it has to stay away for as long as one is used.
     */
    @Synchronized
    fun freeDebugging(free: Boolean) {
        val key = UserManager.DISALLOW_DEBUGGING_FEATURES
        debuggingFree = free
        // Before the first pass over the rules it isn't known what is set.
        if (!debuggingBlocked && restrictions != null) return
        DebugLog.i(TAG, "the block of debugging is ${if (free) "lifted for this app's own use" else "back"}")
        if (free) { attempt(key) { dpm.clearUserRestriction(admin, key) }; restrictions = restrictions?.minus(key) }
        else if (debuggingBlocked) { attempt(key) { dpm.addUserRestriction(admin, key) }; restrictions = restrictions?.plus(key) }
    }

    /** Lifts one restriction for [block]; the next pass of the enforcement loop sets it again. */
    private fun <T> without(key: String, block: () -> T): T {
        val held = restrictions?.contains(key) == true
        if (held) { attempt(key) { dpm.clearUserRestriction(admin, key) }; restrictions = restrictions!! - key }
        return block()
    }

    /** Lifts everything this class can set. */
    @Synchronized
    fun lift() {
        debuggingBlocked = false
        guard(null, false)
        for (key in managed) attempt(key) { dpm.clearUserRestriction(admin, key) }
        attempt("camera") { dpm.setCameraDisabled(admin, false) }
        attempt("screen capture") { dpm.setScreenCaptureDisabled(admin, false) }
        if (wholeDevice) attempt("screen timeout") { keepScreenTimeout(0) }
        screenTimeout = null
        if (wholeDevice && Build.VERSION.SDK_INT >= 33) attempt("Wi-Fi") { dpm.setWifiSsidPolicy(null) }
        restrictions = emptySet(); cameraOff = false; captureOff = false; wifi = null
    }

    private inline fun attempt(what: String, block: () -> Unit) {
        try { block() } catch (e: Exception) { DebugLog.w(TAG, "could not set $what: ${e.message}") }
    }

    /**
     * Adds the networks a parent set up, and keeps the device off blocked ones: with the system's
     * own list on Android 13 and later, else by forgetting them and disconnecting (best effort).
     */
    @SuppressLint("MissingPermission")
    @Suppress("DEPRECATION")
    private fun applyWifi(decisions: List<WifiDecision>, blockOthers: Boolean, toAdd: List<WifiDecision>) {
        val wm = ctx.getSystemService(WifiManager::class.java) ?: return
        val add = toAdd.filter { it.action == "add" }
        val allowed = decisions.filter { it.action != "block" }.mapTo(mutableSetOf()) { it.ssid }
        val denied = decisions.filter { it.action == "block" }.mapTo(mutableSetOf()) { it.ssid }
        if (Build.VERSION.SDK_INT >= 33) {
            fun ids(names: Set<String>) = names.mapTo(mutableSetOf()) { WifiSsid.fromBytes(it.toByteArray()) }
            dpm.setWifiSsidPolicy(
                when {
                    blockOthers && allowed.isNotEmpty() -> WifiSsidPolicy(WifiSsidPolicy.WIFI_SSID_POLICY_TYPE_ALLOWLIST, ids(allowed))
                    !blockOthers && denied.isNotEmpty() -> WifiSsidPolicy(WifiSsidPolicy.WIFI_SSID_POLICY_TYPE_DENYLIST, ids(denied))
                    else -> null
                },
            )
        }
        val saved = runCatching { wm.configuredNetworks }.getOrNull().orEmpty().associateBy { it.SSID?.trim('"') }
        val done = store.wifiAdded.toMutableMap()
        for (n in add) {
            if (done[n.ssid] == n.hashCode() && n.ssid in saved) continue
            saved[n.ssid]?.let { wm.removeNetwork(it.networkId) }
            val id = wm.addNetwork(config(n))
            if (id == -1) { DebugLog.w(TAG, "could not add Wi-Fi network ${n.ssid}"); continue }
            DebugLog.i(TAG, "added Wi-Fi network ${n.ssid}")
            wm.enableNetwork(id, false)
            done[n.ssid] = n.hashCode()
        }
        for (gone in done.keys - add.mapTo(mutableSetOf()) { it.ssid }) {
            saved[gone]?.let { wm.removeNetwork(it.networkId) }
            done -= gone
        }
        if (done != store.wifiAdded) store.wifiAdded = done
        if (Build.VERSION.SDK_INT >= 33) return
        fun bad(ssid: String?) = ssid != null && (ssid in denied || (blockOthers && allowed.isNotEmpty() && ssid !in allowed))
        for ((ssid, c) in saved) if (bad(ssid)) wm.removeNetwork(c.networkId)
        if (bad(wm.connectionInfo?.ssid?.trim('"')?.takeIf { it != "<unknown ssid>" })) wm.disconnect()
    }

    @Suppress("DEPRECATION")
    private fun config(n: WifiDecision) = WifiConfiguration().apply {
        SSID = "\"${n.ssid}\""
        hiddenSSID = n.hidden
        if (Build.VERSION.SDK_INT >= 31) {
            setSecurityParams(
                when (n.security) {
                    "open", "" -> WifiConfiguration.SECURITY_TYPE_OPEN
                    "wpa3" -> WifiConfiguration.SECURITY_TYPE_SAE
                    else -> WifiConfiguration.SECURITY_TYPE_PSK
                },
            )
        } else {
            allowedKeyManagement.set(if (n.password.isEmpty()) WifiConfiguration.KeyMgmt.NONE else WifiConfiguration.KeyMgmt.WPA_PSK)
        }
        if (n.password.isNotEmpty()) preSharedKey = "\"${n.password}\""
    }

    companion object { private const val TAG = "DeviceRules" }
}
