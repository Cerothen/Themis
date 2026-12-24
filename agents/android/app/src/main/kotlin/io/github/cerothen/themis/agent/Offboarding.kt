package io.github.cerothen.themis.agent

import android.app.Activity
import android.app.KeyguardManager
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.admin.DevicePolicyManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import androidx.core.app.NotificationCompat
import java.io.File

/**
 * Remote unlock, offboarding and erase. Android never lets an app remove itself while it is
 * Device Owner, and a plain app needs the user to confirm its uninstall, so offboarding first
 * releases every control and then removes the app over the tablet's own wireless debugging
 * (unattended) when it can, falling back to one confirmation tap.
 */
object Offboarding {
    private const val TAG = "Offboarding"
    private const val NOTIFY_ID = 6

    /** Wakes the screen and dismisses the lock screen. Returns a note for the guardian. */
    fun unlockScreen(ctx: Context): String {
        ctx.startActivity(Intent(ctx, UnlockActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        val km = ctx.getSystemService(KeyguardManager::class.java)
        return if (km.isKeyguardSecure) "Screen is on. The device has a PIN or password, so someone still has to enter it."
        else "Screen is on and unlocked."
    }

    /** Whether the tablet can remove the app with no one touching it. */
    fun canRemoveSilently(ctx: Context): Boolean =
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.R &&
            ctx.checkSelfPermission(android.Manifest.permission.WRITE_SECURE_SETTINGS) == PackageManager.PERMISSION_GRANTED &&
            LocalAdb.hasKey(ctx)

    /**
     * Releases every control, forgets the server and removes the app. Call after the server
     * has the acknowledgement: from here on the agent can't report.
     */
    fun offboard(ctx: Context) {
        val app = AgentApp.from(ctx)
        DebugLog.w(TAG, "offboarding; can remove itself unattended: ${canRemoveSilently(ctx)}")
        runCatching { app.enforcer.releaseDeviceOwner() }.onFailure { DebugLog.w(TAG, "release", it) }
        runCatching { NetworkControl.stop(ctx) }
        app.store.clear()
        DeviceKey.reset()
        app.client.reconfigure()
        ctx.getSystemService(NotificationManager::class.java).cancelAll()
        if (canRemoveSilently(ctx) && removeOverAdb(ctx)) return
        runCatching { Settings.Global.putString(ctx.contentResolver, SelfHelp.PAIRED_FOR, null) } // back to Android's own
        // Fallback: Android asks whoever holds the tablet to confirm.
        val done = PendingIntent.getBroadcast(
            ctx, 0, Intent(ctx, UninstallResultReceiver::class.java).setPackage(ctx.packageName),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
        )
        ctx.packageManager.packageInstaller.uninstall(ctx.packageName, done.intentSender)
        ctx.stopService(Intent(ctx, AgentService::class.java))
    }

    /** Turns on wireless debugging, connects to this device's own adb daemon and uninstalls. */
    private fun removeOverAdb(ctx: Context): Boolean = try {
        Settings.Global.putInt(ctx.contentResolver, "adb_wifi_enabled", 1)
        LocalAdb(ctx).use { adb ->
            if (!adb.connectHere(ctx, 30_000)) {
                DebugLog.w(TAG, "no wireless debugging connection; asking for a tap instead")
                false
            } else {
                // Removing the app ends this process and with it the connection, and turning wireless debugging
                // off ends every shell in it. So the rest must outlive the connection, and that comes last.
                val rest = "pm uninstall ${ctx.packageName}; settings delete global ${SelfHelp.PAIRED_FOR}; settings put global adb_wifi_enabled 0"
                runCatching { adb.shell("trap '' HUP; setsid sh -c '$rest' </dev/null >/dev/null 2>&1") }
                    .onFailure { DebugLog.w(TAG, "the removal's connection ended: ${it.message}") }
                Thread.sleep(20_000) // it goes on without the connection
                DebugLog.w(TAG, "still here after removing the app over wireless debugging")
                false
            }
        }
    } catch (e: Exception) {
        DebugLog.w(TAG, "silent removal failed", e)
        false
    } finally {
        runCatching { Settings.Global.putInt(ctx.contentResolver, "adb_wifi_enabled", 0) }
    }

    /** Factory reset. Returns null when started, or why it can't. */
    @Suppress("DEPRECATION")
    fun wipe(ctx: Context): String? {
        val e = AgentApp.from(ctx).enforcer
        val dpm = ctx.getSystemService(DevicePolicyManager::class.java)
        return when {
            e.isDeviceOwner && Build.VERSION.SDK_INT >= 34 -> { dpm.wipeDevice(0); null }
            e.isDeviceOwner || e.isAdminActive -> { dpm.wipeData(0); null }
            else -> "Erasing needs Device Owner or device admin"
        }
    }

    internal fun onUninstallResult(ctx: Context, intent: Intent) {
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
        if (status != PackageInstaller.STATUS_PENDING_USER_ACTION) return
        @Suppress("DEPRECATION")
        val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
        confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        runCatching { ctx.startActivity(confirm) }
        val tap = PendingIntent.getActivity(ctx, 0, confirm, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n = NotificationCompat.Builder(ctx, AgentApp.CH_SETUP)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(ctx.getString(R.string.released))
            .setContentText(ctx.getString(R.string.released_tap))
            .setContentIntent(tap)
            .setOngoing(true)
            .build()
        ctx.getSystemService(NotificationManager::class.java).notify(NOTIFY_ID, n)
    }
}

class UninstallResultReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = Offboarding.onUninstallResult(context, intent)
}

/** Shows over the lock screen, turns the screen on and asks the system to dismiss the keyguard. */
class UnlockActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O_MR1) {
            @Suppress("DEPRECATION")
            window.addFlags(android.view.WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED or android.view.WindowManager.LayoutParams.FLAG_TURN_SCREEN_ON)
        }
        val km = getSystemService(KeyguardManager::class.java)
        if (!km.isKeyguardLocked) { finish(); return }
        km.requestDismissKeyguard(this, object : KeyguardManager.KeyguardDismissCallback() {
            override fun onDismissSucceeded() = finish()
            override fun onDismissCancelled() = finish()
            override fun onDismissError() = finish()
        })
    }
}
