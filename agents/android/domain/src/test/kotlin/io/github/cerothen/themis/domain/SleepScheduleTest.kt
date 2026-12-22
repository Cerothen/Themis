package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals

class SleepScheduleTest {
    @Test fun `waits grow when a push can wake the device`() {
        assertEquals(listOf(20, 40, 80, 160, 160, 160), (0..5).map { SleepSchedule.minutes(20, 30, it, push = true) })
        assertEquals(listOf(120, 240, 480, 960), (0..3).map { SleepSchedule.minutes(120, 30, it, push = true) })
    }

    @Test fun `waits stay the same without a push`() {
        assertEquals(listOf(30, 30, 30, 30), (0..3).map { SleepSchedule.minutes(20, 30, it, push = false) })
    }

    @Test fun `every other check-in brings a location`() {
        assertEquals(listOf(false, true, false, true), (0..3).map(SleepSchedule::locates))
    }
}
