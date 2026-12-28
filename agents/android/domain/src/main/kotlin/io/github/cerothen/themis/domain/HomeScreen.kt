package io.github.cerothen.themis.domain

/** Which home screen the device shows now. */
sealed interface HomeOwner {
    /** Whoever uses the device picks one; this app only offers its own. */
    data object Free : HomeOwner

    /** This app's, and no other. [lockedDown]: only allowed apps open at all. */
    data class Own(val lockedDown: Boolean) : HomeOwner

    /** Another one for now: [app], or the device's own when that is null or not installed. */
    data class Other(val app: String?) : HomeOwner

    companion object {
        /** By the rules in force; [released] when they no longer hold, [failed] when this app's home screen keeps crashing. */
        fun of(p: Policy?, released: Boolean = false, failed: Boolean = false): HomeOwner {
            val mode = p?.rules?.text(SETTING, FREE) ?: FREE
            return when {
                released -> Other(null)
                mode == FREE -> Free
                failed -> Other(null)
                p!!.paused || p.unlimited && p.rules.flag("home.handover_unlimited") -> Other(p.rules.text("home.handover_app").ifEmpty { null })
                else -> Own(lockedDown = mode == LOCKED)
            }
        }

        const val SETTING = "home.launcher"
        private const val FREE = "free"
        private const val LOCKED = "locked"
    }
}

/** How an app appears on this app's home screen. */
enum class Tile { OPEN, CLOSED, HIDDEN }

object HomeScreen {
    /**
     * How [pkg] appears under [p]. [blockable] is false for apps the device won't let this app
     * block; those only appear when a software group names them. [byHand]: a parent suspended it.
     */
    fun tile(p: Policy, pkg: String, blockable: Boolean, byHand: Boolean = false): Tile {
        if (p.paused) return Tile.OPEN
        if (byHand || p.signInOnly) return Tile.HIDDEN
        return when (val v = p.verdict(pkg)) {
            // The parts of the system a child must always have are open, but nobody chose them.
            is Verdict.Allow -> if (blockable && pkg !in p.essential || p.chosen(pkg)) Tile.OPEN else Tile.HIDDEN
            is Verdict.Block -> when {
                v.reason in NEVER || !blockable && !p.chosen(pkg) || p.rules.text("home.closed_apps") == "hide" -> Tile.HIDDEN
                else -> Tile.CLOSED
            }
        }
    }

    private val NEVER = setOf(BlockReason.ALWAYS_BLOCKED, BlockReason.NOT_IN_ACCOUNT, BlockReason.NO_CHILD)
}

/** The time bar: [left] seconds of the [full] the child got so far, or no bar without a limit. */
data class TimeBar(val left: Long, val full: Long) {
    /** From 0 to 1. */
    val share: Float get() = if (full <= 0) 0f else (left.toFloat() / full).coerceIn(0f, 1f)
    val low: Boolean get() = left <= Policy.WARN_AT_MINUTES.first() * 60L
    /** Whole minutes, so that the last one reads as 1. */
    val minutes: Long get() = (left + 59) / 60

    companion object {
        fun of(p: Policy): TimeBar? = p.remainingSeconds?.let { TimeBar(it, it + p.usedOfRemaining) }
    }
}

/** The buttons in the bar, in their order. */
enum class DockButton { CALL, SIGN_IN, EARN, ASK, CHORES, GAMES, BANK, SWITCH, MORE }

/**
 * How the home screen fills a space of any size and shape, in dp. It goes by the space alone,
 * never by the kind of device, so split screens and folding devices need nothing of their own.
 */
data class HomeLayout(
    /** The buttons stand at the side: the space is too low to give them a row of their own. */
    val dockAtSide: Boolean,
    val columns: Int,
    val rows: Int,
    val icon: Int,
    /** Width of the grid; what is left stays free at both sides. */
    val gridWidth: Int,
    /** How many buttons the bar has room for. */
    val dockRoom: Int,
) {
    val perPage: Int get() = columns * rows

    /** The page that holds the app at [first], so that the same apps stay in view after a turn. */
    fun pageOf(first: Int): Int = first.coerceAtLeast(0) / perPage

    fun pages(apps: Int): Int = ((apps + perPage - 1) / perPage).coerceAtLeast(1)

    companion object {
        private const val LOW = 480
        private const val BIG = 600
        private const val WIDEST = 1080
        /** Room for one button of the bar with its name. */
        const val BUTTON_WIDTH = 68
        const val BUTTON_HEIGHT = 58
        const val BAR = 72
        const val EDGE = 12
        private const val DOTS = 24

        /** For a page of [width] by [height] clear of the system's bars and cut-outs. [text] is Android's font scale. */
        fun of(width: Int, height: Int, text: Float = 1f): HomeLayout {
            val side = height < LOW && width > height
            val big = minOf(width, height) >= BIG
            val icon = if (big) 60 else if (minOf(width, height) < 340) 44 else 48
            val w = (width - 2 * EDGE - if (side) SIDE + EDGE else 0).coerceIn(1, WIDEST)
            val h = height - EDGE - topHeight(side, text) - DOTS - (if (side) 6 else 14) - if (side) EDGE else dockHeight(text) + 2 * EDGE
            val cellWidth = maxOf(icon + 16, (if (big) 110 else 64).let { (it * text.coerceAtMost(1.6f)).toInt() })
            return HomeLayout(
                dockAtSide = side,
                columns = (w / cellWidth).coerceIn(1, 10),
                rows = (h / cellHeight(icon, text)).coerceIn(1, 10),
                icon = icon,
                gridWidth = w,
                dockRoom = if (side) ((height - 2 * EDGE) / (BUTTON_HEIGHT * text.coerceIn(1f, 1.3f))).toInt().coerceAtLeast(2)
                else ((minOf(width, WIDEST) - 2 * EDGE - 8) / (BUTTON_WIDTH * text.coerceIn(1f, 1.3f))).toInt().coerceAtLeast(2),
            )
        }

        const val SIDE = 84
        /** The same with and without a time bar, so that the apps below never move. */
        fun topHeight(low: Boolean, text: Float): Int = if (low) (52 * maxOf(1f, text)).toInt() else (76 * maxOf(1f, text)).toInt()
        fun dockHeight(text: Float): Int = (BAR * maxOf(1f, (1 + text) / 2)).toInt()

        /** Icon, small gaps and two lines of name. */
        fun cellHeight(icon: Int, text: Float): Int = icon + 10 + (32 * text).toInt()

        /**
         * The [wanted] buttons that fit in [room]. Switching child and the bank also open from the
         * child's picture and the time bar, so they go first; what still doesn't fit goes behind More.
         * A call is always one tap away.
         */
        fun dock(wanted: List<DockButton>, room: Int): Pair<List<DockButton>, List<DockButton>> {
            var l = wanted
            for (b in listOf(DockButton.SWITCH, DockButton.BANK)) if (l.size > room) l = l - b
            if (l.size <= room) return l to emptyList()
            return l.take(room - 1) + DockButton.MORE to l.drop(room - 1)
        }
    }
}

/** Counts how often this app's home screen ended the app: too often in a short time, and the device's own takes over. */
object HomeCrashes {
    const val MOST = 3
    const val WITHIN_MS = 5 * 60_000L

    /** Adds a crash at [now]; returns those that still count and whether that is too many. */
    fun add(before: List<Long>, now: Long): Pair<List<Long>, Boolean> {
        val all = before.filter { now - it in 0..WITHIN_MS } + now
        return all to (all.size >= MOST)
    }
}
