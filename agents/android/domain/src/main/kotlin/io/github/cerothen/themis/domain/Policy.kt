package io.github.cerothen.themis.domain

import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

enum class BlockReason {
    /** Shared device and nobody has signed in. */
    NO_CHILD,
    /** No window applies right now. */
    OUTSIDE_WINDOWS,
    /** The window in force is No access. */
    NO_ACCESS,
    /** The window's time is used up. */
    TIME_UP,
    /** The whole day's time is used up. */
    DAILY_LIMIT,
    /** A parent turned this app off. */
    ALWAYS_BLOCKED,
    /** The daily limit of the app's group is used up. */
    APP_LIMIT,
    /** Not in the list of apps allowed in this user account. */
    NOT_IN_ACCOUNT,
}

sealed interface Verdict {
    /** The app may run. [counted] says whether its time uses the child's limits. */
    data class Allow(val counted: Boolean) : Verdict

    /** [source] names the group or schedule that decided, when there is one. */
    data class Block(val reason: BlockReason, val source: Source? = null) : Verdict
}

/**
 * The enforcement decision at one moment, from the cached bundle, the ledger and the clock, so
 * it works offline. The agent rebuilds it on every tick, app switch and ledger change.
 *
 * [essential] are packages that must never be blocked (the agent, the launcher, the dialer and
 * emergency apps, the system UI). [extraAllowed] are allowed for now, such as the store after an
 * app request was approved. [launcher] are the essential ones that make up the home screen, and
 * [system] says whether an app is part of the system and not something a child chose to use.
 */
class Policy(
    val bundle: RulesBundle,
    val childId: String?,
    val now: Instant,
    val zone: ZoneId,
    private val entries: Iterable<LedgerEntry>,
    val essential: Set<String>,
    paused: Boolean = false,
    /** The child's foreground seconds per package today, on all their devices. */
    val usedToday: Map<String, Long> = emptyMap(),
    private val localTemp: List<LocalTempWindow> = emptyList(),
    val extraAllowed: Set<String> = emptySet(),
    val launcher: Set<String> = emptySet(),
    /** This app while it can be the home screen: its time then shows like that of any other home screen. */
    private val ownHome: String? = null,
    private val system: (String) -> Boolean = { false },
    /** The balance of the child's bank, as [TimeAccount.bank] tells it. */
    private val bank: Long = 0,
    /** The windows that the server tells besides those of the bundle. */
    private val known: List<TimeWindow> = emptyList(),
) {
    val child: ChildRules? = childId?.let(bundle::child)

    /** The rules in force: the child's, or the device's own while nobody is signed in. */
    val rules: ChildRules = child ?: bundle.noChild

    /** Nobody is signed in and the device only offers sign-in, Home and emergency calls. */
    val signInOnly: Boolean = child == null && rules.text("device.no_child_access", "sign_in_only") != "unrestricted"

    val today: LocalDate = now.atZone(zone).toLocalDate()
    private val account = TimeAccount.replay(Timeline.windows(rules, now, zone, localTemp, known), if (child == null) emptyList() else entries, now)

    /**
     * Granted time goes on after its window wherever the child has no access otherwise, but not
     * over a temporary window, which has rules of its own.
     */
    val slot: Slot? = Timeline.at(rules, now, zone, localTemp)?.let { s ->
        account.extra()?.takeIf { child != null && s.mode == Mode.NO_ACCESS && !s.temporary }?.let {
            val ref = Slot.EXTRA + it.ref
            Slot(Segment(s.startsAt.toString(), it.ends.toString(), Mode.TIME_LIMITED, windowRef = ref), s.startsAt, it.ends, ref, extra = true)
        } ?: s
    }

    /** Paused by the override PIN, a command or a temporary pause window. */
    val paused: Boolean = paused || slot?.mode == Mode.PAUSE

    /** Seconds left in the current window, or null when it has no limit. */
    val windowRemaining: Long? = slot?.takeIf { child != null && it.mode == Mode.TIME_LIMITED }?.let { account.left(it.ref) }

    private val dailyLimit = if (child == null) 0 else rules.int("time.daily_limit_minutes")

    /** Seconds left of the whole day's limit, or null without one. */
    val dailyRemaining: Long? = if (dailyLimit == 0) null else account.dayLeft(dailyLimit, today, zone, entries)

    /** The earning profile of the current window, when answers earn time now. */
    val earning: EarningProfile? = slot?.segment?.takeIf { child != null && !this.paused && it.earningAllowed }?.let { s ->
        // A temporary window names no profile; the child's own is used then.
        child?.earnings?.get(s.earningId) ?: child?.earnings?.values?.firstOrNull()
    }

    /** The tighter of the two, or null when nothing limits the child now. This is what every page, notice and bar shows as time left. */
    val remainingSeconds: Long? = listOfNotNull(windowRemaining, dailyRemaining).minOrNull()

    /** What is left of the banked time that the child withdrew, on any device. It can be put back. */
    val plannedBank: Long = if (child == null) 0 else account.pool

    /** What is in the bank. */
    val freeBank: Long = if (child == null) 0 else (bank + account.unsettled(entries)).coerceAtLeast(0)

    /** All the banked time they withdrew, used or not. */
    val bankAdded: Long = if (child == null) 0 else account.withdrawn

    /** How much of [remainingSeconds] comes from the bank; it is used last. */
    val bankedSeconds: Long = if (windowRemaining == null || slot?.extra == true) 0 else minOf(plannedBank, remainingSeconds ?: 0)

    /** Whether the child may withdraw banked time now. A server that doesn't tell whole windows can't take note of it either. */
    val usesBank: Boolean = child != null && !this.paused && slot?.mode == Mode.TIME_LIMITED && slot.segment.allowBank && child.segments.none { it.windowStart == null }

    /** Whether to ask the child how much banked time to use: little time left and something in the bank. */
    fun offersBank(soonSeconds: Long = 120): Boolean = usesBank && dailyRemaining != 0L && (windowRemaining ?: 0) <= soonSeconds && plannedBank == 0L && freeBank > 0

    /** What the child used so far of the time that [remainingSeconds] is the rest of. */
    val usedOfRemaining: Long = when (remainingSeconds) {
        null -> 0
        windowRemaining -> account.used(slot!!.ref)
        else -> TimeAccount.usedOn(today, zone, entries)
    }

    /** Whether foreground time must be recorded in the ledger now, also where nothing limits it. */
    val counting: Boolean = child != null && !this.paused && (remainingSeconds != null || account.counts)

    /** Seconds used past the limit of the window: devices that were offline could not see each other's time. */
    val overBy: Long = slot?.let { account.over(it.ref) } ?: 0

    /**
     * The ledger change that takes back [seconds] earned in this window: never more than is left of
     * them in the bank, or in the window for a profile whose time cannot be kept.
     */
    fun revoked(seconds: Long): Pair<LedgerKind, Long> =
        if (earning?.bankable != false) LedgerKind.REVOKED to minOf(seconds, freeBank) else LedgerKind.REVOKED_WINDOW to minOf(seconds, account.added(slot?.ref ?: ""))

    /** Why apps that follow the schedule are blocked right now, or null when they may run. */
    val blockReason: BlockReason? = when {
        this.paused -> null
        signInOnly -> BlockReason.NO_CHILD
        slot == null -> BlockReason.OUTSIDE_WINDOWS.takeIf { child != null }
        slot.mode == Mode.NO_ACCESS && slot.outside -> BlockReason.OUTSIDE_WINDOWS.takeIf { child != null }
        slot.mode == Mode.NO_ACCESS -> BlockReason.NO_ACCESS
        windowRemaining == 0L -> BlockReason.TIME_UP
        dailyRemaining == 0L -> BlockReason.DAILY_LIMIT
        else -> null
    }

    /** Nothing limits the child's time now, though every other rule holds. */
    val unlimited: Boolean = !this.paused && blockReason == null && remainingSeconds == null

    val lockStatusBar: Boolean = !this.paused && blockReason in setOf(BlockReason.NO_ACCESS, BlockReason.OUTSIDE_WINDOWS) &&
        (slot?.segment?.lockStatusBar == true || rules.flag("time.lock_status_bar"))

    /** Apps the window keeps available while it gives no access. */
    private val windowApps: Set<String> =
        slot?.segment?.takeIf { it.mode == Mode.NO_ACCESS }?.let { rules.windowGroups[it.softwareGroup] }?.toSet() ?: emptySet()

    private val accountApps: Set<String>? = bundle.device.onlyApps?.packages?.toSet()

    private val ruleOf: Map<String, Rule> = HashMap<String, Rule>().apply {
        for (r in rules.software) for (p in r.entries) if (p !in this) put(p, r)
    }

    /** Seconds left today under the limit of [pkg]'s group (its apps count together), or null when it has none. */
    fun appSecondsLeft(pkg: String): Long? {
        val r = ruleOf[pkg]?.takeIf { it.action == Rule.LIMIT && it.limitMinutes > 0 } ?: return null
        val used = usedToday.entries.sumOf { (p, s) -> if (ruleOf[p] === r) s else 0L }
        return (r.limitMinutes * 60L - used).coerceAtLeast(0)
    }

    private val countsSystem = rules.flag("time.count_system_apps")

    /** Whether time in [pkg] uses the child's time while something limits it. Only the system's own apps may not. */
    private fun usesTime(pkg: String): Boolean = when {
        pkg in essential -> countsSystem && pkg in launcher
        !system(pkg) -> true
        else -> when (ruleOf[pkg]?.action) {
            Rule.ALLOW, Rule.DENY -> false
            null -> countsSystem
            else -> true // a parent put it under the schedule or a limit
        }
    }

    /** Whether the child sees time in [pkg] on the device: not for parts of the system that don't use their time. */
    fun shows(pkg: String): Boolean = countsSystem && pkg == ownHome || pkg !in essential && !system(pkg) || usesTime(pkg)

    /** Whether a parent chose [pkg] for the child: a software group, the window or the account's list names it. */
    fun chosen(pkg: String): Boolean = ruleOf[pkg]?.let { it.action != Rule.DENY } == true || pkg in windowApps || accountApps?.contains(pkg) == true

    fun verdict(pkg: String): Verdict {
        if (paused || pkg in extraAllowed) return Verdict.Allow(counted = false)
        if (pkg in essential) return Verdict.Allow(counted = counting && blockReason == null && usesTime(pkg))
        if (signInOnly) return Verdict.Block(BlockReason.NO_CHILD)
        if (accountApps != null && pkg !in accountApps) return Verdict.Block(BlockReason.NOT_IN_ACCOUNT)
        val rule = ruleOf[pkg]
        when (rule?.action) {
            Rule.DENY -> return Verdict.Block(BlockReason.ALWAYS_BLOCKED, rule.source)
            Rule.ALLOW -> return Verdict.Allow(counted = false)
            Rule.SCHEDULE, Rule.LIMIT -> Unit // the time decides
            null -> if (rules.text("software.unmatched") == Rule.DENY) return Verdict.Block(BlockReason.ALWAYS_BLOCKED)
        }
        if (appSecondsLeft(pkg) == 0L) return Verdict.Block(BlockReason.APP_LIMIT, rule?.source)
        val reason = blockReason ?: return Verdict.Allow(counted = counting && usesTime(pkg))
        if (reason == BlockReason.NO_ACCESS && pkg in windowApps) return Verdict.Allow(counted = false)
        return Verdict.Block(reason, slot?.segment?.source?.takeIf { reason != BlockReason.DAILY_LIMIT })
    }

    /** Which of [installed] to suspend (Device Owner `setPackagesSuspended`). */
    fun suspendSet(installed: Collection<String>): Set<String> =
        installed.filterTo(mutableSetOf()) { verdict(it) is Verdict.Block }

    /** When the child's time ends: after [seconds], which pass by themselves ([byClock]) or only while time is used. */
    data class Ending(val seconds: Long, val byClock: Boolean)

    /**
     * When apps that follow the schedule get blocked, if that is at most [within] seconds away.
     * Unlike [remainingSeconds] it knows that a window can end before its time is used up, and that
     * another may follow it.
     */
    fun ending(within: Long): Ending? {
        if (child == null || paused || blockReason != null) return null
        var p = this
        var gone = 0L
        // Each round goes to the next thing that ends.
        repeat(10) {
            val s = p.slot ?: return null
            val clock = (Duration.between(p.now, s.endsAt).toMillis() + 999) / 1000
            val left = p.remainingSeconds ?: Long.MAX_VALUE
            val step = minOf(clock, left)
            if (gone + step > within) return null
            gone += step
            p = p.after(step, LedgerEntry(LedgerKind.USED, step, s.ref, child.id, 0, p.now.plusSeconds(step).toString()))
            if (p.paused) return null
            if (p.blockReason != null) return Ending(gone, clock < left)
        }
        return null
    }

    /** The same rules [seconds] later, with one more entry. */
    private fun after(seconds: Long, entry: LedgerEntry) =
        Policy(bundle, childId, now.plusSeconds(seconds), zone, entries + entry, essential, usedToday = usedToday, localTemp = localTemp, known = known)

    companion object {
        /** Minutes-remaining marks at which the child is warned. */
        val WARN_AT_MINUTES = listOf(10, 5, 1)

        /** Warning marks crossed going from [before] to [after] seconds remaining. */
        fun warningsCrossed(before: Long?, after: Long?): List<Int> {
            if (before == null || after == null) return emptyList()
            return WARN_AT_MINUTES.filter { m -> before > m * 60L && after <= m * 60L }
        }
    }
}
