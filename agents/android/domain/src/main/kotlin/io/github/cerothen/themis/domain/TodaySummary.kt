package io.github.cerothen.themis.domain

import java.time.Instant
import java.time.LocalDateTime
import java.time.ZoneId

/** What the child sees on "My time today": time left, when it changes, and where the time went. */
data class TodaySummary(
    val childName: String,
    /** Seconds left in the current limited window, or null when it has no limit or none applies. */
    val remainingSeconds: Long?,
    val blockReason: BlockReason?,
    val paused: Boolean,
    /** When the current window ends, if there is one. */
    val windowEnds: LocalDateTime?,
    /** The next time the rules change (a window starts or ends). */
    val nextChange: LocalDateTime?,
    val usedSeconds: Long,
    /** Apps with the most time today, most first, at most five. */
    val topApps: List<Pair<String, Long>>,
    val earnedSeconds: Long,
    /** Extra time from a parent today, after any taken away. */
    val bonusSeconds: Long,
    /** Banked time this child has on this tablet. */
    val bankSeconds: Long = 0,
) {
    companion object {
        fun of(p: Policy, entries: Iterable<LedgerEntry>, zone: ZoneId): TodaySummary? {
            val child = p.child ?: return null
            val today = p.now.toLocalDate()
            val mine = entries.filter { e ->
                e.childId == child.id && runCatching { Instant.parse(e.occurredAt).atZone(zone).toLocalDate() == today }.getOrDefault(false)
            }
            fun sum(k: LedgerKind) = mine.filter { it.kind == k }.sumOf { it.seconds }
            return TodaySummary(
                childName = child.name,
                remainingSeconds = p.remainingSeconds,
                blockReason = p.blockReason,
                paused = p.paused,
                windowEnds = p.occurrence?.endsAt,
                nextChange = ScheduleEvaluator.nextChange(child, p.now),
                usedSeconds = p.usedToday.values.sum(),
                topApps = p.usedToday.entries.filter { it.value >= 60 }.sortedByDescending { it.value }.take(5).map { it.key to it.value },
                earnedSeconds = sum(LedgerKind.EARNED),
                bonusSeconds = sum(LedgerKind.GRANTED) - sum(LedgerKind.TAKEN),
                bankSeconds = TimeAccount.bankOf(child.id, entries),
            )
        }
    }
}
