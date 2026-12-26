package io.github.cerothen.themis.domain

/**
 * How large and how fine the pictures of a live view are: a slow connection gets smaller ones, so
 * that they keep coming, and a fast one better ones. What changed in a small part of the screen says
 * little about a whole picture, so that only counts when it is slow. Once nothing larger came for a
 * while the next better step is tried, so that a screen that stands still gets sharp.
 */
class LivePace {
    data class Step(val side: Int, val quality: Int)

    private var at = 1
    private var took = START_MS
    /** The last whole picture: its bytes and how long it took. */
    private var full = 0
    private var fullMs = 0L
    /** When the last one came that counts, and how long after it a better step is tried. */
    private var counted = 0L
    private var wait = TRY_MS
    private var tried = false
    val step get() = STEPS[at]

    /** A picture of [bytes] took [ms] to send; [now] is any clock in milliseconds. */
    fun sent(ms: Long, bytes: Int, whole: Boolean, now: Long) {
        if (whole) { full = bytes; fullMs = ms }
        if (!whole && 4L * bytes < full && (bytes < SMALL || ms <= took)) return
        counted = now
        took = (3 * took + ms) / 4
        when {
            took > SLOW_MS && at < STEPS.lastIndex -> {
                at++
                if (tried) wait = minOf(2 * wait, TRY_MOST_MS)
            }
            took < FAST_MS && at > 0 -> { at--; wait = TRY_MS }
            else -> return
        }
        tried = false
        took = START_MS // see how the new size does before changing again
    }

    /** To be asked while little changes on the screen. */
    fun rest(now: Long) {
        if (at == 0 || full == 0 || fullMs > 1000 || now - counted < wait) return
        at--
        took = START_MS
        counted = now
        tried = true
    }

    companion object {
        /** From the best to the smallest; [Step.side] is the picture's long side. */
        val STEPS = listOf(Step(1280, 60), Step(1024, 55), Step(800, 50), Step(640, 40))
        private const val START_MS = 150L
        private const val SLOW_MS = 250L
        private const val FAST_MS = 80L
        private const val TRY_MS = 3_000L
        private const val TRY_MOST_MS = 48_000L
        /** So few bytes tell only how far away the server is. */
        private const val SMALL = 8 shl 10
    }
}
