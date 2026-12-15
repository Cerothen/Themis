package io.github.cerothen.themis.domain

import java.time.DayOfWeek
import java.time.LocalDate
import java.time.Instant
import java.time.LocalDateTime
import java.time.ZoneId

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

    /** The exception for [day], if any (the last listed wins, so a child's beats everyone's). */
    fun exceptionOn(child: ChildRules, day: LocalDate): DayException? = child.dayExceptions.lastOrNull { it.covers(day) }

    /** Occurrences of [window] that start on [day], run as [weekday]. */
    private fun occurrenceOn(schedule: Schedule, index: Int, window: Window, day: LocalDate, weekday: DayOfWeek): Occurrence? {
        if (!window.runsOn(weekday)) return null
        val start = day.atTime(window.startTime)
        val endDay = if (window.endTime.isAfter(window.startTime)) day else day.plusDays(1)
        return Occurrence(schedule, index, window, start, endDay.atTime(window.endTime))
    }

    /** All occurrences for [child] starting between [from] and [to], inclusive of dates. */
    fun occurrences(child: ChildRules, from: LocalDate, to: LocalDate): List<Occurrence> {
        val out = mutableListOf<Occurrence>()
        var d = from
        while (!d.isAfter(to)) {
            val ex = exceptionOn(child, d)
            val mode = when (ex?.kind) {
                DayException.KIND_UNLIMITED -> Mode.UNLIMITED
                DayException.KIND_NO_ACCESS -> Mode.NO_ACCESS
                else -> null
            }
            if (mode != null) {
                // The whole day, above every schedule.
                val s = Schedule(id = "exception-${ex!!.start}", name = ex.name, priority = Int.MAX_VALUE - 1, windows = listOf(Window(0x7f, "00:00", "00:00", mode)))
                out += Occurrence(s, 0, s.windows[0], d.atStartOfDay(), d.plusDays(1).atStartOfDay())
            } else {
                val weekday = if (ex?.kind == DayException.KIND_AS_DAY && ex.weekday in 1..7) DayOfWeek.of(ex.weekday) else d.dayOfWeek
                for (s in child.schedules) {
                    if (!s.enabled) continue
                    s.windows.forEachIndexed { i, w -> occurrenceOn(s, i, w, d, weekday)?.let(out::add) }
                }
            }
            d = d.plusDays(1)
        }
        return out
    }

    /**
     * The occurrence in force at [now], or null when no window applies (which means no access).
     * Higher schedule priority wins; on a tie the earlier schedule, then earlier window, wins.
     */
    fun active(child: ChildRules, now: LocalDateTime, zone: ZoneId = ZoneId.systemDefault()): Occurrence? {
        val nowMs = now.atZone(zone).toInstant().toEpochMilli()
        TempWindow.current(child.tempWindows, nowMs)?.let { return tempOccurrence(it, zone) }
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
    fun nextChange(child: ChildRules, now: LocalDateTime, horizonDays: Long = 8, zone: ZoneId = ZoneId.systemDefault()): LocalDateTime? {
        val today = now.toLocalDate()
        val temps = child.tempWindows.map { tempOccurrence(it, zone) }
        return (occurrences(child, today.minusDays(1), today.plusDays(horizonDays)) + temps)
            .flatMap { listOf(it.startsAt, it.endsAt) }
            .filter { it.isAfter(now) }
            .minOrNull()
    }

    /** The temporary window [t] as an occurrence; its ledger ref starts with `override-<id>`. */
    fun tempOccurrence(t: TempWindow, zone: ZoneId = ZoneId.systemDefault()): Occurrence {
        val w = Window(0x7f, "00:00", "00:00", t.scheduleMode, limitMinutes = maxOf(0, t.limitMinutes), allowEarning = t.allowEarning)
        val s = Schedule(id = "override-${t.id}", name = "Temporary", priority = Int.MAX_VALUE, windows = listOf(w))
        return Occurrence(
            s, 0, w,
            LocalDateTime.ofInstant(Instant.ofEpochMilli(t.startsAt), zone),
            LocalDateTime.ofInstant(Instant.ofEpochMilli(t.endsAt), zone),
        )
    }
}
