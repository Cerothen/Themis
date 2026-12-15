package io.github.cerothen.themis.domain

import io.github.cerothen.themis.domain.questions.Questions
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class QuestionsTest {
    private val grades = listOf("JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8")

    @Test
    fun sameSeedSameQuestion() {
        for (t in Questions.TYPES) for (g in grades) {
            assertEquals(Questions.generate(t, g, 42), Questions.generate(t, g, 42))
        }
    }

    @Test
    fun answersAreRightAndInRange() {
        for (t in Questions.TYPES) for (g in grades) for (seed in 0L until 300L) {
            val q = Questions.generate(t, g, seed)
            assertTrue(q.check(q.answer), "$q")
            if (q.choices.isNotEmpty()) {
                assertTrue(q.answer in q.choices, "answer among choices: $q")
                assertEquals(q.choices.size, q.choices.toSet().size, "distinct choices: $q")
            }
            val band = Questions.band(g)
            if (!band.negatives) assertTrue(q.answer.toLongOrNull()?.let { it >= 0 } ?: true, "no negatives: $q")
            if (t == Questions.ARITHMETIC) verifyArithmetic(q.prompt, q.answer.toLong())
        }
    }

    private fun verifyArithmetic(prompt: String, answer: Long) {
        val (a, op, b) = prompt.removeSuffix(" = ?").split(" ")
        val x = a.toLong(); val y = b.toLong()
        val want = when (op) { "+" -> x + y; "−" -> x - y; "×" -> x * y; else -> x / y.also { assertEquals(0, x % y) } }
        assertEquals(want, answer, prompt)
    }

    @Test
    fun spellingOffersOneRightSpelling() {
        for (g in grades) for (seed in 0L until 200L) {
            val q = Questions.generate(Questions.SPELLING, g, seed)
            assertEquals(4, q.choices.toSet().size, "$q")
            assertEquals(1, q.choices.count { it == q.answer })
            assertEquals(q.answer, q.speak)
            assertTrue(q.answer in Questions.words.getValue(g))
        }
    }

    @Test
    fun measurementAndShapesKnownAnswers() {
        val texts = (0L until 400L).map { Questions.generate(Questions.SHAPES, "8", it) }
        val box = texts.first { it.prompt.startsWith("A box") }
        val (a, b, c) = Regex("(\\d+) cm by (\\d+) cm by (\\d+) cm").find(box.prompt)!!.destructured
        assertEquals(a.toLong() * b.toLong() * c.toLong(), box.answer.toLong())
        val money = (0L until 400L).map { Questions.generate(Questions.MEASUREMENT, "3", it) }.first { it.prompt.contains("change") }
        assertTrue(money.answer.toLong() in 5..500, money.toString())
    }

    @Test
    fun matchingHasFourDistinctPairs() {
        for (g in grades) for (seed in 0L until 200L) {
            val q = Questions.generate(Questions.MATCHING, g, seed)
            assertEquals(4, q.pairs.size, "$q")
            assertEquals(4, q.pairs.map { it.first }.toSet().size)
            assertEquals(4, q.pairs.map { it.second }.toSet().size, "one right side per left: $q")
            for ((l, r) in q.pairs) {
                Regex("^(\\d+) ([+×]) (\\d+)$").find(l)?.destructured?.let { (a, op, b) ->
                    assertEquals(if (op == "+") a.toLong() + b.toLong() else a.toLong() * b.toLong(), r.toLong(), l)
                }
            }
        }
    }

    @Test
    fun wordSearchHidesEveryWordOnALine() {
        for (g in grades) for (seed in 0L until 200L) {
            val q = Questions.generate(Questions.WORD_SEARCH, g, seed)
            assertTrue(q.hidden.size >= 2, "$q")
            val n = q.grid.size
            assertTrue(q.grid.all { it.length == n })
            for (w in q.hidden) {
                val found = (0 until n).any { r0 -> (0 until n).any { c0 -> (0 until n).any { r1 -> (0 until n).any { c1 ->
                    Questions.lineWord(q.grid, r0, c0, r1, c1) == w
                } } } }
                assertTrue(found, "$w in ${q.grid}")
            }
        }
        assertEquals(null, Questions.lineWord(listOf("AB", "CD"), 0, 0, 1, 0 + 3))
        assertEquals("AD", Questions.lineWord(listOf("AB", "CD"), 0, 0, 1, 1))
        assertEquals("DA", Questions.lineWord(listOf("AB", "CD"), 1, 1, 0, 0))
    }

    @Test
    fun youngGradesTapAndOlderType() {
        assertTrue(Questions.generate(Questions.ARITHMETIC, "JK", 1).choices.isNotEmpty())
        assertTrue(Questions.generate(Questions.ARITHMETIC, "5", 1).choices.isEmpty())
        assertEquals(listOf("<", "=", ">"), Questions.generate(Questions.FRACTIONS, "5", 1).choices)
    }

    @Test
    fun weightsPickTypes() {
        val only = (0L until 50L).map { Questions.next("3", mapOf("patterns" to 1), it).type }.toSet()
        assertEquals(setOf("patterns"), only)
        val all = (0L until 500L).map { Questions.next("3", emptyMap(), it).type }.toSet()
        assertEquals(Questions.TYPES.toSet(), all)
    }

    @Test
    fun checkComparesNumbers() {
        val q = Questions.generate(Questions.ARITHMETIC, "3", 7)
        assertTrue(q.check(" 0${q.answer} ") || q.answer.startsWith("-"))
        assertTrue(!q.check("${q.answer.toLong() + 1}"))
    }

    @Test
    fun earningRules() {
        val c = EarningConfig(minutesPerCorrect = 2, minSecondsPerQuestion = 3, skipsPerWindow = 2, skipWindowMinutes = 30)
        val t0 = Instant.parse("2026-12-15T10:00:00Z")
        assertEquals(120, EarningRules.credit(c, true, t0, t0.plusSeconds(5), false, 1800))
        assertEquals(0, EarningRules.credit(c, true, t0, t0.plusSeconds(1), false, 1800), "too fast")
        assertEquals(0, EarningRules.credit(c, true, t0, t0.plusSeconds(5), true, 1800), "left the screen")
        assertEquals(0, EarningRules.credit(c, false, t0, t0.plusSeconds(5), false, 1800), "wrong")
        assertEquals(45, EarningRules.credit(c, true, t0, t0.plusSeconds(5), false, 45), "capped")
        val quarter = c.copy(secondsPerCorrectOrNull = 15)
        assertEquals(15, EarningRules.credit(quarter, true, t0, t0.plusSeconds(5), false, 1800), "quarter minute")
        val skips = listOf(t0.minusSeconds(40 * 60), t0.minusSeconds(60))
        assertEquals(1, EarningRules.skipsLeft(c, skips, t0))
    }
}
