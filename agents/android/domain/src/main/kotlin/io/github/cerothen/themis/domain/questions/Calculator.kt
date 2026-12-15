package io.github.cerothen.themis.domain.questions

import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.round
import kotlin.math.sqrt

/**
 * The calculator offered on applied maths games. Keys grow with the grade: none before grade 1,
 * + and − to grade 3, × and ÷ from grade 4, decimals and % from grade 6, then brackets, x², √ and π
 * from grade 7. Games that practise the arithmetic itself don't offer it (see [offered]).
 */
object Calculator {
    /** Games where working out is the point, so no calculator. */
    private val drills = setOf(
        Questions.ARITHMETIC, Questions.MISSING_NUMBER, Questions.PATTERNS, Questions.FRACTIONS, Questions.MATCHING, Questions.BALANCE,
    )
    private val maths = setOf(
        Questions.WORD_PROBLEMS, Questions.MEASUREMENT, Questions.SHAPES, Questions.MONEY, Questions.CANNON, Questions.POTION,
        Questions.TIMING, Questions.BOLTS, Questions.MAP_GRID, "data_bars", "circuit", "tangram",
    )

    fun offered(type: String, grade: String): Boolean = type in maths && type !in drills && keys(grade).isNotEmpty()

    /** Operator and function keys for a grade (digits, clear and = are always there). */
    fun keys(grade: String): List<String> = when (Grade.of(grade)) {
        Grade.JK, Grade.SK -> emptyList()
        Grade.G1, Grade.G2, Grade.G3 -> listOf("+", "−")
        Grade.G4, Grade.G5 -> listOf("+", "−", "×", "÷")
        Grade.G6 -> listOf("+", "−", "×", "÷", ".", "%")
        Grade.G7, Grade.G8 -> listOf("+", "−", "×", "÷", ".", "%", "(", ")", "x²", "√", "π", "±")
    }

    /** Evaluates an expression typed with those keys; null when it isn't complete or divides by zero. */
    fun eval(expr: String): Double? = runCatching { Parser(expr.replace(" ", "")).run() }.getOrNull()?.takeIf { it.isFinite() }

    /** A result for the display: whole numbers without ".0", others to at most 8 places. */
    fun format(v: Double): String {
        if (abs(v - round(v)) < 1e-9 && abs(v) < 1e15) return round(v).toLong().toString()
        return "%.8f".format(java.util.Locale.ROOT, v).trimEnd('0').trimEnd('.')
    }

    private class Parser(val s: String) {
        var i = 0
        fun run(): Double { val v = sum(); require(i == s.length); return v }
        private fun peek() = s.getOrNull(i)
        private fun sum(): Double {
            var v = product()
            while (true) when (peek()) {
                '+' -> { i++; v += product() }
                '−', '-' -> { i++; v -= product() }
                else -> return v
            }
        }
        private fun product(): Double {
            var v = postfix()
            while (true) when (peek()) {
                '×', '*' -> { i++; v *= postfix() }
                '÷', '/' -> { i++; val d = postfix(); require(d != 0.0); v /= d }
                else -> return v
            }
        }
        private fun postfix(): Double {
            var v = unary()
            while (true) when {
                s.startsWith("²", i) -> { i++; v *= v }
                peek() == '%' -> { i++; v /= 100 }
                else -> return v
            }
        }
        private fun unary(): Double = when {
            peek() == '−' || peek() == '-' -> { i++; -unary() }
            peek() == '√' -> { i++; val v = unary(); require(v >= 0); sqrt(v) }
            else -> atom()
        }
        private fun atom(): Double {
            if (peek() == '(') { i++; val v = sum(); require(peek() == ')'); i++; return v }
            if (peek() == 'π') { i++; return PI }
            val start = i
            while (peek()?.let { it.isDigit() || it == '.' } == true) i++
            return s.substring(start, i).toDouble()
        }
    }
}
