package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class WifiHelpTest {
    private val min = 60_000L
    private val day = 24 * 60 * min
    private var h = WifiHelp()
    private var silent = 0L
    private var elapsed = 1L

    private fun pass(ms: Long, screen: Boolean = false, wifi: Boolean = false, busy: Boolean = false): WifiHelp.Do {
        silent += ms
        elapsed += ms
        return h.step(silent, elapsed, screen, wifi, busy).also { h = it.first }.second
    }

    private fun used() { pass(1); pass(day - 30 * min); }

    @Test
    fun needsADayAndHalfAnHourOfUse() {
        used()
        assertEquals(WifiHelp.Do.NOTHING, pass(29 * min, screen = true))
        assertEquals(WifiHelp.Do.NOTHING, pass(2 * day)) // long, but hardly used
        assertEquals(WifiHelp.Do.TURN_ON, pass(1 * min, screen = true))
        assertEquals(30 * min, h.leftMs)
    }

    @Test
    fun wifiThatIsOnIsNotTheReason() {
        used()
        assertEquals(WifiHelp.Do.NOTHING, pass(40 * min, screen = true, wifi = true))
    }

    @Test
    fun endsAfterHalfAnHourAndWaitsADay() {
        used()
        assertEquals(WifiHelp.Do.TURN_ON, pass(31 * min, screen = true))
        assertEquals(WifiHelp.Do.NOTHING, pass(29 * min, wifi = true))
        assertEquals(WifiHelp.Do.TURN_OFF, pass(1 * min, wifi = true))
        assertEquals(WifiHelp.Do.NOTHING, pass(23 * 60 * min, screen = true))
        assertEquals(WifiHelp.Do.TURN_ON, pass(1 * 60 * min, screen = true))
    }

    @Test
    fun endsWhenEverythingIsUpToDate() {
        used()
        pass(31 * min, screen = true)
        pass(1 * min, wifi = true)
        silent = 0 // the server answered
        assertEquals(WifiHelp.Do.NOTHING, pass(1_000, wifi = true, busy = true))
        assertEquals(WifiHelp.Do.TURN_OFF, pass(1_000, wifi = true))
        assertTrue(h.usedMs < min && h.triedAt == -1L)
    }

    @Test
    fun turningItOffByHandIsRespected() {
        used()
        pass(31 * min, screen = true)
        assertEquals(WifiHelp.Do.NOTHING, pass(5_000)) // still coming on
        assertEquals(30 * min - 5_000, h.leftMs)
        pass(5 * min, wifi = true)
        assertEquals(WifiHelp.Do.NOTHING, pass(1 * min))
        assertEquals(0, h.leftMs)
    }
}
