package io.github.cerothen.themis.agent

import android.accessibilityservice.AccessibilityService
import android.graphics.Bitmap
import android.os.Build
import android.os.SystemClock
import android.view.Display
import android.view.accessibility.AccessibilityEvent
import androidx.annotation.RequiresApi
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.SettingsGuard
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * Tracks the app in front and sends the child home from a blocked app on tiers below Device
 * Owner. As Device Owner it only tracks; suspension does the blocking.
 */
class BlockerAccessibilityService : AccessibilityService() {
    /** Counts the last minutes down, on top of every app. Only this service may do that without another permission. */
    val countdown = CountdownBar(this)
    val touches = TouchWatch(this)

    override fun onConfigurationChanged(newConfig: android.content.res.Configuration) {
        super.onConfigurationChanged(newConfig)
        countdown.turned()
    }

    override fun onServiceConnected() {
        instance = this
        countdown.show(null) // Android may connect a running service again, without the windows it had; the next look shows it
        touches.start()
        DebugLog.i(TAG, "accessibility service connected")
        AgentService.poke(this)
    }

    private val webTracker = io.github.cerothen.themis.domain.WebVisitTracker()
    private var lastBarRead = 0L

    private var lastGuardLook = 0L

    override fun onAccessibilityEvent(event: AccessibilityEvent) {
        val pkg = event.packageName?.toString() ?: return
        val rules = AgentApp.from(this).enforcer.rulesNow()
        if (rules?.flag("web.history", true) == true) BROWSER_BARS[pkg]?.let { readAddressBar(pkg, it) }
        if (rules?.flag("android.settings_guard", true) == true) guardSettings(pkg)
        if (event.eventType != AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED) return
        if (pkg == "com.android.systemui" && SignInHold.held) closeShade()
        // Android's own page over an app this one suspended.
        if (event.className?.endsWith("SuspendedAppActivity") == true) AgentService.lockedTapped()
        if (pkg == currentPackage) return
        currentPackage = pkg
        changedAt = SystemClock.uptimeMillis()
        DebugLog.d(TAG) { "in front: $pkg" }
        AgentService.poke(this)
    }

    /** Notifications and quick settings stay shut while the device waits for a sign-in; with full control they don't open at all. */
    private fun closeShade() {
        if (getSystemService(android.app.KeyguardManager::class.java).isKeyguardLocked) return
        if (Build.VERSION.SDK_INT >= 31) performGlobalAction(GLOBAL_ACTION_DISMISS_NOTIFICATION_SHADE)
        else @Suppress("DEPRECATION") sendBroadcast(android.content.Intent(android.content.Intent.ACTION_CLOSE_SYSTEM_DIALOGS))
    }

    /** Records the page a browser shows, unless the child is typing in the address bar. */
    private fun readAddressBar(pkg: String, ids: List<String>) {
        val now = android.os.SystemClock.elapsedRealtime()
        if (now - lastBarRead < 1000) return
        lastBarRead = now
        val root = rootInActiveWindow ?: return
        if (root.packageName?.toString() != pkg) return
        val node = ids.firstNotNullOfOrNull { id -> root.findAccessibilityNodeInfosByViewId("$pkg:id/$id").firstOrNull() } ?: return
        if (node.isFocused) return
        val url = webTracker.observe(node.text?.toString(), System.currentTimeMillis()) ?: return
        val app = AgentApp.from(this)
        val child = app.enforcer.childId() ?: return
        app.store.addEvent(DeviceEvent(DeviceEvent.WEB, child, java.time.Instant.now().toString(), seq = app.store.takeSeq(), url = "https://$url", browser = pkg))
    }

    /** Sends the child back out of a system screen that could switch this app off ([SettingsGuard]). */
    private fun guardSettings(pkg: String) {
        val app = AgentApp.from(this)
        val store = app.store
        if (store.rules == null || SystemClock.elapsedRealtime() < graceUntil || Lockout.state(store) == Lockout.State.RELEASED) return
        if (!SettingsGuard.watches(pkg, app.enforcer.pausedNow(), Updater.asking)) return
        val now = android.os.SystemClock.elapsedRealtime()
        if (now - lastGuardLook < SettingsGuard.THROTTLE_MS) return
        lastGuardLook = now
        val root = rootInActiveWindow ?: return
        if (root.packageName?.toString() != pkg) return
        val name = applicationInfo.loadLabel(packageManager).toString()
        if (!SettingsGuard.showsAgent(texts(root), name)) return
        DebugLog.i(TAG, "sent out of $pkg, which showed this app's settings")
        performGlobalAction(GLOBAL_ACTION_BACK)
        performGlobalAction(GLOBAL_ACTION_HOME)
        android.widget.Toast.makeText(this, getString(R.string.settings_guarded), android.widget.Toast.LENGTH_LONG).show()
    }

    /** Every text and description on screen, depth first, at most 400 nodes. */
    private fun texts(root: android.view.accessibility.AccessibilityNodeInfo): Sequence<CharSequence?> = sequence {
        val stack = ArrayDeque(listOf(root))
        var seen = 0
        while (stack.isNotEmpty() && seen++ < 400) {
            val n = stack.removeLast()
            yield(n.text)
            yield(n.contentDescription)
            for (i in n.childCount - 1 downTo 0) n.getChild(i)?.let { stack.addLast(it) }
        }
    }

    override fun onInterrupt() = DebugLog.d(TAG) { "interrupted" }

    override fun onDestroy() { DebugLog.w(TAG, "accessibility service stopped"); countdown.show(null); touches.stop(); instance = null; currentPackage = null; super.onDestroy() }

    companion object {
        private const val TAG = "Accessibility"

        /** Address bar view IDs of supported browsers; they can change between browser versions. */
        private val BROWSER_BARS = mapOf(
            "com.android.chrome" to listOf("url_bar"),
            "com.chrome.beta" to listOf("url_bar"),
            "com.microsoft.emmx" to listOf("url_bar"),
            "com.brave.browser" to listOf("url_bar"),
            "org.mozilla.firefox" to listOf("mozac_browser_toolbar_url_view", "url_bar_title"),
            "com.sec.android.app.sbrowser" to listOf("location_bar_edit_text"),
        )
        @Volatile private var instance: BlockerAccessibilityService? = null
        /** When [currentPackage] last changed, on the clock that stands still in sleep. */
        @Volatile private var changedAt = 0L

        /** The app whose window has the focus, asked of Android; null when it doesn't say. */
        fun focused(): String? = runCatching { instance?.rootInActiveWindow?.packageName?.toString() }.getOrNull()

        /**
         * The app in front. Android doesn't announce every change: going back to an app from the
         * notifications or the lock screen often comes without one. So once the last news is a few
         * seconds old, the focused window decides.
         */
        fun front(): String? {
            val told = currentPackage ?: return focused().also { currentPackage = it }
            if (SystemClock.uptimeMillis() - changedAt < 3_000) return told
            val now = focused() ?: return told
            if (now != told && currentPackage == told) {
                DebugLog.d(TAG) { "in front without news: $now, not $told" }
                currentPackage = now
            }
            return now
        }
        // Since the start of the device: setting the clock back must not make it longer.
        @Volatile private var graceUntil = 0L

        /** Lets a guardian who entered the override PIN into the guarded settings for 10 minutes. */
        fun adminGrace() { graceUntil = SystemClock.elapsedRealtime() + 10 * 60_000L }
        @Volatile var currentPackage: String? = null
            private set

        fun goHome() { instance?.performGlobalAction(GLOBAL_ACTION_HOME) }

        /** The running service, for remote control. */
        fun service(): BlockerAccessibilityService? = instance

        /** Sends the child home from a blocked app and explains why. */
        fun block(why: io.github.cerothen.themis.domain.Verdict.Block?, label: String?) {
            val s = instance ?: return DebugLog.w(TAG, "cannot block $label: the accessibility service is not running")
            DebugLog.i(TAG, "sent home from $label: ${why?.reason}")
            s.performGlobalAction(GLOBAL_ACTION_HOME)
            runCatching { BlockedActivity.show(s, why, label) }.onFailure { DebugLog.w(TAG, "blocked screen not shown", it) }
        }

        /** Whether the window in front has a password field. */
        fun showsPassword(): Boolean {
            val stack = ArrayDeque(listOf(instance?.rootInActiveWindow ?: return false))
            var seen = 0
            while (stack.isNotEmpty() && seen++ < 300) {
                val n = stack.removeLast()
                if (n.isPassword) return true
                for (i in n.childCount - 1 downTo 0) n.getChild(i)?.let { stack.addLast(it) }
            }
            return false
        }

        /** Why [capture] can't run here, or null when it can. */
        fun captureUnavailable(): String? = when {
            Build.VERSION.SDK_INT < Build.VERSION_CODES.R -> "Screenshots need Android 11 or newer"
            instance == null -> "The accessibility service is off"
            else -> null
        }

        /** Takes a screenshot of the default display as JPEG, at most [maxSide] pixels on its long side. */
        @RequiresApi(Build.VERSION_CODES.R)
        /** Has [read] look at a picture of the screen, which is gone afterwards. */
        suspend fun <T> capture(maxSide: Int, read: (Bitmap) -> T): T {
            val svc = instance ?: throw IllegalStateException("The accessibility service is off")
            val shot = suspendCancellableCoroutine<ScreenshotResult> { cont ->
                svc.takeScreenshot(Display.DEFAULT_DISPLAY, svc.mainExecutor, object : TakeScreenshotCallback {
                    override fun onSuccess(result: ScreenshotResult) { cont.resume(result) }
                    override fun onFailure(errorCode: Int) {
                        cont.resumeWithException(if (errorCode == ERROR_TAKE_SCREENSHOT_INTERVAL_TIME_SHORT) ScreenshotTooSoon() else IllegalStateException("Screenshot failed (code $errorCode)"))
                    }
                })
            }
            val buffer = shot.hardwareBuffer
            try {
                val hw = Bitmap.wrapHardwareBuffer(buffer, shot.colorSpace)
                    ?: throw IllegalStateException("Screenshot could not be read")
                val soft = hw.copy(Bitmap.Config.ARGB_8888, false)
                hw.recycle()
                val scale = maxSide.toFloat() / maxOf(soft.width, soft.height)
                val out = if (scale < 1f) {
                    Bitmap.createScaledBitmap(soft, (soft.width * scale).toInt(), (soft.height * scale).toInt(), true)
                        .also { soft.recycle() }
                } else soft
                return try { read(out) } finally { out.recycle() }
            } finally {
                buffer.close()
            }
        }
    }
}

/** Android gives a service only so many screenshots a second. */
class ScreenshotTooSoon : IllegalStateException("Screenshots came too fast")
