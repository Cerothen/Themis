package io.github.cerothen.themis.domain

import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

/** One window on one date with its full start and end, whatever lies over it. */
data class TimeWindow(
    val ref: String,
    val start: Instant,
    val end: Instant,
    val mode: Mode,
    /** Seconds of its own, when it is limited. */
    val limit: Long = 0,
    /** When it applied for the first time: what it has left then comes off time granted in windows that ended before. Null for temporary ones, which leave that alone. */
    val begins: Instant? = null,
    /** When it applied for the last time, after which granted time goes on without it. */
    val last: Instant = end,
    /** Something replaced it for good, with the time granted in it. */
    val stopped: Boolean = false,
) {
    val limited: Boolean get() = mode == Mode.TIME_LIMITED
}

/** What a parent gave in one window. */
class Grant(val ref: String, internal val over: Instant, internal var last: Instant) {
    var left: Long = 0
        internal set

    /** When it ends if the child doesn't use the device. */
    var ends: Instant = last
        internal set
}

/**
 * How much of a child's time is left at one moment, worked out from the ledger. The server, the
 * Windows app and the iPhone app have the same in Go (`shared/screentime`); both are held to the
 * examples in `shared/fixtures/time`. The rules: `docs/spec/rules-and-time.md`, "Time".
 */
class TimeAccount private constructor(private val now: Instant) {
    /** What is left of each window's own limit. */
    private val own = HashMap<String, Long>()

    /** What was put into one window and is left, see [LedgerKind.BANK_SPENT]. */
    private val added = HashMap<String, Long>()
    private val used = HashMap<String, Long>()
    private val over = HashMap<String, Long>()
    private val lapsed = HashMap<String, Long>()
    private val grants = mutableListOf<Grant>()
    private var covered = false

    /** What is left of the time withdrawn from the bank, for every window. */
    var pool: Long = 0
        private set

    /** What [pool] was before use. */
    var withdrawn: Long = 0
        private set

    /** Withdrawn time that went back to the bank because nobody used it, and when. */
    val returns = mutableListOf<Pair<Instant, Long>>()

    /** Everything used between the start and the end of window [ref]. */
    fun used(ref: String): Long = used[ref.removePrefix(Slot.EXTRA)] ?: 0

    /** Used in window [ref] with nothing left to pay it: devices that were offline could not see each other's time. */
    fun over(ref: String): Long = over[ref] ?: 0

    /** What is left of the time that was put straight into window [ref]. */
    fun added(ref: String): Long = added[ref] ?: 0

    /** What the child can use now while the limited window [ref] applies. After it has ended ([Slot.EXTRA]) that is only what was granted in it. */
    fun left(ref: String): Long {
        val extra = ref.startsWith(Slot.EXTRA)
        val granted = grants.filter { !extra || it.ref == ref.removePrefix(Slot.EXTRA) }.sumOf { it.left }
        return if (extra) granted else granted + (own[ref] ?: 0) + added(ref) + pool
    }

    /** Granted time that goes on after its window, where the child has no access otherwise. */
    fun extra(): Grant? = grants.lastOrNull { it.left > 0 && it.over <= now }

    /** Whether use has to be noted now, also where nothing limits it: a limited window covers this moment, or some time ends unless the child uses the device. */
    val counts: Boolean get() = covered || pool > 0 || grants.any { it.left > 0 }

    /** What returned to the bank that the server's balance doesn't have yet, given the [entries] it was worked out from. */
    fun unsettled(entries: Iterable<LedgerEntry>): Long {
        val since = now.minus(SETTLED)
        return returns.filter { it.first > since }.sumOf { it.second } -
            entries.sumOf { e -> if (e.kind == LedgerKind.RETURNED && e.ref == AUTO && (e.time ?: since) > since) e.seconds else 0L }
    }

    /** Seconds left of a limit for the whole [day]. Only granted time adds to it. */
    fun dayLeft(minutes: Int, day: LocalDate, zone: ZoneId, entries: Iterable<LedgerEntry>): Long {
        var left = minutes * 60L
        for (e in entries) {
            val sign = when (e.kind) { LedgerKind.USED, LedgerKind.TAKEN -> -1; LedgerKind.GRANTED -> 1; else -> 0 }
            if (sign != 0 && dayOf(e, zone) == day) left += sign * e.seconds
        }
        for ((ref, n) in lapsed) if ((Slot.refDay(ref) ?: now.atZone(zone).toLocalDate()) == day) left -= n
        return left.coerceAtLeast(0)
    }

    private fun take(from: HashMap<String, Long>, ref: String, n: Long): Long {
        val left = from[ref] ?: return 0
        return minOf(left, n).coerceAtLeast(0).also { from[ref] = left - it }
    }

    private fun take(g: Grant, n: Long): Long = minOf(g.left, n).coerceAtLeast(0).also { g.left -= it }

    private fun takePool(n: Long): Long = minOf(pool, n).coerceAtLeast(0).also { pool -= it }

    /** Pays for [seconds] in [w]. */
    private fun use(w: TimeWindow?, extra: Boolean, seconds: Long) {
        if (w == null || !w.limited) return
        var n = seconds
        if (!extra) n -= take(own, w.ref, n)
        for (g in grants) if (!extra || g.ref == w.ref) n -= take(g, n)
        if (extra) return
        n -= take(added, w.ref, n)
        n -= takePool(n)
        if (n > 0) over[w.ref] = over(w.ref) + n
    }

    private fun run(windows: List<TimeWindow>, entries: Iterable<LedgerEntry>) {
        val since = now.minus(REACH)
        val known = LinkedHashMap<String, TimeWindow>()
        for (w in windows) if (w.ref !in known && w.end > since && w.start <= now) {
            known[w.ref] = w
            if (w.limited) { own[w.ref] = w.limit; if (now < w.end) covered = true }
        }
        // At the same moment a window begins first, and what is given counts before what was used until then.
        class Event(val at: Instant, val entry: LedgerEntry?, val begins: TimeWindow?, val rank: Int)
        val events = known.values.filter { w -> w.begins != null && w.begins <= now && (w.limited || w.mode == Mode.UNLIMITED) }.map { Event(it.begins!!, null, it, 0) } +
            entries.mapNotNull { e -> e.time?.takeIf { it > since }?.let { Event(it, e, null, if (e.kind == LedgerKind.USED) 2 else 1) } }
        var last = Instant.EPOCH // the last use
        var filled = Instant.EPOCH // the last time something went into the pool
        fun idle(t: Instant) {
            for (g in grants) {
                g.ends = maxOf(last, g.last).plus(GRANT_IDLE)
                if (g.left > 0 && t >= g.ends) { lapsed[g.ref] = (lapsed[g.ref] ?: 0) + g.left; g.left = 0 }
            }
            val ends = maxOf(last, filled).plus(POOL_IDLE)
            if (pool > 0 && t >= ends) { returns += ends to pool; pool = 0 }
        }
        for (event in events.sortedWith(compareBy({ it.at }, { it.rank }))) {
            val e = event.entry
            if (e == null) {
                idle(event.at)
                val new = event.begins!!
                var n = own[new.ref] ?: 0
                for (g in grants) if (g.ref != new.ref && g.over <= event.at) {
                    if (new.mode == Mode.UNLIMITED) g.left = 0
                    n -= take(g, n)
                }
                continue
            }
            val extra = e.ref?.startsWith(Slot.EXTRA) == true
            val ref = e.ref?.removePrefix(Slot.EXTRA) ?: ""
            val w = known[ref]
            if (e.kind != LedgerKind.USED) idle(event.at)
            when (e.kind) {
                LedgerKind.USED -> {
                    var to = event.at
                    var from = to.minusSeconds(e.seconds)
                    if (w != null && !extra) { // it was noted a moment later
                        if (to > w.end) { from = from.minus(Duration.between(w.end, to)); to = w.end }
                        from = maxOf(from, w.start)
                    }
                    idle(from)
                    use(w, extra, e.seconds)
                    for (x in known.values) {
                        val inside = x === w && !extra
                        val n = if (inside) e.seconds else Duration.between(maxOf(from, x.start), minOf(to, x.end)).seconds
                        if (n <= 0) continue
                        used[x.ref] = used(x.ref) + n
                        if (!inside) take(own, x.ref, n)
                    }
                    last = maxOf(last, event.at)
                }
                // Outside limited windows it opened the device by the clock.
                LedgerKind.GRANTED -> if (w != null && w.limited && !w.stopped) {
                    val g = grants.firstOrNull { it.ref == ref } ?: Grant(ref, w.last, event.at).also { grants += it }
                    g.left += e.seconds
                    g.last = event.at
                }
                LedgerKind.TAKEN -> {
                    var n = e.seconds
                    if (w != null && event.at < w.end) n -= take(own, ref, n)
                    for (g in grants) n -= take(g, n)
                }
                LedgerKind.BANK_SPENT -> added[ref] = added(ref) + e.seconds
                LedgerKind.BANKED, LedgerKind.REVOKED_WINDOW -> take(added, ref, e.seconds)
                LedgerKind.WITHDRAWN -> {
                    if (pool == 0L) withdrawn = 0
                    pool += e.seconds
                    withdrawn += e.seconds
                    filled = event.at
                }
                LedgerKind.RETURNED -> if (e.ref != AUTO) withdrawn -= takePool(e.seconds)
                else -> {}
            }
        }
        idle(now)
        if (pool == 0L && returns.isNotEmpty() && returns.last().first >= filled) withdrawn = 0
    }

    companion object {
        /** The ref of time that the server returned to the bank because nobody used it. Everybody works that out alone. */
        const val AUTO = "auto"

        /** How long granted time may go unused before it ends, and withdrawn time before it returns to the bank. */
        val GRANT_IDLE: Duration = Duration.ofMinutes(30)
        val POOL_IDLE: Duration = Duration.ofHours(2)

        /** How far back entries matter, and how far back returns are certain: before that, an entry they depend on may be out of reach. */
        val REACH: Duration = Duration.ofDays(3)
        private val SETTLED: Duration = Duration.ofDays(2)

        /**
         * Goes through the [entries] in order. Each second used is paid from the own time of the
         * window it was used in, then from granted time, then from withdrawn time; and it counts in
         * every window that covers it. Own time stops at 0, so what went over it earlier takes
         * nothing from time that is given later. Of windows with the same ref the first counts.
         */
        fun replay(windows: List<TimeWindow>, entries: Iterable<LedgerEntry>, now: Instant): TimeAccount = TimeAccount(now).apply { run(windows, entries) }

        private fun Iterable<LedgerEntry>.sum(kind: LedgerKind, ref: String? = null): Long =
            sumOf { if (it.kind == kind && (ref == null || it.ref == ref)) it.seconds else 0L }

        /** The day an entry counts towards: its window's, or for a temporary window the day it happened. */
        private fun dayOf(e: LedgerEntry, zone: ZoneId): LocalDate? = e.ref?.let { Slot.refDay(it) } ?: e.time?.atZone(zone)?.toLocalDate()

        /** Seconds used on [day], as the whole-day limit counts them. */
        fun usedOn(day: LocalDate, zone: ZoneId, entries: Iterable<LedgerEntry>): Long = entries.sumOf { if (it.kind == LedgerKind.USED && dayOf(it, zone) == day) it.seconds else 0L }

        /**
         * The balance of the child's bank, shared by all their devices: the server's [serverSeconds]
         * (which counts this device's entries up to [uploadedSeq]) plus this device's newer changes.
         */
        fun bank(own: Iterable<LedgerEntry>, serverSeconds: Long, uploadedSeq: Long): Long {
            val newer = own.filter { it.seq > uploadedSeq }
            return serverSeconds + newer.sum(LedgerKind.EARNED) + newer.sum(LedgerKind.BANKED) + newer.sum(LedgerKind.RETURNED) - newer.sum(LedgerKind.BANK_SPENT) -
                newer.sum(LedgerKind.WITHDRAWN) - newer.sum(LedgerKind.EXPIRED) - newer.sum(LedgerKind.REVOKED)
        }

        /** Whether earning ended early in [slot] because the child clicked through. */
        fun earningRevoked(slot: Slot, entries: Iterable<LedgerEntry>): Boolean =
            entries.any { it.ref == slot.ref && (it.kind == LedgerKind.REVOKED || it.kind == LedgerKind.REVOKED_WINDOW) }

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
}
