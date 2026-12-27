package io.github.cerothen.themis.agent

import android.accessibilityservice.AccessibilityService
import android.annotation.SuppressLint
import android.graphics.PixelFormat
import android.os.Build
import android.os.SystemClock
import android.provider.Settings
import android.view.Gravity
import android.view.InputDevice
import android.view.MotionEvent
import android.view.View
import android.view.WindowManager
import io.github.cerothen.themis.domain.Away

/**
 * Knows when the screen was last touched. An invisible window of the accessibility service, one
 * pixel large, is told that a touch happened somewhere else, but not where, and takes none itself.
 */
class TouchWatch(private val service: AccessibilityService) {
    private val wm get() = service.getSystemService(WindowManager::class.java)
    private var view: View? = null
    @Volatile private var touchedAt = 0L
    private var darkenedFor = -1L

    /** Milliseconds without a touch on the clock that stands still in sleep, or null when touches can't be seen. */
    val untouchedMs: Long? get() = if (view?.isAttachedToWindow != true) null else SystemClock.uptimeMillis() - touchedAt

    /** How long without a touch means that the device was left alone. */
    val waitMs: Long get() = Away.waitMs(runCatching { Settings.System.getLong(service.contentResolver, Settings.System.SCREEN_OFF_TIMEOUT) }.getOrNull(), chosenMs)
    /** What a parent chose in place of the screen timeout. */
    @Volatile var chosenMs: Long? = null

    /** The child did something: a touch, or the screen turned on. Another app may come up by itself. */
    fun used() {
        val before = untouchedMs
        touchedAt = SystemClock.uptimeMillis()
        if (before != null && before >= Away.doubtMs(waitMs)) AgentService.poke(service)
    }

    /**
     * Whether to turn the screen off now: once after each touch. It looks at the time again, because
     * somebody may have turned the screen on since the caller did, and must not be interrupted.
     */
    fun mayDarken(): Boolean {
        val at = touchedAt
        if (at == darkenedFor || SystemClock.uptimeMillis() - at < waitMs) return false
        darkenedFor = at
        return true
    }

    /** Also when Android connects the running service again: that takes the windows of the time before away without a word. */
    fun start() {
        stop()
        touchedAt = SystemClock.uptimeMillis()
        val v = object : View(service) {
            @SuppressLint("ClickableViewAccessibility")
            override fun onTouchEvent(e: MotionEvent): Boolean { if (e.action == MotionEvent.ACTION_OUTSIDE) used(); return false }
        }
        val params = WindowManager.LayoutParams(
            1, 1, WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
            WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE or WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL or WindowManager.LayoutParams.FLAG_WATCH_OUTSIDE_TOUCH,
            PixelFormat.TRANSPARENT,
        ).apply { gravity = Gravity.TOP or Gravity.START }
        runCatching { wm.addView(v, params) }.onSuccess { view = v }.onFailure { DebugLog.w("TouchWatch", "touches can't be seen", it) }
    }

    fun stop() {
        view?.let { runCatching { wm.removeViewImmediate(it) } }
        view = null
    }

    companion object {
        /** A game controller, mouse or keyboard is connected, whose use isn't seen here. */
        fun controller(): Boolean = InputDevice.getDeviceIds().any { id ->
            val d = InputDevice.getDevice(id) ?: return@any false
            val pad = d.supportsSource(InputDevice.SOURCE_GAMEPAD) || d.supportsSource(InputDevice.SOURCE_JOYSTICK)
            if (Build.VERSION.SDK_INT >= 29) d.isExternal && (pad || d.supportsSource(InputDevice.SOURCE_MOUSE) || d.keyboardType == InputDevice.KEYBOARD_TYPE_ALPHABETIC)
            else pad && !d.isVirtual
        }
    }
}
