package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** What a Data Bars puzzle asks for. */
enum class BarGoal {
    /** Drag every bar to the value in the table (a pictograph in JK and SK). */
    MATCH,
    /** Set the one free bar so the mean of all bars is [DataBarsPuzzle.goalValue]. */
    MEAN,
    /** Set the one free bar so the median of all bars is [DataBarsPuzzle.goalValue]. */
    MEDIAN,
}

/**
 * Data Bars (Ontario Math D1, data): drag bar heights on a bar graph. [target] is one right set of
 * heights; bars marked [fixed] are already drawn and cannot move. Heights snap to [step] and run
 * from 0 to [max]. Free bars start at 0.
 */
data class DataBarsPuzzle(
    val topic: String,
    val labels: List<String>,
    val icons: List<String>,
    val target: List<Int>,
    val fixed: List<Boolean>,
    val step: Int,
    val max: Int,
    val goal: BarGoal,
    val goalValue: Int = 0,
    /** JK and SK: the table shows pictures instead of numbers. */
    val pictures: Boolean = false,
) {
    val start: List<Int> get() = target.indices.map { if (fixed[it]) target[it] else 0 }

    fun check(h: List<Int>): Boolean {
        if (h.size != target.size || h.any { it < 0 || it > max || it % step != 0 }) return false
        if (h.indices.any { fixed[it] && h[it] != target[it] }) return false
        return when (goal) {
            BarGoal.MATCH -> h == target
            BarGoal.MEAN -> h.sum() == goalValue * h.size
            BarGoal.MEDIAN -> h.sorted()[h.size / 2] == goalValue
        }
    }

    fun text(): String = when (goal) {
        BarGoal.MATCH -> "Make the graph match the table: $topic"
        BarGoal.MEAN -> "Set the last bar so the mean is $goalValue"
        BarGoal.MEDIAN -> "Set the last bar so the median is $goalValue"
    }
}

object DataBarsTemplate {
    const val ID = "data.bars"

    private val topics = listOf(
        "Favourite fruit" to listOf("🍎" to "Apples", "🍌" to "Bananas", "🍇" to "Grapes", "🍊" to "Oranges", "🍓" to "Berries"),
        "Class pets" to listOf("🐶" to "Dogs", "🐱" to "Cats", "🐟" to "Fish", "🐰" to "Rabbits", "🐦" to "Birds"),
        "Weather this month" to listOf("☀️" to "Sunny", "🌧️" to "Rainy", "☁️" to "Cloudy", "❄️" to "Snowy", "🌬️" to "Windy"),
        "Favourite sport" to listOf("⚽" to "Soccer", "🏒" to "Hockey", "🏀" to "Basketball", "⚾" to "Baseball", "🏊" to "Swimming"),
    )

    fun generate(grade: String, seed: Long): DataBarsPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): DataBarsPuzzle {
        val g = Grade.of(grade)
        val (topic, all) = topics[r.nextInt(topics.size)]
        fun pick(n: Int) = all.shuffled(r).take(n)
        fun match(n: Int, step: Int, max: Int, pictures: Boolean = false): DataBarsPuzzle {
            val items = pick(n)
            val values = List(n) { step * (1 + r.nextInt(max / step)) }
            return DataBarsPuzzle(topic, items.map { it.second }, items.map { it.first }, values, List(n) { false }, step, max, BarGoal.MATCH, pictures = pictures)
        }
        return when (g) {
            Grade.JK -> match(2, 1, 5, pictures = true)
            Grade.SK -> match(3, 1, 5, pictures = true)
            Grade.G1 -> match(3, 1, 10)
            Grade.G2 -> match(4, 1, 10)
            Grade.G3 -> match(4, 2, 20)
            Grade.G4 -> match(4, 5, 50)
            Grade.G5 -> if (r.nextBoolean()) match(5, 10, 100) else mean(topic, pick(4), 1, 20, r)
            Grade.G6 -> mean(topic, pick(5), 2, 30, r)
            else -> if (r.nextBoolean()) mean(topic, pick(5), 1, 40, r) else median(topic, pick(5), 1, 40, r)
        }
    }

    /** The others are random; the free last bar is the value that makes the mean whole. */
    private fun mean(topic: String, items: List<Pair<String, String>>, step: Int, max: Int, r: Random): DataBarsPuzzle {
        val n = items.size
        while (true) {
            val others = List(n - 1) { step * (1 + r.nextInt(max / step)) }
            val free = step * (1 + r.nextInt(max / step))
            val total = others.sum() + free
            if (total % n != 0) continue
            return DataBarsPuzzle(topic, items.map { it.second }, items.map { it.first }, others + free, List(n - 1) { true } + false, step, max, BarGoal.MEAN, total / n)
        }
    }

    /** Two fixed bars below the answer and two above, so only the answer gives that median. */
    private fun median(topic: String, items: List<Pair<String, String>>, step: Int, max: Int, r: Random): DataBarsPuzzle {
        val v = step * (3 + r.nextInt(max / step - 5))
        val low = List(2) { step * (1 + r.nextInt(v / step - 1)) }
        val high = List(2) { v + step * (1 + r.nextInt((max - v) / step)) }
        val others = (low + high).shuffled(r)
        return DataBarsPuzzle(topic, items.map { it.second }, items.map { it.first }, others + v, List(4) { true } + false, step, max, BarGoal.MEDIAN, v)
    }
}
