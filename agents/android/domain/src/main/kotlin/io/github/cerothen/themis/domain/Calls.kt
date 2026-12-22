package io.github.cerothen.themis.domain

/** Decides whether a call may ring or be placed. Pure, so every agent can share the rules. */
object CallPolicy {
    /** How long call rules stay off after an emergency call. */
    const val EMERGENCY_LIFT_MS = 2 * 60 * 60 * 1000L

    /** Emergency numbers used around the world; the platform's own check is asked as well. */
    val EMERGENCY = setOf("911", "112", "999", "000", "110", "118", "119", "100", "101", "102", "108", "997", "998", "08", "061", "150", "155", "190", "193", "194")

    fun normalize(n: String?): String =
        (n ?: "").trim().filterIndexed { i, c -> c in '0'..'9' || (c == '+' && i == 0) }

    fun isEmergency(n: String?): Boolean = normalize(n).removePrefix("+") in EMERGENCY

    /** The same number written with or without the country code: compare the last 10 digits (exact when shorter). */
    fun same(a: String, b: String): Boolean {
        val x = normalize(a).removePrefix("+")
        val y = normalize(b).removePrefix("+")
        if (x.isEmpty() || y.isEmpty()) return false
        if (x.length < 7 || y.length < 7) return x == y
        return x.takeLast(10) == y.takeLast(10) && (x.endsWith(y) || y.endsWith(x))
    }

    private fun covers(direction: String, incoming: Boolean) = when (direction) {
        "both" -> true
        "incoming" -> incoming
        "outgoing" -> !incoming
        else -> false
    }

    /**
     * Whether a call to or from [number] is allowed. Emergency numbers always are, and so is
     * every call within 2 hours after an emergency call. Where the direction is restricted, the
     * first phone group with the number decides; then "block unknown numbers" ([known] = in the
     * contacts) and "block all calls".
     */
    fun allows(rules: ChildRules, number: String?, incoming: Boolean, known: Boolean, emergency: Boolean, lastEmergencyAt: Long?, now: Long): Boolean {
        if (emergency || isEmergency(number)) return true
        if (lastEmergencyAt != null && now - lastEmergencyAt in 0 until EMERGENCY_LIFT_MS) return true
        if (!rules.flag(if (incoming) "calling.restrict_incoming" else "calling.restrict_outgoing")) return true
        if (number != null) {
            rules.phones.firstOrNull { r -> r.entries.any { same(it, number) } }?.let { return it.action != Rule.DENY }
        }
        if (!known && covers(rules.text("calling.unknown_calls", "none"), incoming)) return false
        return !covers(rules.text("calling.all_calls", "none"), incoming)
    }
}
