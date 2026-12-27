package io.github.cerothen.themis.domain

import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals

class AwayTest {
    private fun use(minutes: Double?, game: Boolean = true, sound: Boolean = true, controller: Boolean = false) =
        Away.use(minutes?.let { (it * 60_000).toLong() }, 600_000, game, sound, controller)

    @Test
    fun aDeviceThatWasPutDownIsLeft() {
        assertEquals(Use.LEFT, use(10.0))
        assertEquals(Use.LEFT, use(10.0, game = false, sound = false))
        assertEquals(Use.DOUBT, use(9.9))
        assertEquals(Use.DOUBT, use(2.5))
        assertEquals(Use.SURE, use(2.4))
        assertEquals(Use.SURE, use(10.0, game = false)) // a film
        assertEquals(Use.SURE, use(10.0, controller = true))
        assertEquals(Use.SURE, use(null))
        assertEquals(Use.LEFT, Away.atScreenOff(599_000, 600_000))
        assertEquals(Use.SURE, Away.atScreenOff(400_000, 600_000))
        assertEquals(Use.SURE, Away.atScreenOff(null, 600_000))
    }

    @Test
    fun theWaitIsTheScreenTimeoutOfTheDevice() {
        for ((set, wait) in listOf(30L to 5, 300L to 5, 600L to 10, 1800L to 30, Int.MAX_VALUE / 1000L to 10, -1L to 10)) assertEquals(wait * 60_000L, Away.waitMs(set * 1000), "$set s")
        assertEquals(600_000, Away.waitMs(null))
        assertEquals(300_000, Away.waitMs(900_000, chosenMs = 60_000))
        assertEquals(3_600_000, Away.waitMs(30_000, chosenMs = 3_600_000))
    }

    private val t0 = Instant.parse("2026-12-26T20:00:00Z")
    private val meter = UsageMeter()
    private val apps = AppUsageMeter()
    private val line = AppTimeline()
    private val ended = mutableListOf<AppTime>()

    /** Looks every 15 seconds at a game last touched at second [touched]. */
    private fun look(seconds: IntProgression, touched: Int) {
        for (s in seconds) {
            val use = use((s - touched) / 60.0)
            val left = use == Use.LEFT
            meter.observe(s * 1000L, !left, "w", use = use)
            apps.observe(s * 1000L, "d", "kid", "game".takeUnless { left }, use)
            ended += line.observe(s * 1000L, t0.plusSeconds(s.toLong()), "d", "kid", "game", !left, use)
        }
    }

    @Test
    fun threeQuartersOfTheWaitIsGivenBack() {
        look(0..585 step 15, touched = 0)
        // Until it is known the time counts, but it isn't noted.
        assertEquals(mapOf("w" to 435L), meter.held)
        assertEquals(435L, apps.held.single().seconds)
        assertEquals(150L, line.open?.seconds)
        look(600..3600 step 15, touched = 0)
        assertEquals(emptyMap(), meter.held)
        assertEquals(mapOf("w" to 150L), meter.drain())
        assertEquals(150L, apps.drainInto(emptyList(), setOf("d")).single().seconds)
        assertEquals(listOf(AppTime("kid", "game", "2026-12-26T20:00:00Z", 150, true)), ended)
        assertEquals(AppTime("kid", "game", "2026-12-26T20:02:30Z", 3450, false), line.open)
    }

    @Test
    fun aTouchInTimeKeepsItAll() {
        look(0..570 step 15, touched = 0)
        look(585..630 step 15, touched = 580)
        assertEquals(mapOf("w" to 630L), meter.drain())
        assertEquals(630L, apps.drainInto(emptyList(), setOf("d")).single().seconds)
        assertEquals(emptyList(), ended)
        assertEquals(AppTime("kid", "game", "2026-12-26T20:00:00Z", 630, true), line.open)
    }
}
