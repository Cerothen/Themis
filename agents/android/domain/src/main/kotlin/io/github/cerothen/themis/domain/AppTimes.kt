package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.time.Instant

/** A stretch of time in which one app was in front; [counted] when the child's time was running. */
@Serializable
data class AppTime(
    val childId: String,
    @SerialName("package") val packageName: String,
    /** RFC 3339, in whole seconds. */
    val start: String,
    val seconds: Long,
    val counted: Boolean,
) {
    fun event() = DeviceEvent(DeviceEvent.APP_TIME, childId, start, packageName = packageName, seconds = seconds, counted = counted)
}

/**
 * Turns the same observations as [AppUsageMeter] into exact times for the report. A stretch ends
 * when another app comes to the front, when time starts or stops being counted, at midnight, and
 * after a gap in the observations. Counted time in [Use.DOUBT] isn't shown until it is sure: with
 * [Use.LEFT] the stretch turns out to have stopped counting where the doubt began.
 */
class AppTimeline(private val maxGapMs: Long = UsageMeter.MAX_GAP_MS) {
    private data class Key(val day: String, val childId: String, val pkg: String, val counted: Boolean)

    private var key: Key? = null
    private var start = Instant.EPOCH
    private var startMs = 0L
    private var lastMs = 0L

    /** When doubt began about the stretch that is open. */
    private var doubt: Pair<Instant, Long>? = null

    /** What is in front now, with its time up to the last observation. */
    val open: AppTime? get() = key?.let { span(it, doubt?.second ?: lastMs) }

    /** Returns the stretches that ended with this observation, without those shorter than a second. */
    fun observe(elapsedMs: Long, now: Instant, day: String, childId: String?, pkg: String?, counted: Boolean, use: Use = Use.SURE): List<AppTime> {
        val ended = mutableListOf<AppTime?>()
        doubt?.takeIf { use == Use.LEFT }?.let { (since, ms) ->
            ended += key?.let { span(it, ms) }
            key = key?.copy(counted = false)
            start = since
            startMs = ms
        }
        if (use != Use.DOUBT) doubt = null
        val new = if (childId != null && pkg != null) Key(day, childId, pkg, counted) else null
        val old = key
        val gap = elapsedMs - lastMs > maxGapMs
        if (new != old || gap) {
            ended += old?.let { span(it, if (gap) lastMs else elapsedMs) }
            key = new
            start = now
            startMs = elapsedMs
            doubt = null
        }
        lastMs = elapsedMs
        if (use == Use.DOUBT && doubt == null && new?.counted == true) doubt = now to elapsedMs
        return ended.filterNotNull()
    }

    private fun span(k: Key, until: Long): AppTime? {
        val seconds = (until - startMs) / 1000
        return if (seconds < 1) null else AppTime(k.childId, k.pkg, Instant.ofEpochSecond(start.epochSecond).toString(), seconds, k.counted)
    }
}
