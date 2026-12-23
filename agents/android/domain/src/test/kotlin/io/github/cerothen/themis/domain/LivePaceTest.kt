package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals

class LivePaceTest {
    @Test
    fun `follows the connection and stays within the steps`() {
        val pace = LivePace()
        repeat(40) { pace.sent(1000) }
        assertEquals(LivePace.STEPS.last(), pace.step)
        repeat(80) { pace.sent(10) }
        assertEquals(LivePace.STEPS.first(), pace.step)
        repeat(40) { pace.sent(150) }
        assertEquals(LivePace.STEPS.first(), pace.step)
    }
}
