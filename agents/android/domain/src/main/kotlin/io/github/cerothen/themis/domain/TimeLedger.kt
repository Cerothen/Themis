package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
enum class LedgerKind {
    /** Foreground time spent in counted apps. */
    @SerialName("used") USED,
    /** Earned by answering questions; extends the occurrence it was earned in. */
    @SerialName("earned") EARNED,
    /** Unused earned time moved to the bank when an occurrence ended. */
    @SerialName("banked") BANKED,
    /** Bank time spent to extend an occurrence. */
    @SerialName("bank_spent") BANK_SPENT,
    /** Extra time a guardian granted for one occurrence. */
    @SerialName("granted") GRANTED,
    /** Bank time removed (for example by a guardian or a bank cap). */
    @SerialName("expired") EXPIRED,
    /** Time a guardian took away from one occurrence. */
    @SerialName("taken") TAKEN,
}

/**
 * One change to a child's time. Amounts are in seconds so usage needs no rounding.
 * [ref] is the occurrence ref for occurrence-scoped kinds, null for bank-only entries.
 * Devices number their own entries with [deviceSeq]; the server de-duplicates on
 * (deviceId, deviceSeq).
 */
@Serializable
data class LedgerEntry(
    val kind: LedgerKind,
    val seconds: Long,
    val ref: String? = null,
    @SerialName("child_id") val childId: String,
    @SerialName("device_id") val deviceId: String,
    @SerialName("device_seq") val deviceSeq: Long,
    @SerialName("occurred_at") val occurredAt: String,
) {
    init { require(seconds >= 0) { "ledger amounts are never negative" } }
}

/** Sums over a child's ledger. Pure functions; callers pass the entries they hold. */
object TimeAccount {

    private fun Iterable<LedgerEntry>.sum(kind: LedgerKind, ref: String? = null): Long =
        filter { it.kind == kind && (ref == null || it.ref == ref) }.sumOf { it.seconds }

    /** Seconds left in [occ], or null when the window has no limit. Never below 0. */
    fun remaining(occ: Occurrence, entries: Iterable<LedgerEntry>): Long? = rawRemaining(occ, entries)?.coerceAtLeast(0)

    /**
     * Seconds past the limit of [occ] (0 when within it). Only happens when devices that were
     * offline could not see each other's time; the balance itself stays at 0.
     */
    fun overBy(occ: Occurrence, entries: Iterable<LedgerEntry>): Long = (-(rawRemaining(occ, entries) ?: 0)).coerceAtLeast(0)

    private fun rawRemaining(occ: Occurrence, entries: Iterable<LedgerEntry>): Long? = when (occ.window.mode) {
        Mode.UNLIMITED -> null
        Mode.NO_ACCESS -> 0
        Mode.FIXED -> occ.window.limitMinutes * 60L +
            entries.sum(LedgerKind.GRANTED, occ.ref) -
            entries.sum(LedgerKind.TAKEN, occ.ref) - entries.sum(LedgerKind.USED, occ.ref)
        Mode.FLEXIBLE -> occ.window.limitMinutes * 60L +
            entries.sum(LedgerKind.EARNED, occ.ref) +
            entries.sum(LedgerKind.GRANTED, occ.ref) +
            entries.sum(LedgerKind.BANK_SPENT, occ.ref) -
            entries.sum(LedgerKind.TAKEN, occ.ref) -
            entries.sum(LedgerKind.USED, occ.ref)
    }

    /** The child's bank balance in seconds. */
    fun bank(entries: Iterable<LedgerEntry>): Long =
        (entries.sum(LedgerKind.BANKED) - entries.sum(LedgerKind.BANK_SPENT) - entries.sum(LedgerKind.EXPIRED))
            .coerceAtLeast(0)

    /** One ledger change that a guardian's bonus or penalty turns into. */
    data class Adjustment(val kind: LedgerKind, val seconds: Long, val ref: String)

    /**
     * Turns a guardian's bonus (positive [seconds]) or penalty (negative) into a change to the
     * current limited window; a penalty takes at most what is left. Null outside a limited
     * window (the caller unlocks apps for a bonus instead) or when nothing would change.
     */
    fun adjustment(occ: Occurrence?, seconds: Long, entries: Iterable<LedgerEntry>): Adjustment? {
        if (occ == null || (occ.window.mode != Mode.FIXED && occ.window.mode != Mode.FLEXIBLE)) return null
        val a = if (seconds > 0) Adjustment(LedgerKind.GRANTED, seconds, occ.ref)
        else Adjustment(LedgerKind.TAKEN, minOf(-seconds, remaining(occ, entries) ?: 0), occ.ref)
        return a.takeIf { it.seconds > 0 }
    }

    /** [childId]'s bank balance in seconds, from a ledger that may hold several children. */
    fun bankOf(childId: String, entries: Iterable<LedgerEntry>): Long = bank(entries.filter { it.childId == childId })

    /**
     * [childId]'s bank, shared by all their devices: the server's balance [serverSeconds] (which
     * counts this device's entries up to [uploadedSeq]) plus this device's newer bank entries.
     */
    fun sharedBank(childId: String, local: Iterable<LedgerEntry>, serverSeconds: Long, uploadedSeq: Long): Long {
        val newer = local.filter { it.childId == childId && it.deviceSeq > uploadedSeq && it.deviceId != SharedTime.OTHER_DEVICES }
        return (serverSeconds + newer.sum(LedgerKind.BANKED) - newer.sum(LedgerKind.BANK_SPENT) - newer.sum(LedgerKind.EXPIRED)).coerceAtLeast(0)
    }

    /** Whether [occ] can draw on the bank: a flexible window with the bank option. */
    fun usesBank(occ: Occurrence?): Boolean = occ != null && occ.window.allowBank && occ.window.mode == Mode.FLEXIBLE

    /**
     * Seconds to draw from the bank into [occ] now. The child chose to use up to [allowance]
     * seconds of banked time in this window; it is drawn [chunk] at a time only once the window's
     * own time has run out, so banked time is spent as it is used.
     */
    fun bankToSpend(occ: Occurrence?, childId: String, entries: Iterable<LedgerEntry>, allowance: Long, bank: Long, chunk: Long = 60): Long {
        if (occ == null || !usesBank(occ) || allowance <= 0) return 0
        if ((remaining(occ, entries) ?: return 0) > 0) return 0
        val left = allowance - entries.filter { it.childId == childId }.sum(LedgerKind.BANK_SPENT, occ.ref)
        return minOf(chunk, left, bank).coerceAtLeast(0)
    }

    /** Whether to ask the child how much banked time to use: under [soonSeconds] left (or none) and money in the bank. */
    fun shouldOfferBank(occ: Occurrence?, entries: Iterable<LedgerEntry>, bank: Long, soonSeconds: Long = 120): Boolean {
        if (occ == null || !usesBank(occ)) return false
        val r = remaining(occ, entries) ?: return false
        return r <= soonSeconds && bank > 0
    }

    /** Bank time drawn into [occ] but not used by its end, which goes back to the bank. */
    fun unusedDraw(occ: Occurrence, entries: Iterable<LedgerEntry>, alsoBanking: Long): Long {
        val drawn = entries.sum(LedgerKind.BANK_SPENT, occ.ref)
        val left = (remaining(occ, entries) ?: 0) - alsoBanking
        return minOf(drawn, left).coerceAtLeast(0)
    }

    /** Whether [occ] has already been banked (a `banked` entry carries its ref). */
    fun bankedAlready(occ: Occurrence, childId: String, entries: Iterable<LedgerEntry>): Boolean =
        entries.any { it.kind == LedgerKind.BANKED && it.ref == occ.ref && it.childId == childId }

    /** Seconds the child can still earn in [occ] before the per-block cap. */
    fun earnable(occ: Occurrence, config: EarningConfig?, entries: Iterable<LedgerEntry>): Long {
        if (config == null || !occ.window.earns) return 0
        return (config.maxMinutesPerBlock * 60L - entries.sum(LedgerKind.EARNED, occ.ref)).coerceAtLeast(0)
    }

    /**
     * Seconds of unused earned time to move to the bank when [occ] ends: the smaller of what
     * was earned and what was left. Zero unless the window and the child's config allow banking.
     */
    fun toBankAtEnd(occ: Occurrence, config: EarningConfig?, entries: Iterable<LedgerEntry>): Long {
        if (config?.bankable != true || !occ.window.allowBank || occ.window.mode != Mode.FLEXIBLE) return 0
        val earned = entries.sum(LedgerKind.EARNED, occ.ref)
        val left = remaining(occ, entries) ?: 0
        return minOf(earned, left)
    }
}
