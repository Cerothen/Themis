package io.github.cerothen.themis.domain

import kotlinx.serialization.Serializable
import java.time.Duration
import java.time.Instant
import kotlin.random.Random

/**
 * Earning rules for one answered question: a minimum time before an answer counts, no credit if
 * the child left the screen, and never more than the window's cap.
 */
object EarningRules {
    /** Seconds to credit for an answer in [game]. [earnable] comes from [TimeAccount.earnable]. */
    fun credit(profile: EarningProfile, game: String, correct: Boolean, shownAt: Instant, answeredAt: Instant, leftScreen: Boolean, earnable: Long): Long {
        if (!correct || leftScreen) return 0
        if (Duration.between(shownAt, answeredAt).seconds < profile.minSeconds) return 0
        return minOf(profile.creditSeconds(game), earnable).coerceAtLeast(0)
    }

    /** Skips the child has left, given when earlier skips happened. */
    fun skipsLeft(profile: EarningProfile, skips: List<Instant>, now: Instant): Int {
        val since = now.minus(Duration.ofMinutes(profile.skipWindowMinutes.toLong()))
        return (profile.skips - skips.count { it.isAfter(since) }).coerceAtLeast(0)
    }
}

/** One answered puzzle in the earning window [ref]; [ms] counts from when the game was ready. */
@Serializable
data class Answer(val id: String, val childId: String, val ref: String, val passed: Boolean, val ms: Long, val earned: Long)

/**
 * Notices a child who only clicks through: [ANSWERS] answers in a row that took less than [MS]
 * each on average, with at least [WRONG_PCT] percent of them wrong. The same in every agent.
 */
object ClickingThrough {
    private const val ANSWERS = 10
    private const val MS = 5000L
    private const val WRONG_PCT = 65

    private fun guessed(a: List<Answer>) = a.sumOf { it.ms } < MS * a.size && a.count { !it.passed } * 100 >= WRONG_PCT * a.size

    /**
     * The last of [answers] (oldest first) that were only clicked through, or none. Quick answers
     * just before the ones that gave it away belong to them; slow ones don't.
     */
    fun find(answers: List<Answer>): List<Answer> {
        var from = answers.size - ANSWERS
        if (from < 0 || !guessed(answers.drop(from))) return emptyList()
        while (from > 0 && answers[from - 1].ms < MS && guessed(answers.drop(from - 1))) from--
        return answers.drop(from).dropWhile { it.ms >= MS }
    }
}

/** What came up in a child's earning window [ref], oldest first. */
@Serializable
data class Played(val childId: String, val ref: String, val games: List<String>)

/** Picks games from an earning profile. */
object EarningMix {
    val GRADES = listOf("JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8")

    /** The number of a grade (JK = -1, SK = 0). */
    fun number(grade: String): Int = (GRADES.indexOf(grade).takeIf { it >= 0 } ?: 2) - 1
    fun grade(number: Int): String = GRADES[(number + 1).coerceIn(0, GRADES.size - 1)]

    /** [grade] made [offset] grades harder (or easier), kept between JK and 8. */
    fun level(grade: String, offset: Int): String = grade(number(grade) + offset)

    /**
     * The games of [profile] this device can play at the child's grade: those [playable] accepts
     * at the shifted grade.
     */
    fun games(profile: EarningProfile, grade: String, playable: (key: String, grade: String) -> Boolean): List<WeightedGame> =
        profile.games.filter { it.weight > 0 && playable(it.key, level(grade, it.gradeOffset)) }

    /** The game a device falls back on: plain sums, made for every grade and every browser. */
    const val BASIC = "arithmetic"

    /**
     * What to play from the games that can be: not one that just broke down, unless nothing else is
     * left, and [BASIC] when a profile leaves this device with nothing at all.
     */
    fun offer(games: List<WeightedGame>, broken: Set<String>, basicReady: Boolean): List<WeightedGame> {
        val basic = if (basicReady) listOf(WeightedGame(BASIC)) else emptyList()
        return games.filter { it.key !in broken }.ifEmpty { basic.filter { it.key !in broken } }.ifEmpty { games }.ifEmpty { basic }
    }

    /** A child's free-time list on a device: what [runs] there, or [BASIC] when the list has games and none does. */
    fun freeTime(list: List<ArcadeGame>, runs: (key: String) -> Boolean): List<ArcadeGame> =
        list.filter { runs(it.key) }.ifEmpty { if (list.isEmpty()) list else listOf(ArcadeGame(BASIC, "")) }

    /**
     * Gives games that came up lately less weight: the profile's percentage off for each time in
     * [played] (oldest first), down to a tenth, until enough questions came without the game.
     * Weights come back in hundredths. The same in every agent.
     */
    fun varied(profile: EarningProfile, games: List<WeightedGame>, played: List<String>): List<WeightedGame> = games.map { g ->
        var times = 0
        var without = 0
        for (key in played.asReversed()) {
            if (key == g.key) { times++; without = 0 } else if (++without >= profile.repeatForgetAfter) break
        }
        g.copy(weight = g.weight * (100 - profile.repeatPenaltyPct * times).coerceAtLeast(10))
    }

    /** One game, at random by weight, avoiding [last] when there is another. */
    fun pick(games: List<WeightedGame>, random: Random, last: String? = null): WeightedGame? {
        val pool = games.filter { it.key != last }.ifEmpty { games }
        if (pool.isEmpty()) return null
        var n = random.nextInt(pool.sumOf { it.weight })
        for (g in pool) { n -= g.weight; if (n < 0) return g }
        return pool.last()
    }
}
