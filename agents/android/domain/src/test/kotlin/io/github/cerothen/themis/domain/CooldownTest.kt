package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class CooldownTest {
    /** Tries once a second and counts what goes out. */
    private fun Cooldown.tries(from: Long, seconds: Int) = (0 until seconds).count { s ->
        val now = from + s * 1000L
        allows(now).also { if (it) failed(now) }
    }

    @Test
    fun `a server out of reach is asked ever less often`() {
        val c = Cooldown()
        assertEquals(7, c.tries(0, 80)) // at 0, 1, 2, 7, 17, 37 and 77 seconds
        assertEquals(10, c.tries(137_000, 600)) // then once a minute
        c.reset()
        assertTrue(c.allows(800_000))
        assertEquals(3, c.tries(800_000, 5))
    }

    @Test
    fun `too early pauses at once and ever longer`() {
        val c = Cooldown()
        repeat(5) { c.slower(1_000) } // a burst counts once
        c.answered(900) // sent before the pause
        assertFalse(c.allows(1_999))
        assertTrue(c.allows(2_000))
        c.slower(2_000)
        assertFalse(c.allows(3_999))
        c.slower(4_000, 45_000)
        assertFalse(c.allows(48_999))
        c.answered(49_000)
        c.slower(50_000)
        assertTrue(c.allows(51_000))
    }
}
