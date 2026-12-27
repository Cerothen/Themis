package io.github.cerothen.themis.domain

/**
 * Turns foreground-app observations into `used` seconds, timed with a monotonic clock that stands
 * still while the device sleeps (Android: `SystemClock.uptimeMillis`), so changing the wall clock
 * gains nothing and sleep costs nothing.
 *
 * The agent calls [observe] on every app switch and on a periodic tick with whether the app in
 * front counts and the occurrence ref it belongs to. Time is charged to the state that was in
 * force since the previous observation, unless that is more than [maxGapMs] ago: then nobody knows
 * whether the device was used. [drain] returns the whole seconds collected per ref.
 *
 * Time in [Use.DOUBT] waits in [held]: it is collected with the next [Use.SURE], and gone with [Use.LEFT].
 */
class UsageMeter(private val maxGapMs: Long = MAX_GAP_MS) {
    private var lastElapsedMs: Long? = null
    private var lastRef: String? = null
    private var lastCounted = false
    private var lastDoubt = false
    private val pendingMs = linkedMapOf<String, Long>()
    private val heldMs = linkedMapOf<String, Long>()

    /** Whole seconds per ref that count for now and may be given back. */
    val held: Map<String, Long> get() = heldMs.mapValues { it.value / 1000 }

    fun observe(elapsedMs: Long, counted: Boolean, ref: String?, screenOn: Boolean = true, use: Use = Use.SURE) {
        val prev = lastElapsedMs
        val prevRef = lastRef
        if (prev != null && elapsedMs - prev in 1..maxGapMs && lastCounted && prevRef != null) {
            (if (lastDoubt) heldMs else pendingMs).merge(prevRef, elapsedMs - prev, Long::plus)
        }
        if (use == Use.SURE) heldMs.forEach { (ref, ms) -> pendingMs.merge(ref, ms, Long::plus) }
        if (use != Use.DOUBT) heldMs.clear()
        lastDoubt = use == Use.DOUBT
        lastElapsedMs = elapsedMs
        lastCounted = counted && screenOn && ref != null
        lastRef = ref
    }

    /** Whole seconds collected per occurrence ref; the sub-second remainder is kept. */
    fun drain(): Map<String, Long> {
        val out = linkedMapOf<String, Long>()
        val iter = pendingMs.entries.iterator()
        while (iter.hasNext()) {
            val e = iter.next()
            val s = e.value / 1000
            if (s > 0) out[e.key] = s
            val rest = e.value - s * 1000
            if (rest == 0L) iter.remove() else e.setValue(rest)
        }
        return out
    }

    companion object {
        /** Several times the pause between two looks at the screen. */
        const val MAX_GAP_MS = 120_000L
    }

    /** Seconds collected but not yet drained, for an up-to-date countdown. */
    fun pendingSeconds(ref: String): Long = (pendingMs[ref] ?: 0) / 1000
}
