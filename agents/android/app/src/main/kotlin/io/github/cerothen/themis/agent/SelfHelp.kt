package io.github.cerothen.themis.agent

import android.content.Context
import android.os.PowerManager
import android.os.UserManager
import android.provider.Settings

/**
 * Permissions that only adb can give. Where the device's own wireless debugging trusts this app
 * (setup did it that way), the app gives itself the ones that are missing.
 */
object SelfHelp {
    private const val TAG = "SelfHelp"
    private const val EVERY_MS = 12 * 3_600_000L
    private const val WIFI_DEBUGGING = "adb_wifi_enabled"

    private fun missing(ctx: Context): List<String> = buildList {
        if (!ScreenCapture.projectionAllowed(ctx)) add("appops set ${ctx.packageName} PROJECT_MEDIA allow") // a fluent live view
        val push = WakePush.keep(ctx)
        // In deep sleep Android cuts off a push app that isn't exempt from battery saving.
        if (push != null && !ctx.getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(push)) add("dumpsys deviceidle whitelist +$push")
    }

    /** At most twice a day. Wireless debugging is on for a few seconds and then as it was. */
    @Synchronized
    fun run(ctx: Context) {
        val store = AgentApp.from(ctx).store
        val now = System.currentTimeMillis()
        if (now - store.selfHelpAt in 0..EVERY_MS || !Offboarding.canRemoveSilently(ctx)) return
        if (ctx.getSystemService(UserManager::class.java).hasUserRestriction(UserManager.DISALLOW_DEBUGGING_FEATURES)) return
        val todo = missing(ctx).ifEmpty { return }
        store.selfHelpAt = now
        val before = Settings.Global.getInt(ctx.contentResolver, WIFI_DEBUGGING, 0)
        try {
            Settings.Global.putInt(ctx.contentResolver, WIFI_DEBUGGING, 1)
            LocalAdb(ctx).use { adb ->
                if (!adb.connectTls(ctx, 15_000)) return
                for (c in todo) DebugLog.i(TAG, "$c: ${adb.shell(c).ifEmpty { "done" }}")
            }
        } catch (e: Exception) {
            DebugLog.w(TAG, "could not get missing permissions", e)
        } finally {
            if (before == 0) runCatching { Settings.Global.putInt(ctx.contentResolver, WIFI_DEBUGGING, 0) }
        }
    }
}
