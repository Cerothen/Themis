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

    override fun onAccessibilityEvent(event: AccessibilityEvent) {
        if (event.eventType != AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED) return
        val pkg = event.packageName?.toString() ?: return
        if (pkg == currentPackage) return
        currentPackage = pkg
        AgentService.poke(this)
    }

    override fun onInterrupt() {}

    override fun onDestroy() { instance = null; currentPackage = null; super.onDestroy() }

    companion object {
        @Volatile private var instance: BlockerAccessibilityService? = null
        @Volatile var currentPackage: String? = null
            private set

        fun goHome() { instance?.performGlobalAction(GLOBAL_ACTION_HOME) }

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
