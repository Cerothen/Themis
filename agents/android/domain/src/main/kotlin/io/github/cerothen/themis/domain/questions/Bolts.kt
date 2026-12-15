package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** How bolt clues are given. */
enum class BoltStyle { WORDS, STEPS, QUADRANT_ONE, FOUR_QUADRANTS, TRANSFORM }

/** One missing bolt: what the child reads, and the point it belongs at (math coordinates). */
data class BoltClue(val text: String, val target: Cell)

/**
 * Scaffold Bolts (Set → Run → Observe; Ontario Math E location, movement and transformations):
 * tap points on the scaffold to put bolts in, press Tighten, and watch the beams lock or wobble
 * loose. Points use math coordinates: x right, y up, from [min] to [max] on both axes. Existing
 * bolts and the star are [marks] (label to point).
 */
data class BoltPuzzle(val style: BoltStyle, val min: Int, val max: Int, val marks: List<Pair<String, Cell>>, val clues: List<BoltClue>) {
    val targets get() = clues.map { it.target }.toSet()
    fun check(placed: Set<Cell>) = placed == targets
    fun missing(placed: Set<Cell>) = targets - placed
    fun extra(placed: Set<Cell>) = placed - targets
    fun inside(c: Cell) = c.x in min..max && c.y in min..max
}

object BoltTemplate {
    const val ID = "spatial.bolts"

    fun generate(grade: String, seed: Long): BoltPuzzle = generate(grade, Random(seed))

    private fun cell(r: Random, lo: Int, hi: Int) = Cell(r.nextInt(lo, hi + 1), r.nextInt(lo, hi + 1))

    internal fun generate(grade: String, r: Random): BoltPuzzle {
        val g = Grade.of(grade)
        repeat(200) {
            val p = when (g) {
                Grade.JK, Grade.SK -> {
                    val star = cell(r, 1, 3)
                    val (word, d) = listOf("above" to Cell(0, 1), "below" to Cell(0, -1), "left of" to Cell(-1, 0), "right of" to Cell(1, 0)).random(r)
                    BoltPuzzle(BoltStyle.WORDS, 0, 4, listOf("★" to star), listOf(BoltClue("Put a bolt $word the star", Cell(star.x + d.x, star.y + d.y))))
                }
                Grade.G1, Grade.G2, Grade.G3 -> {
                    val star = cell(r, 1, 4)
                    val n = if (g == Grade.G3) 2 else 1
                    val clues = List(n) {
                        val dx = r.nextInt(-3, 4); val dy = r.nextInt(-3, 4)
                        val h = when { dx > 0 -> "$dx right"; dx < 0 -> "${-dx} left"; else -> "" }
                        val v = when { dy > 0 -> "$dy up"; dy < 0 -> "${-dy} down"; else -> "" }
                        BoltClue("Go ${listOf(h, v).filter { it.isNotEmpty() }.joinToString(" and ")} from the star", Cell(star.x + dx, star.y + dy))
                    }
                    if (clues.any { it.text.endsWith("Go  from the star") || it.target == star }) null
                    else BoltPuzzle(BoltStyle.STEPS, 0, 6, listOf("★" to star), clues)
                }
                Grade.G4, Grade.G5 -> BoltPuzzle(BoltStyle.QUADRANT_ONE, 0, 8, emptyList(),
                    List(if (g == Grade.G4) 2 else 3) { cell(r, 0, 8).let { BoltClue("(${it.x}, ${it.y})", it) } })
                Grade.G6 -> BoltPuzzle(BoltStyle.FOUR_QUADRANTS, -5, 5, emptyList(), List(3) { cell(r, -5, 5).let { BoltClue("(${it.x}, ${it.y})", it) } })
                Grade.G7, Grade.G8 -> {
                    val a = cell(r, -4, 4)
                    val b = cell(r, -4, 4)
                    val tx = r.nextInt(-3, 4); val ty = r.nextInt(-3, 4)
                    val moves = buildList {
                        add(BoltClue("Reflect A in the y-axis", Cell(-a.x, a.y)))
                        add(BoltClue("Reflect B in the x-axis", Cell(b.x, -b.y)))
                        add(BoltClue("Translate A ${if (tx >= 0) "$tx right" else "${-tx} left"} and ${if (ty >= 0) "$ty up" else "${-ty} down"}", Cell(a.x + tx, a.y + ty)))
                        if (g == Grade.G8) add(BoltClue("Rotate B 180° about the origin", Cell(-b.x, -b.y)))
                        if (g == Grade.G8) add(BoltClue("Rotate A 90° clockwise about the origin", Cell(a.y, -a.x)))
                    }.shuffled(r).take(if (g == Grade.G7) 2 else 3)
                    BoltPuzzle(BoltStyle.TRANSFORM, -5, 5, listOf("A" to a, "B" to b), moves)
                }
            }
            if (p != null && p.clues.all { p.inside(it.target) } && p.targets.size == p.clues.size && p.marks.none { it.second in p.targets }) return p
        }
        return BoltPuzzle(BoltStyle.QUADRANT_ONE, 0, 8, emptyList(), listOf(BoltClue("(2, 3)", Cell(2, 3))))
    }
}
