package io.github.cerothen.themis.agent

import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import androidx.core.app.NotificationCompat

/**
 * Removes apps for the uninstall_app command. As Device Owner that is silent; on lower tiers the
 * child gets a notification to confirm.
 */
object AppRemover {
    private const val TAG = "AppRemover"
    private const val EXTRA_LABEL = "label"

    fun uninstall(ctx: Context, pkg: String): String {
        if (pkg == ctx.packageName) throw IllegalArgumentException("use offboard to remove this app")
        val label = runCatching { ctx.packageManager.getApplicationLabel(ctx.packageManager.getApplicationInfo(pkg, 0)).toString() }
            .getOrElse { throw IllegalStateException("$pkg isn't installed") }
        AgentApp.from(ctx).enforcer.device.letGo(pkg)
        ctx.packageManager.packageInstaller.uninstall(pkg, result(ctx, pkg.hashCode(), label))
        return if (AgentApp.from(ctx).enforcer.ownsUser) "Removing $label" else "Asked the child to confirm removing $label"
    }

    private fun result(ctx: Context, code: Int, label: String) = PendingIntent.getBroadcast(
        ctx, code,
        Intent(ctx, RemoveResultReceiver::class.java).setPackage(ctx.packageName).putExtra(EXTRA_LABEL, label),
        // The installer fills in the status extras, so the PendingIntent must be mutable.
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
    ).intentSender

    internal fun onResult(ctx: Context, intent: Intent) {
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
        val label = intent.getStringExtra(EXTRA_LABEL) ?: "an app"
        if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) {
            @Suppress("DEPRECATION")
            val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
            val tap = PendingIntent.getActivity(ctx, label.hashCode(), confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            val n = NotificationCompat.Builder(ctx, AgentApp.CH_SETUP)
                .setSmallIcon(R.drawable.ic_notification)
                .setContentTitle(ctx.getString(R.string.removing_app, label))
                .setContentText(ctx.getString(R.string.removing_app_tap))
                .setContentIntent(tap)
                .setAutoCancel(true)
                .build()
            ctx.getSystemService(NotificationManager::class.java).notify(label.hashCode(), n)
        } else if (status != PackageInstaller.STATUS_SUCCESS) {
            DebugLog.w(TAG, "uninstall of $label failed: $status ${intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)}")
        } else {
            AgentService.poke(ctx) // report the new app list soon
        }
    }
}

class RemoveResultReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = AppRemover.onResult(context, intent)
}
