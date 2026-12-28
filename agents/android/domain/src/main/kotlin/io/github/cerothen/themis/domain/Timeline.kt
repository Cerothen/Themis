package io.github.cerothen.themis.domain

import kotlinx.serialization.Serializable
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

/** The window governing a moment. */
data class Slot(
    val segment: Segment,
    val startsAt: Instant,
    val endsAt: Instant,
    /** Key for ledger entries: the same on every device for the same window. */
    val ref: String,
    /** From the repeated week, because the device has been offline longer than its bundle reaches. */
    val stale: Boolean = false,
    /** What was left of the time a parent granted in a window that has ended. It goes on while it is used. */
    val extra: Boolean = false,
) {
    val mode: Mode get() = segment.mode

    /** The current time is in no window at all. */
    val outside: Boolean get() = ref.startsWith("outside/")

    /** A parent changed the rules for a while. */
    val temporary: Boolean get() = ref.startsWith("temp/")

    /** The local day a daily limit counts this window's time towards. */
    fun day(zone: ZoneId): LocalDate = refDay(ref) ?: startsAt.atZone(zone).toLocalDate()

    companion object {
        /** Before the ref of a window that has ended: its granted time, used after it. */
        const val EXTRA = "extra/"

        /** The date a ref ends with; temporary windows have none. */
        fun refDay(ref: String): LocalDate? = runCatching { LocalDate.parse(ref.substringAfterLast('/')) }.getOrNull()
    }
}

/** A temporary window a parent started on this device, kept until the bundle carries it. */
@Serializable
data class LocalTempWindow(
    val id: String,
    val childId: String,
    val mode: Mode,
    val limitMinutes: Int = 0,
    val earningAllowed: Boolean = false,
    val allowBank: Boolean = false,
    val startsAt: String,
    val endsAt: String,
    val uploaded: Boolean = false,
    /** It ended early. */
    val stopped: Boolean = false,
) {
    val ref: String get() = "temp/$id"

    fun slot(): Slot = Segment(startsAt, endsAt, mode, limitMinutes, earningAllowed && (mode == Mode.UNLIMITED || mode == Mode.TIME_LIMITED), "",
        allowBank && mode == Mode.TIME_LIMITED, windowRef = ref, windowStart = startsAt, windowEnd = endsAt).let { Slot(it, it.startsAt, it.endsAt, ref) }
}

/** Finds which window applies. Offline past the bundle's end, the plain week repeats by weekday. */
object Timeline {
    /** Days of segments a bundle holds, less the day it was made. */
    const val FRESH_DAYS = 7L

    /** The window at [now]. Of the temporary ones only the one started last counts, also once it is over. */
    fun at(rules: ChildRules, now: Instant, zone: ZoneId, local: List<LocalTempWindow> = emptyList()): Slot? {
        val last = local.filter { t -> t.childId == rules.id && rules.segments.none { it.windowRef == t.ref } }
            .map { it.slot() }.filter { it.startsAt <= now }.maxByOrNull { it.startsAt }
        val slot = rules.segments.firstOrNull { now >= it.startsAt && now < it.endsAt }?.let { Slot(it, it.startsAt, it.endsAt, it.windowRef) }
        val newer = slot != null && slot.temporary && (last == null || slot.startsAt > last.startsAt)
        if (last != null && !newer && now in last) return last
        // The window started here replaced this one for good, which the server doesn't know yet. The
        // plain week tells what is under it.
        if (last != null && !newer && slot?.temporary == true) return repeated(rules, now, zone)?.copy(stale = false) ?: slot
        return slot ?: repeated(rules, now, zone)
    }

    /** A stretch of time in which a window applies. */
    private class Piece(val ref: String, val from: Instant, val to: Instant, val segment: Segment, val start: Instant?, val end: Instant?) {
        val temporary = ref.startsWith("temp/")
    }

    /**
     * All windows in which the child's time is counted: those of the bundle, or of its week where
     * it doesn't reach, the temporary ones started here, and those the server knows besides ([known]).
     */
    fun windows(rules: ChildRules, now: Instant, zone: ZoneId, local: List<LocalTempWindow>, known: List<TimeWindow>): List<TimeWindow> {
        val pieces = rules.segments.mapTo(mutableListOf()) { s -> Piece(s.windowRef, s.startsAt, s.endsAt, s, s.windowStart?.let(Segment::parseInstant), s.windowEnd?.let(Segment::parseInstant)) }
        val until = now.plusSeconds(24 * 3600)
        val told = pieces.lastOrNull()?.to ?: now.minus(TimeAccount.REACH)
        if (rules.week.isNotEmpty() && told < until) {
            var weeks = weeksSince(rules, told, zone)
            do {
                for (s in rules.week) {
                    fun shift(t: Instant) = t.atZone(zone).plusWeeks(weeks).toInstant()
                    val (from, to) = shift(s.startsAt) to shift(s.endsAt)
                    if (to > told && from < until) pieces += Piece(shiftedRef(s.windowRef, weeks), maxOf(from, told), to, s, s.windowStart?.let { shift(Segment.parseInstant(it)) }, s.windowEnd?.let { shift(Segment.parseInstant(it)) })
                }
                weeks++
            } while (rules.week.last().endsAt.atZone(zone).plusWeeks(weeks - 1).toInstant() < until)
        }
        val out = LinkedHashMap<String, TimeWindow>()
        for ((ref, of) in pieces.groupBy { it.ref }) {
            val first = of.first()
            val w = TimeWindow(ref, first.start ?: first.from, first.end ?: of.last().to, first.segment.mode, first.segment.limitMinutes * 60L)
            // The list starts in the middle of its first window.
            out[ref] = w.copy(begins = if (first.temporary) null else if (first === pieces[0]) w.start else first.from, last = of.last().to)
        }
        val mine = local.filter { t -> t.childId == rules.id && t.ref !in out }.map { t -> t.slot().let { TimeWindow(t.ref, it.startsAt, it.endsAt, t.mode, t.limitMinutes * 60L, stopped = t.stopped) } }
        // One started here ends the others for good, and one started elsewhere ends it.
        val elsewhere = rules.segments.mapTo(mutableSetOf()) { it.windowRef }.filter { it.startsWith("temp/") }.map { out.getValue(it) }
        fun TimeWindow.cut(by: List<TimeWindow>): TimeWindow = by.filter { it.start > start && it.start < end && it.start <= now }.minByOrNull { it.start }?.let { copy(end = it.start, last = it.start, stopped = true) } ?: this
        for (w in elsewhere) out[w.ref] = w.cut(mine)
        for (w in mine) out[w.ref] = w.cut(mine + elsewhere)
        for (w in known) if (w.stopped || w.ref !in out) out[w.ref] = w
        return out.values.toList()
    }

    private fun weeksSince(rules: ChildRules, t: Instant, zone: ZoneId): Long =
        Math.floorDiv(t.atZone(zone).toLocalDate().toEpochDay() - rules.week.first().startsAt.atZone(zone).toLocalDate().toEpochDay(), 7L)

    private fun shiftedRef(ref: String, weeks: Long): String = Slot.refDay(ref)?.let { ref.substringBeforeLast('/') + "/" + it.plusWeeks(weeks) } ?: ref

    private operator fun Slot.contains(t: Instant) = t >= startsAt && t < endsAt

    private fun repeated(rules: ChildRules, now: Instant, zone: ZoneId): Slot? {
        if (rules.week.isEmpty()) return null
        val weeks = weeksSince(rules, now, zone)
        val then = now.atZone(zone).minusWeeks(weeks).toInstant()
        val s = rules.week.firstOrNull { then >= it.startsAt && then < it.endsAt } ?: return null
        fun shift(t: Instant) = t.atZone(zone).plusWeeks(weeks).toInstant()
        return Slot(s, shift(s.startsAt), shift(s.endsAt), shiftedRef(s.windowRef, weeks), stale = true)
    }

    /** The next time the governing window changes, at most a day ahead. */
    fun nextChange(rules: ChildRules, now: Instant, zone: ZoneId, local: List<LocalTempWindow> = emptyList()): Instant {
        val day = now.plusSeconds(24 * 3600)
        val cur = at(rules, now, zone, local)?.endsAt ?: day
        val temp = local.filter { it.childId == rules.id }.map { it.slot().startsAt }.filter { it > now }.minOrNull() ?: day
        return minOf(cur, temp, day)
    }
}
