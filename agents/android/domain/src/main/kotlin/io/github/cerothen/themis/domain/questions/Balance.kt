package io.github.cerothen.themis.domain.questions

import kotlin.math.abs
import kotlin.random.Random

/**
 * Scale Balancer: `coefficient × ? + constant = total`. The child drags a number weight from
 * [tray] into the box on the left pan; the beam levels when the equation holds.
 */
data class BalancePuzzle(
    val coefficient: Int,
    val constant: Int,
    val total: Int,
    val answer: Int,
    /** Weights offered, shuffled by the seed; contains [answer] once. */
    val tray: List<Int>,
) {
    /** The left side's value with [x] in the box (no weight: the box counts as empty). */
    fun left(x: Int?): Int = coefficient * (x ?: 0) + constant

    /** Beam tilt from -1 (left side up) to 1 (left side down); 0 is balanced. */
    fun tilt(x: Int?): Float {
        val diff = (left(x) - total).toFloat()
        val scale = maxOf(abs(total), abs(left(x)), 1)
        return (diff / scale * 2f).coerceIn(-1f, 1f)
    }

    /** The equation as text, with `?` for the box; also what the learning report shows. */
    val text: String
        get() = buildString {
            if (coefficient != 1) append("$coefficient × ")
            append("?")
            when {
                constant > 0 -> append(" + $constant")
                constant < 0 -> append(" − ${-constant}")
            }
            append(" = $total")
        }
}

object BalanceTemplate {
    const val ID = "math.balance"

    /** Same (grade, seed) always gives the same puzzle. */
    fun generate(grade: String, seed: Long): BalancePuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): BalancePuzzle {
        val (coef, x, c) = when (CurriculumBand.of(grade)) {
            CurriculumBand.EARLY_JK_1 -> {
                val max = if (grade == "1") 10 else 5
                Triple(1, r.nextInt(1, max + 1), r.nextInt(1, max + 1))
            }
            CurriculumBand.PRIMARY_2_3 ->
                if (grade == "3" && r.nextBoolean()) Triple(r.nextInt(2, 6), r.nextInt(1, 11), 0)
                else Triple(1, r.nextInt(1, 51), r.nextInt(1, 51))
            CurriculumBand.JUNIOR_4_6 -> Triple(r.nextInt(2, 11), r.nextInt(1, 13), r.nextInt(0, 31))
            CurriculumBand.INTERMEDIATE_7_8 -> Triple(r.nextInt(2, 13), r.nextInt(-10, 15).let { if (it >= 0) it + 1 else it }, r.nextInt(-30, 31))
        }
        val negatives = CurriculumBand.of(grade) == CurriculumBand.INTERMEDIATE_7_8
        val size = if (CurriculumBand.of(grade) == CurriculumBand.EARLY_JK_1) 4 else 5
        val tray = linkedSetOf(x)
        while (tray.size < size) {
            val d = x + r.nextInt(-5, 6)
            if (d != x && (negatives || d >= 0)) tray += d
        }
        return BalancePuzzle(coef, c, coef * x + c, x, tray.shuffled(r))
    }
}

/**
 * One Scale Balancer round's rules. A wrong weight tips the beam and springs back; the second
 * wrong one ends the round with no credit, so trying every weight never pays. Drops faster than
 * [minGapMs] apart lock the tray for [cooldownMs] (random flinging).
 */
class BalanceRound(
    val puzzle: BalancePuzzle,
    private val maxWrong: Int = 2,
    private val minGapMs: Long = 700,
    private val cooldownMs: Long = 3000,
) {
    enum class Outcome { SOLVED, TRY_AGAIN, FAILED, LOCKED }

    var wrong = 0
        private set
    var lockedUntil = 0L
        private set
    private var lastDrop = Long.MIN_VALUE / 2

    fun locked(nowMs: Long) = nowMs < lockedUntil

    fun drop(x: Int, nowMs: Long): Outcome {
        if (locked(nowMs)) return Outcome.LOCKED
        val fast = nowMs - lastDrop < minGapMs
        lastDrop = nowMs
        if (x == puzzle.answer) return Outcome.SOLVED
        wrong++
        if (wrong >= maxWrong) return Outcome.FAILED
        if (fast) lockedUntil = nowMs + cooldownMs
        return Outcome.TRY_AGAIN
    }
}
