package io.github.cerothen.themis.domain

import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class AppTimelineTest {
    private val t0 = Instant.parse("2026-12-26T20:00:00.700Z")
    private val line = AppTimeline()
    private fun see(second: Long, pkg: String?, counted: Boolean = true, day: String = "2026-12-26") =
        line.observe(second * 1000, t0.plusSeconds(second), day, "kid", pkg, counted).also { assertTrue(it.size < 2) }.singleOrNull()

    @Test
    fun saysWhenAppsWereInFront() {
        assertNull(see(0, "com.game"))
        assertNull(see(15, "com.game"))
        assertEquals(AppTime("kid", "com.game", "2026-12-26T20:00:00Z", 15, true), line.open)
        assertEquals(AppTime("kid", "com.game", "2026-12-26T20:00:00Z", 20, true), see(20, "com.read"))
        // The time stopped counting while the app stayed open.
        assertEquals(20, see(40, "com.read", counted = false)?.seconds)
        assertEquals(AppTime("kid", "com.read", "2026-12-26T20:00:40Z", 10, false), see(50, null))
        assertNull(line.open)
        assertNull(see(90, "com.game"))
        assertEquals(5, see(95, "com.game", day = "2026-12-27")?.seconds)
    }

    @Test
    fun aGapEndsAtTheLastLook() {
        see(0, "com.game")
        see(15, "com.game")
        assertEquals(15, see(4000, "com.game")?.seconds)
        assertNull(line.open)
        assertEquals("2026-12-26T21:06:40Z", see(4010, null)?.start)
    }

    @Test
    fun aGapUsesNoTime() {
        val m = UsageMeter()
        m.observe(0, true, "w")
        m.observe(15_000, true, "w")
        m.observe(3_600_000, true, "w")
        m.observe(3_610_000, true, "w")
        assertEquals(mapOf("w" to 25L), m.drain())
    }
}
