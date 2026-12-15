package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/**
 * Market & Vault: drag Canadian coins and bills into the vault until it holds [target] cents.
 * In "change" puzzles the target is what the shopkeeper owes ([paid] − [price]).
 */
data class MarketPuzzle(
    val target: Int,
    /** Denominations offered, in cents, smallest first. */
    val money: List<Int>,
    /** For making change: the price and the amount paid, else 0. */
    val price: Int = 0,
    val paid: Int = 0,
    /** Most pieces allowed (fewest-pieces challenge in grades 7 and 8), or 0 for no limit. */
    val maxPieces: Int = 0,
) {
    val text: String
        get() = if (price > 0) "Price ${cents(price)}, paid ${cents(paid)}: give ${cents(target)} change"
        else "Put ${cents(target)} in the vault" + if (maxPieces > 0) " with at most $maxPieces pieces" else ""

    fun check(pieces: List<Int>) = pieces.sum() == target && (maxPieces == 0 || pieces.size <= maxPieces)

    companion object {
        fun cents(c: Int) = if (c < 100) "${c}¢" else "$" + (c / 100) + "." + (c % 100).toString().padStart(2, '0')

        /** Fewest pieces that make [amount] from [money] (greedy works for Canadian money). */
        fun fewest(amount: Int, money: List<Int>): Int {
            var left = amount
            var n = 0
            for (d in money.sortedDescending()) { n += left / d; left %= d }
            return if (left == 0) n else Int.MAX_VALUE
        }
    }
}

object MarketTemplate {
    const val ID = "money.vault"
    private val COINS = listOf(5, 10, 25, 100, 200)
    private val BILLS = listOf(500, 1000, 2000)

    fun generate(grade: String, seed: Long): MarketPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): MarketPuzzle = when (CurriculumBand.of(grade)) {
        CurriculumBand.EARLY_JK_1 -> {
            // Kindergarten and Grade 1: count small amounts with nickels, dimes and quarters.
            val money = if (grade == "1") listOf(5, 10, 25) else listOf(5, 10)
            MarketPuzzle(5 * r.nextInt(2, if (grade == "1") 11 else 7), money)
        }
        CurriculumBand.PRIMARY_2_3 ->
            if (grade == "3" && r.nextBoolean()) change(r, 50..500, COINS)
            else MarketPuzzle(5 * r.nextInt(5, 61), COINS)
        CurriculumBand.JUNIOR_4_6 ->
            if (r.nextBoolean()) change(r, 100..5000, COINS + BILLS) else MarketPuzzle(5 * r.nextInt(40, 2001), COINS + BILLS)
        CurriculumBand.INTERMEDIATE_7_8 -> {
            val target = 5 * r.nextInt(100, 4001)
            MarketPuzzle(target, COINS + BILLS, maxPieces = MarketPuzzle.fewest(target, COINS + BILLS))
        }
    }

    private fun change(r: Random, prices: IntRange, money: List<Int>): MarketPuzzle {
        val price = 5 * r.nextInt(prices.first / 5, prices.last / 5 + 1)
        // Pay with the next round bill or coin above the price.
        val paid = listOf(100, 200, 500, 1000, 2000, 5000, 10000).first { it > price }
        return MarketPuzzle(paid - price, money, price, paid)
    }
}
