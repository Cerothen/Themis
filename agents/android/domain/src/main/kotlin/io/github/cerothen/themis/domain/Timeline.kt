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
) {
    val ref: String get() = "temp/$id"

    fun slot(): Slot = Segment(startsAt, endsAt, mode, limitMinutes, earningAllowed && (mode == Mode.UNLIMITED || mode == Mode.TIME_LIMITED), "",
        allowBank && mode == Mode.TIME_LIMITED, windowRef = ref).let { Slot(it, it.startsAt, it.endsAt, ref) }
}

/** Finds which window applies. Offline past the bundle's end, the plain week repeats by weekday. */
object Timeline {
    /** Days of segments a bundle holds, less the day it was made. */
    const val FRESH_DAYS = 7L

    /** Granted time is looked for in windows that ended at most this long ago. */
    private const val EXTRA_SECONDS = 24 * 3600L

    /** The window at [now]. With the child's [entries], granted time that outlasts its window counts too. */
    fun at(rules: ChildRules, now: Instant, zone: ZoneId, local: List<LocalTempWindow> = emptyList(), entries: Iterable<LedgerEntry> = emptyList()): Slot? {
        val slot = window(rules, now, zone, local) ?: return null
        return extra(rules, now, zone, local, slot, entries) ?: slot
    }

    /**
     * Granted time left when its window ended goes on from there wherever the child has no time
     * otherwise, but not over a temporary window: that has rules of its own.
     */
    private fun extra(rules: ChildRules, now: Instant, zone: ZoneId, local: List<LocalTempWindow>, slot: Slot, entries: Iterable<LedgerEntry>): Slot? {
        if (slot.temporary || slot.mode == Mode.UNLIMITED || slot.mode == Mode.PAUSE || entries.none { it.kind == LedgerKind.GRANTED }) return null
        if ((TimeAccount.remaining(slot, entries) ?: 0) > 0) return null
        val seen = mutableSetOf(slot.ref)
        var next = slot
        while (next.startsAt > now.minusSeconds(EXTRA_SECONDS)) {
            val w = window(rules, next.startsAt.minusMillis(1), zone, local) ?: return null
            // A window that others only interrupt has not ended.
            if (seen.add(w.ref) && w.mode == Mode.TIME_LIMITED && rules.segments.none { it.windowRef == w.ref && it.startsAt > now }) {
                val end = TimeAccount.idleEnd(w.ref, entries)
                val ref = Slot.EXTRA + w.ref
                if (end != null && now < end && TimeAccount.grantedLeft(w, entries) > 0)
                    return Slot(Segment(w.endsAt.toString(), end.toString(), Mode.TIME_LIMITED, w.segment.limitMinutes, windowRef = ref), w.endsAt, end, ref, extra = true)
            }
            next = w
        }
        return null
    }

    /** The window that applies by itself. Of the temporary ones only the one started last counts, also once it is over. */
    private fun window(rules: ChildRules, now: Instant, zone: ZoneId, local: List<LocalTempWindow>): Slot? {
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

    /** What [TimeAccount.lapse] needs to know about window [ref], or null when it has no limit or isn't known. */
    fun grantWindow(rules: ChildRules, ref: String, now: Instant, zone: ZoneId, local: List<LocalTempWindow>): GrantWindow? {
        val day = Slot.refDay(ref)
        val s = local.firstOrNull { it.ref == ref }?.slot()?.segment ?: rules.segments.firstOrNull { it.windowRef == ref }
            ?: rules.week.firstOrNull { day != null && it.windowRef.substringBeforeLast('/') == ref.substringBeforeLast('/') && Slot.refDay(it.windowRef)?.dayOfWeek == day.dayOfWeek }
        return s?.takeIf { it.mode == Mode.TIME_LIMITED }?.let { GrantWindow(it.limitMinutes, later(rules, ref, now, zone, local)) }
    }

    /** The windows with time of their own that began after window [ref] ended. Temporary ones have rules of their own. */
    private fun later(rules: ChildRules, ref: String, now: Instant, zone: ZoneId, local: List<LocalTempWindow>): List<Pair<Instant, Long>> {
        if (rules.segments.any { it.windowRef == ref && it.startsAt > now }) return emptyList()
        val found = linkedMapOf<String, Pair<Instant, Long>>()
        var w = window(rules, now, zone, local)
        while (w != null && w.ref != ref) {
            if (w.startsAt <= now.minusSeconds(EXTRA_SECONDS)) return emptyList()
            // The first part of a window that others interrupt is the last one seen here.
            if (!w.temporary && w.mode == Mode.TIME_LIMITED) found[w.ref] = w.startsAt to w.segment.limitMinutes * 60L
            if (!w.temporary && w.mode == Mode.UNLIMITED) found[w.ref] = w.startsAt to Long.MAX_VALUE
            w = window(rules, w.startsAt.minusMillis(1), zone, local)
        }
        return if (w == null) emptyList() else found.values.toList()
    }

    private operator fun Slot.contains(t: Instant) = t >= startsAt && t < endsAt

    private fun repeated(rules: ChildRules, now: Instant, zone: ZoneId): Slot? {
        val first = rules.week.firstOrNull() ?: return null
        val base = first.startsAt.atZone(zone).toLocalDate()
        val here = now.atZone(zone)
        val weeks = Math.floorDiv(here.toLocalDate().toEpochDay() - base.toEpochDay(), 7L)
        val then = here.minusWeeks(weeks).toInstant()
        val s = rules.week.firstOrNull { then >= it.startsAt && then < it.endsAt } ?: return null
        val day = Slot.refDay(s.windowRef)
        val ref = if (day == null) s.windowRef else s.windowRef.substringBeforeLast('/') + "/" + day.plusWeeks(weeks)
        fun shift(t: Instant) = t.atZone(zone).plusWeeks(weeks).toInstant()
        return Slot(s, shift(s.startsAt), shift(s.endsAt), ref, stale = true)
    }

    /** The next time the governing window changes, at most a day ahead. */
    fun nextChange(rules: ChildRules, now: Instant, zone: ZoneId, local: List<LocalTempWindow> = emptyList(), entries: Iterable<LedgerEntry> = emptyList()): Instant {
        val day = now.plusSeconds(24 * 3600)
        val cur = at(rules, now, zone, local, entries)?.endsAt ?: day
        val temp = local.filter { it.childId == rules.id }.map { it.slot().startsAt }.filter { it > now }.minOrNull() ?: day
        return minOf(cur, temp, day)
    }

    /** The coming windows, for the child's "what's next" line. */
    fun after(rules: ChildRules, slot: Slot, zone: ZoneId, local: List<LocalTempWindow> = emptyList(), entries: Iterable<LedgerEntry> = emptyList()): Slot? = at(rules, slot.endsAt, zone, local, entries)
}
