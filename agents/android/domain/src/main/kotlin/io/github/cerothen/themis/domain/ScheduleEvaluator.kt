package io.github.cerothen.themis.domain

import java.time.LocalDate
import java.time.LocalDateTime

/** One concrete occurrence of a window, in device-local wall-clock time. */
data class Occurrence(
    val schedule: Schedule,
    val windowIndex: Int,
    val window: Window,
    val startsAt: LocalDateTime,
    val endsAt: LocalDateTime,
) {
    /** Stable key for ledger entries: same on every device for the same occurrence. */
    val ref: String get() = "${schedule.id}/$windowIndex/${startsAt.toLocalDate()}"

    operator fun contains(t: LocalDateTime): Boolean = !t.isBefore(startsAt) && t.isBefore(endsAt)
}

/**
 * Finds which window applies at a given local time. Windows are evaluated in the device's
 * current time zone, so callers pass `LocalDateTime.now(zone)`.
 */
object ScheduleEvaluator {

    /** Occurrences of [window] that start on [day]. */
    private fun occurrenceOn(schedule: Schedule, index: Int, window: Window, day: LocalDate): Occurrence? {
        if (!window.runsOn(day.dayOfWeek)) return null
        val start = day.atTime(window.startTime)
        val endDay = if (window.endTime.isAfter(window.startTime)) day else day.plusDays(1)
        return Occurrence(schedule, index, window, start, endDay.atTime(window.endTime))
    }

    /** All occurrences for [child] starting between [from] and [to], inclusive of dates. */
    fun occurrences(child: ChildRules, from: LocalDate, to: LocalDate): List<Occurrence> {
        val out = mutableListOf<Occurrence>()
        var d = from
        while (!d.isAfter(to)) {
            for (s in child.schedules) {
                if (!s.enabled) continue
                s.windows.forEachIndexed { i, w -> occurrenceOn(s, i, w, d)?.let(out::add) }
            }
            d = d.plusDays(1)
        }
        return out
    }

    /**
     * The occurrence in force at [now], or null when no window applies (which means no access).
     * Higher schedule priority wins; on a tie the earlier schedule, then earlier window, wins.
     */
    fun active(child: ChildRules, now: LocalDateTime): Occurrence? {
        val today = now.toLocalDate()
        val candidates = occurrences(child, today.minusDays(1), today).filter { now in it }
        return candidates.minWithOrNull(
            compareByDescending<Occurrence> { it.schedule.priority }
                .thenBy { child.schedules.indexOf(it.schedule) }
                .thenBy { it.windowIndex },
        )
    }

    /**
     * The next local time after [now] at which the active window may change, looking up to
     * [horizonDays] ahead. Used to schedule the next re-evaluation alarm.
     */
    fun nextChange(child: ChildRules, now: LocalDateTime, horizonDays: Long = 8): LocalDateTime? {
        val today = now.toLocalDate()
        return occurrences(child, today.minusDays(1), today.plusDays(horizonDays))
            .flatMap { listOf(it.startsAt, it.endsAt) }
            .filter { it.isAfter(now) }
            .minOrNull()
    }
}
