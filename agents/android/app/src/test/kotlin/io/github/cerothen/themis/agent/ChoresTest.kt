package io.github.cerothen.themis.agent

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ChoresTest {
    @Test
    fun `a refused chore can be ticked again and then waits for a parent`() {
        assertTrue(Chores.canTick(null))
        assertTrue(Chores.canTick(Chores.status("denied", ticked = false)))
        assertEquals("pending", Chores.status("denied", ticked = true))
        assertFalse(Chores.canTick("pending"))
        assertEquals("approved", Chores.status("approved", ticked = true))
    }
}
