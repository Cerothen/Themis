package io.github.cerothen.themis.agent

import android.accessibilityservice.AccessibilityService
import android.accessibilityservice.GestureDescription
import android.content.Context
import android.graphics.Path
import android.util.DisplayMetrics
import android.view.WindowManager
import kotlinx.serialization.Serializable

/** One remote-control action from a guardian (coordinates are fractions of the screen). */
@Serializable
data class RemoteInput(
    val kind: String,
    val x: Double = 0.0,
    val y: Double = 0.0,
    val x2: Double = 0.0,
    val y2: Double = 0.0,
    val durationMs: Int = 0,
    val text: String = "",
    val key: String = "",
    val mods: List<String> = emptyList(),
)

/** Plays guardian input through the accessibility service: no prompt, works unattended. */
object RemoteControl {
    fun available(): Boolean = BlockerAccessibilityService.service() != null

    @Suppress("DEPRECATION")
    private fun screen(ctx: Context): Pair<Float, Float> {
        val m = DisplayMetrics()
        ctx.getSystemService(WindowManager::class.java).defaultDisplay.getRealMetrics(m)
        return m.widthPixels.toFloat() to m.heightPixels.toFloat()
    }

    fun perform(ctx: Context, i: RemoteInput): Boolean {
        val s = BlockerAccessibilityService.service() ?: return false.also { DebugLog.w("RemoteControl", "${i.kind} ignored: the accessibility service is off") }
        val (w, h) = screen(ctx)
        fun px(f: Double, size: Float) = (f.coerceIn(0.0, 1.0) * (size - 1)).toFloat()
        val done = when (i.kind) {
            "back" -> s.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK)
            "home" -> s.performGlobalAction(AccessibilityService.GLOBAL_ACTION_HOME)
            "recents" -> s.performGlobalAction(AccessibilityService.GLOBAL_ACTION_RECENTS)
            "notifications" -> s.performGlobalAction(AccessibilityService.GLOBAL_ACTION_NOTIFICATIONS)
            "tap", "long_press", "swipe" -> {
                val path = Path().apply {
                    moveTo(px(i.x, w), px(i.y, h))
                    if (i.kind == "swipe") lineTo(px(i.x2, w), px(i.y2, h)) else lineTo(px(i.x, w) + 1, px(i.y, h))
                }
                val dur = when (i.kind) {
                    "tap" -> 50L
                    "long_press" -> 700L
                    else -> i.durationMs.toLong().coerceIn(80, 3000)
                }
                s.dispatchGesture(GestureDescription.Builder().addStroke(GestureDescription.StrokeDescription(path, 0, dur)).build(), null, null)
            }
            "text" -> RemoteKeys.text(s, i.text)
            "key" -> RemoteKeys.key(s, i.key, i.mods)
            else -> false
        }
        DebugLog.d("RemoteControl") { "${i.kind} ${if (done) "sent" else "refused by Android"}" }
        return done
    }
}
