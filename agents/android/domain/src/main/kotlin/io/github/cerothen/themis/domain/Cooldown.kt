package io.github.cerothen.themis.domain

/**
 * How long to leave a server alone that can't be reached. A guard in front of it (fail2ban) that
 * blocks this home would go on doing so while every timer of the app keeps knocking.
 */
class Cooldown {
    private var failures = 0
    private var early = 0
    private var until = 0L

    /** Whether to try at all at [now], in milliseconds of any steady clock. */
    @Synchronized
    fun allows(now: Long) = now >= until

    /** Requests that were on their way together count as one try. */
    @Synchronized
    fun failed(now: Long) {
        if (now < until) return
        failures++
        if (failures > FREE) pause(now, FIRST_MS shl (failures - FREE - 1).coerceAtMost(10))
    }

    /** Something in front of the server said "too early" (425) or "too many" (429): pause a little at once, for [asked] ms if it said how long. */
    @Synchronized
    fun slower(now: Long, asked: Long = 0) {
        if (now < until) return
        pause(now, maxOf(asked, EARLY_MS shl early.coerceAtMost(10)))
        early++
    }

    private fun pause(now: Long, ms: Long) { until = now + ms.coerceAtMost(MOST_MS) }

    /** The server answered what was sent at [sent]. An answer to something from before a pause doesn't end it. */
    @Synchronized
    fun answered(sent: Long) { if (sent >= until) reset() }

    /** The network or the address changed: nothing of the past counts. */
    @Synchronized
    fun reset() { failures = 0; early = 0; until = 0 }

    companion object {
        /** A single lost request says nothing yet. */
        const val FREE = 2
        const val FIRST_MS = 5_000L
        const val EARLY_MS = 1_000L
        const val MOST_MS = 60_000L
    }
}
