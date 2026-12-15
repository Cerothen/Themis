package io.github.cerothen.themis.domain.questions

import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.sin
import kotlin.math.sqrt
import kotlin.random.Random

/** A point in the cannon world, in metres: x to the right, y up, 0 at the ground. */
data class Pt(val x: Double, val y: Double)

/**
 * Cannon & Hoop (Set → Run → Observe; Ontario Math B, C, E and Science forces): pick an angle
 * and a power, press Launch, and watch the ball fly. It scores when it drops through the hoop
 * from above without touching the wall.
 *
 * Controls are discrete so every grade has a solution the generator has proven: [angles] in
 * degrees, [powers] as labels 1..n that map to a launch speed by [speed]. Grades up to 2 use one
 * angle and a power that lands exactly on a number ("power 6 lands on 6"), so the child counts;
 * from grade 3 angle and power both matter; wind from grade 6; coordinates from grade 7.
 */
data class CannonPuzzle(
    val grade: String,
    val launch: Pt,
    val hoop: Pt,
    /** Half the hoop's opening, in metres. */
    val hoopHalf: Double,
    val angles: List<Int>,
    val powers: List<Int>,
    /** Metres per power step for counting grades (speed lands the ball on power × unit); 0 from grade 3. */
    val unit: Double,
    /** A wall between cannon and hoop: its x and height, or null. */
    val wall: Pt?,
    /** Steady wind, m/s² along x (negative blows back toward the cannon). */
    val wind: Double,
    /** Show coordinates (grade 7 and 8) instead of plain distances. */
    val coordinates: Boolean,
    /** One proven (angle, power), for the parent console; never shown to the child. */
    val solution: Pair<Int, Int>,
) {
    enum class Outcome { SCORED, SHORT, LONG, HIT_WALL, RIM }

    data class Shot(val trail: List<Pt>, val outcome: Outcome, val landX: Double)

    /** Launch speed in m/s for a power step. */
    fun speed(power: Int): Double =
        if (unit > 0) sqrt(power * unit * G) // flat ground at 45°: range = v²/g
        else 4.0 + power * 1.0

    /** Flies the ball in steps of [DT] seconds until it lands, hits the wall or scores. */
    fun simulate(angle: Int, power: Int): Shot {
        val a = angle * PI / 180
        val v = speed(power)
        var x = launch.x
        var y = launch.y
        var vx = v * cos(a)
        var vy = v * sin(a)
        val trail = mutableListOf(Pt(x, y))
        var steps = 0
        while (steps++ < 4000) {
            val px = x
            val py = y
            vx += wind * DT
            vy -= G * DT
            x += vx * DT
            y += vy * DT
            trail += Pt(x, y)
            val w = wall
            if (w != null && (px - w.x) * (x - w.x) <= 0 && y <= w.y) return Shot(trail, Outcome.HIT_WALL, x)
            // Crossing the hoop's height going down: in through the opening, or off the rim.
            if (vy < 0 && py >= hoop.y && y < hoop.y) {
                val t = (py - hoop.y) / (py - y)
                val cx = px + (x - px) * t
                if (abs(cx - hoop.x) <= hoopHalf) return Shot(trail, Outcome.SCORED, cx)
                if (abs(cx - hoop.x) <= hoopHalf + RIM) return Shot(trail, Outcome.RIM, cx)
            }
            if (y <= GROUND) {
                return Shot(trail, if (x < hoop.x) Outcome.SHORT else Outcome.LONG, x)
            }
        }
        return Shot(trail, Outcome.LONG, x)
    }

    fun scores(angle: Int, power: Int) = simulate(angle, power).outcome == Outcome.SCORED

    companion object {
        const val G = 9.8
        const val DT = 0.01
        const val RIM = 0.15
        const val GROUND = 0.0
    }
}

/**
 * Per-grade parameters for Cannon & Hoop. Spelled out for all ten grades (see the table in
 * docs/spec/earning.md) so the difficulty curve is easy to read and tune.
 */
data class CannonLevel(
    val angles: List<Int>,
    val powers: IntRange,
    val unit: Double,
    val hoopRange: IntRange,
    val hoopHeight: IntRange,
    val hoopHalf: Double,
    val wall: Boolean,
    val wind: Double,
    val coordinates: Boolean,
) {
    companion object {
        fun of(g: Grade): CannonLevel = when (g) {
            Grade.JK -> CannonLevel(listOf(45), 1..3, 3.0, 1..3, 0..0, 1.2, wall = false, wind = 0.0, coordinates = false)
            Grade.SK -> CannonLevel(listOf(45), 1..5, 2.0, 2..5, 0..0, 0.8, wall = false, wind = 0.0, coordinates = false)
            Grade.G1 -> CannonLevel(listOf(45), 1..10, 1.0, 3..10, 0..0, 0.4, wall = false, wind = 0.0, coordinates = false)
            Grade.G2 -> CannonLevel(listOf(45), 1..10, 2.0, 2..10, 0..0, 0.6, wall = false, wind = 0.0, coordinates = false)
            Grade.G3 -> CannonLevel(listOf(30, 45, 60), 1..12, 0.0, 8..16, 1..2, 0.6, wall = true, wind = 0.0, coordinates = false)
            Grade.G4 -> CannonLevel((20..70 step 10).toList(), 1..14, 0.0, 8..18, 1..3, 0.5, wall = true, wind = 0.0, coordinates = false)
            Grade.G5 -> CannonLevel((15..75 step 5).toList(), 1..16, 0.0, 10..20, 2..5, 0.45, wall = true, wind = 0.0, coordinates = false)
            Grade.G6 -> CannonLevel((15..75 step 5).toList(), 1..16, 0.0, 10..20, 1..5, 0.45, wall = true, wind = 1.0, coordinates = false)
            Grade.G7 -> CannonLevel((10..80 step 5).toList(), 1..18, 0.0, 10..22, 1..6, 0.4, wall = true, wind = 1.5, coordinates = true)
            Grade.G8 -> CannonLevel((10..80 step 5).toList(), 1..20, 0.0, 12..24, 2..7, 0.35, wall = true, wind = 2.0, coordinates = true)
        }
    }
}

object CannonTemplate {
    const val ID = "physics.cannon"

    /** Rounds to half metres, so walls read as plain numbers. */
    private fun half(d: Double) = kotlin.math.round(d * 2) / 2

    fun generate(grade: String, seed: Long): CannonPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): CannonPuzzle {
        val g = Grade.of(grade)
        val lv = CannonLevel.of(g)
        repeat(300) {
            val powers = lv.powers.toList()
            // Counting grades: hoopRange counts power steps, and the basket sits where one lands.
            val n = r.nextInt(lv.hoopRange.first, lv.hoopRange.last + 1)
            val hx = if (lv.unit > 0) n * lv.unit else n.toDouble()
            val hy = r.nextInt(lv.hoopHeight.first, lv.hoopHeight.last + 1).toDouble()
            // Coordinates: the cannon stands left of the y-axis, so some x values are negative.
            val launch = if (lv.coordinates) Pt(-r.nextInt(2, 6).toDouble(), r.nextInt(0, 3).toDouble()) else Pt(0.0, 0.0)
            val hoop = Pt(if (lv.coordinates) launch.x + hx else hx, hy)
            val wall = if (lv.wall && hx >= 6) Pt(half(launch.x + hx * r.nextDouble(0.35, 0.65)), half(hy + r.nextDouble(1.0, 3.5))) else null
            val wind = if (lv.wind > 0) (r.nextInt(-2, 3) * lv.wind / 2) else 0.0
            val p = CannonPuzzle(grade, launch, hoop, lv.hoopHalf, lv.angles, powers, lv.unit, wall, wind, lv.coordinates, 0 to 0)
            val wins = lv.angles.flatMap { a -> powers.map { a to it } }.filter { (a, pw) -> p.scores(a, pw) }
            // Proven solvable, and not so easy that most settings score.
            if (wins.isNotEmpty() && wins.size <= maxOf(1, lv.angles.size * powers.size / 6)) return p.copy(solution = wins[r.nextInt(wins.size)])
        }
        val p = CannonPuzzle(grade, Pt(0.0, 0.0), Pt(5.0, 0.0), 0.6, listOf(45), (1..10).toList(), 1.0, null, 0.0, false, 0 to 0)
        return p.copy(solution = 45 to 5)
    }
}
