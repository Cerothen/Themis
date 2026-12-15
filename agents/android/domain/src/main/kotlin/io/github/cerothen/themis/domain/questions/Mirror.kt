package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** Where the mirror runs: down the middle, across the middle, corner to corner, or both middles. */
enum class MirrorLine { VERTICAL, HORIZONTAL, DIAGONAL, BOTH }

/**
 * Laser Mirror (Ontario Math E, symmetry and transformations): light the squares that mirror
 * [pattern] across [line]. The child lights squares only on their side ([editable]).
 */
data class MirrorPuzzle(val size: Int, val line: MirrorLine, val pattern: Set<Cell>) {
    private fun v(c: Cell) = Cell(size - 1 - c.x, c.y)
    private fun h(c: Cell) = Cell(c.x, size - 1 - c.y)

    /** Squares that must be lit to finish. */
    val target: Set<Cell>
        get() = when (line) {
            MirrorLine.VERTICAL -> pattern.map(::v).toSet()
            MirrorLine.HORIZONTAL -> pattern.map(::h).toSet()
            MirrorLine.DIAGONAL -> pattern.map { Cell(it.y, it.x) }.toSet()
            MirrorLine.BOTH -> pattern.flatMap { listOf(v(it), h(it), v(h(it))) }.toSet()
        }

    /** The pattern's side of the line. */
    fun source(c: Cell): Boolean = when (line) {
        MirrorLine.VERTICAL -> c.x < size / 2
        MirrorLine.HORIZONTAL -> c.y < size / 2
        MirrorLine.DIAGONAL -> c.y > c.x
        MirrorLine.BOTH -> c.x < size / 2 && c.y < size / 2
    }

    /** Squares the child may light (not the pattern's side, and not on a diagonal mirror). */
    fun editable(c: Cell): Boolean = c.x in 0 until size && c.y in 0 until size && !source(c) && !(line == MirrorLine.DIAGONAL && c.x == c.y)

    fun check(lit: Set<Cell>) = lit == target

    /** Most squares the child may have lit at once: the answer plus a little room to fix mistakes. */
    val maxLit: Int get() = target.size + 3
}

object MirrorTemplate {
    const val ID = "spatial.mirror"

    fun generate(grade: String, seed: Long): MirrorPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): MirrorPuzzle {
        val (size, line, count) = when (CurriculumBand.of(grade)) {
            CurriculumBand.EARLY_JK_1 -> Triple(4, MirrorLine.VERTICAL, if (grade == "1") 3 else 2)
            CurriculumBand.PRIMARY_2_3 -> Triple(6, if (r.nextBoolean()) MirrorLine.VERTICAL else MirrorLine.HORIZONTAL, r.nextInt(3, 6))
            CurriculumBand.JUNIOR_4_6 -> Triple(6, listOf(MirrorLine.VERTICAL, MirrorLine.HORIZONTAL, MirrorLine.DIAGONAL)[r.nextInt(3)], r.nextInt(4, 7))
            CurriculumBand.INTERMEDIATE_7_8 ->
                if (r.nextBoolean()) Triple(8, MirrorLine.BOTH, r.nextInt(3, 6)) else Triple(8, MirrorLine.DIAGONAL, r.nextInt(6, 10))
        }
        val blank = MirrorPuzzle(size, line, emptySet())
        val cells = (0 until size).flatMap { y -> (0 until size).map { x -> Cell(x, y) } }.filter { blank.source(it) }
        return MirrorPuzzle(size, line, cells.shuffled(r).take(count).toSet())
    }
}
