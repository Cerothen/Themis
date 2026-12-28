package io.github.cerothen.themis.domain

import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.GameAccessibility
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import java.time.DayOfWeek
import java.time.Instant

/*
 * The policy bundle, version 2: every value already resolved by the server for
 * this device (server/internal/policy/bundle.go). The device keeps the last one
 * it received and enforces it offline.
 */

/** What a schedule window allows. */
@Serializable
enum class Mode {
    @SerialName("unlimited") UNLIMITED,
    @SerialName("time_limited") TIME_LIMITED,
    @SerialName("no_access") NO_ACCESS,
    /** Every restriction off (temporary windows only). */
    @SerialName("pause") PAUSE,
}

/** The policy, and the building block in it, that a value came from. */
@Serializable
data class Source(val policyId: String = "", val policyName: String = "", val blockId: String = "", val blockName: String = "") {
    /** What to call it on a blocked screen. */
    val label: String get() = blockName.ifEmpty { policyName }
}

/** One group in a list where the first group that matches decides. */
@Serializable
data class Rule(
    val action: String,
    val limitMinutes: Int = 0,
    val entries: List<String> = emptyList(),
    /** Hashes of downloaded lists with more entries. */
    val lists: List<String> = emptyList(),
    val source: Source = Source(),
) {
    companion object {
        /** Software only: open while the schedule gives time, and counted. */
        const val SCHEDULE = "schedule"
        /** Software: open at any time, also during no access, and not counted. */
        const val ALLOW = "allow"
        const val DENY = "deny"
        const val LIMIT = "limit"
    }
}

@Serializable
data class HardwareDecision(val action: String, val source: Source? = null)

@Serializable
data class WifiDecision(
    val ssid: String,
    /** add, allow or block. */
    val action: String,
    val security: String = "",
    val password: String = "",
    val hidden: Boolean = false,
    val autoJoin: Boolean = false,
    val source: Source = Source(),
)

@Serializable
data class Place(val id: String, val name: String, val lat: Double, val lon: Double, val radiusM: Int)

/** [action] is arrive, leave or both. */
@Serializable
data class PlaceRule(val place: Place, val action: String, val source: Source = Source())

/** A stretch of time governed by exactly one window. Segments never overlap. */
@Serializable
data class Segment(
    val start: String,
    val end: String,
    val mode: Mode,
    val limitMinutes: Int = 0,
    val earningAllowed: Boolean = false,
    val earningId: String = "",
    val allowBank: Boolean = false,
    val lockStatusBar: Boolean = false,
    /** Apps of this software group stay available when [mode] is no access. */
    val softwareGroup: String = "",
    val windowRef: String,
    val holidayId: String = "",
    val source: Source? = null,
    /** The whole window, whatever lies over it. Servers from before 2026-12-28 don't tell. */
    val windowStart: String? = null,
    val windowEnd: String? = null,
) {
    val startsAt: Instant by lazy { parseInstant(start) }
    val endsAt: Instant by lazy { parseInstant(end) }

    companion object {
        /** RFC 3339 with any offset. */
        fun parseInstant(s: String): Instant = java.time.OffsetDateTime.parse(s).toInstant()
    }
}

@Serializable
data class WeightedGame(
    val key: String,
    val weight: Int = 1,
    val gradeOffset: Int = 0,
    /** Percent of the profile's time per right answer. */
    val timeMultiplierPct: Int = 100,
)

/** How answers earn time in the windows that name this profile. */
@Serializable
data class EarningProfile(
    val id: String,
    val name: String = "",
    val secondsPerCorrect: Int = 60,
    val maxMinutesPerWindow: Int = 30,
    val skips: Int = 3,
    val skipWindowMinutes: Int = 60,
    val minSeconds: Int = 3,
    /** Unused earned time stays in the bank after the window; otherwise it is lost. */
    val bankable: Boolean = true,
    /** Games with no learning goal may be in the mix and earn too. */
    val arcadeToLearning: Boolean = false,
    /** Each time a game comes up in a window it gets this much less likely; 0 from a server that doesn't know it. */
    val repeatPenaltyPct: Int = 0,
    /** Until so many questions came without the game. */
    val repeatForgetAfter: Int = 15,
    val games: List<WeightedGame> = emptyList(),
) {
    /** Seconds one correct answer in [game] is worth, with the game's multiplier. */
    fun creditSeconds(game: String): Long =
        secondsPerCorrect.toLong() * (games.firstOrNull { it.key == game }?.timeMultiplierPct ?: 100) / 100
}

/** A free-time game. Grades run from -1 (JK) to 8. */
@Serializable
data class ArcadeGame(val key: String, val name: String, val gradeMin: Int = -1, val gradeMax: Int = 8)

/** How a child signs in on a shared device: none, pin, password, symbol or pattern. */
@Serializable
data class Credential(val kind: String = NONE, val hash: String = "") {
    companion object {
        const val NONE = "none"
        const val PIN = "pin"
        const val PASSWORD = "password"
        const val SYMBOL = "symbol"
        const val PATTERN = "pattern"
        val KINDS = listOf(NONE, PIN, PASSWORD, SYMBOL, PATTERN)
    }
}

/** A chore on [days] (bit 0 = Monday ... bit 6 = Sunday). */
@Serializable
data class Chore(val id: String, val name: String, val rewardSeconds: Long, val days: Int = 127, val expiresAt: String? = null) {
    fun dueOn(day: DayOfWeek, now: Instant): Boolean =
        days and (1 shl (day.value - 1)) != 0 && (expiresAt == null || now < Segment.parseInstant(expiresAt))
}

/** The resolved policy of one child, or of nobody. */
@Serializable
data class ChildRules(
    val id: String = "",
    val name: String = "",
    val grade: String = "",
    val credential: Credential? = null,
    val settings: Map<String, JsonElement> = emptyMap(),
    val software: List<Rule> = emptyList(),
    val domains: List<Rule> = emptyList(),
    val phones: List<Rule> = emptyList(),
    /** Feature id to decision; "*" decides the features nothing names. */
    val hardware: Map<String, HardwareDecision> = emptyMap(),
    val wifi: List<WifiDecision> = emptyList(),
    val places: List<PlaceRule> = emptyList(),
    val segments: List<Segment> = emptyList(),
    /** A plain week to repeat when the device has been offline longer than [segments] reach. */
    val week: List<Segment> = emptyList(),
    val earnings: Map<String, EarningProfile> = emptyMap(),
    val arcade: List<ArcadeGame> = emptyList(),
    val chores: List<Chore> = emptyList(),
    val notApplied: Int = 0,
    val windowGroups: Map<String, List<String>> = emptyMap(),
    val color: String = "",
    val avatarSymbol: String = "",
    /** Hash of the profile picture; empty without one. */
    val avatar: String = "",
    val accessibility: GameAccessibility = GameAccessibility(),
    /** What changes while policies with triggers apply; see [during]. */
    val variants: List<Variant> = emptyList(),
) {
    private fun value(key: String): JsonPrimitive? = settings[key] as? JsonPrimitive

    /** A resolved setting. Defaults matter only for a server older than the setting. */
    fun flag(key: String, default: Boolean = false): Boolean = value(key)?.booleanOrNull ?: default
    fun int(key: String, default: Int = 0): Int = value(key)?.intOrNull ?: default
    fun text(key: String, default: String = ""): String = value(key)?.contentOrNull ?: default

    fun hardwareBlocked(feature: String): Boolean = (hardware[feature] ?: hardware["*"])?.action == "block"
}

/** What the device does when it cannot reach its server for long. */
@Serializable
data class LockoutConfig(
    /** 0 = never. */
    val expireDays: Int = 90,
    val wipeOnExpiry: Boolean = false,
    val ntpServer: String = "time.android.com",
)

/** A software group used as the list of allowed apps. */
@Serializable
data class OnlyApps(val id: String = "", val name: String = "", val packages: List<String> = emptyList())

/** What the server shows in place of the product's own look. [logo], [wordmark] and [picture] are hashes of pictures, [color] is #rrggbb. */
@Serializable
data class Branding(
    val name: String = "",
    val logo: String = "",
    val wordmark: String = "",
    val color: String = "",
    /** "hill", "blocks", "plain" or "picture". */
    val background: String = "hill",
    val picture: String = "",
)

@Serializable
data class BundleDevice(
    val id: String = "",
    val os: String = "android",
    val timezone: String = "",
    /** default_child, or ask (the child picks at unlock). */
    val loginMode: String = "default_child",
    val defaultChildId: String = "",
    /** The only apps allowed in this user account of the device, whoever uses it; null without such a list. */
    val onlyApps: OnlyApps? = null,
    val branding: Branding? = null,
    val overridePinHash: String = "",
    val lockout: LockoutConfig = LockoutConfig(),
    /** Kind of collected data to days kept; 0 = until a parent deletes it. */
    val retention: Map<String, Int> = emptyMap(),
    val wireguard: String = "",
    val allowUntrustedCerts: Boolean = false,
)

@Serializable
data class RulesBundle(
    val version: Int = 2,
    val revision: Long = 0,
    val generatedAt: String = "",
    val device: BundleDevice = BundleDevice(),
    val noChild: ChildRules = ChildRules(),
    val children: List<ChildRules> = emptyList(),
    val customGames: List<CustomPackage> = emptyList(),
    /** The policies that apply only while something is met. */
    val triggers: List<BundleTrigger> = emptyList(),
) {
    fun child(id: String): ChildRules? = children.firstOrNull { it.id == id }

    /** Nothing but the sign-in page until a child signs in or a parent opens the device. */
    val mustSignIn: Boolean get() = noChild.text("device.no_child_access") == "must_sign_in"

    /** Whether children choose who they are on this device. */
    val asks: Boolean get() = device.loginMode == "ask" || mustSignIn

    /** Who uses the device: [signedIn], else its default child; null when somebody has to say who they are. */
    fun current(signedIn: String?): ChildRules? =
        signedIn?.let(::child) ?: if (asks) null else child(device.defaultChildId) ?: children.singleOrNull()

    fun toJson(): String = json.encodeToString(serializer(), this)

    companion object {
        const val VERSION = 2
        val json = Json { ignoreUnknownKeys = true; encodeDefaults = true; coerceInputValues = true }
        fun fromJson(text: String): RulesBundle = json.decodeFromString(serializer(), text)
    }
}
