package io.github.cerothen.themis.domain

/**
 * How large and how fine the pictures of a live view are: a slow connection gets smaller ones, so
 * that they keep coming, and a fast one better ones.
 */
class LivePace {
    data class Step(val side: Int, val quality: Int)

    private var at = 1
    private var took = START_MS
    val step get() = STEPS[at]

    /** A picture took [ms] to send. */
    fun sent(ms: Long) {
        took = (3 * took + ms) / 4
        when {
            took > SLOW_MS && at < STEPS.lastIndex -> at++
            took < FAST_MS && at > 0 -> at--
            else -> return
        }
        took = START_MS // see how the new size does before changing again
    }

    companion object {
        /** From the best to the smallest; [Step.side] is the picture's long side. */
        val STEPS = listOf(Step(1280, 60), Step(1024, 55), Step(800, 50), Step(640, 40))
        private const val START_MS = 150L
        private const val SLOW_MS = 250L
        private const val FAST_MS = 80L
    }
}
