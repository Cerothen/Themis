package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** Which experiment a Habitat & Force Lab puzzle runs. */
enum class LabKind { FLOAT, FRICTION, CIRCUIT, LEVER }

/** Something to drop in the water tank. */
data class LabThing(val name: String, val floats: Boolean)

/** A surface for the friction ramp, with how strongly it slows the block. */
data class Surface(val name: String, val grip: Double)

/** A circuit branch: its bulb lights when every switch on it is closed. */
data class Branch(val bulb: String, val switches: List<Int>)

/**
 * Habitat & Force Lab (Set → Run → Observe; Ontario Science and Technology: Gr 1 to 2 materials
 * and sink or float, Gr 3 forces and friction, Gr 4 to 6 electricity, Gr 5 and 8 levers and
 * mechanical advantage): set the switches or sliders, press Run, and watch the experiment.
 * Only the fields for [kind] are used.
 */
data class LabPuzzle(
    val kind: LabKind,
    // FLOAT: predict which things float.
    val things: List<LabThing> = emptyList(),
    // FRICTION: push strength 1..10 on a surface; the block slides push × 2 ÷ grip metres.
    val surfaces: List<Surface> = emptyList(),
    val fixedSurface: Int? = null,
    val zone: Pair<Double, Double> = 0.0 to 0.0,
    // CIRCUIT: switches to close so exactly the [lit] bulbs glow.
    val switchCount: Int = 0,
    val branches: List<Branch> = emptyList(),
    val lit: Set<String> = emptySet(),
    // LEVER: a load on the left at [loadAt] (negative), balance it with one of [weights] at a
    // position 1..[arm] on the right; or for [fulcrumMode], move the fulcrum on a fixed bar.
    val load: Int = 0,
    val loadAt: Int = 0,
    val weights: List<Int> = emptyList(),
    val arm: Int = 0,
    val fulcrumMode: Boolean = false,
    val barLength: Int = 0,
    val effort: Int = 0,
) {
    fun slide(surface: Int, push: Int) = push * 2.0 / surfaces[surface].grip

    fun frictionOk(surface: Int, push: Int) = (fixedSurface == null || surface == fixedSurface) && slide(surface, push).let { it >= zone.first && it <= zone.second }

    fun glowing(closed: Set<Int>) = branches.filter { b -> b.switches.all { it in closed } }.map { it.bulb }.toSet()

    fun circuitOk(closed: Set<Int>) = glowing(closed) == lit

    fun floatOk(guessFloats: Set<Int>) = guessFloats == things.indices.filter { things[it].floats }.toSet()

    /** Torque left vs right: equal is balanced. */
    fun leverOk(weightIdx: Int, at: Int) = load * -loadAt == weights[weightIdx] * at

    /** Fulcrum mode: bar from 0 to [barLength], load at 0, effort at the far end; fulcrum at f. */
    fun fulcrumOk(f: Int) = f in 1 until barLength && load * f == effort * (barLength - f)
}

object LabTemplate {
    const val ID = "science.lab"
    private val FLOATERS = listOf("leaf", "cork", "rubber duck", "apple", "wooden block", "feather", "plastic bottle", "ice cube", "sponge")
    private val SINKERS = listOf("rock", "coin", "key", "marble", "spoon", "nail", "paper clip", "ring")
    private val SURFACES = listOf(Surface("ice", 0.5), Surface("wood", 1.0), Surface("carpet", 2.0))

    fun generate(grade: String, seed: Long): LabPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): LabPuzzle = when (val g = Grade.of(grade)) {
        Grade.JK, Grade.SK, Grade.G1 -> {
            val n = when (g) { Grade.JK -> 2; Grade.SK -> 3; else -> 4 }
            val f = r.nextInt(1, n)
            LabPuzzle(LabKind.FLOAT, things = (FLOATERS.shuffled(r).take(f).map { LabThing(it, true) } + SINKERS.shuffled(r).take(n - f).map { LabThing(it, false) }).shuffled(r))
        }
        Grade.G2, Grade.G3 -> {
            val s = r.nextInt(SURFACES.size)
            val push = r.nextInt(2, 11)
            val d = push * 2.0 / SURFACES[s].grip
            LabPuzzle(LabKind.FRICTION, surfaces = SURFACES, fixedSurface = if (g == Grade.G2) s else null, zone = (d - 0.5) to (d + 0.5))
        }
        Grade.G4, Grade.G6 -> {
            val sw = if (g == Grade.G4) 3 else 5
            val bulbs = listOf("red", "green", "blue")
            val branches = bulbs.mapIndexed { i, b -> Branch(b, (0 until sw).shuffled(r).take(if (g == Grade.G4) 1 else 2).sorted()) }
            var lit: Set<String>
            do { lit = bulbs.filter { r.nextBoolean() }.toSet() } while (lit.isEmpty() || !solvable(sw, branches, lit))
            LabPuzzle(LabKind.CIRCUIT, switchCount = sw, branches = branches, lit = lit)
        }
        Grade.G5, Grade.G7 -> {
            val weights = listOf(1, 2, 3, 4, 5, 6).shuffled(r).take(if (g == Grade.G5) 1 else 3).sorted()
            val arm = 6
            var load: Int; var loadAt: Int
            do {
                load = r.nextInt(1, 10); loadAt = -r.nextInt(1, 6)
            } while (weights.none { w -> (1..arm).any { load * -loadAt == w * it } })
            LabPuzzle(LabKind.LEVER, load = load, loadAt = loadAt, weights = weights, arm = arm)
        }
        Grade.G8 -> {
            val bar = 10
            var f: Int; var load: Int; var effort: Int
            do {
                f = r.nextInt(1, 5); effort = r.nextInt(1, 10) * 50; load = effort * (bar - f) / f
            } while (load * f != effort * (bar - f) || load > 2000)
            LabPuzzle(LabKind.LEVER, load = load, effort = effort, fulcrumMode = true, barLength = bar)
        }
    }

    private fun solvable(sw: Int, branches: List<Branch>, lit: Set<String>) =
        (0 until (1 shl sw)).any { m -> LabPuzzle(LabKind.CIRCUIT, branches = branches, lit = lit).circuitOk((0 until sw).filter { m shr it and 1 == 1 }.toSet()) }
}
