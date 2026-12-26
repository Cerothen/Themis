package io.github.cerothen.themis.agent

import android.app.KeyguardManager
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.PowerManager
import android.view.accessibility.AccessibilityNodeInfo
import androidx.core.app.NotificationCompat
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import io.github.cerothen.themis.domain.ApkBundle
import java.io.File
import java.util.zip.ZipFile

/**
 * Installs apps for the install_app command: a file from the server, or an app of the store.
 * A file usually needs nobody at the device ([Installer]); Android lets only the store itself install
 * from the store, so there this app opens the page and presses Install.
 */
object AppInstaller {
    private const val TAG = "AppInstaller"
    private const val STORE_MS = 15 * 60_000L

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
            val refused = Installer.install(ctx, parts, name)
            when {
                refused == null -> "Installed $name"
                refused.confirm != null -> {
                    offer(ctx, name, refused.confirm)
                    "Asked whoever uses the device to install $name"
                }
                refused.reason == Installer.Reason.VERIFICATION -> throw IllegalStateException("Android refused it, because Google doesn't know who made this app" + withoutAdb(refused.adb))
                else -> throw IllegalStateException(refused.message)
            }
        } finally {
            dir.deleteRecursively()
        }
    }

    /** Why the device's own wireless debugging couldn't install it either, as the end of a sentence. */
    internal fun withoutAdb(why: Installer.Adb?): String = if (why == null) "" else ", and " + when (why) {
        Installer.Adb.OLD_ANDROID -> "installing it without anyone at the device needs Android 11 or newer"
        Installer.Adb.NO_WIFI -> "the device isn't in a Wi-Fi, which its own wireless debugging needs"
        Installer.Adb.UNTRUSTED_WIFI -> "wireless debugging isn't allowed in the Wi-Fi it is in"
        Installer.Adb.FAILED -> "installing it over the device's own wireless debugging failed"
        Installer.Adb.NOT_PAIRED -> "the app may not use the device's own wireless debugging; the USB setup allows it"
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
