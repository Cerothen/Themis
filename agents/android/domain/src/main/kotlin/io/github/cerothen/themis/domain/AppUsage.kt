package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** Foreground time of one app for one child on one local day; uploaded as an absolute total. */
@Serializable
data class AppUsageDay(
    val day: String,
    val childId: String,
    @SerialName("package") val packageName: String,
    val seconds: Long,
)

/**
 * Adds up foreground time per (day, child, app) from periodic observations. Time between two
 * observations goes to what was in front at the first one. Gaps longer than [maxGapMs] (the
 * device slept or the process died) count nothing. Doubtful time is held as in [UsageMeter].
 */
class AppUsageMeter(private val maxGapMs: Long = UsageMeter.MAX_GAP_MS) {
    private val ms = linkedMapOf<Triple<String, String, String>, Long>()
    private val heldMs = linkedMapOf<Triple<String, String, String>, Long>()
    private var lastDoubt = false
    private var last: Pair<Long, Triple<String, String, String>?>? = null

    /** [pkg] is the app in front, or null when the screen is off or nothing counts. */
    fun observe(elapsedMs: Long, day: String, childId: String?, pkg: String?, use: Use = Use.SURE) {
        val prev = last
        if (prev != null) {
            val gap = elapsedMs - prev.first
            val key = prev.second
            if (key != null && gap in 1..maxGapMs) (if (lastDoubt) heldMs else ms).merge(key, gap, Long::plus)
        }
        if (use == Use.SURE) heldMs.forEach { (k, v) -> ms.merge(k, v, Long::plus) }
        if (use != Use.DOUBT) heldMs.clear()
        lastDoubt = use == Use.DOUBT
        last = elapsedMs to (if (childId != null && pkg != null) Triple(day, childId, pkg) else null)
    }

    /** Time that counts for now and may be given back. */
    val held: List<AppUsageDay> get() = heldMs.map { (k, v) -> AppUsageDay(k.first, k.second, k.third, v / 1000) }

    /** Merges the collected time into [days] (whole seconds; remainders stay) and returns the result. */
    fun drainInto(days: List<AppUsageDay>, keepDays: Set<String>): List<AppUsageDay> {
        val totals = days.filter { it.day in keepDays }.associateBy({ Triple(it.day, it.childId, it.packageName) }, { it.seconds }).toMutableMap()
        val iter = ms.entries.iterator()
        while (iter.hasNext()) {
            val e = iter.next()
            val s = e.value / 1000
            if (s > 0) totals.merge(e.key, s, Long::plus)
            val rest = e.value - s * 1000
            if (rest == 0L) iter.remove() else e.setValue(rest)
        }
        return totals.filterKeys { it.first in keepDays }.map { (k, v) -> AppUsageDay(k.first, k.second, k.third, v) }
    }
}
