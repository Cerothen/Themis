package io.github.cerothen.themis.agent

import android.app.KeyguardManager
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.os.Build
import android.os.PowerManager
import android.view.accessibility.AccessibilityNodeInfo
import androidx.core.app.NotificationCompat
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import io.github.cerothen.themis.domain.ApkBundle
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import java.util.zip.ZipFile

/**
 * Installs apps for the install_app command: a file from the server, or an app of the store.
 * As Device Owner a file needs nobody at the device; Android lets only the store itself install
 * from the store, so there this app opens the page and presses Install.
 */
object AppInstaller {
    private const val TAG = "AppInstaller"
    private const val EXTRA_SESSION = "session"
    private const val EXTRA_LABEL = "label"
    private const val INSTALL_MS = 5 * 60_000L
    private const val STORE_MS = 15 * 60_000L

    /** What came of a session: null when it is installed, else why not. [asked] says that a person has to confirm. */
    private class Outcome(val error: String? = null, val asked: Boolean = false)

    private val waiting = ConcurrentHashMap<Int, CompletableDeferred<Outcome>>()

    // --- Files ---------------------------------------------------------------------------------

    suspend fun file(ctx: Context, id: String, name: String, sha256: String): String = withContext(Dispatchers.IO) {
        val app = AgentApp.from(ctx)
        val dir = File(ctx.cacheDir, "install-$id-${System.nanoTime()}").apply { mkdirs() }
        try {
            val file = File(dir, "download")
            app.client.downloadAppFile(id, file)
            check(Updater.sha256(file).equals(sha256, ignoreCase = true)) { "the download was damaged; try again" }
            val parts = ZipFile(file).use { zip ->
                if (zip.getEntry("AndroidManifest.xml") != null) listOf(file)
                else zip.entries().asSequence().filter { !it.isDirectory }.map { it.name }.toList().let { names ->
                    ApkBundle.otherProcessor(names, Build.SUPPORTED_ABIS.toList())?.let { throw IllegalStateException("this file is for devices with another processor ($it); this one has ${Build.SUPPORTED_ABIS.first()}") }
                    ApkBundle.parts(names, Build.SUPPORTED_ABIS.toList())
                }
                    .ifEmpty { throw IllegalStateException("there is no Android app in this file") }
                    .mapIndexed { i, entry -> File(dir, "$i.apk").also { out -> zip.getInputStream(zip.getEntry(entry)).use { s -> out.outputStream().use { s.copyTo(it) } } } }
            }
            val done = CompletableDeferred<Outcome>()
            val session = app.enforcer.device.installing { commit(ctx, parts, name, done) }
            val outcome = try { withTimeoutOrNull(INSTALL_MS) { done.await() } } finally { waiting -= session }
            when {
                outcome == null -> throw IllegalStateException("Android didn't finish within five minutes")
                outcome.asked -> "Asked whoever uses the device to install $name"
                outcome.error != null -> throw IllegalStateException(outcome.error)
                else -> "Installed $name"
            }
        } finally {
            dir.deleteRecursively()
        }
    }

    private fun commit(ctx: Context, parts: List<File>, label: String, done: CompletableDeferred<Outcome>): Int {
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

    internal fun onResult(ctx: Context, intent: Intent) {
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
        val label = intent.getStringExtra(EXTRA_LABEL).orEmpty()
        val done = waiting[intent.getIntExtra(EXTRA_SESSION, 0)]
        when (status) {
            PackageInstaller.STATUS_SUCCESS -> { DebugLog.i(TAG, "$label is installed"); done?.complete(Outcome()) }
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                @Suppress("DEPRECATION")
                val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
                offer(ctx, label, confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                done?.complete(Outcome(asked = true))
            }
            else -> {
                val why = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE) ?: "code $status"
                DebugLog.w(TAG, "$label was not installed: $status $why")
                done?.complete(Outcome(error = why))
            }
        }
    }

    /** A notification that a parent installs [label]; a tap opens [open]. */
    private fun offer(ctx: Context, label: String, open: Intent) {
        val tap = PendingIntent.getActivity(ctx, label.hashCode(), open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val n = NotificationCompat.Builder(ctx, AgentApp.CH_SETUP)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(ctx.getString(R.string.installing_app, label))
            .setContentText(ctx.getString(R.string.installing_app_tap))
            .setContentIntent(tap)
            .setAutoCancel(true)
            .build()
        ctx.getSystemService(NotificationManager::class.java).notify(label.hashCode(), n)
    }

    // --- The store -----------------------------------------------------------------------------

    suspend fun fromStore(ctx: Context, pkg: String, name: String): String {
        val app = AgentApp.from(ctx)
        if (installed(ctx, pkg)) return "$pkg is installed already"
        val page = ShareActivity.storePage(ctx, pkg)
        check(page.data?.scheme == "market") { "this device has no app store" }
        app.store.installWindow = InstallWindow(app.enforcer.childId(), pkg, System.currentTimeMillis() + STORE_MS)
        AgentService.poke(ctx)
        delay(1500) // the loop opens the store for this child
        val awake = ctx.getSystemService(PowerManager::class.java).isInteractive && !ctx.getSystemService(KeyguardManager::class.java).isKeyguardLocked
        val service = BlockerAccessibilityService.service()
        if (!awake || service == null) {
            offer(ctx, name, page)
            return "Asked whoever uses the device to install $name from the store: " + if (awake) "without the accessibility service this app can't press Install itself" else "the screen is off or locked"
        }
        withContext(Dispatchers.Main) { service.startActivity(page) }
        val store = page.`package` ?: page.resolveActivity(ctx.packageManager)?.packageName
        val pressed = withTimeoutOrNull(60_000L) {
            while (!service.pressInstall(store)) { delay(700); if (installed(ctx, pkg)) break }
            true
        } == true
        val here = withTimeoutOrNull(if (pressed) STORE_MS - 60_000L else 60_000L) {
            while (!installed(ctx, pkg)) delay(2000)
            true
        } == true
        return when {
            here -> { app.store.installWindow = null; AgentService.poke(ctx); "Installed $name" }
            pressed -> "The store was told to install $name, but it hasn't finished in 15 minutes"
            else -> { offer(ctx, name, page); "The store's page is open, but this app found no Install button to press; it may need a purchase, or this device can't run $name" }
        }
    }

    private fun installed(ctx: Context, pkg: String) = runCatching { ctx.packageManager.getPackageInfo(pkg, 0) }.isSuccess

    private fun BlockerAccessibilityService.pressInstall(store: String?): Boolean {
        val root = rootInActiveWindow?.takeIf { store == null || it.packageName?.toString() == store } ?: return false
        val todo = ArrayDeque(listOf(root))
        var seen = 0
        while (todo.isNotEmpty() && seen++ < 600) {
            val n = todo.removeFirst()
            if (ApkBundle.isInstallWord(n.text) || ApkBundle.isInstallWord(n.contentDescription)) {
                generateSequence(n) { it.parent }.take(5).firstOrNull { it.isClickable && it.isEnabled }
                    ?.let { if (it.performAction(AccessibilityNodeInfo.ACTION_CLICK)) return true.also { DebugLog.i(TAG, "pressed Install in the store") } }
            }
            for (i in 0 until n.childCount) n.getChild(i)?.let { todo.addLast(it) }
        }
        return false
    }
}

class InstallResultReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = AppInstaller.onResult(context, intent)
}
