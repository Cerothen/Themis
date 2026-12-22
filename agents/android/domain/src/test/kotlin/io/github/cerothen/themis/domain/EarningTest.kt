package io.github.cerothen.themis.domain

import java.time.Instant
import kotlin.random.Random
import kotlin.test.Test
import kotlin.test.assertEquals

class EarningTest {
    @Test
    fun weightsPickGames() {
        val games = listOf(WeightedGame("a", 3), WeightedGame("b", 1), WeightedGame("c", 0))
        val r = Random(1)
        val picked = List(400) { EarningMix.pick(games.filter { g -> g.weight > 0 }, r)!!.key }
        assertEquals(setOf("a", "b"), picked.toSet())
        assertEquals(true, picked.count { it == "a" } > 250)
        assertEquals("b", EarningMix.pick(games.take(2), r, last = "a")!!.key, "not the same game twice")
    }

    @Test
    fun earningRules() {
        val c = EarningProfile("e", secondsPerCorrect = 120, minSeconds = 3, skips = 2, skipWindowMinutes = 30)
        val t0 = Instant.parse("2026-12-15T10:00:00Z")
        assertEquals(120, EarningRules.credit(c, true, t0, t0.plusSeconds(5), false, 1800))
        assertEquals(0, EarningRules.credit(c, true, t0, t0.plusSeconds(1), false, 1800), "too fast")
        assertEquals(0, EarningRules.credit(c, true, t0, t0.plusSeconds(5), true, 1800), "left the screen")
        assertEquals(0, EarningRules.credit(c, false, t0, t0.plusSeconds(5), false, 1800), "wrong")
        assertEquals(45, EarningRules.credit(c, true, t0, t0.plusSeconds(5), false, 45), "capped")
        val quarter = c.copy(secondsPerCorrect = 15)
        assertEquals(15, EarningRules.credit(quarter, true, t0, t0.plusSeconds(5), false, 1800), "quarter minute")
        val skips = listOf(t0.minusSeconds(40 * 60), t0.minusSeconds(60))
        assertEquals(1, EarningRules.skipsLeft(c, skips, t0))
    }
}

