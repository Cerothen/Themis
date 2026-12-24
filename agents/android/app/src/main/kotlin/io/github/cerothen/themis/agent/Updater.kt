package io.github.cerothen.themis.agent

import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.content.pm.PackageInfoCompat
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File
import java.security.MessageDigest

/**
 * Updates the app from the release the server offers. As Device Owner the install is silent;
 * on other tiers Android asks the child to confirm through a notification.
 */
object Updater {
    private const val TAG = "Updater"
    private const val NOTIFY_ID = 4

    /** What happened, for the command result and logs. */
    sealed class Outcome(val message: String) {
        class UpToDate(m: String) : Outcome(m)
        class Started(m: String) : Outcome(m)
        class Refused(m: String) : Outcome(m)
    }

    /**
     * Checks for a newer release and installs it. Without [force], a tablet that would have to
     * ask the child offers each version only once.
     */
    suspend fun check(ctx: Context, force: Boolean): Outcome {
        val app = AgentApp.from(ctx)
        if (app.store.accountOf != null) return Outcome.UpToDate("The app in the device's main user updates it for everybody")
        val latest = app.client.latestApp() ?: return Outcome.UpToDate("The server has no app release")
        val own = PackageInfoCompat.getLongVersionCode(ctx.packageManager.getPackageInfo(ctx.packageName, 0))
        when {
            latest.packageName != ctx.packageName -> return Outcome.Refused("The server's release is a different app (${latest.packageName})")
            latest.versionCode <= own -> return Outcome.UpToDate("Already on ${latest.version} or newer")
            latest.signedBy.isNotEmpty() && latest.signedBy !in ownSigners(ctx) ->
                return Outcome.Refused("${latest.version} is signed with another key; set this device up again to update")
            latest.minSdk > Build.VERSION.SDK_INT -> return Outcome.Refused("${latest.version} needs a newer Android version")
        }
        val silent = app.enforcer.isDeviceOwner
        if (!silent && !force && app.store.offeredVersion >= latest.versionCode) {
            return Outcome.UpToDate("${latest.version} was already offered")
        }
        DebugLog.i(TAG, "updating from $own to ${latest.versionCode} (${latest.version}), silent: $silent")
        val apk = File(ctx.cacheDir, "update.apk")
        try {
            app.client.downloadApp(apk)
            val sum = withContext(Dispatchers.IO) { sha256(apk) }
            if (!sum.equals(latest.sha256, ignoreCase = true)) return Outcome.Refused("Download was corrupted; will retry")
            withContext(Dispatchers.IO) { if (silent) app.enforcer.device.installing { install(ctx, apk) } else install(ctx, apk) }
        } finally {
            apk.delete()
        }
        app.store.offeredVersion = latest.versionCode
        return Outcome.Started(
            if (silent) "Installing ${latest.version}" else "Asked the child to install ${latest.version}",
        )
    }

    /** Certificates (hex SHA-256) the installed app is signed with; Android only accepts updates signed with the same. */
    fun ownSigners(ctx: Context): List<String> {
        val pm = ctx.packageManager
        val signers = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            pm.getPackageInfo(ctx.packageName, PackageManager.GET_SIGNING_CERTIFICATES).signingInfo?.apkContentsSigners
        } else {
            @Suppress("DEPRECATION")
            pm.getPackageInfo(ctx.packageName, PackageManager.GET_SIGNATURES).signatures
        }
        return signers.orEmpty().map { s -> MessageDigest.getInstance("SHA-256").digest(s.toByteArray()).joinToString("") { "%02x".format(it) } }
    }

    internal fun sha256(f: File): String {
        val md = MessageDigest.getInstance("SHA-256")
        f.inputStream().use { input ->
            val buf = ByteArray(64 * 1024)
            while (true) {
                val n = input.read(buf)
                if (n < 0) break
                md.update(buf, 0, n)
            }
        }
        return md.digest().joinToString("") { "%02x".format(it) }
    }

    private fun install(ctx: Context, apk: File) {
        val installer = ctx.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(ctx.packageName)
            setSize(apk.length())
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
            }
        }
        val id = installer.createSession(params)
        installer.openSession(id).use { session ->
            session.openWrite("base.apk", 0, apk.length()).use { out ->
                apk.inputStream().use { it.copyTo(out) }
                session.fsync(out)
            }
            // The installer fills in the status extras, so the PendingIntent must be mutable.
            val done = PendingIntent.getBroadcast(
                ctx, id, Intent(ctx, UpdateResultReceiver::class.java).setPackage(ctx.packageName),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
            )
            session.commit(done.intentSender)
        }
    }

    /** Android asks somebody to confirm this app's own update. */
    @Volatile var asking = false
        private set

    /** Called with the installer's answer. A user-confirmation request becomes a notification. */
    internal fun onResult(ctx: Context, intent: Intent) {
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
        val msg = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)
        asking = status == PackageInstaller.STATUS_PENDING_USER_ACTION
        if (status == PackageInstaller.STATUS_SUCCESS) DebugLog.i(TAG, "update installed")
        if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) {
            DebugLog.i(TAG, "Android wants a tap to install the update")
            @Suppress("DEPRECATION")
            val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
            val tap = PendingIntent.getActivity(ctx, 0, confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            val n = NotificationCompat.Builder(ctx, AgentApp.CH_SETUP)
                .setSmallIcon(R.drawable.ic_notification)
                .setContentTitle(ctx.getString(R.string.update_ready))
                .setContentText(ctx.getString(R.string.update_tap))
                .setContentIntent(tap)
                .setAutoCancel(true)
                .build()
            ctx.getSystemService(NotificationManager::class.java).notify(NOTIFY_ID, n)
        } else if (status != PackageInstaller.STATUS_SUCCESS) {
            DebugLog.w(TAG, "update failed: $status $msg")
        }
    }
}

class UpdateResultReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = Updater.onResult(context, intent)
}
