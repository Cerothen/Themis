package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class LivePaceTest {
    private var now = 1_000_000L
    private fun LivePace.sent(times: Int, ms: Long, bytes: Int = FULL, whole: Boolean = true) = repeat(times) { now += ms; sent(ms, bytes, whole, now) }

    @Test
    fun `follows the connection and stays within the steps`() {
        val pace = LivePace()
        pace.sent(40, 1000)
        assertEquals(LivePace.STEPS.last(), pace.step)
        pace.sent(80, 10)
        assertEquals(LivePace.STEPS.first(), pace.step)
        pace.sent(40, 150)
        assertEquals(LivePace.STEPS.first(), pace.step)
    }

    @Test
    fun `small changes count only when they are slow`() {
        val pace = LivePace()
        pace.sent(1, 150)
        pace.sent(40, 10, FULL / 20, false)
        pace.sent(40, 400, 500, false)
        assertEquals(LivePace.STEPS[1], pace.step)
        pace.sent(40, 400, FULL / 5, false)
        assertEquals(LivePace.STEPS.last(), pace.step)
    }

    @Test
    fun `a still screen gets sharp, without trying what is too much all the time`() {
        var pace = LivePace()
        pace.sent(1, 150)
        pace.rest(now + 1000)
        assertEquals(LivePace.STEPS[1], pace.step)
        pace.rest(now + 4000)
        assertEquals(LivePace.STEPS.first(), pace.step)

        pace = LivePace()
        var tries = 0
        pace.sent(1, 150)
        repeat(1200) { // two minutes of a small video that is slow in every size but the smallest
            now += 100
            val was = LivePace.STEPS.indexOf(pace.step)
            pace.rest(now)
            val step = LivePace.STEPS.indexOf(pace.step)
            if (step < was) tries++
            pace.sent((4 - step) * 150L, if (step != was) FULL else FULL / 5, step != was, now)
        }
        assertTrue(tries in 1..12, "$tries tries")
    }

    private companion object { const val FULL = 100_000 }
}
