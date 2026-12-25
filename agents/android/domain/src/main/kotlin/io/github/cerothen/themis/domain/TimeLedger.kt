package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

@Serializable
enum class LedgerKind {
    /** Foreground time in counted apps. */
    @SerialName("used") USED,
    /** Earned by answering questions; goes to the bank. The ref names the window it was earned in. */
    @SerialName("earned") EARNED,
    /** Added to the bank: drawn time that was not used, or a gift. */
    @SerialName("banked") BANKED,
    /** Taken from the bank to extend a window. */
    @SerialName("bank_spent") BANK_SPENT,
    /** Extra time a parent gave in one window. */
    @SerialName("granted") GRANTED,
    /** Removed from the bank. */
    @SerialName("expired") EXPIRED,
    /** Time a parent took away in one window. */
    @SerialName("taken") TAKEN,
    /**
     * Earned by only clicking through games, and taken back out of the bank. This and
     * [REVOKED_WINDOW] also end earning in their window, on every device, even with 0 seconds.
     */
    @SerialName("revoked") REVOKED,
    /** The same for time that was put straight into the window. */
    @SerialName("revoked_window") REVOKED_WINDOW,
    /** Granted time that ended because the child left it unused. Worked out here ([TimeAccount.lapse]), never sent or stored. */
    @SerialName("lapsed") LAPSED,
    /** Granted time that gave way to the own time of a window that began later. Worked out like [LAPSED]. */
    @SerialName("replaced") REPLACED,
}

/**
 * One change to a child's time, in seconds. [ref] is the window it belongs to, or null for
 * bank-only changes. Devices number their own entries with [seq], which the server uses to
 * ignore repeats; entries from other devices have [seq] 0.
 */
@Serializable
data class LedgerEntry(
    val kind: LedgerKind,
    val seconds: Long,
    val ref: String? = null,
    val childId: String,
    val seq: Long,
    /** RFC 3339. */
    val at: String,
) {
    init { require(seconds >= 0) { "ledger amounts are never negative" } }
}

/** A window in which time was granted: its own limit, and when others began after its end, with their seconds. */
data class GrantWindow(val limitMinutes: Int, val later: List<Pair<Instant, Long>> = emptyList())

/** Sums over one child's ledger. Pure functions; callers pass the entries they hold. */
object TimeAccount {
    private fun Iterable<LedgerEntry>.sum(kind: LedgerKind, ref: String? = null): Long =
        sumOf { if (it.kind == kind && (ref == null || it.ref == ref)) it.seconds else 0L }

    /** Seconds left in [slot], or null when it has no limit. Never below 0. */
    fun remaining(slot: Slot, entries: Iterable<LedgerEntry>): Long? = raw(slot, entries)?.coerceAtLeast(0)

    /** Seconds used in [slot]. */
    fun used(slot: Slot, entries: Iterable<LedgerEntry>): Long = entries.sum(LedgerKind.USED, slot.ref)

    /** Seconds used on [day], as the whole-day limit counts them. */
    fun usedOn(day: LocalDate, zone: ZoneId, entries: Iterable<LedgerEntry>): Long = entries.sumOf { if (it.kind == LedgerKind.USED && dayOf(it, zone) == day) it.seconds else 0L }

    /** Seconds past the limit of [slot]: devices that were offline could not see each other's time. */
    fun overBy(slot: Slot, entries: Iterable<LedgerEntry>): Long = (-(raw(slot, entries) ?: 0)).coerceAtLeast(0)

    private fun raw(slot: Slot, entries: Iterable<LedgerEntry>): Long? =
        if (slot.mode != Mode.TIME_LIMITED) null
        else if (slot.extra) grantedLeft(slot, entries)
        else slot.segment.limitMinutes * 60L + entries.sum(LedgerKind.GRANTED, slot.ref) + entries.sum(LedgerKind.BANK_SPENT, slot.ref) -
            entries.sum(LedgerKind.TAKEN, slot.ref) - entries.sum(LedgerKind.REVOKED_WINDOW, slot.ref) - entries.sum(LedgerKind.USED, slot.ref) -
            entries.sum(LedgerKind.LAPSED, slot.ref) - entries.sum(LedgerKind.REPLACED, slot.ref)

    /**
     * Seconds left of what a parent granted in [slot]. The window's own time is used up first, then
     * the granted time, and banked time last. What is used after the window has [Slot.EXTRA] before its ref.
     */
    fun grantedLeft(slot: Slot, entries: Iterable<LedgerEntry>): Long {
        val ref = slot.ref.removePrefix(Slot.EXTRA)
        val granted = entries.sum(LedgerKind.GRANTED, ref) - entries.sum(LedgerKind.LAPSED, ref) - entries.sum(LedgerKind.REPLACED, ref)
        val own = slot.segment.limitMinutes * 60L - entries.sum(LedgerKind.TAKEN, ref) - entries.sum(LedgerKind.REVOKED_WINDOW, ref) - entries.sum(LedgerKind.USED, ref)
        return (minOf(granted, own + granted) - entries.sum(LedgerKind.USED, Slot.EXTRA + ref)).coerceAtLeast(0)
    }

    /** Granted time ends when the child doesn't use the device for this long. */
    const val IDLE_SECONDS = 30 * 60L

    /** When granted time in window [ref] ends if it is not used from now on, or null without any. */
    fun idleEnd(ref: String, entries: Iterable<LedgerEntry>): Instant? =
        entries.filter { it.kind == LedgerKind.USED || it.kind == LedgerKind.GRANTED && it.ref == ref }
            .mapNotNull { it.time() }.maxOrNull()?.plusSeconds(IDLE_SECONDS)

    private fun LedgerEntry.time(): Instant? = runCatching { Segment.parseInstant(at) }.getOrNull()

    /**
     * [entries] with what became of granted time: a [LedgerKind.LAPSED] one when the device was
     * left unused for [IDLE_SECONDS], and a [LedgerKind.REPLACED] one when a window with time of
     * its own began. [window] tells about the window of a ref. Every device works this out from
     * the same entries, so nothing about it is stored.
     */
    fun lapse(entries: List<LedgerEntry>, now: Instant, window: (ref: String) -> GrantWindow?): List<LedgerEntry> =
        entries + entries.filter { it.kind == LedgerKind.GRANTED }.mapNotNull { it.ref }.distinct().flatMap { ref ->
            val (lapsed, replaced) = window(ref)?.let { gone(ref, it, entries, now) } ?: return@flatMap emptyList()
            listOf(LedgerKind.LAPSED to lapsed, LedgerKind.REPLACED to replaced).filter { it.second > 0 }
                .map { (kind, seconds) -> LedgerEntry(kind, seconds, ref, entries.first().childId, 0, now.toString()) }
        }

    /** Seconds granted in window [ref] that lapsed, and that gave way to later windows. */
    private fun gone(ref: String, w: GrantWindow, entries: List<LedgerEntry>, now: Instant): Pair<Long, Long> {
        var own = w.limitMinutes * 60L
        var granted = 0L
        var after = 0L
        var lapsed = 0L
        var replaced = 0L
        var last: Instant? = null
        fun left() = (minOf(granted, own + granted) - after).coerceAtLeast(0)
        fun idle(t: Instant) {
            if (last?.let { t >= it.plusSeconds(IDLE_SECONDS) } == true) left().let { lapsed += it; granted -= it }
        }
        // Later windows come first at the same moment: their time replaces what was left before it.
        val events = w.later.filter { it.first <= now }.map { Triple(it.first, null, it.second) } +
            entries.mapNotNull { e -> e.time()?.let { Triple(it, e, e.seconds) } }
        for ((t, e, seconds) in events.sortedBy { it.first }) {
            val mine = e?.ref?.removePrefix(Slot.EXTRA) == ref
            when (e?.kind) {
                null -> { idle(t); minOf(left(), seconds).let { replaced += it; granted -= it } }
                // Use in any window counts as use of the device.
                LedgerKind.USED -> { idle(t.minusSeconds(seconds)); if (e.ref == ref) own -= seconds else if (mine) after += seconds; last = t }
                LedgerKind.GRANTED -> if (mine) { idle(t); granted += seconds; last = t }
                LedgerKind.TAKEN, LedgerKind.REVOKED_WINDOW -> if (mine) own -= seconds
                else -> {}
            }
        }
        idle(now)
        return lapsed to replaced
    }

    /** The day an entry counts towards: its window's, or for a temporary window the day it happened. */
    private fun dayOf(e: LedgerEntry, zone: ZoneId): LocalDate? =
        e.ref?.let { Slot.refDay(it) } ?: runCatching { Segment.parseInstant(e.at).atZone(zone).toLocalDate() }.getOrNull()

    /** Seconds left of a whole-day limit. Only a parent's grants extend it. */
    fun dailyRemaining(limitMinutes: Int, day: LocalDate, zone: ZoneId, entries: Iterable<LedgerEntry>): Long {
        var left = limitMinutes * 60L
        for (e in entries) {
            val sign = when (e.kind) { LedgerKind.USED, LedgerKind.TAKEN, LedgerKind.LAPSED -> -1; LedgerKind.GRANTED -> 1; else -> 0 }
            if (sign != 0 && dayOf(e, zone) == day) left += sign * e.seconds
        }
        return left.coerceAtLeast(0)
    }

    /**
     * The child's bank, shared by all their devices: the server's balance [serverSeconds] (which
     * counts this device's entries up to [uploadedSeq]) plus this device's newer changes.
     */
    fun bank(own: Iterable<LedgerEntry>, serverSeconds: Long, uploadedSeq: Long): Long {
        val newer = own.filter { it.seq > uploadedSeq }
        return (serverSeconds + newer.sum(LedgerKind.EARNED) + newer.sum(LedgerKind.BANKED) - newer.sum(LedgerKind.BANK_SPENT) - newer.sum(LedgerKind.EXPIRED) -
            newer.sum(LedgerKind.REVOKED))
            .coerceAtLeast(0)
    }

    /** Whether [slot] can be extended from the bank. */
    fun usesBank(slot: Slot?): Boolean = slot != null && slot.mode == Mode.TIME_LIMITED && slot.segment.allowBank

    /** Banked time drawn into [slot]. Earned time that can't be kept goes in the same way, but was never in the bank. */
    fun drawn(slot: Slot, entries: Iterable<LedgerEntry>, profile: EarningProfile?): Long {
        val passed = if (profile != null && !profile.bankable) entries.sum(LedgerKind.EARNED, slot.ref) else 0
        return (entries.sum(LedgerKind.BANK_SPENT, slot.ref) - passed).coerceAtLeast(0)
    }

    /**
     * What is still to come of the [allowance] the child chose to use in [slot]. It is set aside
     * but still in the bank, so the child can put it back.
     */
    fun planned(slot: Slot?, entries: Iterable<LedgerEntry>, profile: EarningProfile?, allowance: Long, bank: Long): Long =
        if (slot == null || !usesBank(slot) || allowance <= 0) 0 else minOf(allowance - drawn(slot, entries, profile), bank).coerceAtLeast(0)

    /**
     * Seconds to draw from the bank into [slot] now: some of what is [planned], [chunk] at a time
     * once the window's own time has run out, so banked time is spent as it is used.
     */
    fun bankToSpend(slot: Slot?, entries: Iterable<LedgerEntry>, planned: Long, dailyRemaining: Long?, chunk: Long = 60): Long {
        if (slot == null || !usesBank(slot) || dailyRemaining == 0L) return 0
        if ((remaining(slot, entries) ?: return 0) > 0) return 0
        return minOf(chunk, planned)
    }

    /** Whether to ask the child how much banked time to use: little time left and something in the bank. */
    fun shouldOfferBank(slot: Slot?, entries: Iterable<LedgerEntry>, bank: Long, dailyRemaining: Long?, soonSeconds: Long = 120): Boolean {
        if (slot == null || !usesBank(slot) || dailyRemaining == 0L) return false
        return (remaining(slot, entries) ?: return false) <= soonSeconds && bank > 0
    }

    /** Banked time drawn into [slot] but not used by its end, which goes back to the bank. */
    fun unusedDraw(slot: Slot, entries: Iterable<LedgerEntry>, profile: EarningProfile?): Long =
        minOf(drawn(slot, entries, profile), remaining(slot, entries) ?: 0)

    /** Whether [slot]'s unused time was already returned (a `banked` entry carries its ref). */
    fun settled(slot: Slot, entries: Iterable<LedgerEntry>): Boolean = entries.any { it.kind == LedgerKind.BANKED && it.ref == slot.ref }

    /** Whether earning ended early in [slot] because the child clicked through. */
    fun earningRevoked(slot: Slot, entries: Iterable<LedgerEntry>): Boolean =
        entries.any { it.ref == slot.ref && (it.kind == LedgerKind.REVOKED || it.kind == LedgerKind.REVOKED_WINDOW) }

    /**
     * The ledger change that takes back [seconds] earned in [slot]: never more than is left of
     * them in the bank, or in the window for a profile whose time cannot be kept.
     */
    fun revoked(slot: Slot, profile: EarningProfile, seconds: Long, bank: Long, entries: Iterable<LedgerEntry>): Pair<LedgerKind, Long> =
        if (profile.bankable) LedgerKind.REVOKED to minOf(seconds, bank).coerceAtLeast(0)
        else LedgerKind.REVOKED_WINDOW to minOf(seconds, remaining(slot, entries) ?: 0).coerceAtLeast(0)

    /** Seconds the child can still earn in [slot] before the profile's cap. */
    fun earnable(slot: Slot?, profile: EarningProfile?, entries: Iterable<LedgerEntry>): Long {
        if (slot == null || profile == null || !slot.segment.earningAllowed || earningRevoked(slot, entries)) return 0
        return (profile.maxMinutesPerWindow * 60L - entries.sum(LedgerKind.EARNED, slot.ref)).coerceAtLeast(0)
    }

    /**
     * The ledger changes for [seconds] earned in [slot]: into the bank, and for a profile whose
     * time cannot be kept, straight on into a limited window. Earning that could not be used at
     * all (not bankable, and no limit to extend) is worth nothing.
     */
    fun earned(slot: Slot, profile: EarningProfile, seconds: Long): List<Pair<LedgerKind, Long>> = when {
        seconds <= 0 -> emptyList()
        profile.bankable -> listOf(LedgerKind.EARNED to seconds)
        slot.mode == Mode.TIME_LIMITED -> listOf(LedgerKind.EARNED to seconds, LedgerKind.BANK_SPENT to seconds)
        else -> emptyList()
    }
}
