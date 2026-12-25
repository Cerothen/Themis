package io.github.cerothen.themis.agent

import android.accessibilityservice.AccessibilityService
import android.annotation.SuppressLint
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.Point
import android.graphics.Typeface
import android.hardware.display.DisplayManager
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.view.Display
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.WindowManager
import android.view.accessibility.AccessibilityEvent
import io.github.cerothen.themis.domain.CountdownLook
import kotlin.math.abs
import kotlin.math.roundToInt

/**
 * A small bar over every app that counts the child's last minutes down. It can be dragged
 * anywhere and stays there. It is a window of the accessibility service: other apps still get
 * every touch beside it.
 */
class CountdownBar(private val service: AccessibilityService) {
    /** What is left. It stands still while the app in front doesn't use time. */
    data class Left(val look: CountdownLook, val seconds: Long, val runs: Boolean)

    private val main = Handler(Looper.getMainLooper())
    private val wm get() = service.getSystemService(WindowManager::class.java)
    private val store get() = AgentApp.from(service).store
    private var bar: Bar? = null
    private var look = CountdownLook(1, 0)
    private var runs = false
    private var leftMs = 0L
    /** When nothing is left, by the time since the start of the device. */
    private var endsAt = 0L

    /** Shows what is left, or nothing. Between calls the bar counts by itself. */
    fun show(left: Left?) {
        main.post { if (left == null) hide() else put(left) }
    }

    /** The screen was turned or folded. */
    fun turned() { bar?.let { it.post { it.place() } } }

    private fun put(left: Left) {
        val end = SystemClock.elapsedRealtime() + left.seconds * 1000
        // Whole seconds arrive, so a small difference is no news and would make the bar stutter.
        if (bar == null || !runs || !left.runs || abs(end - endsAt) > 2000) endsAt = end
        look = left.look
        runs = left.runs
        leftMs = left.seconds * 1000
        if (bar == null) {
            val b = Bar()
            runCatching { wm.addView(b, b.params) }
                .onSuccess { bar = b }
                .onFailure { DebugLog.w(TAG, "the countdown can't be shown", it) }
        }
        bar?.step()
    }

    private fun hide() {
        val b = bar ?: return
        bar = null
        b.removeCallbacks(b.next)
        runCatching { wm.removeViewImmediate(b) }
    }

    private fun now(): Long = if (runs) (endsAt - SystemClock.elapsedRealtime()).coerceAtLeast(0) else leftMs

    @SuppressLint("ViewConstructor")
    private inner class Bar : View(service) {
        private val dp = resources.displayMetrics.density
        private val wide = (WIDTH * dp).roundToInt()
        private val high = (HEIGHT * dp).roundToInt()
        val next = Runnable { step() }

        val params = WindowManager.LayoutParams(
            wide, high, WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
            WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL or WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
            PixelFormat.TRANSLUCENT,
        ).apply { gravity = Gravity.TOP or Gravity.START }

        private val fill = Paint(Paint.ANTI_ALIAS_FLAG)
        private val edge = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE; strokeWidth = 1.5f * dp; color = 0xE6FFFFFF.toInt() }
        private val text = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = 0xFFFFFFFF.toInt()
            textSize = 17 * dp
            typeface = Typeface.create("sans-serif-medium", Typeface.BOLD)
            textAlign = Paint.Align.CENTER
            fontFeatureSettings = "tnum"
            setShadowLayer(2.5f * dp, 0f, 0.5f * dp, 0xFF000000.toInt())
        }
        private val shape = Path()
        private var told = -1L

        init { spot() }

        /** Puts the bar where the child left it, on a screen of any size; at first in the middle at the top. */
        private fun spot() {
            val room = room()
            val (x, y) = store.countdownAt?.split(' ')?.mapNotNull { it.toFloatOrNull() }?.takeIf { it.size == 2 } ?: listOf(0.5f, 0.06f)
            params.x = (x.coerceIn(0f, 1f) * room.x).roundToInt()
            params.y = (y.coerceIn(0f, 1f) * room.y).roundToInt()
        }

        fun place() {
            spot()
            if (isAttachedToWindow) wm.updateViewLayout(this, params)
        }

        @Suppress("DEPRECATION") // the whole display, on every version
        private fun room(): Point = Point().also {
            service.getSystemService(DisplayManager::class.java).getDisplay(Display.DEFAULT_DISPLAY).getRealSize(it)
            it.set((it.x - wide).coerceAtLeast(1), (it.y - high).coerceAtLeast(1))
        }

        /** Draws what is left now, and comes back when that looks different. */
        fun step() {
            invalidate()
            val ms = now()
            if (told != ms / 60_000) {
                told = ms / 60_000
                contentDescription = "${resources.getString(R.string.time_left)} ${CountdownLook.text(ms)}"
            }
            removeCallbacks(next)
            if (runs && ms > 0) postDelayed(next, (ms - 1) % CountdownLook.FLASH_MS + 1)
        }

        override fun onDraw(c: Canvas) {
            val ms = now()
            val inset = edge.strokeWidth
            val (w, h) = width - inset to height - inset
            val r = (h - inset) / 2
            shape.rewind()
            shape.addRoundRect(inset, inset, w, h, r, r, Path.Direction.CW)
            c.save()
            c.clipPath(shape)
            c.drawColor(look.back(ms, runs))
            fill.color = look.color(ms, runs)
            c.drawRect(inset, inset, inset + (w - inset) * look.part(ms), h, fill)
            c.restore()
            c.drawPath(shape, edge)
            val mid = height / 2f - (text.ascent() + text.descent()) / 2
            c.drawText(CountdownLook.text(ms), width / 2f, mid, text)
            if (!runs) { // time stands still
                val x = r + 2 * dp
                for (i in 0..1) c.drawRect(x + i * 6 * dp, height / 2f - 5 * dp, x + (i * 6 + 3) * dp, height / 2f + 5 * dp, text)
            }
        }

        /** Android announces a new window this way, and the service would take this app for the one in front. */
        override fun sendAccessibilityEventUnchecked(event: AccessibilityEvent) {
            if (event.eventType != AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED) super.sendAccessibilityEventUnchecked(event)
        }

        override fun sendAccessibilityEvent(type: Int) {
            if (type != AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED) super.sendAccessibilityEvent(type)
        }

        private var grabX = 0f
        private var grabY = 0f

        @SuppressLint("ClickableViewAccessibility") // nothing happens on a click
        override fun onTouchEvent(e: MotionEvent): Boolean {
            when (e.actionMasked) {
                MotionEvent.ACTION_DOWN -> { grabX = e.rawX - params.x; grabY = e.rawY - params.y }
                MotionEvent.ACTION_MOVE -> {
                    val room = room()
                    params.x = (e.rawX - grabX).roundToInt().coerceIn(0, room.x)
                    params.y = (e.rawY - grabY).roundToInt().coerceIn(0, room.y)
                    if (isAttachedToWindow) wm.updateViewLayout(this, params)
                }
                MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> room().let { store.countdownAt = "${params.x.toFloat() / it.x} ${params.y.toFloat() / it.y}" }
            }
            return true
        }
    }

    private companion object {
        const val TAG = "Countdown"
        const val WIDTH = 200
        const val HEIGHT = 32
    }
}
