package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.time.Instant

@Serializable
enum class LedgerKind {
    /** Foreground time in counted apps. */
    @SerialName("used") USED,
    /** Earned by answering questions; goes to the bank. The ref names the window it was earned in. */
    @SerialName("earned") EARNED,
    /** A gift to the bank, or what an older app drew and didn't use. */
    @SerialName("banked") BANKED,
    /** Put into one window: earned time that can't be kept, and what older apps drew from the bank. */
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
    /** Out of the bank, for every window. */
    @SerialName("withdrawn") WITHDRAWN,
    /** Withdrawn and put back. */
    @SerialName("returned") RETURNED,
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

    val time: Instant? by lazy { runCatching { Segment.parseInstant(at) }.getOrNull() }
}
