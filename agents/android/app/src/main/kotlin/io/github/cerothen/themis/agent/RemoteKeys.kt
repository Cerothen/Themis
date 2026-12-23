package io.github.cerothen.themis.agent

import android.accessibilityservice.AccessibilityService
import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import android.view.KeyEvent
import android.view.View
import android.view.accessibility.AccessibilityNodeInfo
import android.view.accessibility.AccessibilityNodeInfo.AccessibilityAction
import android.view.inputmethod.EditorInfo
import androidx.annotation.RequiresApi

/**
 * Types for a guardian. From Android 13 on the accessibility service reaches the text field like a
 * keyboard does; before that it can only replace the text of the field that has the cursor.
 */
internal object RemoteKeys {
    private val codes = mapOf(
        "enter" to KeyEvent.KEYCODE_ENTER, "tab" to KeyEvent.KEYCODE_TAB, "escape" to KeyEvent.KEYCODE_ESCAPE,
        "backspace" to KeyEvent.KEYCODE_DEL, "delete" to KeyEvent.KEYCODE_FORWARD_DEL, "insert" to KeyEvent.KEYCODE_INSERT,
        "up" to KeyEvent.KEYCODE_DPAD_UP, "down" to KeyEvent.KEYCODE_DPAD_DOWN, "left" to KeyEvent.KEYCODE_DPAD_LEFT, "right" to KeyEvent.KEYCODE_DPAD_RIGHT,
        "home" to KeyEvent.KEYCODE_MOVE_HOME, "end" to KeyEvent.KEYCODE_MOVE_END, "page_up" to KeyEvent.KEYCODE_PAGE_UP, "page_down" to KeyEvent.KEYCODE_PAGE_DOWN,
        "space" to KeyEvent.KEYCODE_SPACE,
    )

    /** What was typed into a password field, whose text Android doesn't tell. */
    private var secretField: AccessibilityNodeInfo? = null
    private var secret = ""

    fun text(s: AccessibilityService, text: String): Boolean {
        if (Build.VERSION.SDK_INT >= 33 && Keyboard.type(s, text)) return true
        return edit(s) { at -> at.put(text) }
    }

    fun key(s: AccessibilityService, key: String, mods: List<String>): Boolean {
        if (Build.VERSION.SDK_INT >= 33 && Keyboard.press(s, key, mods)) return true
        val done = when (key) {
            "space" -> edit(s) { it.put(" ") }
            "backspace" -> edit(s) { if (it.start == it.end && it.start > 0) it.copy(start = it.text.offsetByCodePoints(it.start, -1)).put("") else it.put("") }
            "delete" -> edit(s) { if (it.start == it.end && it.end < it.text.length) it.copy(end = it.text.offsetByCodePoints(it.end, 1)).put("") else it.put("") }
            "left" -> edit(s) { it.at(if (it.start != it.end) it.start else (it.start - 1).coerceAtLeast(0)) }
            "right" -> edit(s) { it.at(if (it.start != it.end) it.end else (it.end + 1).coerceAtMost(it.text.length)) }
            "home" -> edit(s) { it.at(0) }
            "end" -> edit(s) { it.at(it.text.length) }
            "enter" -> enter(s)
            "tab" -> field(s)?.focusSearch(if ("shift" in mods) View.FOCUS_BACKWARD else View.FOCUS_FORWARD)?.performAction(AccessibilityNodeInfo.ACTION_FOCUS) == true
            else -> false
        }
        if (done) return true
        // Nothing takes text now, so the key moves around the screen instead.
        val action = when (key) {
            "escape" -> AccessibilityService.GLOBAL_ACTION_BACK
            "up" -> if (Build.VERSION.SDK_INT >= 33) AccessibilityService.GLOBAL_ACTION_DPAD_UP else return false
            "down" -> if (Build.VERSION.SDK_INT >= 33) AccessibilityService.GLOBAL_ACTION_DPAD_DOWN else return false
            "left" -> if (Build.VERSION.SDK_INT >= 33) AccessibilityService.GLOBAL_ACTION_DPAD_LEFT else return false
            "right" -> if (Build.VERSION.SDK_INT >= 33) AccessibilityService.GLOBAL_ACTION_DPAD_RIGHT else return false
            "enter" -> if (Build.VERSION.SDK_INT >= 33) AccessibilityService.GLOBAL_ACTION_DPAD_CENTER else return false
            else -> return false
        }
        return s.performGlobalAction(action)
    }

    /** The text field with the cursor, as it is now: Android remembers what it was a moment ago. */
    private fun field(s: AccessibilityService): AccessibilityNodeInfo? = s.findFocus(AccessibilityNodeInfo.FOCUS_INPUT)?.takeIf { it.refresh() && it.isEditable }

    private fun enter(s: AccessibilityService): Boolean {
        val f = field(s) ?: return false
        if (f.isMultiLine) return edit(s) { it.put("\n") }
        return Build.VERSION.SDK_INT >= 30 && f.performAction(AccessibilityAction.ACTION_IME_ENTER.id)
    }

    private fun edit(s: AccessibilityService, change: (Editing) -> Editing): Boolean {
        val f = field(s) ?: return false
        val shown = if (f.isShowingHintText) "" else f.text?.toString().orEmpty()
        val now = if (f.isPassword) {
            // Another field, or one that somebody else typed in: what is in it isn't known.
            if (f != secretField || shown.length != secret.length) secret = ""
            secretField = f
            Editing(secret, secret.length, secret.length)
        } else {
            val a = f.textSelectionStart.takeIf { it in 0..shown.length } ?: shown.length
            val b = f.textSelectionEnd.takeIf { it in 0..shown.length } ?: a
            Editing(shown, minOf(a, b), maxOf(a, b))
        }
        val next = change(now)
        if (next.text != now.text) {
            DebugLog.d("RemoteKeys") { "no keyboard connection, the field's text is replaced" }
            val ok = f.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, Bundle().apply { putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, next.text) })
            if (!ok) return false
            if (f.isPassword) secret = next.text
        }
        f.performAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, Bundle().apply {
            putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, next.start)
            putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, next.end)
        })
        return true
    }

    /** A text field's words, with the cursor or what is marked. */
    private data class Editing(val text: String, val start: Int, val end: Int) {
        fun put(s: String) = Editing(text.replaceRange(start, end, s), start + s.length, start + s.length)
        fun at(i: Int) = copy(start = i, end = i)
    }

    @RequiresApi(33)
    private object Keyboard {
        fun type(s: AccessibilityService, text: String): Boolean {
            val c = s.inputMethod?.currentInputConnection ?: return false
            c.commitText(text, 1, null)
            return true
        }

        fun press(s: AccessibilityService, key: String, mods: List<String>): Boolean {
            val ime = s.inputMethod ?: return false
            val c = ime.currentInputConnection ?: return false
            if (key == "enter") {
                val o = ime.currentInputEditorInfo?.imeOptions ?: 0
                val action = o and EditorInfo.IME_MASK_ACTION
                if (o and EditorInfo.IME_FLAG_NO_ENTER_ACTION == 0 && action != EditorInfo.IME_ACTION_NONE && action != EditorInfo.IME_ACTION_UNSPECIFIED) {
                    c.performEditorAction(action)
                    return true
                }
            }
            val code = codes[key] ?: KeyEvent.keyCodeFromString("KEYCODE_${key.uppercase()}")
            if (code == KeyEvent.KEYCODE_UNKNOWN) return false
            var meta = 0
            if ("ctrl" in mods) meta = meta or KeyEvent.META_CTRL_ON or KeyEvent.META_CTRL_LEFT_ON
            if ("alt" in mods) meta = meta or KeyEvent.META_ALT_ON or KeyEvent.META_ALT_LEFT_ON
            if ("shift" in mods) meta = meta or KeyEvent.META_SHIFT_ON or KeyEvent.META_SHIFT_LEFT_ON
            val t = SystemClock.uptimeMillis()
            c.sendKeyEvent(KeyEvent(t, t, KeyEvent.ACTION_DOWN, code, 0, meta))
            c.sendKeyEvent(KeyEvent(t, SystemClock.uptimeMillis(), KeyEvent.ACTION_UP, code, 0, meta))
            return true
        }
    }
}
