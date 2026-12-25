package io.github.cerothen.themis.domain

import java.time.Instant

/** What the child sees on Home: time left, when it changes, and where the time went. */
data class TodaySummary(
    val childName: String,
    /** Seconds left now with the banked time the child added, or null when nothing limits the child. */
    val remainingSeconds: Long?,
    val blockReason: BlockReason?,
    val paused: Boolean,
    /** When the current window ends. */
    val windowEnds: Instant?,
    val next: Slot?,
    /** Without parts of the system that don't use the child's time ([Policy.shows]); so are the next two. */
    val usedSeconds: Long,
    /** Apps with the most time today, most first, at most five. */
    val topApps: List<Pair<String, Long>>,
    /** Seconds today per device name; this device first. */
    val perDevice: List<Pair<String, Long>>,
    val earnedSeconds: Long,
    /** Extra time from a parent today, after any taken away. */
    val bonusSeconds: Long,
    /** What is in the bank, without what the child added to this window. */
    val bankSeconds: Long = 0,
    /** Banked time added to this window, how much of it is left in [remainingSeconds], and how much can be put back. */
    val addedSeconds: Long = 0,
    val bankedSeconds: Long = 0,
    val returnableSeconds: Long = 0,
    /** The most that can be earned in this window, or 0 when nothing can, and how much of it is still open. */
    val earnCap: Long = 0,
    val earnableSeconds: Long = 0,
) {
    companion object {
        fun of(p: Policy, entries: Iterable<LedgerEntry>, shared: SharedState, thisDevice: String, local: List<LocalTempWindow>): TodaySummary? {
            val child = p.child ?: return null
            val day = p.today.toString()
            val mine = entries.filter { runCatching { Segment.parseInstant(it.at).atZone(p.zone).toLocalDate() == p.today }.getOrDefault(false) }
            fun sum(k: LedgerKind) = mine.filter { it.kind == k }.sumOf { it.seconds }
            val others = shared.child(child.id)?.devicesOn(day, p::shows).orEmpty()
            val used = p.usedToday.filterKeys(p::shows)
            val total = used.values.sum()
            return TodaySummary(
                childName = child.name,
                remainingSeconds = p.totalSeconds,
                blockReason = p.blockReason,
                paused = p.paused,
                windowEnds = p.slot?.takeUnless { it.extra }?.endsAt,
                next = p.slot?.takeUnless { it.extra }?.let { Timeline.after(child, it, p.zone, local, entries) },
                usedSeconds = total,
                topApps = used.entries.filter { it.value >= 60 }.sortedByDescending { it.value }.take(5).map { it.key to it.value },
                perDevice = listOf(thisDevice to (total - others.values.sum()).coerceAtLeast(0)) + others.map { (id, s) -> (shared.devices[id] ?: "?") to s },
                earnedSeconds = (sum(LedgerKind.EARNED) - sum(LedgerKind.REVOKED) - sum(LedgerKind.REVOKED_WINDOW)).coerceAtLeast(0),
                bonusSeconds = sum(LedgerKind.GRANTED) - sum(LedgerKind.TAKEN) - sum(LedgerKind.LAPSED) - sum(LedgerKind.REPLACED),
                bankSeconds = p.freeBank,
                addedSeconds = p.bankAdded,
                bankedSeconds = p.bankedSeconds,
                returnableSeconds = p.plannedBank,
                earnCap = (p.earning?.maxMinutesPerWindow ?: 0) * 60L,
                earnableSeconds = TimeAccount.earnable(p.slot, p.earning, entries),
            )
        }
    }
}
