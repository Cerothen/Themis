package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.time.DayOfWeek
import java.time.LocalTime

/** What a schedule window allows. See docs/spec/rules-and-time.md. */
@Serializable
enum class Mode {
    @SerialName("unlimited") UNLIMITED,
    @SerialName("fixed") FIXED,
    @SerialName("flexible") FLEXIBLE,
    @SerialName("no_access") NO_ACCESS,
}

/** Whether a time limit counts all apps or one app group. */
@Serializable
enum class Scope {
    @SerialName("device") DEVICE,
    @SerialName("group") GROUP,
}

/**
 * One recurring window. [days] is a bit mask, bit 0 = Monday .. bit 6 = Sunday, and names the
 * day the window starts on. [end] at or before [start] means the window runs past midnight.
 */
@Serializable
data class Window(
    val days: Int,
    val start: String,
    val end: String,
    val mode: Mode,
    @SerialName("limit_minutes") val limitMinutes: Int = 0,
    val scope: Scope = Scope.DEVICE,
    @SerialName("group_id") val groupId: String? = null,
    @SerialName("allow_earning") val allowEarning: Boolean = false,
    @SerialName("allow_bank") val allowBank: Boolean = false,
    @SerialName("lock_status_bar") val lockStatusBar: Boolean = false,
) {
    val startTime: LocalTime get() = LocalTime.parse(start)
    val endTime: LocalTime get() = LocalTime.parse(end)

    fun runsOn(day: DayOfWeek): Boolean = days and dayBit(day) != 0

    /** Whether earned minutes can extend this window. Only flexible windows earn. */
    val earns: Boolean get() = mode == Mode.FLEXIBLE && allowEarning

    init {
        require(days in 0..0x7f) { "days mask out of range: $days" }
        LocalTime.parse(start)
        LocalTime.parse(end)
        require(limitMinutes >= 0) { "limit_minutes must not be negative" }
        require(scope == Scope.DEVICE || groupId != null) { "group scope needs group_id" }
    }

    companion object {
        fun dayBit(day: DayOfWeek): Int = 1 shl (day.value - 1)
        val WEEKDAYS = 0b0011111
        val WEEKEND = 0b1100000
        val EVERY_DAY = 0b1111111
    }
}

@Serializable
data class Schedule(
    val id: String,
    val name: String = "",
    val priority: Int = 0,
    val enabled: Boolean = true,
    val windows: List<Window> = emptyList(),
)

@Serializable
data class AppGroup(
    val id: String,
    val name: String = "",
    val packages: Set<String> = emptySet(),
)

@Serializable
data class EarningConfig(
    val grade: String = "1",
    @SerialName("minutes_per_correct") val minutesPerCorrect: Int = 1,
    /** Reward in seconds (15 s steps); older servers send only [minutesPerCorrect]. */
    @SerialName("seconds_per_correct") val secondsPerCorrectOrNull: Int? = null,
    @SerialName("max_minutes_per_block") val maxMinutesPerBlock: Int = 30,
    @SerialName("skips_per_window") val skipsPerWindow: Int = 3,
    @SerialName("skip_window_minutes") val skipWindowMinutes: Int = 60,
    @SerialName("min_seconds_per_question") val minSecondsPerQuestion: Int = 3,
    val bankable: Boolean = false,
    /** Question type to relative weight; empty means every type equally. */
    @SerialName("question_types") val questionTypes: Map<String, Int> = emptyMap(),
    /** "Read it" button on questions that aren't about reading; null = by grade (on for JK to 2). */
    @SerialName("read_aloud") val readAloud: Boolean? = null,
) {
    val secondsPerCorrect: Long get() = secondsPerCorrectOrNull?.toLong() ?: (minutesPerCorrect * 60L)
}

@Serializable
data class ChildRules(
    val id: String,
    val name: String = "",
    val schedules: List<Schedule> = emptyList(),
    @SerialName("always_allowed") val alwaysAllowed: Set<String> = emptySet(),
    /** Apps this child may never use, whatever the schedule. */
    @SerialName("always_blocked") val alwaysBlocked: Set<String> = emptySet(),
    /** DNS filter: domains blocked or allowed (with subdomains) for this child. */
    @SerialName("blocked_domains") val blockedDomains: Set<String> = emptySet(),
    @SerialName("allowed_domains") val allowedDomains: Set<String> = emptySet(),
    /** Holidays and other exception days (every child's, then this child's; a later one wins). */
    @SerialName("day_exceptions") val dayExceptions: List<DayException> = emptyList(),
    /** Temporary override windows; the newest running one outranks every schedule and exception day. */
    @SerialName("temp_windows") val tempWindows: List<TempWindow> = emptyList(),
    /** Who may call this child and whom they may call; null = no call rules. */
    val calls: CallRules? = null,
    /** Daily time limits per app or app group, on top of the schedule. */
    @SerialName("app_limits") val appLimits: List<AppLimit> = emptyList(),
    /** Chores the child can tick off for bonus minutes once a guardian checks them. */
    val chores: List<Chore> = emptyList(),
    val earning: EarningConfig? = null,
    /** What the child enters on a shared tablet: `none`, `pin` or `password`. */
    @SerialName("credential_kind") val credentialKind: String = "none",
    /** Hash of the profile picture, or null; the app caches the picture by it. */
    val avatar: String? = null,
    /** [PinHash.encode] of the PIN or password, when [credentialKind] isn't `none`. */
    @SerialName("credential_hash") val credentialHash: String? = null,
    /** Custom games in this child's earning mix (weight above 0). */
    @SerialName("custom_games") val customGames: List<io.github.cerothen.themis.domain.games.ChildCustomGame> = emptyList(),
    /** Passed to games as accessibilityPrefs. */
    val accessibility: io.github.cerothen.themis.domain.games.GameAccessibility = io.github.cerothen.themis.domain.games.GameAccessibility(),
)

/**
 * A temporary override window from [startsAt] to [endsAt] (epoch ms). [mode] is a [Mode] name
 * or [MODE_PAUSE] (all restrictions off).
 */
@Serializable
data class TempWindow(
    val id: String,
    val mode: String,
    @SerialName("limit_minutes") val limitMinutes: Int = 0,
    @SerialName("allow_earning") val allowEarning: Boolean = false,
    @SerialName("starts_at") val startsAt: Long,
    @SerialName("ends_at") val endsAt: Long,
) {
    fun runningAt(ms: Long): Boolean = ms in startsAt until endsAt

    val paused: Boolean get() = mode == MODE_PAUSE

    /** The schedule mode it runs as; a pause runs as unlimited (and the caller pauses rules). */
    val scheduleMode: Mode get() = when (mode) {
        "fixed" -> Mode.FIXED
        "flexible" -> Mode.FLEXIBLE
        "no_access" -> Mode.NO_ACCESS
        else -> Mode.UNLIMITED
    }

    companion object {
        const val MODE_PAUSE = "pause"
        val MODES = listOf("unlimited", "fixed", "flexible", "no_access", MODE_PAUSE)

        /** The window that applies at [ms]: of the running ones, the one started last. */
        fun current(list: List<TempWindow>, ms: Long): TempWindow? =
            list.filter { it.runningAt(ms) }.maxWithOrNull(compareBy<TempWindow> { it.startsAt }.thenBy { it.id })
    }
}

/** A temporary window started on this tablet, kept until the server has it. */
@Serializable
data class LocalTempWindow(
    @SerialName("child_id") val childId: String,
    val window: TempWindow,
    val uploaded: Boolean = false,
)

/** This bundle with [local] windows added where the server's copy doesn't have them yet (the server's copy wins). */
fun RulesBundle.withLocalTempWindows(local: List<LocalTempWindow>): RulesBundle {
    if (local.isEmpty()) return this
    return copy(
        children = children.map { c ->
            val extra = local.filter { l -> l.childId == c.id && c.tempWindows.none { it.id == l.window.id } }.map { it.window }
            if (extra.isEmpty()) c else c.copy(tempWindows = c.tempWindows + extra)
        },
    )
}

/** A chore worth [seconds] of bonus time, on [days] (1 = Monday ... 7 = Sunday; empty = every day). */
@Serializable
data class Chore(
    val id: String,
    val name: String,
    val seconds: Long,
    val days: List<Int> = emptyList(),
) {
    fun dueOn(day: java.time.DayOfWeek) = days.isEmpty() || day.value in days
}

/**
 * A holiday or other exception from [start] to [end] (local dates, inclusive): run another
 * weekday's windows ([KIND_AS_DAY] with [weekday] 1 = Monday … 7 = Sunday), or no limit or no
 * access all day.
 */
@Serializable
data class DayException(
    val start: String,
    val end: String,
    val kind: String,
    val weekday: Int = 0,
    val name: String = "",
) {
    fun covers(day: java.time.LocalDate): Boolean = day.toString() in start..end

    companion object {
        const val KIND_AS_DAY = "as_day"
        const val KIND_UNLIMITED = "unlimited"
        const val KIND_NO_ACCESS = "no_access"
    }
}

/** A daily limit on one app or one app group (whose apps count together). */
@Serializable
data class AppLimit(
    @SerialName("package") val packageName: String? = null,
    @SerialName("group_id") val groupId: String? = null,
    val minutes: Int,
)

/** Per-device network settings: the DNS filter and Android's always-on lockdown for it. */
@Serializable
data class NetworkSettings(
    @SerialName("dns_filter") val dnsFilter: Boolean = false,
    val lockdown: Boolean = false,
    /** wg-quick text of a WireGuard tunnel to run instead of the DNS filter. */
    val wireguard: String? = null,
)

/**
 * Everything a device needs to enforce offline. The server sends a new bundle whenever rules
 * change; the device keeps the last one it received.
 */
/**
 * How one earning game behaves for every child in one grade, set on the server's Grades page.
 * Off means never asked; [weight] multiplies the child's own weight; [levelShift] plays the game
 * at an easier (-) or harder (+) grade's level.
 */
@Serializable
data class GameGrade(
    val type: String,
    val grade: String,
    val enabled: Boolean = true,
    val weight: Int = 1,
    @SerialName("level_shift") val levelShift: Int = 0,
)

/** Combines a child's question mix with the per grade controls. */
object EarningMix {
    private val order = listOf("JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8")

    /** The child's weights (empty = every type equally), with grade controls applied. */
    fun weights(types: List<String>, child: Map<String, Int>, grade: String, cells: List<GameGrade>): Map<String, Int> =
        types.associateWith { t ->
            val base = if (child.isEmpty()) 1 else child[t] ?: 0
            val cell = cells.firstOrNull { it.type == t && it.grade == grade }
            if (cell != null && !cell.enabled) 0 else base * (cell?.weight ?: 1)
        }.filterValues { it > 0 }

    /** The grade a game is played at, after its level shift; clamped to JK and 8. */
    fun level(type: String, grade: String, cells: List<GameGrade>): String {
        val shift = cells.firstOrNull { it.type == type && it.grade == grade }?.levelShift ?: 0
        val i = order.indexOf(grade).takeIf { it >= 0 } ?: return grade
        return order[(i + shift).coerceIn(0, order.size - 1)]
    }
}

@Serializable
data class RulesBundle(
    val revision: Long,
    @SerialName("always_allowed") val alwaysAllowed: Set<String> = emptySet(),
    /** Apps no child may ever use. */
    @SerialName("always_blocked") val alwaysBlocked: Set<String> = emptySet(),
    /** DNS filter: domains blocked or allowed (with subdomains) for every child. */
    @SerialName("blocked_domains") val blockedDomains: Set<String> = emptySet(),
    @SerialName("allowed_domains") val allowedDomains: Set<String> = emptySet(),
    /** This device's network settings. */
    val network: NetworkSettings = NetworkSettings(),
    @SerialName("app_groups") val appGroups: List<AppGroup> = emptyList(),
    val children: List<ChildRules> = emptyList(),
    /** This device's override PIN as [PinHash.encode] output. */
    @SerialName("override_pin_hash") val overridePinHash: String? = null,
    /** The child assumed when nobody picks one (assignment mode `default_child`). */
    @SerialName("default_child_id") val defaultChildId: String? = null,
    /** `default_child` or `ask` (the child picks at unlock). */
    @SerialName("login_mode") val loginMode: String = "default_child",
    /** Earning controls per game and grade that differ from the defaults (on, weight 1, no shift). */
    @SerialName("game_grades") val gameGrades: List<GameGrade> = emptyList(),
    /** Custom game packages the children here use; download, check the hash, unpack. */
    @SerialName("custom_games") val customGames: List<io.github.cerothen.themis.domain.games.CustomPackage> = emptyList(),
) {
    fun child(id: String): ChildRules? = children.firstOrNull { it.id == id }
    fun group(id: String): AppGroup? = appGroups.firstOrNull { it.id == id }

    /** Packages never blocked and never counted for this child. */
    fun alwaysAllowedFor(child: ChildRules?): Set<String> = alwaysAllowed + (child?.alwaysAllowed ?: emptySet())

    /** Packages never allowed for this child (blocked outright, even inside a window). */
    fun alwaysBlockedFor(child: ChildRules?): Set<String> = alwaysBlocked + (child?.alwaysBlocked ?: emptySet())

    fun toJson(): String = json.encodeToString(serializer(), this)

    companion object {
        val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }
        fun fromJson(text: String): RulesBundle = json.decodeFromString(serializer(), text)
    }
}
