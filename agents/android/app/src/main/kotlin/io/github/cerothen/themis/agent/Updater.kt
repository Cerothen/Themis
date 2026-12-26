package io.github.cerothen.themis.agent

import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.content.pm.PackageInfoCompat
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import java.io.File
import java.security.MessageDigest

/** Why the app couldn't update itself to one version, kept so that the same file isn't fetched at every check-in. */
@Serializable
data class UpdateProblem(
    val versionCode: Long, val version: String, val reason: String, val adb: String? = null, val message: String? = null,
    /** When it was last tried, in wall-clock millis. */
    val at: Long,
)

/**
 * Updates the app from the release the server offers, without anyone at the device where that is
 * possible ([Installer]). What stands in the way is kept and reported to parents.
 */
object Updater {
    private const val TAG = "Updater"
    private const val NOTIFY_ID = 4
    private const val HOUR = 3_600_000L

    /** What happened, for the command result and logs. */
    sealed class Outcome(val message: String) {
        class UpToDate(m: String) : Outcome(m)
        class Started(m: String) : Outcome(m)
        class Refused(m: String) : Outcome(m)
    }

    private val one = Mutex()

    /**
     * Checks for a newer release and installs it. Without [force], one that couldn't be installed
     * is tried again once a day, or every few hours when only the right Wi-Fi was missing.
     */
    suspend fun check(ctx: Context, force: Boolean): Outcome = one.withLock {
        val app = AgentApp.from(ctx)
        val s = app.store
        if (s.accountOf != null) return Outcome.UpToDate("The app in the device's main user updates it for everybody")
        val latest = app.client.latestApp() ?: return Outcome.UpToDate("The server has no app release")
        val own = ownVersion(ctx)
        fun problem(reason: Installer.Reason, adb: Installer.Adb? = null, message: String? = null) {
            val before = s.updateProblem
            s.updateProblem = UpdateProblem(latest.versionCode, latest.version, reason.name.lowercase(), adb?.name?.lowercase(), message?.take(500)?.ifEmpty { null }, System.currentTimeMillis())
            // Parents hear about it with the next status; no need to wait for the usual one.
            if (before?.versionCode != latest.versionCode || before.reason != s.updateProblem?.reason) AgentService.checkinNow(ctx)
        }
        when {
            latest.packageName != ctx.packageName -> return Outcome.Refused("The server's release is a different app (${latest.packageName})")
            latest.versionCode <= own -> {
                if (s.updateProblem != null) ctx.getSystemService(NotificationManager::class.java).cancel(NOTIFY_ID)
                s.updateProblem = null
                return Outcome.UpToDate("Already on ${latest.version} or newer")
            }
            latest.minSdk > Build.VERSION.SDK_INT -> return Outcome.Refused("${latest.version} needs a newer Android version")
            !accepts(ownSigners(ctx), latest) -> {
                problem(Installer.Reason.KEY)
                return Outcome.Refused("${latest.version} is signed with a key this app doesn't accept; set this device up again to update")
            }
        }
        val last = s.updateProblem?.takeIf { it.versionCode == latest.versionCode }
        if (last != null && !force && !again(last, System.currentTimeMillis())) return Outcome.UpToDate("${latest.version} couldn't be installed; it is tried again later")
        DebugLog.i(TAG, "updating from $own to ${latest.versionCode} (${latest.version})")
        val apk = File(ctx.cacheDir, "update.apk")
        val refused = try {
            app.client.downloadApp(apk)
            val sum = withContext(Dispatchers.IO) { sha256(apk) }
            if (!sum.equals(latest.sha256, ignoreCase = true)) return Outcome.Refused("Download was corrupted; will retry")
            Installer.install(ctx, listOf(apk), latest.version)
        } finally {
            apk.delete()
        }
        // Mostly Android has ended this app by now and started the new version.
        if (refused == null) return Outcome.Started("Installing ${latest.version}")
        problem(refused.reason, refused.adb, refused.message)
        if (refused.confirm != null) {
            offer(ctx, refused.confirm)
            return Outcome.Started("Android wants somebody at the device to confirm ${latest.version}${AppInstaller.withoutAdb(refused.adb)}")
        }
        val why = if (refused.reason == Installer.Reason.VERIFICATION) "Android refused ${latest.version}, because Google doesn't know who made this app" else "Android refused ${latest.version} (${refused.message})"
        return Outcome.Refused(why + AppInstaller.withoutAdb(refused.adb))
    }

    fun ownVersion(ctx: Context): Long = PackageInfoCompat.getLongVersionCode(ctx.packageManager.getPackageInfo(ctx.packageName, 0))

    /** What still keeps this app from updating; null when nothing does. */
    fun problem(ctx: Context): UpdateProblem? = AgentApp.from(ctx).store.updateProblem?.takeIf { it.versionCode > ownVersion(ctx) }

    /** Android takes an update by a key this app has, or by a newer one that this app's key vouches for. */
    internal fun accepts(own: List<String>, latest: ServerClient.LatestApp): Boolean {
        val takes = latest.signers.ifEmpty { listOf(latest.signedBy).filter { it.isNotEmpty() } }
        return takes.isEmpty() || own.any { it in takes }
    }

    internal fun again(last: UpdateProblem, now: Long): Boolean =
        now - last.at !in 0 until if (last.adb == "no_wifi" || last.adb == "untrusted_wifi") 3 * HOUR else 24 * HOUR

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

    /** Android asks somebody to confirm this app's own update. */
    @Volatile var asking = false
        private set

    /** Whoever was asked has answered. */
    internal fun answered(status: Int) { if (status != PackageInstaller.STATUS_PENDING_USER_ACTION) asking = false }

    private fun offer(ctx: Context, confirm: Intent) {
        asking = true
        val tap = PendingIntent.getActivity(ctx, 0, confirm, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n = NotificationCompat.Builder(ctx, AgentApp.CH_SETUP)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(ctx.getString(R.string.update_ready))
            .setContentText(ctx.getString(R.string.update_tap))
            .setContentIntent(tap)
            .setAutoCancel(true)
            .build()
        ctx.getSystemService(NotificationManager::class.java).notify(NOTIFY_ID, n)
    }
}
