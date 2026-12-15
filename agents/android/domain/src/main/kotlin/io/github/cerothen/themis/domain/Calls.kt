package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** One number on a call list: `both`, `incoming`, `outgoing` or `none`. */
@Serializable
data class CallNumber(val number: String, val allow: String)

/** A child's call rules from the bundle (see docs/spec/rules-and-time.md, "Calls"). */
@Serializable
data class CallRules(
    @SerialName("restrict_incoming") val restrictIncoming: Boolean = false,
    @SerialName("restrict_outgoing") val restrictOutgoing: Boolean = false,
    val all: String = "both",
    val unknown: String = "both",
    val numbers: List<CallNumber> = emptyList(),
)

/** Decides whether a call may ring or be placed. Pure, so every agent can share the rules. */
object CallPolicy {
    /** How long call rules stay off after an emergency call. */
    const val EMERGENCY_LIFT_MS = 2 * 60 * 60 * 1000L

    /** Emergency numbers used around the world; the platform's own check is asked as well. */
    val EMERGENCY = setOf("911", "112", "999", "000", "110", "118", "119", "100", "101", "102", "108", "997", "998", "08", "061", "150", "155", "190", "193", "194")

    fun normalize(n: String?): String =
        (n ?: "").trim().filterIndexed { i, c -> c.isDigit() || (c == '+' && i == 0) }

    fun isEmergency(n: String?): Boolean = normalize(n).removePrefix("+") in EMERGENCY

    /** The same number written with or without the country code: compare the last 10 digits (exact when shorter). */
    fun same(a: String, b: String): Boolean {
        val x = normalize(a).removePrefix("+")
        val y = normalize(b).removePrefix("+")
        if (x.isEmpty() || y.isEmpty()) return false
        if (x.length < 7 || y.length < 7) return x == y
        return x.takeLast(10) == y.takeLast(10) && (x.endsWith(y) || y.endsWith(x))
    }

    private fun covers(allow: String, incoming: Boolean) = when (allow) {
        "both" -> true
        "incoming" -> incoming
        "outgoing" -> !incoming
        else -> false
    }

    /**
     * Whether a call to or from [number] is allowed. Rules apply from general to specific: all
     * calls, then unknown callers ([known] = in the device's contacts), then the number's own
     * entry. Emergency numbers, and every call within 2 hours after an emergency call, are allowed.
     */
    fun allows(rules: CallRules?, number: String?, incoming: Boolean, known: Boolean, emergency: Boolean, lastEmergencyAt: Long?, now: Long): Boolean {
        if (rules == null || emergency || isEmergency(number)) return true
        if (lastEmergencyAt != null && now - lastEmergencyAt in 0 until EMERGENCY_LIFT_MS) return true
        if (if (incoming) !rules.restrictIncoming else !rules.restrictOutgoing) return true
        var allow = rules.all
        val entry = number?.let { n -> rules.numbers.firstOrNull { same(it.number, n) } }
        if (entry == null && !known) allow = rules.unknown
        if (entry != null) allow = entry.allow
        return covers(allow, incoming)
    }
}
