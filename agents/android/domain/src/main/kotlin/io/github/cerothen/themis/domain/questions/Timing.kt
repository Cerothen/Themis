package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/**
 * A traffic light on the road: the car reaches it [at] ticks after leaving. It is green at tick
 * [offset] and then every [period] ticks.
 */
data class Signal(val at: Int, val period: Int, val offset: Int = 0, val distance: Double = 0.0) {
    fun green(tick: Int) = tick >= offset && (tick - offset) % period == 0
}

/** How a timing puzzle is told: beats, skip counting, clock times, light cycles, or distance and speed. */
enum class TimingStyle { BEATS, SKIP, CLOCK, CYCLES, RATE }

/**
 * Traffic Timing (Set → Run → Observe; Ontario Math B multiples, C patterns, measurement of
 * time; Gr 6 to 8 d = r × t): choose when the car leaves (1 to [maxStart]); press Go and watch
 * it drive. It must reach every light just as that light is green. [speed] is metres per tick
 * for RATE puzzles; [clockStart] is minutes after midnight at tick 0 with 5 minutes a tick.
 */
data class TimingPuzzle(
    val style: TimingStyle,
    val signals: List<Signal>,
    val maxStart: Int,
    val speed: Double = 1.0,
    val clockStart: Int = 0,
) {
    fun check(start: Int) = start in 1..maxStart && signals.all { it.green(start + it.at) }

    /** The first light the car reaches on red, or null. */
    fun firstRed(start: Int) = signals.sortedBy { it.at }.firstOrNull { !it.green(start + it.at) }

    val solutions: List<Int> get() = (1..maxStart).filter(::check)

    fun clock(tick: Int): String {
        val m = clockStart + tick * 5
        return "${(m / 60 - 1) % 12 + 1}:${(m % 60).toString().padStart(2, '0')}"
    }
}

object TimingTemplate {
    const val ID = "math.timing"

    fun generate(grade: String, seed: Long): TimingPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): TimingPuzzle {
        repeat(500) {
            val p = candidate(Grade.of(grade), r)
            val s = p.solutions
            // Solvable, and not so loose that most starts work.
            if (s.isNotEmpty() && s.size * 3 <= p.maxStart) return p
        }
        return TimingPuzzle(TimingStyle.BEATS, listOf(Signal(0, 1000, 2)), 5)
    }

    private fun periods(r: Random, from: List<Int>, n: Int) = from.shuffled(r).take(n)

    private fun candidate(g: Grade, r: Random): TimingPuzzle = when (g) {
        Grade.JK -> TimingPuzzle(TimingStyle.BEATS, listOf(Signal(0, 1000, r.nextInt(1, 4))), 5)
        Grade.SK -> TimingPuzzle(TimingStyle.BEATS, listOf(Signal(0, 1000, r.nextInt(3, 11))), 12)
        Grade.G1 -> TimingPuzzle(TimingStyle.SKIP, listOf(Signal(r.nextInt(1, 5), listOf(2, 5).random(r))), 20)
        Grade.G2 -> TimingPuzzle(TimingStyle.SKIP, listOf(Signal(r.nextInt(1, 10), listOf(5, 10).random(r))), 30)
        Grade.G3 -> TimingPuzzle(TimingStyle.CLOCK, listOf(Signal(r.nextInt(1, 8), listOf(3, 4, 6).random(r), r.nextInt(0, 3))), 12,
            clockStart = (r.nextInt(7, 17) * 60) + r.nextInt(0, 12) * 5)
        Grade.G4 -> TimingPuzzle(TimingStyle.CYCLES, periods(r, listOf(2, 3, 4, 5, 6), 2).mapIndexed { i, p -> Signal(2 + i * r.nextInt(2, 5), p) }, 30)
        Grade.G5 -> TimingPuzzle(TimingStyle.CYCLES, periods(r, listOf(2, 3, 4, 5, 6), 3).mapIndexed { i, p -> Signal(1 + i * r.nextInt(2, 4), p) }, 60)
        Grade.G6 -> rate(r, listOf(2.0, 3.0, 4.0, 5.0).random(r), 2, 40)
        Grade.G7 -> rate(r, listOf(1.5, 2.5, 3.5, 4.5).random(r), 2, 50)
        Grade.G8 -> {
            val speed = listOf(2.5, 4.0, 7.5).random(r)
            val ats = generateSequence(r.nextInt(2, 5)) { it + r.nextInt(2, 6) }.take(3).toList()
            TimingPuzzle(TimingStyle.RATE, ats.map { Signal(it, listOf(3, 4, 5, 6).random(r), r.nextInt(0, 4), it * speed) }, 60, speed)
        }
    }

    private fun rate(r: Random, speed: Double, n: Int, max: Int): TimingPuzzle {
        val ats = generateSequence(r.nextInt(2, 5)) { it + r.nextInt(2, 6) }.take(n).toList()
        return TimingPuzzle(TimingStyle.RATE, ats.map { Signal(it, listOf(3, 4, 5, 6).random(r), 0, it * speed) }, max, speed)
    }
}
