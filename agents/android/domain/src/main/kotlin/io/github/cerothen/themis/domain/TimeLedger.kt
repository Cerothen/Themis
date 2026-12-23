package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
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

/** Sums over one child's ledger. Pure functions; callers pass the entries they hold. */
object TimeAccount {
    private fun Iterable<LedgerEntry>.sum(kind: LedgerKind, ref: String? = null): Long =
        sumOf { if (it.kind == kind && (ref == null || it.ref == ref)) it.seconds else 0L }

    /** Seconds left in [slot], or null when it has no limit. Never below 0. */
    fun remaining(slot: Slot, entries: Iterable<LedgerEntry>): Long? = raw(slot, entries)?.coerceAtLeast(0)

    /** Seconds past the limit of [slot]: devices that were offline could not see each other's time. */
    fun overBy(slot: Slot, entries: Iterable<LedgerEntry>): Long = (-(raw(slot, entries) ?: 0)).coerceAtLeast(0)

    private fun raw(slot: Slot, entries: Iterable<LedgerEntry>): Long? =
        if (slot.mode != Mode.TIME_LIMITED) null
        else slot.segment.limitMinutes * 60L + entries.sum(LedgerKind.GRANTED, slot.ref) + entries.sum(LedgerKind.BANK_SPENT, slot.ref) -
            entries.sum(LedgerKind.TAKEN, slot.ref) - entries.sum(LedgerKind.REVOKED_WINDOW, slot.ref) - entries.sum(LedgerKind.USED, slot.ref)

    /** The day an entry counts towards: its window's, or for a temporary window the day it happened. */
    private fun dayOf(e: LedgerEntry, zone: ZoneId): LocalDate? =
        e.ref?.let { Slot.refDay(it) } ?: runCatching { Segment.parseInstant(e.at).atZone(zone).toLocalDate() }.getOrNull()

    /** Seconds left of a whole-day limit. Only a parent's grants extend it. */
    fun dailyRemaining(limitMinutes: Int, day: LocalDate, zone: ZoneId, entries: Iterable<LedgerEntry>): Long {
        var left = limitMinutes * 60L
        for (e in entries) {
            val sign = when (e.kind) { LedgerKind.USED, LedgerKind.TAKEN -> -1; LedgerKind.GRANTED -> 1; else -> 0 }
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

    /**
     * Seconds to draw from the bank into [slot] now. The child chose to use up to [allowance]
     * seconds in this window; they are drawn [chunk] at a time once the window's own time has
     * run out, so banked time is spent as it is used.
     */
    fun bankToSpend(slot: Slot?, entries: Iterable<LedgerEntry>, allowance: Long, bank: Long, dailyRemaining: Long?, chunk: Long = 60): Long {
        if (slot == null || !usesBank(slot) || allowance <= 0 || dailyRemaining == 0L) return 0
        if ((remaining(slot, entries) ?: return 0) > 0) return 0
        return minOf(chunk, allowance - entries.sum(LedgerKind.BANK_SPENT, slot.ref), bank).coerceAtLeast(0)
    }

    /** Whether to ask the child how much banked time to use: little time left and something in the bank. */
    fun shouldOfferBank(slot: Slot?, entries: Iterable<LedgerEntry>, bank: Long, dailyRemaining: Long?, soonSeconds: Long = 120): Boolean {
        if (slot == null || !usesBank(slot) || dailyRemaining == 0L) return false
        return (remaining(slot, entries) ?: return false) <= soonSeconds && bank > 0
    }

    /** Banked time drawn into [slot] but not used by its end, which goes back to the bank. */
    fun unusedDraw(slot: Slot, entries: Iterable<LedgerEntry>, profile: EarningProfile?): Long {
        // Time that may not be banked was put straight into the window; it ends with it.
        val lost = if (profile != null && !profile.bankable) entries.sum(LedgerKind.EARNED, slot.ref) else 0
        return minOf(entries.sum(LedgerKind.BANK_SPENT, slot.ref) - lost, remaining(slot, entries) ?: 0).coerceAtLeast(0)
    }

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
