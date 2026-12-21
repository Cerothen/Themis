package io.github.cerothen.themis.domain

import kotlinx.serialization.Serializable

/**
 * How long the server has been out of reach, counted so that changing the clock gains nothing.
 * Persist it; [tick] it on every loop and reset it with [contact] after every answer whose
 * signature was checked.
 */
@Serializable
data class SilentClock(
    /** Server time of the last verified contact (epoch ms), or 0 when there never was one. */
    val contactAt: Long = 0,
    /** Milliseconds counted since then. */
    val silentMs: Long = 0,
    val lastWall: Long = 0,
    val lastElapsed: Long = 0,
) {
    fun contact(serverTime: Long, wall: Long, elapsed: Long) = SilentClock(serverTime, 0, wall, elapsed)

    /**
     * Adds the time since the last tick. [elapsed] is the monotonic clock, which restarts with
     * the device; across a restart the wall clock is used, but a jump of more than a day is
     * ignored. [networkTime], when an NTP server answered, settles it either way.
     */
    fun tick(wall: Long, elapsed: Long, networkTime: Long? = null): SilentClock {
        if (contactAt == 0L) return copy(lastWall = wall, lastElapsed = elapsed)
        if (networkTime != null) return copy(silentMs = (networkTime - contactAt).coerceAtLeast(0), lastWall = wall, lastElapsed = elapsed)
        val sameBoot = elapsed >= lastElapsed && lastElapsed > 0
        val step = if (sameBoot) elapsed - lastElapsed else (wall - lastWall).takeIf { it in 0..DAY_MS } ?: 0
        return copy(silentMs = silentMs + step, lastWall = wall, lastElapsed = elapsed)
    }

    /** Whole days until [config] applies, or null when it never does. */
    fun daysLeft(config: LockoutConfig): Int? =
        if (config.expireDays <= 0 || contactAt == 0L) null
        else ((config.expireDays * DAY_MS - silentMs + DAY_MS - 1) / DAY_MS).coerceAtLeast(0).toInt()

    fun expired(config: LockoutConfig): Boolean = config.expireDays > 0 && contactAt != 0L && silentMs >= config.expireDays * DAY_MS

    companion object {
        const val DAY_MS = 24 * 60 * 60 * 1000L
    }
}
