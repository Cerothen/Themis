package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** A move on the Matrix Lock: turn a quarter clockwise, or flip left-right or top-bottom. */
enum class MatrixOp { ROTATE, FLIP_H, FLIP_V }

/**
 * Matrix Lock (Ontario Math E, rotations and reflections): turn and flip the [start] pattern
 * with the allowed [ops] until it matches [target]. [minMoves] is the fewest moves that do it;
 * the child gets [maxMoves].
 */
data class MatrixPuzzle(val size: Int, val start: Set<Cell>, val target: Set<Cell>, val ops: List<MatrixOp>, val minMoves: Int) {
    val maxMoves: Int get() = minMoves + 2

    fun apply(op: MatrixOp, cells: Set<Cell>): Set<Cell> = cells.map { c ->
        when (op) {
            MatrixOp.ROTATE -> Cell(size - 1 - c.y, c.x)
            MatrixOp.FLIP_H -> Cell(size - 1 - c.x, c.y)
            MatrixOp.FLIP_V -> Cell(c.x, size - 1 - c.y)
        }
    }.toSet()

    fun check(cells: Set<Cell>) = cells == target

    companion object {
        /** Fewest moves from [from] to [to] with [ops], by breadth-first search (at most 8 shapes). */
        fun fewest(size: Int, from: Set<Cell>, to: Set<Cell>, ops: List<MatrixOp>): Int? {
            val p = MatrixPuzzle(size, from, to, ops, 0)
            var frontier = listOf(from)
            val seen = mutableSetOf(from)
            for (depth in 0..8) {
                if (frontier.any { it == to }) return depth
                frontier = frontier.flatMap { s -> ops.map { p.apply(it, s) } }.filter { seen.add(it) }
                if (frontier.isEmpty()) return null
            }
            return null
        }
    }
}

object MatrixLockTemplate {
    const val ID = "spatial.matrix"

    fun generate(grade: String, seed: Long): MatrixPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): MatrixPuzzle {
        data class Level(val size: Int, val ops: List<MatrixOp>, val moves: IntRange, val cells: IntRange)
        val lv = when (CurriculumBand.of(grade)) {
            CurriculumBand.EARLY_JK_1 -> Level(3, listOf(MatrixOp.FLIP_H), 1..1, 2..3)
            CurriculumBand.PRIMARY_2_3 -> Level(3, listOf(MatrixOp.ROTATE, MatrixOp.FLIP_H), 1..2, 3..4)
            CurriculumBand.JUNIOR_4_6 -> Level(3, MatrixOp.entries, 2..3, 3..5)
            CurriculumBand.INTERMEDIATE_7_8 -> Level(4, MatrixOp.entries, 2..3, 4..7)
        }
        val all = (0 until lv.size).flatMap { y -> (0 until lv.size).map { x -> Cell(x, y) } }
        repeat(200) {
            val start = all.shuffled(r).take(r.nextInt(lv.cells.first, lv.cells.last + 1)).toSet()
            val probe = MatrixPuzzle(lv.size, start, start, lv.ops, 0)
            // Every rotation and flip must look different, so there is only one way to read it.
            val shapes = MatrixOp.entries.map { probe.apply(it, start) } + listOf(probe.apply(MatrixOp.ROTATE, probe.apply(MatrixOp.ROTATE, start)))
            if (shapes.any { it == start }) return@repeat
            var target = start
            repeat(r.nextInt(lv.moves.first, lv.moves.last + 1)) { target = probe.apply(lv.ops[r.nextInt(lv.ops.size)], target) }
            val min = MatrixPuzzle.fewest(lv.size, start, target, lv.ops) ?: return@repeat
            if (min in lv.moves) return MatrixPuzzle(lv.size, start, target, lv.ops, min)
        }
        // Fallback: an L shape flipped once; reached only if the random draws all fail.
        val l = setOf(Cell(0, 0), Cell(0, 1), Cell(0, 2), Cell(1, 2))
        val p = MatrixPuzzle(3, l, l, listOf(MatrixOp.FLIP_H), 1)
        return p.copy(target = p.apply(MatrixOp.FLIP_H, l))
    }
}
