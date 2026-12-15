package io.github.cerothen.themis.domain

import java.time.LocalDateTime

enum class BlockReason {
    /** Shared device and nobody has picked who is using it. */
    NO_CHILD,
    /** No window applies right now. */
    OUTSIDE_WINDOWS,
    /** The window in force is No access. */
    NO_ACCESS,
    /** The window's time is used up. */
    TIME_UP,
    /** A parent turned this app off for the child (always blocked). */
    ALWAYS_BLOCKED,
    /** The app's (or its group's) daily limit is used up. */
    APP_LIMIT,
}

sealed interface Verdict {
    /** The app may run. [counted] says whether its foreground time uses the child's limit. */
    data class Allow(val counted: Boolean) : Verdict
    data class Block(val reason: BlockReason) : Verdict
}

/**
 * The enforcement decision at one moment. Built from the cached rules bundle, the ledger and
 * the local time, so it works offline. The agent rebuilds it on every tick, app switch, ledger
 * change and window boundary.
 *
 * [essential] are packages the agent itself must never block (its own package, the launcher,
 * the dialer and emergency apps, the system UI).
 */
class Policy(
    val bundle: RulesBundle,
    val childId: String?,
    val now: LocalDateTime,
    entries: Iterable<LedgerEntry>,
    val essential: Set<String>,
    paused: Boolean = false,
    /** The child's foreground seconds per package on the current local day (for daily app limits). */
    val usedToday: Map<String, Long> = emptyMap(),
) {
    val child: ChildRules? = childId?.let(bundle::child)

    /** The running temporary window, if any. */
    val tempWindow: TempWindow? = child?.let { TempWindow.current(it.tempWindows, now.atZone(java.time.ZoneId.systemDefault()).toInstant().toEpochMilli()) }

    /** Paused by the override PIN or a command, or by a running temporary pause window. */
    val paused: Boolean = paused || tempWindow?.paused == true
    val occurrence: Occurrence? = child?.let { ScheduleEvaluator.active(it, now) }
    private val allowed: Set<String> = essential + bundle.alwaysAllowedFor(child)

    /** Always blocked wins over always allowed; essential apps are never blocked. */
    private val blocked: Set<String> = bundle.alwaysBlockedFor(child) - essential

    /** Seconds left in the current window, or null when it has no limit or none applies. */
    val remainingSeconds: Long? = occurrence?.let { TimeAccount.remaining(it, entries) }

    /** Packages whose foreground time counts towards the limit, or null for all. */
    private val scopePackages: Set<String>? = occurrence?.window?.let { w ->
        if (w.scope == Scope.GROUP) bundle.group(w.groupId!!)?.packages ?: emptySet() else null
    }

    /** Why counted apps are blocked right now, or null when they may run. */
    val blockReason: BlockReason? = when {
        paused -> null
        child == null -> BlockReason.NO_CHILD
        occurrence == null -> BlockReason.OUTSIDE_WINDOWS
        occurrence.window.mode == Mode.NO_ACCESS -> BlockReason.NO_ACCESS
        remainingSeconds != null && remainingSeconds <= 0 -> BlockReason.TIME_UP
        else -> null
    }

    /** Whether the status bar and Quick Settings should be locked now. */
    val lockStatusBar: Boolean =
        !paused && occurrence?.window?.let { it.lockStatusBar && it.mode == Mode.NO_ACCESS } == true

    private fun limitPackages(l: AppLimit): Set<String> =
        l.packageName?.let { setOf(it) } ?: l.groupId?.let { bundle.group(it)?.packages } ?: emptySet()

    /** Seconds left today under the tightest daily limit covering [pkg], or null when none does. */
    fun appSecondsLeft(pkg: String): Long? = child?.appLimits
        ?.filter { pkg in limitPackages(it) }
        ?.minOfOrNull { l -> (l.minutes * 60L - limitPackages(l).sumOf { usedToday[it] ?: 0L }).coerceAtLeast(0) }

    private fun inScope(pkg: String): Boolean = scopePackages?.contains(pkg) ?: true

    fun verdict(pkg: String): Verdict {
        if (paused) return Verdict.Allow(counted = false)
        if (pkg in blocked) return Verdict.Block(BlockReason.ALWAYS_BLOCKED)
        if (pkg in allowed) return Verdict.Allow(counted = false)
        if (appSecondsLeft(pkg) == 0L) return Verdict.Block(BlockReason.APP_LIMIT)
        val reason = blockReason
        // A group-scoped limit only restricts the group; other apps run uncounted.
        val timeLimited = reason == BlockReason.TIME_UP || reason == null
        if (timeLimited && !inScope(pkg)) return Verdict.Allow(counted = false)
        if (reason != null) return Verdict.Block(reason)
        return Verdict.Allow(counted = remainingSeconds != null)
    }

    /** Which of [installed] to suspend (Device Owner `setPackagesSuspended`). */
    fun suspendSet(installed: Collection<String>): Set<String> =
        installed.filterTo(mutableSetOf()) { verdict(it) is Verdict.Block }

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
