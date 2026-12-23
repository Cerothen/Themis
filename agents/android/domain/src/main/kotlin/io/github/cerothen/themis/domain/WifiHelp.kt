package io.github.cerothen.themis.domain

import kotlinx.serialization.Serializable

/**
 * Turns Wi-Fi on for a while when somebody left it off and the server hasn't been reached for a
 * day in which the device was also used: up to 30 minutes, once in 24 hours, and off again as soon
 * as everything is up to date. Feed [step] on every loop and persist the result.
 */
@Serializable
data class WifiHelp(
    /** Screen time since the last contact. */
    val usedMs: Long = 0,
    /** What is left of the time Wi-Fi is on because of this; 0 when it isn't. */
    val leftMs: Long = 0,
    /** The silent time at which it was last turned on, or -1 when it wasn't since the last contact. */
    val triedAt: Long = -1,
    val lastSilent: Long = 0,
    val lastElapsed: Long = 0,
) {
    enum class Do { NOTHING, TURN_ON, TURN_OFF }

    /** [silentMs] is from [SilentClock]; [busy] while a sync is still going on. */
    fun step(silentMs: Long, elapsed: Long, screenOn: Boolean, wifiOn: Boolean, busy: Boolean): Pair<WifiHelp, Do> {
        val passed = if (lastElapsed in 1..elapsed) elapsed - lastElapsed else 0 // a restart begins a new count
        val met = silentMs < lastSilent
        val next = copy(usedMs = (if (met) 0 else usedMs) + if (screenOn) passed else 0, triedAt = if (met) -1 else triedAt, lastSilent = silentMs, lastElapsed = elapsed)
        if (leftMs > 0) {
            val left = (leftMs - passed).coerceAtLeast(0)
            return when {
                // Somebody turned it off themselves; it needs a moment to come on, though.
                !wifiOn && left < FOR_MS - SETTLE_MS -> next.copy(leftMs = 0) to Do.NOTHING
                left == 0L || silentMs < AFTER_MS && !busy -> next.copy(leftMs = 0) to Do.TURN_OFF
                else -> next.copy(leftMs = left) to Do.NOTHING
            }
        }
        val due = !wifiOn && silentMs >= AFTER_MS && next.usedMs >= USED_MS && (next.triedAt < 0 || silentMs - next.triedAt >= AFTER_MS)
        return if (due) next.copy(leftMs = FOR_MS, triedAt = silentMs) to Do.TURN_ON else next to Do.NOTHING
    }

    companion object {
        const val AFTER_MS = 24 * 60 * 60_000L
        const val USED_MS = 30 * 60_000L
        const val FOR_MS = 30 * 60_000L
        private const val SETTLE_MS = 60_000L
    }
}
