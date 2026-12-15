package io.github.cerothen.themis.domain

import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class CallsTest {
    private val rules = CallRules(
        restrictIncoming = true, restrictOutgoing = true, all = "none", unknown = "incoming",
        numbers = listOf(CallNumber("4165550100", "both"), CallNumber("+14165550199", "incoming")),
    )
    private fun ok(n: String?, incoming: Boolean, known: Boolean = false, last: Long? = null) =
        CallPolicy.allows(rules, n, incoming, known, emergency = false, lastEmergencyAt = last, now = 10_000_000L)

    @Test
    fun appliesAllThenUnknownThenNumber() {
        assertTrue(ok("+1 (416) 555-0100", incoming = false)) // number: both
        assertTrue(ok("416-555-0199", incoming = true)) // number: incoming only
        assertFalse(ok("4165550199", incoming = false))
        assertTrue(ok("6475550000", incoming = true)) // unknown: incoming
        assertFalse(ok("6475550000", incoming = false))
        assertFalse(ok("6475550000", incoming = true, known = true)) // a contact falls back to all: none
        assertTrue(ok(null, incoming = true)) // hidden number counts as unknown
    }

    @Test
    fun emergencyAlwaysGoesThroughAndLiftsRulesForTwoHours() {
        assertTrue(ok("911", incoming = false))
        assertTrue(ok("112", incoming = false))
        assertTrue(ok("6475550000", incoming = false, last = 10_000_000L - 60_000))
        assertFalse(ok("6475550000", incoming = false, last = 10_000_000L - CallPolicy.EMERGENCY_LIFT_MS - 1))
        assertTrue(CallPolicy.allows(rules.copy(restrictOutgoing = false), "6475550000", false, false, false, null, 0))
    }
}
