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
    fun somethingIsAlwaysOffered() {
        val games = listOf(WeightedGame("a"), WeightedGame("b"))
        fun offer(g: List<WeightedGame>, vararg broken: String, ready: Boolean = true) = EarningMix.offer(g, broken.toSet(), ready).map { it.key }
        assertEquals(listOf("a", "b"), offer(games))
        assertEquals(listOf("b"), offer(games, "a"))
        assertEquals(listOf("arithmetic"), offer(games, "a", "b"), "every game broke down")
        assertEquals(listOf("a", "b"), offer(games, "a", "b", "arithmetic"), "even the basic one: try again")
        assertEquals(listOf("arithmetic"), offer(emptyList()), "the profile leaves nothing for this device")
        assertEquals(listOf("arithmetic"), offer(emptyList(), "arithmetic"))
        assertEquals(emptyList(), offer(emptyList(), ready = false), "not downloaded yet")
    }

    @Test
    fun freeTimeHasAGame() {
        val list = listOf(ArcadeGame("a", "A"), ArcadeGame("b", "B"))
        assertEquals(listOf("b"), EarningMix.freeTime(list) { it == "b" }.map { it.key })
        assertEquals(listOf("arithmetic"), EarningMix.freeTime(list) { false }.map { it.key })
        assertEquals(emptyList(), EarningMix.freeTime(emptyList()) { true }, "a parent gave none")
    }

    @Test
    fun gamesNeedAnEngine() {
        val old = io.github.cerothen.themis.domain.games.CustomPackage(gameId = "a", version = "1", packageHash = "")
        val new = old.copy(minChrome = 94)
        assertEquals(listOf(true, true, true), listOf(old.runsOn(64), new.runsOn(94), new.runsOn(0)))
        assertEquals(false, new.runsOn(93))
    }

    @Test
    fun earningRules() {
        val c = EarningProfile("e", secondsPerCorrect = 120, minSeconds = 3, skips = 2, skipWindowMinutes = 30)
        val t0 = Instant.parse("2026-12-15T10:00:00Z")
        assertEquals(120, EarningRules.credit(c, "math", true, t0, t0.plusSeconds(5), false, 1800))
        assertEquals(0, EarningRules.credit(c, "math", true, t0, t0.plusSeconds(1), false, 1800), "too fast")
        assertEquals(0, EarningRules.credit(c, "math", true, t0, t0.plusSeconds(5), true, 1800), "left the screen")
        assertEquals(0, EarningRules.credit(c, "math", false, t0, t0.plusSeconds(5), false, 1800), "wrong")
        assertEquals(45, EarningRules.credit(c, "math", true, t0, t0.plusSeconds(5), false, 45), "capped")
        val quarter = c.copy(secondsPerCorrect = 15)
        assertEquals(15, EarningRules.credit(quarter, "math", true, t0, t0.plusSeconds(5), false, 1800), "quarter minute")
        val skips = listOf(t0.minusSeconds(40 * 60), t0.minusSeconds(60))
        assertEquals(1, EarningRules.skipsLeft(c, skips, t0))
    }
}

