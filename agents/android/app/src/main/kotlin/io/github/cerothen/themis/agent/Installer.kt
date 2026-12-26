package io.github.cerothen.themis.agent

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.os.Build
import android.os.UserManager
import android.provider.Settings
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File
import java.io.IOException
import java.io.OutputStream
import java.util.concurrent.ConcurrentHashMap

/**
 * Installs packages, this app's own update included. Android's installer comes first. Where that
 * refuses or wants somebody to confirm, root does it if a parent gave it, or else this device's own
 * wireless debugging, both without anyone at the device (docs/spec/device-onboarding.md, Updates).
 */
object Installer {
    private const val TAG = "Installer"
    private const val EXTRA_SESSION = "session"
    private const val EXTRA_LABEL = "label"
    private const val ANSWER_MS = 5 * 60_000L
    private const val CONNECT_MS = 30_000L

    /** Why Android's installer didn't do it; the names are those of the device API. */
    enum class Reason { VERIFICATION, TAP, KEY, OTHER }

    /** Why this device's own wireless debugging couldn't help; the names are those of the device API. */
    enum class Adb { OLD_ANDROID, NOT_PAIRED, NO_WIFI, UNTRUSTED_WIFI, FAILED }

    /**
     * Nothing worked. [message] is what Android said, and [confirm] opens its question when a tap
     * would do. [adb] is null when another way couldn't have helped, or wasn't tried.
     */
    class Refused(val reason: Reason, val message: String, val confirm: Intent? = null, val adb: Adb? = null)

    private class Answer(val status: Int, val message: String, val verification: Boolean, val confirm: Intent?)

    private val waiting = ConcurrentHashMap<Int, CompletableDeferred<Answer>>()

    /** Installs one app from its [parts]. Null when it is installed. An update of this app ends the process before that. */
    suspend fun install(ctx: Context, parts: List<File>, label: String): Refused? = withContext(Dispatchers.IO) {
        val app = AgentApp.from(ctx)
        val done = CompletableDeferred<Answer>()
        val installer = ctx.packageManager.packageInstaller
        val session = app.enforcer.device.installing { commit(ctx, parts, label, done) }
        val answer = try { withTimeoutOrNull(ANSWER_MS) { done.await() } } finally { waiting -= session }
            ?: return@withContext Refused(Reason.OTHER, "Android didn't finish within five minutes")
        if (answer.status == PackageInstaller.STATUS_SUCCESS) return@withContext null
        val reason = when {
            answer.verification -> Reason.VERIFICATION
            answer.confirm != null -> Reason.TAP
            answer.status == PackageInstaller.STATUS_FAILURE_CONFLICT && "INCOMPATIBLE" in answer.message -> Reason.KEY
            else -> Reason.OTHER
        }
        DebugLog.w(TAG, "$label: Android's installer said $reason, ${answer.status} ${answer.message}")
        val refused = Refused(reason, answer.message, answer.confirm)
        // A broken or unsuitable package is one for every way.
        if (answer.status in setOf(PackageInstaller.STATUS_FAILURE_INVALID, PackageInstaller.STATUS_FAILURE_CONFLICT, PackageInstaller.STATUS_FAILURE_STORAGE, PackageInstaller.STATUS_FAILURE_INCOMPATIBLE)) return@withContext refused
        // Another user's copy can't use the device's debugging, and root managers answer the main one only.
        if (app.store.accountOf != null) return@withContext refused
        if (Root.works(ctx)) {
            DebugLog.i(TAG, "$label: trying with root") // an update of this app ends it before it can say more
            try {
                app.enforcer.device.installing { throughPm(ctx, parts) { command, input -> asRoot(ctx, command, input) } }
                DebugLog.i(TAG, "$label is installed, with root")
                drop(installer, session)
                return@withContext null
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                DebugLog.w(TAG, "$label: root didn't help", e)
            }
        }
        try {
            overAdb(ctx) { adb ->
                DebugLog.i(TAG, "$label: trying over this device's own wireless debugging")
                app.enforcer.device.installing { throughPm(ctx, parts) { command, input -> adb.exec(command, input) } }
            }
            DebugLog.i(TAG, "$label is installed, over this device's own wireless debugging")
            drop(installer, session)
            null
        } catch (e: AdbUnavailable) {
            DebugLog.i(TAG, "$label: no wireless debugging: ${e.why}")
            Refused(reason, answer.message, answer.confirm, e.why)
        } catch (e: Exception) {
            if (e is CancellationException) throw e
            DebugLog.w(TAG, "$label: wireless debugging didn't help", e)
            Refused(reason, listOf(answer.message, e.message.orEmpty()).filter { it.isNotEmpty() }.joinToString("; "), answer.confirm, Adb.FAILED)
        }
    }

    /** The session Android wanted a tap for is of no use once the app is installed. */
    private fun drop(installer: PackageInstaller, session: Int) { runCatching { installer.abandonSession(session) } }

    // --- Android's installer ----------------------------------------------------------------------

    private fun commit(ctx: Context, parts: List<File>, label: String, done: CompletableDeferred<Answer>): Int {
        val installer = ctx.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setSize(parts.sumOf { it.length() })
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
        }
        val id = installer.createSession(params)
        waiting[id] = done
        try {
            installer.openSession(id).use { session ->
                for ((i, part) in parts.withIndex()) session.openWrite("part$i.apk", 0, part.length()).use { out ->
                    part.inputStream().use { it.copyTo(out) }
                    session.fsync(out)
                }
                val answer = PendingIntent.getBroadcast(
                    ctx, id, Intent(ctx, InstallResultReceiver::class.java).setPackage(ctx.packageName).putExtra(EXTRA_SESSION, id).putExtra(EXTRA_LABEL, label),
                    // The installer fills in the status extras, so the PendingIntent must be mutable.
                    PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
                )
                session.commit(answer.intentSender)
            }
        } catch (e: Exception) {
            waiting -= id
            runCatching { installer.abandonSession(id) }
            throw e
        }
        return id
    }

    internal fun onResult(intent: Intent) {
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
        val said = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE).orEmpty()
        val label = intent.getStringExtra(EXTRA_LABEL).orEmpty()
        @Suppress("DEPRECATION")
        val confirm = if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) else null
        // Android 16 and later say why with a reason of its own, or ask about the developer in a dialog of its own.
        val unknownDeveloper = intent.hasExtra(DEVELOPER_REASON) || confirm?.action == CONFIRM_DEVELOPER
        DebugLog.i(TAG, "$label: ${if (status == PackageInstaller.STATUS_SUCCESS) "installed" else "answer $status $said"}")
        // Once somebody was asked, nobody waits here for their answer.
        waiting[intent.getIntExtra(EXTRA_SESSION, 0)]?.complete(Answer(status, said.ifEmpty { if (confirm != null) "" else "code $status" }, unknownDeveloper, confirm?.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)))
            ?: Updater.answered(status)
    }

    private const val DEVELOPER_REASON = "android.content.pm.extra.DEVELOPER_VERIFICATION_FAILURE_REASON"
    private const val CONFIRM_DEVELOPER = "android.content.pm.action.CONFIRM_DEVELOPER_VERIFICATION"

    // --- As root or adb's shell -------------------------------------------------------------------

    /**
     * Android's `pm`, run by [shell] with a command and what to send to it. The files are sent rather
     * than named, so none has to lie where others can read it, and nothing is left when Android ends
     * this app to replace it. Throws with what `pm` said.
     */
    internal fun throughPm(ctx: Context, parts: List<File>, shell: (String, File?) -> String) {
        // This app stays the installer of record, so Android lets it update these apps by itself later.
        val said = shell("pm install-create -r -i ${ctx.packageName} --user ${DeviceUsers.myId} -S ${parts.sumOf { it.length() }}", null)
        val id = Regex("\\[(\\d+)]").find(said)?.groupValues?.get(1) ?: throw IllegalStateException(short(said))
        try {
            for ((i, part) in parts.withIndex()) {
                val out = shell("pm install-write -S ${part.length()} $id part$i.apk -", part)
                check("Success" in out) { short(out) }
            }
            val out = shell("pm install-commit $id", null)
            check("Success" in out) { short(out) }
        } catch (e: Exception) {
            runCatching { shell("pm install-abandon $id", null) }
            throw e
        }
    }

    private fun short(out: String) = out.trim().lineSequence().firstOrNull { it.isNotBlank() }?.take(300) ?: "pm said nothing"

    private fun asRoot(ctx: Context, command: String, input: File?): String {
        // Not every root manager hands its own input on to a program that Android's services read from, but all do to cat.
        val p = Root.process(ctx, if (input == null) command else "cat | $command")
        return try {
            send(input, p.outputStream)
            runCatching { p.outputStream.close() }
            p.inputStream.bufferedReader().readText().trim()
        } finally {
            p.destroy()
        }
    }

    private fun LocalAdb.exec(command: String, input: File?): String = openStream("exec:$command").use { s ->
        // pm reads as many bytes as it was told; the stream stays open for its answer.
        send(input, s.openOutputStream())
        s.openInputStream().bufferedReader().readText().trim()
    }

    /** When pm stops listening halfway, what it says is worth more than the broken pipe. */
    private fun send(input: File?, out: OutputStream) = try {
        input?.inputStream()?.use { it.copyTo(out, 64 * 1024) }
        out.flush()
    } catch (e: IOException) {
        DebugLog.w(TAG, "not everything was sent: ${e.message}")
    }

    private class AdbUnavailable(val why: Adb) : Exception(why.name)

    /** Runs [block] connected to this device's own wireless debugging, which is on just for that. */
    private fun <T> overAdb(ctx: Context, block: (LocalAdb) -> T): T {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) throw AdbUnavailable(Adb.OLD_ANDROID)
        if (!Offboarding.canRemoveSilently(ctx)) throw AdbUnavailable(Adb.NOT_PAIRED)
        if (ctx.getSystemService(UserManager::class.java).hasUserRestriction(UserManager.DISALLOW_DEBUGGING_FEATURES)) throw AdbUnavailable(Adb.FAILED)
        val wifi = ctx.getSystemService(android.net.ConnectivityManager::class.java).run { getNetworkCapabilities(activeNetwork)?.hasTransport(android.net.NetworkCapabilities.TRANSPORT_WIFI) == true }
        if (!wifi) throw AdbUnavailable(Adb.NO_WIFI)
        val cr = ctx.contentResolver
        val before = Settings.Global.getInt(cr, "adb_wifi_enabled", 0)
        try {
            Settings.Global.putInt(cr, "adb_wifi_enabled", 1)
            return LocalAdb(ctx).use { adb ->
                if (!adb.connectHere(ctx, CONNECT_MS)) {
                    // Android switches it off again by itself in a Wi-Fi that nobody trusted for it.
                    throw AdbUnavailable(if (Settings.Global.getInt(cr, "adb_wifi_enabled", 0) == 0) Adb.UNTRUSTED_WIFI else Adb.FAILED)
                }
                block(adb)
            }
        } finally {
            if (before == 0) runCatching { Settings.Global.putInt(cr, "adb_wifi_enabled", 0) }
        }
    }
}

class InstallResultReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = Installer.onResult(intent)
}
