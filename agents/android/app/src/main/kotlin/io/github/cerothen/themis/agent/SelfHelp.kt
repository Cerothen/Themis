package io.github.cerothen.themis.agent

import android.Manifest
import android.content.ComponentName
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.os.PowerManager
import android.os.UserManager
import android.provider.Settings
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Permissions that only adb can give. Where the device's own wireless debugging trusts this app
 * (setup did it that way), the app gives itself the ones that are missing.
 */
object SelfHelp {
    private const val TAG = "SelfHelp"
    private const val EVERY_MS = 12 * 3_600_000L
    const val PAIRED_FOR = "adb_allowed_connection_time"
    private const val WIFI_DEBUGGING = "adb_wifi_enabled"

    private fun missing(ctx: Context): List<String> = buildList {
        if (!ScreenCapture.projectionAllowed(ctx)) add("appops set ${ctx.packageName} PROJECT_MEDIA allow") // a fluent live view
        if (Build.VERSION.SDK_INT >= 29 && !ScreenSound.permitted(ctx)) add("pm grant ${ctx.packageName} ${Manifest.permission.RECORD_AUDIO}") // its sound
        val push = WakePush.keep(ctx)
        // In deep sleep Android cuts off a push app that isn't exempt from battery saving.
        if (push != null && !ctx.getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(push)) add("dumpsys deviceidle whitelist +$push")
    }

    /**
     * Android sometimes leaves an accessibility service that is switched on without running it, for
     * example after an update. Switching it off and on starts it again. One that a person switched
     * off stays off. Whether it runs now.
     */
    suspend fun accessibility(ctx: Context): Boolean {
        fun runs() = BlockerAccessibilityService.service() != null
        if (runs()) return true
        if (!AgentApp.from(ctx).enforcer.hasAccessibility || ctx.checkSelfPermission(Manifest.permission.WRITE_SECURE_SETTINGS) != PackageManager.PERMISSION_GRANTED) return false
        return reviving.withLock {
            if (runs()) return true
            val key = Settings.Secure.ENABLED_ACCESSIBILITY_SERVICES
            val all = Settings.Secure.getString(ctx.contentResolver, key)?.split(':').orEmpty()
            val others = all.filter { ComponentName.unflattenFromString(it)?.packageName != ctx.packageName }
            DebugLog.i(TAG, "the accessibility service is on but not running, starting it again")
            withContext(NonCancellable) {
                runCatching {
                    Settings.Secure.putString(ctx.contentResolver, key, others.joinToString(":"))
                    delay(500)
                }.onFailure { DebugLog.w(TAG, "could not restart the accessibility service", it) }
                Settings.Secure.putString(ctx.contentResolver, key, all.joinToString(":"))
                Settings.Secure.putInt(ctx.contentResolver, Settings.Secure.ACCESSIBILITY_ENABLED, 1)
            }
            withTimeoutOrNull(5_000) { while (!runs()) delay(100) }
            runs()
        }
    }

    private val reviving = Mutex()

    /** Android forgets who may use adb after 7 days without a connection, this app included; 0 is never. */
    private fun keepPairing(ctx: Context) {
        runCatching {
            if (Settings.Global.getLong(ctx.contentResolver, PAIRED_FOR, -1) != 0L) Settings.Global.putLong(ctx.contentResolver, PAIRED_FOR, 0)
        }.onFailure { DebugLog.w(TAG, "Android may forget the pairing with wireless debugging", it) }
    }

    /** At most twice a day. Wireless debugging is on for a few seconds and then as it was. */
    @Synchronized
    fun run(ctx: Context) {
        val store = AgentApp.from(ctx).store
        val now = System.currentTimeMillis()
        if (Offboarding.canRemoveSilently(ctx)) keepPairing(ctx)
        if (now - store.selfHelpAt in 0..EVERY_MS || !Offboarding.canRemoveSilently(ctx)) return
        if (ctx.getSystemService(UserManager::class.java).hasUserRestriction(UserManager.DISALLOW_DEBUGGING_FEATURES)) return
        val todo = missing(ctx).ifEmpty { return }
        store.selfHelpAt = now
        val before = Settings.Global.getInt(ctx.contentResolver, WIFI_DEBUGGING, 0)
        try {
            Settings.Global.putInt(ctx.contentResolver, WIFI_DEBUGGING, 1)
            LocalAdb(ctx).use { adb ->
                if (!adb.connectHere(ctx, 15_000)) return
                for (c in todo) DebugLog.i(TAG, "$c: ${adb.shell(c).ifEmpty { "done" }}")
            }
        } catch (e: Exception) {
            DebugLog.w(TAG, "could not get missing permissions", e)
        } finally {
            if (before == 0) runCatching { Settings.Global.putInt(ctx.contentResolver, WIFI_DEBUGGING, 0) }
        }
    }
}
