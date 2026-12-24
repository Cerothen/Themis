package io.github.cerothen.themis.agent

import android.annotation.SuppressLint
import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.UserManager
import com.wireguard.android.backend.GoBackend
import com.wireguard.android.backend.Tunnel
import com.wireguard.config.Config
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.WireGuardText

/**
 * Runs the one VPN a device's settings ask for: the DNS filter or a WireGuard tunnel (Android
 * allows one at a time), or none. This app is always left out of either, so its HTTPS and
 * WebSocket connections to the server keep using the normal network.
 */
object NetworkControl {
    private const val TAG = "NetworkControl"

    /** Browsers that read the Chrome DnsOverHttpsMode managed setting. */
    private val CHROMIUM = listOf("com.android.chrome", "com.microsoft.emmx", "com.brave.browser")

    // Holds only the application context, so it can't leak an activity.
    @SuppressLint("StaticFieldLeak")
    private var backend: GoBackend? = null
    private var tunnelText: String? = null
    private val tunnel = object : Tunnel {
        override fun getName() = "managed"
        override fun onStateChange(newState: Tunnel.State) { DebugLog.i(TAG, "tunnel $newState") }
    }

    enum class Mode { NONE, DNS, WIREGUARD }

    /** The VPN the rules ask for. WireGuard needs a tunnel set on the device. */
    fun mode(rules: ChildRules?, wireguard: String): Mode = when (rules?.text("web.network_mode")) {
        "dns_filter" -> Mode.DNS
        "wireguard" -> if (wireguard.isBlank()) Mode.NONE else Mode.WIREGUARD
        else -> Mode.NONE
    }

    /** The VPN in force for whoever uses the device now. */
    fun modeNow(ctx: Context): Mode {
        val app = AgentApp.from(ctx)
        val rules = app.store.rules ?: return Mode.NONE
        if (Lockout.state(app.store) == Lockout.State.RELEASED) return Mode.NONE
        if (app.enforcer.pausedNow()) return Mode.NONE
        return mode(app.enforcer.rulesNow(), rules.device.wireguard)
    }

    /** Whether Android still needs the person to allow a VPN (no Device Owner always-on). */
    fun needsConsent(ctx: Context) = VpnService.prepare(ctx) != null

    /** Whether the tunnel is up now. */
    val wireguardUp: Boolean get() = tunnelText != null

    /**
     * Applies the cached rules for whoever uses the device now. As Device Owner: always-on
     * (for WireGuard with optional lockdown) while a VPN is wanted, and for the DNS filter Private DNS forced to
     * automatic and Chrome's secure DNS off. Call it from a background thread only.
     */
    @Synchronized
    fun reapply(ctx: Context) {
        val app = AgentApp.from(ctx)
        val rules = app.store.rules ?: return
        apply(ctx, modeNow(ctx), app.enforcer.rulesNow()?.flag("web.lockdown") == true, rules.device.wireguard)
    }

    /** Ends any VPN of this app. */
    @Synchronized
    fun stop(ctx: Context) = apply(ctx, Mode.NONE, false, "")

    /** The push app that wakes this device: left out of the DNS filter, so that no blocked name cuts it off. */
    fun leftOut(ctx: Context): String? = WakePush.keep(ctx)

    private fun apply(ctx: Context, mode: Mode, lockdown: Boolean, wireguard: String) {
        val consent = needsConsent(ctx)
        DebugLog.i(TAG, "VPN wanted: $mode, lockdown: $lockdown, needs a tap to allow: $consent")
        GoBackend.setAlwaysOnCallback { Thread { reapply(ctx.applicationContext) }.start() }
        devicePolicy(ctx, mode, lockdown)
        if (mode != Mode.WIREGUARD) tunnelDown(ctx)
        if (mode != Mode.DNS) DnsFilterService.stop(ctx)
        if (needsConsent(ctx)) return
        when (mode) {
            Mode.DNS -> DnsFilterService.start(ctx)
            Mode.WIREGUARD -> tunnelUp(ctx, wireguard)
            Mode.NONE -> {}
        }
    }

    private fun tunnelUp(ctx: Context, text: String) {
        if (text == tunnelText) return
        try {
            val cfg = Config.parse(WireGuardText.excludeApp(text, ctx.packageName).byteInputStream())
            val b = backend ?: GoBackend(ctx.applicationContext).also { backend = it }
            if (tunnelText != null) b.setState(tunnel, Tunnel.State.DOWN, null)
            b.setState(tunnel, Tunnel.State.UP, cfg)
            tunnelText = text
        } catch (e: Exception) {
            DebugLog.w(TAG, "WireGuard tunnel failed", e)
            tunnelText = null
        }
    }

    private fun tunnelDown(ctx: Context) {
        if (tunnelText == null) return
        runCatching { (backend ?: GoBackend(ctx.applicationContext)).setState(tunnel, Tunnel.State.DOWN, null) }
            .onFailure { DebugLog.w(TAG, "stopping the tunnel", it) }
        tunnelText = null
    }

    private fun devicePolicy(ctx: Context, mode: Mode, lockdown: Boolean) {
        val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
        if (!AgentApp.from(ctx).enforcer.ownsUser) return
        val admin = ComponentName(ctx, AdminReceiver::class.java)
        runCatching {
            val mine = dpm.getAlwaysOnVpnPackage(admin) == ctx.packageName
            // The filter's VPN carries DNS only. Android's lockdown would drop everything else, and even the
            // lookups (seen on Android 14), so with the filter always-on alone has to do.
            if (mode != Mode.NONE) alwaysOn(ctx, dpm, admin, lockdown && mode == Mode.WIREGUARD)
            else if (mine) dpm.setAlwaysOnVpnPackage(admin, null, false)
            val dns = mode == Mode.DNS
            if (Build.VERSION.SDK_INT >= 29 && dpm.isDeviceOwnerApp(ctx.packageName)) {
                if (dns) {
                    dpm.setGlobalPrivateDnsModeOpportunistic(admin)
                    dpm.addUserRestriction(admin, UserManager.DISALLOW_CONFIG_PRIVATE_DNS)
                } else {
                    dpm.clearUserRestriction(admin, UserManager.DISALLOW_CONFIG_PRIVATE_DNS)
                }
            }
            DebugLog.d(TAG) { "always-on VPN: ${dpm.getAlwaysOnVpnPackage(admin)}" }
            for (browser in CHROMIUM) {
                dpm.setApplicationRestrictions(admin, browser, if (dns) Bundle().apply { putString("DnsOverHttpsMode", "off") } else Bundle())
            }
        }.onFailure { DebugLog.w(TAG, "network policy", it) }
    }

    /** Always-on VPN; the push app keeps its network in lockdown, also while the VPN is down. */
    private fun alwaysOn(ctx: Context, dpm: DevicePolicyManager, admin: ComponentName, lockdown: Boolean) {
        val push = WakePush.keep(ctx)
        if (lockdown && push != null && Build.VERSION.SDK_INT >= 29) {
            runCatching { dpm.setAlwaysOnVpnPackage(admin, ctx.packageName, true, setOf(push)) }.onSuccess { return }
                .onFailure { DebugLog.w(TAG, "$push gets no exception from the lockdown", it) }
        }
        dpm.setAlwaysOnVpnPackage(admin, ctx.packageName, lockdown)
    }

    /** For Android's VPN consent screen. */
    fun consentIntent(ctx: Context): Intent? = VpnService.prepare(ctx)
}
