package io.github.cerothen.themis.domain.questions

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlin.math.abs
import kotlin.random.Random

/** Number ranges for one grade, from grades.json. */
@Serializable
data class GradeBand(
    val addMax: Int,
    val subMax: Int,
    val mulMax: Int,
    val divMax: Int,
    val fracDen: Int,
    val negatives: Boolean,
    /** 0: missing addend only; 1: one-step equations; 2: two-step equations. */
    val algebra: Int,
    val patternStep: Int,
    val choices: Boolean,
)

@Serializable
private data class GradeFile(val grades: Map<String, GradeBand>)

/**
 * A generated question. [answer] is the canonical answer; when [choices] is not empty the child
 * taps one of them, otherwise types a number.
 */
data class Question(
    val type: String,
    val grade: String,
    val seed: Long,
    val prompt: String,
    val answer: String,
    val choices: List<String>,
) {
    /** Whether [input] is right. Numbers compare by value, so "07" matches "7". */
    fun check(input: String): Boolean {
        val a = input.trim().replace('−', '-')
        if (a.equals(answer, ignoreCase = true)) return true
        val n = a.toLongOrNull() ?: return false
        return n == answer.toLongOrNull()
    }
}

/**
 * Deterministic question generators: the same (type, grade, seed) always gives the same
 * question, so a disputed one can be replayed. See docs/spec/earning.md.
 */
object Questions {
    const val ARITHMETIC = "arithmetic"
    const val MISSING_NUMBER = "missing_number"
    const val PATTERNS = "patterns"
    const val FRACTIONS = "fractions"
    const val WORD_PROBLEMS = "word_problems"
    val TYPES = listOf(ARITHMETIC, MISSING_NUMBER, PATTERNS, FRACTIONS, WORD_PROBLEMS)

    val grades: Map<String, GradeBand> by lazy {
        val text = Questions::class.java.getResourceAsStream("/io/github/cerothen/themis/domain/questions/grades.json")!!.bufferedReader().use { it.readText() }
        Json { ignoreUnknownKeys = true }.decodeFromString(GradeFile.serializer(), text).grades
    }

    fun band(grade: String): GradeBand = grades[grade] ?: grades.getValue("1")

    /** Picks a type by [weights] (type to weight; empty means all equal) and generates a question. */
    fun next(grade: String, weights: Map<String, Int>, seed: Long): Question {
        val pool = TYPES.map { it to (if (weights.isEmpty()) 1 else weights[it] ?: 0) }.filter { it.second > 0 }
            .ifEmpty { listOf(ARITHMETIC to 1) }
        val r = Random(seed)
        var roll = r.nextInt(pool.sumOf { it.second })
        val type = pool.first { (_, w) -> (roll < w).also { roll -= w } }.first
        return generate(type, grade, r.nextLong())
    }

    fun generate(type: String, grade: String, seed: Long): Question {
        val g = band(grade)
        val r = Random(seed)
        val (prompt, answer, kind) = when (type) {
            MISSING_NUMBER -> missing(g, r)
            PATTERNS -> pattern(g, r)
            FRACTIONS -> fraction(g, r)
            WORD_PROBLEMS -> word(g, r)
            else -> arithmetic(g, r)
        }
        val choices = when {
            kind == Kind.COMPARE -> listOf("<", "=", ">")
            g.choices -> numberChoices(answer.toLong(), g.negatives, r)
            else -> emptyList()
        }
        return Question(type, grade, seed, prompt, answer, choices)
    }

    private enum class Kind { NUMBER, COMPARE }
    private data class Made(val prompt: String, val answer: String, val kind: Kind = Kind.NUMBER)

    private fun Random.upTo(max: Int, min: Int = 0) = nextInt(min, maxOf(min, max) + 1)

    private fun ops(g: GradeBand) = buildList {
        add('+')
        if (g.subMax > 0) add('−')
        if (g.mulMax > 0) add('×')
        if (g.divMax > 0) add('÷')
    }

    /** Two operands and the result of [op], within the grade's ranges. */
    private fun operands(op: Char, g: GradeBand, r: Random): Triple<Long, Long, Long> = when (op) {
        '−' -> {
            val a = r.upTo(g.subMax, 1).toLong()
            val b = if (g.negatives) r.upTo(g.subMax).toLong() else r.upTo(a.toInt()).toLong()
            Triple(a, b, a - b)
        }
        '×' -> {
            // No zero factors: "x × 0 = 0" has no single answer.
            val a = r.upTo(g.mulMax, 1).toLong()
            val b = r.upTo(g.mulMax, 1).toLong()
            Triple(a, b, a * b)
        }
        '÷' -> {
            val b = r.upTo(g.divMax, 1).toLong()
            val q = r.upTo(g.divMax).toLong()
            Triple(b * q, b, q)
        }
        else -> {
            val a = r.upTo(g.addMax).toLong()
            val b = r.upTo(g.addMax - a.toInt()).toLong()
            Triple(a, b, a + b)
        }
    }

    private fun arithmetic(g: GradeBand, r: Random): Made {
        val op = ops(g).random(r)
        val (a, b, c) = operands(op, g, r)
        return Made("$a $op $b = ?", c.toString())
    }

    private fun missing(g: GradeBand, r: Random): Made = when (g.algebra) {
        0 -> {
            val (a, b, c) = operands('+', g, r)
            if (r.nextBoolean()) Made("? + $b = $c", a.toString()) else Made("$a + ? = $c", b.toString())
        }
        1 -> {
            val op = ops(g).random(r)
            val (a, b, c) = operands(op, g, r)
            Made("x $op $b = $c\nx = ?", a.toString())
        }
        else -> {
            val m = r.upTo(9, 2).toLong()
            val x = (if (g.negatives) r.upTo(20, -10) else r.upTo(20)).toLong()
            val k = r.upTo(30, 1).toLong()
            if (r.nextBoolean()) Made("${m}x + $k = ${m * x + k}\nx = ?", x.toString())
            else Made("${m}x − $k = ${m * x - k}\nx = ?", x.toString())
        }
    }

    private fun pattern(g: GradeBand, r: Random): Made {
        val step = r.upTo(g.patternStep, 1).toLong().let { if (g.negatives && r.nextBoolean()) -it else it }
        val start = r.upTo(maxOf(10, g.patternStep * 2)).toLong() + if (step < 0) abs(step) * 5 else 0
        val seq = (0 until 5).map { start + it * step }
        val hide = r.upTo(4, 2) // never the first two, so the step can be seen
        val shown = seq.mapIndexed { i, v -> if (i == hide) "?" else v.toString() }
        return Made(shown.joinToString(", "), seq[hide].toString())
    }

    private fun fraction(g: GradeBand, r: Random): Made {
        if (g.fracDen < 2) {
            // Before fractions: compare two whole numbers.
            val a = r.upTo(maxOf(g.addMax, 5)).toLong()
            val b = r.upTo(maxOf(g.addMax, 5)).toLong()
            return Made("$a  ?  $b", sign(a.compareTo(b)), Kind.COMPARE)
        }
        val d1 = r.upTo(g.fracDen, 2)
        val d2 = if (g.fracDen <= 4 || r.nextBoolean()) d1 else r.upTo(g.fracDen, 2)
        val n1 = r.upTo(d1 - 1, 1)
        val n2 = r.upTo(d2 - 1, 1)
        return Made("$n1/$d1  ?  $n2/$d2", sign((n1 * d2).compareTo(n2 * d1)), Kind.COMPARE)
    }

    private fun sign(c: Int) = when { c < 0 -> "<"; c > 0 -> ">"; else -> "=" }

    private val names = listOf("Maya", "Leo", "Aiden", "Priya", "Noah", "Zara", "Sam", "Mei", "Omar", "Chloe", "Jonah", "Ava")
    private val things = listOf("apples", "stickers", "marbles", "books", "cookies", "shells", "pencils", "cards", "blocks", "stamps")

    private fun word(g: GradeBand, r: Random): Made {
        val name = names.random(r)
        val friend = names.filter { it != name }.random(r)
        val thing = things.random(r)
        return when (ops(g).random(r)) {
            '−' -> {
                val (a, b, c) = operands('−', g.copy(negatives = false), r)
                Made("$name has $a $thing and gives $b to $friend. How many $thing does $name have left?", c.toString())
            }
            '×' -> {
                val (a, b, c) = operands('×', g, r)
                Made("$name has $a bags with $b $thing in each bag. How many $thing is that altogether?", c.toString())
            }
            '÷' -> {
                val (a, b, c) = operands('÷', g, r)
                Made("$name shares $a $thing equally among $b friends. How many $thing does each friend get?", c.toString())
            }
            else -> {
                val (a, b, c) = operands('+', g, r)
                Made("$name has $a $thing. $friend gives $name $b more. How many $thing does $name have now?", c.toString())
            }
        }
    }

    private fun numberChoices(answer: Long, negatives: Boolean, r: Random): List<String> {
        val out = linkedSetOf(answer)
        var spread = 1
        while (out.size < 4) {
            val c = answer + r.upTo(spread, -spread)
            if (negatives || c >= 0) out += c
            spread++
        }
        return out.map { it.toString() }.shuffled(r)
    }
}
