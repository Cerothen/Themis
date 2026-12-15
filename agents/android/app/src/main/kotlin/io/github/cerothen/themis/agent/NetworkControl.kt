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
import android.util.Log
import com.wireguard.android.backend.GoBackend
import com.wireguard.android.backend.Tunnel
import com.wireguard.config.Config
import io.github.cerothen.themis.domain.NetworkSettings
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
        override fun onStateChange(newState: Tunnel.State) { Log.i(TAG, "tunnel $newState") }
    }

    enum class Mode { NONE, DNS, WIREGUARD }

    fun mode(n: NetworkSettings?): Mode = when {
        n == null -> Mode.NONE
        !n.wireguard.isNullOrBlank() -> Mode.WIREGUARD
        n.dnsFilter -> Mode.DNS
        else -> Mode.NONE
    }

    /** Whether Android still needs the person to allow a VPN (no Device Owner always-on). */
    fun needsConsent(ctx: Context) = VpnService.prepare(ctx) != null

    /** Whether the tunnel is up now. */
    val wireguardUp: Boolean get() = tunnelText != null

    /** Settings from the cached rules, applied again (after the system starts a VPN service on its own). */
    fun reapply(ctx: Context) {
        AgentApp.from(ctx).store.rules?.network?.let { apply(ctx, it) }
    }

    /**
     * Applies [n]. As Device Owner: always-on (optional lockdown) while a VPN is wanted, and for
     * the DNS filter Private DNS forced to automatic and Chrome's secure DNS off. Blocking (the
     * tunnel) is fine to call from a background thread only.
     */
    @Synchronized
    fun apply(ctx: Context, n: NetworkSettings) {
        GoBackend.setAlwaysOnCallback { Thread { reapply(ctx.applicationContext) }.start() }
        val mode = mode(n)
        devicePolicy(ctx, mode, n.lockdown)
        if (mode != Mode.WIREGUARD) tunnelDown(ctx)
        if (mode != Mode.DNS) DnsFilterService.stop(ctx)
        if (needsConsent(ctx)) return
        when (mode) {
            Mode.DNS -> DnsFilterService.start(ctx)
            Mode.WIREGUARD -> tunnelUp(ctx, n.wireguard!!)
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
            Log.w(TAG, "WireGuard tunnel failed", e)
            tunnelText = null
        }
    }

    private fun tunnelDown(ctx: Context) {
        if (tunnelText == null) return
        runCatching { (backend ?: GoBackend(ctx.applicationContext)).setState(tunnel, Tunnel.State.DOWN, null) }
            .onFailure { Log.w(TAG, "stopping the tunnel", it) }
        tunnelText = null
    }

    private fun devicePolicy(ctx: Context, mode: Mode, lockdown: Boolean) {
        val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
        if (!dpm.isDeviceOwnerApp(ctx.packageName)) return
        val admin = ComponentName(ctx, AdminReceiver::class.java)
        runCatching {
            val mine = dpm.getAlwaysOnVpnPackage(admin) == ctx.packageName
            if (mode != Mode.NONE) dpm.setAlwaysOnVpnPackage(admin, ctx.packageName, lockdown)
            else if (mine) dpm.setAlwaysOnVpnPackage(admin, null, false)
            val dns = mode == Mode.DNS
            if (Build.VERSION.SDK_INT >= 29) {
                if (dns) {
                    dpm.setGlobalPrivateDnsModeOpportunistic(admin)
                    dpm.addUserRestriction(admin, UserManager.DISALLOW_CONFIG_PRIVATE_DNS)
                } else {
                    dpm.clearUserRestriction(admin, UserManager.DISALLOW_CONFIG_PRIVATE_DNS)
                }
            }
            for (browser in CHROMIUM) {
                dpm.setApplicationRestrictions(admin, browser, if (dns) Bundle().apply { putString("DnsOverHttpsMode", "off") } else Bundle())
            }
        }.onFailure { Log.w(TAG, "network policy", it) }
    }

    /** For Android's VPN consent screen. */
    fun consentIntent(ctx: Context): Intent? = VpnService.prepare(ctx)
}
