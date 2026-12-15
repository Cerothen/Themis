package io.github.cerothen.themis.domain

import io.github.cerothen.themis.domain.questions.BalanceRound
import io.github.cerothen.themis.domain.questions.BalanceTemplate
import io.github.cerothen.themis.domain.questions.Block
import io.github.cerothen.themis.domain.questions.BotPuzzle
import io.github.cerothen.themis.domain.questions.BotRouterTemplate
import io.github.cerothen.themis.domain.questions.MarketPuzzle
import io.github.cerothen.themis.domain.questions.MarketTemplate
import io.github.cerothen.themis.domain.questions.MirrorLine
import io.github.cerothen.themis.domain.questions.MirrorPuzzle
import io.github.cerothen.themis.domain.questions.MirrorTemplate
import io.github.cerothen.themis.domain.questions.RunGate
import io.github.cerothen.themis.domain.questions.CurriculumBand
import io.github.cerothen.themis.domain.questions.Questions
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class QuestionsTest {
    private val grades = listOf("JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8")

    private val PINNED_CANNON_42 = "Pt(x=18.0, y=1.0) Pt(x=11.0, y=2.5) -0.5 (40, 10)"
    private val PINNED_MATRIX_42 = "MatrixPuzzle(size=3, start=[Cell(x=2, y=0), Cell(x=0, y=2), Cell(x=1, y=0)], target=[Cell(x=2, y=0), Cell(x=0, y=2), Cell(x=2, y=1)], ops=[ROTATE, FLIP_H, FLIP_V], minMoves=2)"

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
    fun balancePuzzles() {
        for (g in grades) for (seed in 0L until 300L) {
            val b = Questions.generate(Questions.BALANCE, g, seed).balance!!
            assertEquals(b.total, b.left(b.answer), "$b")
            assertEquals(0f, b.tilt(b.answer))
            assertTrue(b.tilt(null) != 0f, "empty box must not balance: $b")
            assertEquals(1, b.tray.count { it == b.answer })
            assertEquals(b.tray.size, b.tray.toSet().size)
            if (CurriculumBand.of(g) != CurriculumBand.INTERMEDIATE_7_8) assertTrue(b.tray.all { it >= 0 } && b.constant >= 0, "$b")
            b.tray.filter { it != b.answer }.forEach { assertTrue(b.tilt(it) != 0f, "wrong weight balances: $b") }
        }
        assertEquals(CurriculumBand.JUNIOR_4_6, CurriculumBand.of("5"))
    }

    @Test
    fun seed42IsPinned() {
        // Replays in the parent console depend on this never changing for a given (template, grade, seed).
        val b = BalanceTemplate.generate("5", 42L)
        assertEquals(PINNED_42, b.toString())
        assertEquals(b, BalanceTemplate.generate("5", 42L))
    }

    @Test
    fun botRouterPuzzlesAreSolvable() {
        for (g in grades) for (seed in 0L until 300L) {
            val b = BotRouterTemplate.generate(g, seed)
            assertEquals(BotPuzzle.End.REACHED, b.run(b.solution).end, "$b")
            assertTrue(b.solution.size <= b.maxBlocks)
            assertTrue(b.solution.all { it in b.palette || it == Block.Forward }, "solution uses only palette blocks: $b")
            assertTrue(b.battery != b.start && b.battery !in b.walls && b.start !in b.walls)
            assertEquals(BotPuzzle.End.STOPPED_SHORT, b.run(emptyList()).end)
        }
        assertEquals(BotRouterTemplate.generate("4", 42L), BotRouterTemplate.generate("4", 42L))
        assertEquals(PINNED_BOT_42, BotRouterTemplate.text(BotRouterTemplate.generate("4", 42L).solution))
    }

    @Test
    fun botRunnerCrashesAndRepeats() {
        val p = BotPuzzle(3, io.github.cerothen.themis.domain.questions.Cell(0, 0), io.github.cerothen.themis.domain.questions.Dir.E,
            io.github.cerothen.themis.domain.questions.Cell(2, 1), setOf(io.github.cerothen.themis.domain.questions.Cell(1, 1)), 10, emptyList(), emptyList())
        assertEquals(BotPuzzle.End.REACHED, p.run(listOf(Block.Repeat(2), Block.Forward, Block.Right, Block.Forward)).end)
        assertEquals(BotPuzzle.End.CRASHED, p.run(listOf(Block.Right, Block.Forward, Block.Left, Block.Forward)).end)
        assertEquals(BotPuzzle.End.CRASHED, p.run(listOf(Block.Repeat(3), Block.Forward)).end)
        assertEquals(BotPuzzle.End.TOO_LONG, p.copy(maxBlocks = 2).run(listOf(Block.Forward, Block.Forward, Block.Forward)).end)
        assertEquals("2×F R F", BotRouterTemplate.text(listOf(Block.Repeat(2), Block.Forward, Block.Right, Block.Forward)))
        val gate = RunGate()
        assertEquals(false, gate.mayRun(Long.MIN_VALUE / 2 + 1000))
        assertEquals(false, gate.record(10_000, false))
        assertEquals(false, gate.mayRun(10_500))
        gate.record(20_000, false)
        assertEquals(true, gate.record(30_000, false))
    }

    @Test
    fun mirrorPuzzles() {
        for (g in grades) for (seed in 0L until 300L) {
            val m = MirrorTemplate.generate(g, seed)
            assertTrue(m.pattern.isNotEmpty() && m.pattern.all { m.source(it) }, "$m")
            assertTrue(m.target.all { m.editable(it) }, "target on the child's side: $m")
            assertTrue(m.check(m.target) && !m.check(emptySet()))
        }
        val c = io.github.cerothen.themis.domain.questions.Cell(0, 1)
        assertEquals(setOf(io.github.cerothen.themis.domain.questions.Cell(3, 1)), MirrorPuzzle(4, MirrorLine.VERTICAL, setOf(c)).target)
        assertEquals(setOf(io.github.cerothen.themis.domain.questions.Cell(1, 0)), MirrorPuzzle(4, MirrorLine.DIAGONAL, setOf(c)).target)
        assertEquals(3, MirrorPuzzle(4, MirrorLine.BOTH, setOf(c)).target.size)
        assertEquals(PINNED_MIRROR_42, MirrorTemplate.generate("5", 42L).toString())
    }

    @Test
    fun forgeMatrixAndMapPuzzles() {
        for (g in grades) for (seed in 0L until 300L) {
            val f = io.github.cerothen.themis.domain.questions.WordForgeTemplate.generate(g, seed)
            val left = f.tiles.toMutableList()
            assertTrue(f.word.all { left.remove(it) }, "tiles spell the word: $f")
            val m = io.github.cerothen.themis.domain.questions.MatrixLockTemplate.generate(g, seed)
            assertTrue(m.minMoves >= 1 && !m.check(m.start), "$m")
            assertEquals(m.minMoves, io.github.cerothen.themis.domain.questions.MatrixPuzzle.fewest(m.size, m.start, m.target, m.ops))
            val p = io.github.cerothen.themis.domain.questions.MapPinTemplate.generate(g, seed)
            assertTrue(p.target.x in 0 until p.size && p.target.y in 0 until p.size, "$p")
        }
        val m = io.github.cerothen.themis.domain.questions.MapPuzzle(9, io.github.cerothen.themis.domain.questions.MapStyle.FOUR_QUADRANTS, io.github.cerothen.themis.domain.questions.Cell(0, 0))
        assertEquals("(-4, 4)", m.label(m.target))
        assertEquals("(0, 3)", io.github.cerothen.themis.domain.questions.MapPuzzle(4, io.github.cerothen.themis.domain.questions.MapStyle.QUADRANT_ONE, io.github.cerothen.themis.domain.questions.Cell(0, 0)).let { it.label(it.target) })
        assertEquals("B3", io.github.cerothen.themis.domain.questions.MapPuzzle(4, io.github.cerothen.themis.domain.questions.MapStyle.LETTER_NUMBER, io.github.cerothen.themis.domain.questions.Cell(1, 2)).let { it.label(it.target) })
        assertEquals(PINNED_MATRIX_42, io.github.cerothen.themis.domain.questions.MatrixLockTemplate.generate("5", 42L).toString())
    }

    @Test
    fun gradeControls() {
        val cells = listOf(GameGrade("cannon", "3", enabled = false), GameGrade("balance", "3", weight = 3, levelShift = -1), GameGrade("money", "8", levelShift = 2))
        val w = EarningMix.weights(listOf("cannon", "balance", "money"), emptyMap(), "3", cells)
        assertEquals(mapOf("balance" to 3, "money" to 1), w)
        assertEquals("2", EarningMix.level("balance", "3", cells))
        assertEquals("8", EarningMix.level("money", "8", cells))
        assertEquals(emptyMap(), EarningMix.weights(listOf("cannon"), mapOf("cannon" to 2), "3", cells))
        val q = Questions.next("3", w, 9L) { EarningMix.level(it, "3", cells) }
        assertTrue(q.type != "cannon" && (q.type != "balance" || q.grade == "2"), "$q")
    }

    @Test
    fun circusPuzzles() {
        val Q = "io.github.cerothen.themis.domain.questions"
        for (g in grades) for (seed in 0L until 100L) {
            val p = io.github.cerothen.themis.domain.questions.PotionTemplate.generate(g, seed)
            val sizes = p.beakers.map { it.parts }
            assertTrue(io.github.cerothen.themis.domain.questions.PotionPuzzle.fewest(p.target, sizes) != null && p.target <= p.capacity, "potion reachable: $p")
            val t = io.github.cerothen.themis.domain.questions.TimingTemplate.generate(g, seed)
            assertTrue(t.solutions.isNotEmpty(), "timing solvable: $t")
            val l = io.github.cerothen.themis.domain.questions.LogicTemplate.generate(g, seed)
            assertEquals(1, io.github.cerothen.themis.domain.questions.LogicPuzzle.permutations(l.n).count { l.check(it) }, "unique line-up: $l")
            val b = io.github.cerothen.themis.domain.questions.BoltTemplate.generate(g, seed)
            assertTrue(b.check(b.targets) && b.targets.all { b.inside(it) }, "$b")
            val s = io.github.cerothen.themis.domain.questions.SentenceTemplate.generate(g, seed)
            assertTrue(s.check(s.switches.map { it.answer }) && s.switches.isNotEmpty(), "$s")
            val lab = io.github.cerothen.themis.domain.questions.LabTemplate.generate(g, seed)
            assertTrue(lab.kind.name.isNotEmpty())
        }
        // Potion ratio grades have a mix that works.
        val p6 = io.github.cerothen.themis.domain.questions.PotionTemplate.generate("6", 3L)
        val (a, b2) = p6.ratio!!
        val k = p6.target / (a + b2)
        assertEquals(io.github.cerothen.themis.domain.questions.PotionPuzzle.Outcome.EXACT, p6.check(List(a * k) { 0 } + List(b2 * k) { 2 }))
        assertEquals("3/4", io.github.cerothen.themis.domain.questions.PotionPuzzle.fraction(18, 24))
        assertTrue(Q.isNotEmpty())
    }

    @Test
    fun tracing() {
        for (c in ('A'..'Z') + ('a'..'z')) assertTrue(io.github.cerothen.themis.domain.questions.StrokeFont.glyph(c) != null, "glyph $c")
        for (g in grades) for (seed in 0L until 60L) {
            val t = io.github.cerothen.themis.domain.questions.TracerTemplate.generate(g, seed)
            // Following the path itself passes; a scribble in one corner doesn't.
            val exact = t.strokes.flatMap { s -> s.zipWithNext().flatMap { (a, b) -> (0..4).map { k -> io.github.cerothen.themis.domain.questions.P2(a.x + (b.x - a.x) * k / 4, a.y + (b.y - a.y) * k / 4) } } }
            assertTrue(t.passes(exact), "own path passes: ${t.text}")
            assertTrue(!t.passes(List(50) { io.github.cerothen.themis.domain.questions.P2(0.0, 0.0) }), "scribble fails: ${t.text}")
            // Backwards doesn't count as tracing.
            if (t.checkpoints.size > 3) assertTrue(!t.passes(exact.reversed()), "reversed fails: ${t.text}")
        }
    }

    @Test
    fun cannonPuzzles() {
        for (g in grades) for (seed in 0L until 120L) {
            val c = io.github.cerothen.themis.domain.questions.CannonTemplate.generate(g, seed)
            val (a, p) = c.solution
            assertTrue(a in c.angles && p in c.powers && c.scores(a, p), "proven solution scores: $c")
            assertEquals(c, io.github.cerothen.themis.domain.questions.CannonTemplate.generate(g, seed))
        }
        // Counting grades: power n lands on n units at 45°.
        val c = io.github.cerothen.themis.domain.questions.CannonTemplate.generate("1", 7L)
        val shot = c.simulate(45, 4)
        assertTrue(kotlin.math.abs(shot.landX - 4.0) < 0.3, "lands near 4: ${shot.landX}")
        assertEquals(io.github.cerothen.themis.domain.questions.Grade.G5, io.github.cerothen.themis.domain.questions.Grade.of("5"))
        assertEquals(PINNED_CANNON_42, io.github.cerothen.themis.domain.questions.CannonTemplate.generate("6", 42L).let { "${it.hoop} ${it.wall} ${it.wind} ${it.solution}" })
    }

    @Test
    fun marketPuzzles() {
        for (g in grades) for (seed in 0L until 300L) {
            val m = MarketTemplate.generate(g, seed)
            assertTrue(m.target > 0 && m.target % 5 == 0, "$m")
            assertTrue(MarketPuzzle.fewest(m.target, m.money) != Int.MAX_VALUE, "makeable: $m")
            if (m.price > 0) assertEquals(m.paid - m.price, m.target)
            if (m.maxPieces > 0) assertEquals(m.maxPieces, MarketPuzzle.fewest(m.target, m.money))
        }
        val m = MarketPuzzle(65, listOf(5, 10, 25))
        assertTrue(m.check(listOf(25, 25, 10, 5)))
        assertEquals(false, m.check(listOf(25, 25, 10)))
        assertEquals(false, m.copy(maxPieces = 3).check(listOf(25, 25, 10, 5)))
        assertEquals("$1.05", MarketPuzzle.cents(105))
        assertEquals(PINNED_MONEY_42, MarketTemplate.generate("3", 42L).toString())
    }

    @Test
    fun balanceRoundStopsBruteForce() {
        val b = BalanceTemplate.generate("4", 7L)
        val wrong = b.tray.first { it != b.answer }
        val r = BalanceRound(b)
        assertEquals(BalanceRound.Outcome.TRY_AGAIN, r.drop(wrong, 1_000))
        assertEquals(BalanceRound.Outcome.FAILED, r.drop(wrong, 5_000))
        val fast = BalanceRound(b)
        fast.drop(wrong, 1_000)
        val r2 = BalanceRound(b, maxWrong = 5)
        r2.drop(wrong, 1_000)
        assertEquals(BalanceRound.Outcome.TRY_AGAIN, r2.drop(wrong, 1_200))
        assertEquals(BalanceRound.Outcome.LOCKED, r2.drop(b.answer, 2_000))
        assertEquals(BalanceRound.Outcome.SOLVED, r2.drop(b.answer, 4_500))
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

private const val PINNED_42 = "BalancePuzzle(coefficient=10, constant=16, total=26, answer=1, tray=[4, 1, 3, 5, 6])"
private const val PINNED_BOT_42 = "2×F L F R F"
private const val PINNED_MONEY_42 = "MarketPuzzle(target=265, money=[5, 10, 25, 100, 200], price=0, paid=0, maxPieces=0)"
private const val PINNED_MIRROR_42 = "MirrorPuzzle(size=6, line=DIAGONAL, pattern=[Cell(x=1, y=4), Cell(x=2, y=5), Cell(x=0, y=3), Cell(x=1, y=2)])"
