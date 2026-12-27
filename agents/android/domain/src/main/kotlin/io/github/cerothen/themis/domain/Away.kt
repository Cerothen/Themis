package io.github.cerothen.themis.domain

/** How sure it is that somebody uses a device whose screen is on. */
enum class Use {
    SURE,
    /** Nobody touched it for a while: time runs on, but is given back if it turns out to be [LEFT]. */
    DOUBT,
    /** It was left alone: nothing counts. */
    LEFT,
}

/**
 * Whether a device whose screen is on was left alone. Games keep the screen on by themselves, so
 * one that was put down with a game open would use up the child's time.
 */
object Away {
    private const val MINUTE_MS = 60_000L
    private const val SHORTEST_MS = 5 * MINUTE_MS
    private const val LONGEST_MS = 30 * MINUTE_MS
    /** For a screen that is set to stay on for hours or forever, or whose setting can't be read. */
    private const val USUAL_MS = 10 * MINUTE_MS
    /** The screen goes off by itself at the end of the wait, maybe a moment before the last look. */
    private const val SLACK_MS = 20_000L

    /** Seconds without a touch that a parent chose in place of the screen timeout, or null. */
    fun chosenMs(rules: ChildRules?): Long? =
        rules?.takeIf { it.text(SCREEN_OFF) == "seconds" }?.let { it.int("time.untouched_seconds", 600) * 1000L }

    /** Whether the screen is to be turned off once the device was left alone. */
    fun screenOff(rules: ChildRules): Boolean = rules.text(SCREEN_OFF, "off") != "off"

    private const val SCREEN_OFF = "time.screen_off_untouched"

    /** How long without a touch means left alone: [chosenMs], or the device's own [screenTimeoutMs], but at least 5 minutes. */
    fun waitMs(screenTimeoutMs: Long?, chosenMs: Long? = null): Long =
        if (chosenMs != null) maxOf(chosenMs, SHORTEST_MS)
        else if (screenTimeoutMs == null || screenTimeoutMs !in 0..LONGEST_MS) USUAL_MS else maxOf(screenTimeoutMs, SHORTEST_MS)

    /** The time after this part of the wait is given back: three quarters of it. */
    fun doubtMs(waitMs: Long): Long = waitMs / 4

    /**
     * [untouchedMs] is the time since the last touch, or null when touches can't be seen. A film
     * is watched without touching, so [sound] keeps an app in use, but not a [game]: its music goes
     * on by itself. With a [controller] or keyboard connected nobody has to touch the screen.
     */
    fun use(untouchedMs: Long?, waitMs: Long, game: Boolean, sound: Boolean, controller: Boolean): Use = when {
        untouchedMs == null || controller || sound && !game -> Use.SURE
        untouchedMs >= waitMs -> Use.LEFT
        untouchedMs >= doubtMs(waitMs) -> Use.DOUBT
        else -> Use.SURE
    }

    /** What became of a doubt when the screen goes off. */
    fun atScreenOff(untouchedMs: Long?, waitMs: Long): Use = if (untouchedMs != null && untouchedMs >= waitMs - SLACK_MS) Use.LEFT else Use.SURE
}
