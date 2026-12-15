package io.github.cerothen.themis.domain

/**
 * Turns foreground-app observations into `used` seconds, timed with a monotonic clock
 * (Android: `SystemClock.elapsedRealtime`) so changing the wall clock gains nothing.
 *
 * The agent calls [observe] on every app switch and on a periodic tick with whether the app in
 * front counts and the occurrence ref it belongs to. Time is charged to the state that was in
 * force since the previous observation. [drain] returns the whole seconds collected per ref.
 */
class UsageMeter {
    private var lastElapsedMs: Long? = null
    private var lastRef: String? = null
    private var lastCounted = false
    private val pendingMs = linkedMapOf<String, Long>()

    fun observe(elapsedMs: Long, counted: Boolean, ref: String?, screenOn: Boolean = true) {
        val prev = lastElapsedMs
        val prevRef = lastRef
        if (prev != null && elapsedMs > prev && lastCounted && prevRef != null) {
            pendingMs.merge(prevRef, elapsedMs - prev, Long::plus)
        }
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

    /** Seconds collected but not yet drained, for an up-to-date countdown. */
    fun pendingSeconds(ref: String): Long = (pendingMs[ref] ?: 0) / 1000
}
