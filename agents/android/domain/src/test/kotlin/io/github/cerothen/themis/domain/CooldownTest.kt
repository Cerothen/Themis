package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals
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
}
