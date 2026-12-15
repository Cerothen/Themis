package io.github.cerothen.themis.domain

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import java.time.LocalDateTime
import java.time.ZoneId

class TempWindowTest {
    private val zone = ZoneId.systemDefault()
    private val now = LocalDateTime.of(2026, 12, 15, 10, 0)
    private val nowMs = now.atZone(zone).toInstant().toEpochMilli()
    private val noAccessAllDay = Schedule("s", priority = 5, windows = listOf(Window(0x7f, "00:00", "00:00", Mode.NO_ACCESS)))
    private val holiday = DayException("2026-12-15", "2026-12-15", DayException.KIND_NO_ACCESS)

    private fun temp(id: String, mode: String, startMin: Int, endMin: Int, limit: Int = 0) =
        TempWindow(id, mode, limit, startsAt = nowMs + startMin * 60_000L, endsAt = nowMs + endMin * 60_000L)

    @Test
    fun runningWindowOutranksSchedulesAndExceptionDays() {
        val c = ChildRules("c1", schedules = listOf(noAccessAllDay), dayExceptions = listOf(holiday), tempWindows = listOf(temp("t", "unlimited", -10, 50)))
        val occ = ScheduleEvaluator.active(c, now, zone)!!
        assertEquals(Mode.UNLIMITED, occ.window.mode)
        assertTrue(occ.ref.startsWith("override-t/"))
        assertEquals(now.plusMinutes(50), ScheduleEvaluator.nextChange(c, now, zone = zone))
    }

    @Test
    fun endedWindowNoLongerApplies() {
        val c = ChildRules("c1", schedules = listOf(noAccessAllDay), tempWindows = listOf(temp("t", "unlimited", -60, -1)))
        assertEquals(Mode.NO_ACCESS, ScheduleEvaluator.active(c, now, zone)!!.window.mode)
    }

    @Test
    fun newestRunningWindowWinsAndPausePauses() {
        val c = ChildRules("c1", tempWindows = listOf(temp("a", "fixed", -30, 60, limit = 20), temp("b", TempWindow.MODE_PAUSE, -5, 30)))
        val b = RulesBundle(revision = 1, children = listOf(c))
        val p = Policy(b, "c1", now, emptyList(), emptySet())
        assertEquals("b", p.tempWindow?.id)
        assertTrue(p.paused)
        assertNull(p.blockReason)
    }

    @Test
    fun localWindowsMergeUntilTheServerHasThem() {
        val server = temp("x", "no_access", 0, 10)
        val b = RulesBundle(revision = 1, children = listOf(ChildRules("c1", tempWindows = listOf(server))))
        val merged = b.withLocalTempWindows(listOf(LocalTempWindow("c1", temp("x", "unlimited", 0, 99)), LocalTempWindow("c1", temp("y", "pause", 0, 5))))
        val list = merged.children[0].tempWindows
        assertEquals(listOf("x", "y"), list.map { it.id })
        assertEquals("no_access", list[0].mode) // the server's copy wins
    }
}
