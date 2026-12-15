package io.github.cerothen.themis.agent

import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.os.Build
import android.util.Log
import androidx.core.app.NotificationCompat
import java.io.File
import java.security.MessageDigest

/**
 * Installs and removes other apps for install_app and uninstall_app commands. As Device Owner
 * both are silent; on lower tiers the child gets a notification to confirm.
 */
object AppInstaller {
    private const val TAG = "AppInstaller"
    private const val EXTRA_LABEL = "label"
    private const val EXTRA_REMOVE = "remove"

    /** Downloads, verifies and starts installing; returns a message for the command result. */
    suspend fun install(ctx: Context, apkId: String, pkg: String, label: String, sha256: String, minSdk: Int): String {
        if (minSdk > Build.VERSION.SDK_INT) throw IllegalStateException("$label needs Android SDK $minSdk; this tablet has ${Build.VERSION.SDK_INT}")
        val app = AgentApp.from(ctx)
        val apk = File(ctx.cacheDir, "install-$apkId.apk")
        try {
            app.client.downloadLibraryApk(apkId, apk)
            if (!sha256.equals(digest(apk), ignoreCase = true)) throw IllegalStateException("download didn't match its checksum")
            val installer = ctx.packageManager.packageInstaller
            val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
                setAppPackageName(pkg)
                setSize(apk.length())
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
            }
            val id = installer.createSession(params)
            installer.openSession(id).use { session ->
                session.openWrite("base.apk", 0, apk.length()).use { out ->
                    apk.inputStream().use { it.copyTo(out) }
                    session.fsync(out)
                }
                session.commit(result(ctx, id, label, remove = false))
            }
        } finally {
            apk.delete()
        }
        return if (app.enforcer.isDeviceOwner) "Installing $label" else "Asked the child to confirm installing $label"
    }

    fun uninstall(ctx: Context, pkg: String): String {
        if (pkg == ctx.packageName) throw IllegalArgumentException("use offboard to remove this app")
        val label = runCatching { ctx.packageManager.getApplicationLabel(ctx.packageManager.getApplicationInfo(pkg, 0)).toString() }
            .getOrElse { throw IllegalStateException("$pkg isn't installed") }
        ctx.packageManager.packageInstaller.uninstall(pkg, result(ctx, pkg.hashCode(), label, remove = true))
        return if (AgentApp.from(ctx).enforcer.isDeviceOwner) "Removing $label" else "Asked the child to confirm removing $label"
    }

    private fun result(ctx: Context, code: Int, label: String, remove: Boolean) = PendingIntent.getBroadcast(
        ctx, code,
        Intent(ctx, InstallResultReceiver::class.java).setPackage(ctx.packageName).putExtra(EXTRA_LABEL, label).putExtra(EXTRA_REMOVE, remove),
        // The installer fills in the status extras, so the PendingIntent must be mutable.
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
    ).intentSender

    private fun digest(f: File): String {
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

    internal fun onResult(ctx: Context, intent: Intent) {
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
        val label = intent.getStringExtra(EXTRA_LABEL) ?: "an app"
        val remove = intent.getBooleanExtra(EXTRA_REMOVE, false)
        if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) {
            @Suppress("DEPRECATION")
            val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
            val tap = PendingIntent.getActivity(ctx, label.hashCode(), confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            val n = NotificationCompat.Builder(ctx, AgentApp.CH_SETUP)
                .setSmallIcon(R.drawable.ic_shield)
                .setContentTitle(if (remove) "A parent is removing $label" else "A parent sent you $label")
                .setContentText(if (remove) "Tap to confirm removing it." else "Tap to install it.")
                .setContentIntent(tap)
                .setAutoCancel(true)
                .build()
            ctx.getSystemService(NotificationManager::class.java).notify(label.hashCode(), n)
        } else if (status != PackageInstaller.STATUS_SUCCESS) {
            Log.w(TAG, "${if (remove) "uninstall" else "install"} of $label failed: $status ${intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)}")
        } else {
            AgentService.poke(ctx) // report the new app list soon
        }
    }
}

class InstallResultReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = AppInstaller.onResult(context, intent)
}
