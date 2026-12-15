package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** Foreground time of one app for one child on one local day; uploaded as an absolute total. */
@Serializable
data class AppUsageDay(
    val day: String,
    @SerialName("child_id") val childId: String,
    @SerialName("package") val packageName: String,
    @SerialName("seconds") val seconds: Long,
)

/**
 * Adds up foreground time per (day, child, app) from periodic observations. Time between two
 * observations goes to what was in front at the first one. Gaps longer than [maxGapMs] (the
 * device slept or the process died) count nothing.
 */
class AppUsageMeter(private val maxGapMs: Long = 120_000) {
    private val ms = linkedMapOf<Triple<String, String, String>, Long>()
    private var last: Pair<Long, Triple<String, String, String>?>? = null

    /** [pkg] is the app in front, or null when the screen is off or nothing counts. */
    fun observe(elapsedMs: Long, day: String, childId: String?, pkg: String?) {
        val prev = last
        if (prev != null) {
            val gap = elapsedMs - prev.first
            val key = prev.second
            if (key != null && gap in 1..maxGapMs) ms.merge(key, gap, Long::plus)
        }
        last = elapsedMs to (if (childId != null && pkg != null) Triple(day, childId, pkg) else null)
    }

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
