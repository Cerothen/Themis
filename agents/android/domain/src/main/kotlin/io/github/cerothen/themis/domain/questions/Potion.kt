package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** How amounts are written in a Potion & Beaker puzzle. */
enum class PotionStyle { HALVES, CUPS, FRACTIONS, MILLILITRES, LITRES, RATIO, PERCENT, MIXED_UNITS }

/** A beaker the child can pour again and again: [parts] of the puzzle's unit, of liquid 0 or 1. */
data class Beaker(val parts: Int, val liquid: Int = 0)

/**
 * Potion & Beaker Lab (Set → Run → Observe; Ontario Math B fractions, decimals, ratios and
 * measurement): tap beakers to line up pours, press Pour, and watch the flask fill. It must end
 * exactly on the line ([target] parts) without overflowing [capacity]. In ratio and percent
 * grades the two liquids must also be in [ratio]. [maxPours] (0 = any) asks for few pours.
 * [partSize] is what one part is worth in the style's unit (mL for MILLILITRES, PERCENT and
 * MIXED_UNITS, the denominator for FRACTIONS and LITRES).
 */
data class PotionPuzzle(
    val style: PotionStyle,
    val partSize: Int,
    val capacity: Int,
    val target: Int,
    val beakers: List<Beaker>,
    val ratio: Pair<Int, Int>? = null,
    val maxPours: Int = 0,
    /** Grade 8: the unit each beaker is labelled in (mL, cL or L), for unit conversion. */
    val units: List<String> = emptyList(),
) {
    enum class Outcome { EXACT, UNDER, OVER, OVERFLOW, WRONG_MIX, TOO_MANY_POURS }

    fun total(pours: List<Int>) = pours.sumOf { beakers[it].parts }

    fun check(pours: List<Int>): Outcome {
        val t = total(pours)
        val r = ratio
        return when {
            t > capacity -> Outcome.OVERFLOW
            t > target -> Outcome.OVER
            t < target -> Outcome.UNDER
            r != null && pours.filter { beakers[it].liquid == 0 }.sumOf { beakers[it].parts } * r.second !=
                pours.filter { beakers[it].liquid == 1 }.sumOf { beakers[it].parts } * r.first -> Outcome.WRONG_MIX
            maxPours > 0 && pours.size > maxPours -> Outcome.TOO_MANY_POURS
            else -> Outcome.EXACT
        }
    }

    /** An amount in this puzzle's words: "½", "3 cups", "3/4", "250 mL", "0.25 L". */
    fun label(parts: Int, unit: String? = null): String = when (style) {
        PotionStyle.HALVES -> when (parts) { 1 -> "½"; 2 -> "1 full"; else -> if (parts % 2 == 0) "${parts / 2} full" else "${parts / 2}½" }
        PotionStyle.CUPS, PotionStyle.RATIO -> "$parts cup${if (parts == 1) "" else "s"}"
        PotionStyle.FRACTIONS -> fraction(parts, partSize)
        PotionStyle.LITRES -> decimal(parts.toDouble() / partSize) + " L"
        PotionStyle.MILLILITRES, PotionStyle.PERCENT -> "${parts * partSize} mL"
        PotionStyle.MIXED_UNITS -> {
            val ml = parts * partSize
            when (unit) {
                "L" -> decimal(ml / 1000.0) + " L"
                "cL" -> decimal(ml / 10.0) + " cL"
                else -> "$ml mL"
            }
        }
    }

    companion object {
        fun gcd(a: Int, b: Int): Int = if (b == 0) a else gcd(b, a % b)

        fun fraction(n: Int, d: Int): String {
            if (n % d == 0) return "${n / d}"
            val whole = n / d
            val g = gcd(n % d, d)
            val f = "${(n % d) / g}/${d / g}"
            return if (whole > 0) "$whole $f" else f
        }

        fun decimal(d: Double): String = if (d == d.toLong().toDouble()) d.toLong().toString() else String.format(java.util.Locale.ROOT, "%.3f", d).trimEnd('0').trimEnd('.')

        /** Fewest pours that add up to [target] from [sizes], or null. */
        fun fewest(target: Int, sizes: List<Int>): Int? {
            val best = IntArray(target + 1) { Int.MAX_VALUE }
            best[0] = 0
            for (t in 1..target) for (s in sizes) if (s <= t && best[t - s] != Int.MAX_VALUE) best[t] = minOf(best[t], best[t - s] + 1)
            return best[target].takeIf { it != Int.MAX_VALUE }
        }
    }
}

object PotionTemplate {
    const val ID = "math.potion"

    fun generate(grade: String, seed: Long): PotionPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): PotionPuzzle = when (Grade.of(grade)) {
        Grade.JK -> PotionPuzzle(PotionStyle.HALVES, 2, 2, r.nextInt(1, 3), listOf(Beaker(1), Beaker(2)))
        Grade.SK -> PotionPuzzle(PotionStyle.HALVES, 2, 4, r.nextInt(2, 5), listOf(Beaker(1)))
        Grade.G1 -> few(PotionPuzzle(PotionStyle.CUPS, 1, 12, r.nextInt(3, 11), listOf(Beaker(1), Beaker(2), Beaker(5))))
        Grade.G2 -> few(PotionPuzzle(PotionStyle.FRACTIONS, 4, 12, r.nextInt(3, 13), listOf(Beaker(2), Beaker(1))))
        Grade.G3 -> few(PotionPuzzle(PotionStyle.MILLILITRES, 50, 40, r.nextInt(6, 41), listOf(Beaker(2), Beaker(5), Beaker(10))))
        Grade.G4 -> {
            val sizes = listOf(12, 8, 6, 4, 3).shuffled(r).take(3).sortedDescending()
            var t: Int
            do { t = List(r.nextInt(2, 4)) { sizes[r.nextInt(sizes.size)] }.sum() } while (t > 24)
            PotionPuzzle(PotionStyle.FRACTIONS, 24, 24, t, sizes.map { Beaker(it) })
        }
        Grade.G5 -> few(PotionPuzzle(PotionStyle.LITRES, 20, 60, r.nextInt(4, 61), listOf(Beaker(2), Beaker(5), Beaker(10))))
        Grade.G6 -> {
            val (a, b) = listOf(1 to 2, 2 to 1, 2 to 3, 3 to 2, 1 to 3, 3 to 1).random(r)
            val k = r.nextInt(1, maxOf(2, 12 / (a + b) + 1))
            PotionPuzzle(PotionStyle.RATIO, 1, 12, k * (a + b), listOf(Beaker(1, 0), Beaker(2, 0), Beaker(1, 1), Beaker(2, 1)), ratio = a to b)
        }
        Grade.G7 -> {
            // total mL and percent so the juice is a whole number of 50 mL parts.
            val (total, pct) = listOf(500 to 10, 500 to 20, 500 to 40, 1000 to 25, 1000 to 15, 1000 to 35, 1000 to 50, 500 to 30).random(r)
            val juice = total * pct / 100 / 50
            val parts = total / 50
            PotionPuzzle(PotionStyle.PERCENT, 50, parts + 4, parts, listOf(Beaker(1, 0), Beaker(2, 0), Beaker(2, 1), Beaker(5, 1)), ratio = juice to (parts - juice))
        }
        Grade.G8 -> {
            val sizes = listOf(Beaker(25), Beaker(5), Beaker(15), Beaker(10))
            val units = listOf("L", "cL", "mL", "L")
            few(PotionPuzzle(PotionStyle.MIXED_UNITS, 10, 150, r.nextInt(6, 25) * 5, sizes, units = units))
        }
    }

    /** Asks for the fewest pours plus one. */
    private fun few(p: PotionPuzzle) = p.copy(maxPours = (PotionPuzzle.fewest(p.target, p.beakers.map { it.parts }) ?: 0) + 1)
}
