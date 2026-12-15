package io.github.cerothen.themis.agent

import android.accessibilityservice.AccessibilityService
import android.graphics.Bitmap
import android.os.Build
import android.view.Display
import android.view.accessibility.AccessibilityEvent
import androidx.annotation.RequiresApi
import kotlinx.coroutines.suspendCancellableCoroutine
import java.io.ByteArrayOutputStream
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * Tracks the app in front and sends the child home from a blocked app on tiers below Device
 * Owner. As Device Owner it only tracks; suspension does the blocking.
 */
class BlockerAccessibilityService : AccessibilityService() {
    override fun onServiceConnected() { instance = this }

    private val webTracker = io.github.cerothen.themis.domain.WebVisitTracker()
    private var lastBarRead = 0L

    override fun onAccessibilityEvent(event: AccessibilityEvent) {
        val pkg = event.packageName?.toString() ?: return
        BROWSER_BARS[pkg]?.let { readAddressBar(pkg, it) }
        if (event.eventType != AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED) return
        if (pkg == currentPackage) return
        currentPackage = pkg
        AgentService.poke(this)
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
        AgentApp.from(this).enforcer.recordWebVisit(url, pkg)
    }

    override fun onInterrupt() {}

    override fun onDestroy() { instance = null; currentPackage = null; super.onDestroy() }

    companion object {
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
        @Volatile var currentPackage: String? = null
            private set

        fun goHome() { instance?.performGlobalAction(GLOBAL_ACTION_HOME) }

        /** Sends the child home from a blocked app and explains why. */
        fun block(reason: io.github.cerothen.themis.domain.BlockReason?, label: String?) {
            val s = instance ?: return
            s.performGlobalAction(GLOBAL_ACTION_HOME)
            runCatching { BlockedActivity.show(s, reason, label) }
        }

        /** Why [capture] can't run here, or null when it can. */
        fun captureUnavailable(): String? = when {
            Build.VERSION.SDK_INT < Build.VERSION_CODES.R -> "Screenshots need Android 11 or newer"
            instance == null -> "The accessibility service is off"
            else -> null
        }

        /** Takes a screenshot of the default display as JPEG, at most [maxSide] pixels on its long side. */
        @RequiresApi(Build.VERSION_CODES.R)
        suspend fun capture(maxSide: Int = 1600, quality: Int = 70): ByteArray {
            val svc = instance ?: throw IllegalStateException("The accessibility service is off")
            val shot = suspendCancellableCoroutine<ScreenshotResult> { cont ->
                svc.takeScreenshot(Display.DEFAULT_DISPLAY, svc.mainExecutor, object : TakeScreenshotCallback {
                    override fun onSuccess(result: ScreenshotResult) { cont.resume(result) }
                    override fun onFailure(errorCode: Int) {
                        cont.resumeWithException(IllegalStateException("Screenshot failed (code $errorCode)"))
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
                return ByteArrayOutputStream().use { bytes ->
                    out.compress(Bitmap.CompressFormat.JPEG, quality, bytes)
                    out.recycle()
                    bytes.toByteArray()
                }
            } finally {
                buffer.close()
            }
        }
    }
}
