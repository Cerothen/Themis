package io.github.cerothen.themis.domain

/**
 * How long to leave a server alone that can't be reached. A guard in front of it (fail2ban) that
 * blocks this home would go on doing so while every timer of the app keeps knocking.
 */
class Cooldown {
    private var failures = 0
    private var until = 0L

    /** Whether to try at all at [now], in milliseconds of any steady clock. */
    @Synchronized
    fun allows(now: Long) = now >= until

    /** Requests that were on their way together count as one try. */
    @Synchronized
    fun failed(now: Long) {
        if (now < until) return
        failures++
        if (failures > FREE) until = now + (FIRST_MS shl (failures - FREE - 1).coerceAtMost(10)).coerceAtMost(MOST_MS)
    }

    /** The server answered, or the network changed: nothing of the past counts. */
    @Synchronized
    fun reset() { failures = 0; until = 0 }

    companion object {
        /** A single lost request says nothing yet. */
        const val FREE = 2
        const val FIRST_MS = 5_000L
        const val MOST_MS = 60_000L
    }
}
