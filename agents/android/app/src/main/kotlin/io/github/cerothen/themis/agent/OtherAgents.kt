package io.github.cerothen.themis.agent

import android.app.admin.DeviceAdminReceiver
import android.app.admin.DevicePolicyManager
import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager

/**
 * Another server's copy of this app on the same device would work against this one. The one that is
 * Device Owner switches it off; parents hear about it either way. Every server names the app
 * differently, but the class of its administrator is the same everywhere.
 */
object OtherAgents {
    private const val TAG = "OtherAgents"

    /** The other copies in this user account, switched off where Android allows it. */
    fun check(ctx: Context): List<OtherAgent> {
        val app = AgentApp.from(ctx)
        val pm = ctx.packageManager
        val found = find(ctx)
        val e = app.enforcer
        if (e.isDeviceOwner) for (pkg in found) if (!hidden(ctx, pkg)) {
            val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
            val off = runCatching { dpm.setApplicationHidden(e.admin, pkg, true) }.onFailure { DebugLog.w(TAG, "could not switch $pkg off", it) }.getOrDefault(false)
            DebugLog.w(TAG, "$pkg does the same as this app; switched off: $off")
            if (off && pkg !in app.store.otherAgentsOff) app.store.otherAgentsOff += pkg
        }
        return found.map { pkg ->
            @Suppress("DEPRECATION")
            val label = runCatching { pm.getApplicationLabel(pm.getApplicationInfo(pkg, PackageManager.MATCH_UNINSTALLED_PACKAGES)).toString() }.getOrNull()
            OtherAgent(pkg, label, hidden(ctx, pkg))
        }
    }

    /** Gives back what [check] switched off, before this app gives up control. */
    fun letGo(ctx: Context) {
        val app = AgentApp.from(ctx)
        val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
        if (app.enforcer.isDeviceOwner) for (pkg in app.store.otherAgentsOff) runCatching { dpm.setApplicationHidden(app.enforcer.admin, pkg, false) }.onFailure { DebugLog.w(TAG, "could not switch $pkg on", it) }
        app.store.otherAgentsOff = emptyList()
    }

    private fun find(ctx: Context): List<String> {
        // A hidden app counts as uninstalled to those who only ask for installed ones.
        val flags = PackageManager.MATCH_DISABLED_COMPONENTS or PackageManager.MATCH_UNINSTALLED_PACKAGES or PackageManager.MATCH_DIRECT_BOOT_AWARE or PackageManager.MATCH_DIRECT_BOOT_UNAWARE
        val seen = ctx.packageManager.queryBroadcastReceivers(Intent(DeviceAdminReceiver.ACTION_DEVICE_ADMIN_ENABLED), flags)
            .filter { it.activityInfo.name == AdminReceiver::class.java.name }.map { it.activityInfo.packageName }.filter { there(ctx, it) }
        return (seen + AgentApp.from(ctx).store.otherAgentsOff.filter { there(ctx, it) }).distinct().filter { it != ctx.packageName }.sorted()
    }

    /** Whether it is installed in this user account, hidden or not. */
    @Suppress("DEPRECATION")
    private fun there(ctx: Context, pkg: String) =
        runCatching { ctx.packageManager.getApplicationInfo(pkg, PackageManager.MATCH_UNINSTALLED_PACKAGES).flags and ApplicationInfo.FLAG_INSTALLED != 0 }.getOrDefault(false)

    private fun hidden(ctx: Context, pkg: String): Boolean {
        val e = AgentApp.from(ctx).enforcer
        return e.isDeviceOwner && runCatching { ctx.getSystemService(DevicePolicyManager::class.java).isApplicationHidden(e.admin, pkg) }.getOrDefault(false)
    }
}
