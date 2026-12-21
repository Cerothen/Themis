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
) {
    val mode: Mode get() = segment.mode

    /** The current time is in no window at all. */
    val outside: Boolean get() = ref.startsWith("outside/")

    /** The local day a daily limit counts this window's time towards. */
    fun day(zone: ZoneId): LocalDate = refDay(ref) ?: startsAt.atZone(zone).toLocalDate()

    companion object {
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

    fun at(rules: ChildRules, now: Instant, zone: ZoneId, local: List<LocalTempWindow> = emptyList()): Slot? {
        local.filter { t -> t.childId == rules.id && rules.segments.none { it.windowRef == t.ref } }
            .map { it.slot() }.filter { now in it }.maxByOrNull { it.startsAt }?.let { return it }
        rules.segments.firstOrNull { now >= it.startsAt && now < it.endsAt }?.let { return Slot(it, it.startsAt, it.endsAt, it.windowRef) }
        return repeated(rules, now, zone)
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
    fun nextChange(rules: ChildRules, now: Instant, zone: ZoneId, local: List<LocalTempWindow> = emptyList()): Instant {
        val day = now.plusSeconds(24 * 3600)
        val cur = at(rules, now, zone, local)?.endsAt ?: day
        val temp = local.filter { it.childId == rules.id }.map { it.slot().startsAt }.filter { it > now }.minOrNull() ?: day
        return minOf(cur, temp, day)
    }

    /** The coming windows, for the child's "what's next" line. */
    fun after(rules: ChildRules, slot: Slot, zone: ZoneId, local: List<LocalTempWindow> = emptyList()): Slot? = at(rules, slot.endsAt, zone, local)
}
