package io.github.cerothen.themis.domain

import io.github.cerothen.themis.domain.questions.BarGoal
import io.github.cerothen.themis.domain.questions.CircuitTemplate
import io.github.cerothen.themis.domain.questions.DataBarsTemplate
import io.github.cerothen.themis.domain.questions.FoodChainTemplate
import io.github.cerothen.themis.domain.questions.Questions
import io.github.cerothen.themis.domain.questions.Tangram
import io.github.cerothen.themis.domain.questions.TangramTemplate
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class NewGamesTest {
    private val grades = listOf("JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8")

    @Test
    fun dataBarsAreSolvableAndStartUnsolved() {
        for (g in grades) for (seed in 0L until 200) {
            val b = DataBarsTemplate.generate(g, seed)
            assertTrue(b.check(b.target), "$g/$seed")
            assertFalse(b.check(b.start), "$g/$seed starts solved")
            assertTrue(b.target.all { it in b.step..b.max && it % b.step == 0 }, "$g/$seed range")
            if (b.goal != BarGoal.MATCH) assertEquals(1, b.fixed.count { !it })
            if (b.goal == BarGoal.MEDIAN) for (v in 0..b.max) if (v != b.target.last()) assertFalse(b.check(b.target.dropLast(1) + v), "$g/$seed median not unique")
        }
        assertEquals(DataBarsTemplate.generate("5", 9), DataBarsTemplate.generate("5", 9))
    }

    @Test
    fun foodChainsUseTheirHabitat() {
        for (g in grades) for (seed in 0L until 200) {
            val f = FoodChainTemplate.generate(g, seed)
            assertTrue(f.check(f.chain))
            assertTrue(f.tray.containsAll(f.chain) && f.tray.containsAll(f.decoys))
            val habitat = FoodChainTemplate.chains.first { it.first == f.habitat }.second.flatten().map { it.name }
            assertTrue(f.decoys.none { it.name in habitat }, "$g/$seed decoy from same habitat")
            assertEquals(f.chain.size, f.chain.map { it.name }.toSet().size)
        }
        assertEquals(2, FoodChainTemplate.generate("JK", 1).chain.size)
        assertEquals(5, FoodChainTemplate.generate("7", 1).chain.size)
    }

    @Test
    fun circuitsLightOnlyWhenSolved() {
        for (g in grades) for (seed in 0L until 300) {
            val c = CircuitTemplate.generate(g, seed)
            assertTrue(c.lit(c.solution), "$g/$seed solution")
            assertFalse(c.lit(c.start), "$g/$seed starts lit")
            c.fixed.forEach { assertEquals(c.solution[it], c.start[it]) }
        }
        assertEquals(CircuitTemplate.generate("6", 4), CircuitTemplate.generate("6", 4))
    }

    @Test
    fun tangramsCoverTheirSilhouetteExactly() {
        val quarters = mapOf(Tangram.LARGE to 16, Tangram.MEDIUM to 8, Tangram.SMALL to 4, Tangram.SQUARE to 8, Tangram.PARALLELOGRAM to 8)
        for (g in grades) for (seed in 0L until 60) {
            val t = TangramTemplate.generate(g, seed)
            t.solution.forEach { p -> for (r in 0..3) assertEquals(quarters[p.piece], Tangram.quarters(p.copy(rot = r)).size) }
            assertTrue(t.check(t.solution), "$g/$seed")
            assertEquals(t.pieces.sumOf { quarters.getValue(it) }, t.silhouette.size, "$g/$seed overlap")
            assertFalse(t.check(t.solution.map { it.copy(x = it.x + 1) }))
            assertTrue(t.width <= 10 && t.height <= 10, "$g/$seed too big ${t.width}x${t.height}")
        }
    }

    @Test
    fun newTypesGenerate() {
        for (type in listOf(Questions.DATA_BARS, Questions.FOOD_CHAIN, Questions.CIRCUIT, Questions.TANGRAM)) for (g in grades) {
            val q = Questions.generate(type, g, 5)
            assertEquals(q, Questions.generate(type, g, 5))
        }
    }
}
