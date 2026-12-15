package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** A cell on the Bot Router grid, column [x] from the left and row [y] from the top. */
data class Cell(val x: Int, val y: Int) {
    fun step(d: Dir) = Cell(x + d.dx, y + d.dy)
}

/** Headings, clockwise from east. */
enum class Dir(val dx: Int, val dy: Int) {
    E(1, 0), S(0, 1), W(-1, 0), N(0, -1);

    fun right() = entries[(ordinal + 1) % 4]
    fun left() = entries[(ordinal + 3) % 4]
}

/**
 * A program block. [Repeat] is a prefix: it runs the block after it [times] times (grade 2 up,
 * Ontario Math C3 "repetition"). A trailing Repeat does nothing.
 */
sealed interface Block {
    data object Forward : Block
    data object Left : Block
    data object Right : Block
    data class Repeat(val times: Int) : Block
}

/** Bot Router: build a program that drives the robot from [start] to the [battery]. */
data class BotPuzzle(
    val size: Int,
    val start: Cell,
    val facing: Dir,
    val battery: Cell,
    val walls: Set<Cell>,
    /** Most blocks the program may use; forces loops in later bands. */
    val maxBlocks: Int,
    /** Blocks offered in the palette. */
    val palette: List<Block>,
    /** One program that works (never shown; proves the puzzle can be solved). */
    val solution: List<Block>,
) {
    enum class End { REACHED, CRASHED, STOPPED_SHORT, TOO_LONG }

    data class Run(val trail: List<Pair<Cell, Dir>>, val end: End)

    fun inside(c: Cell) = c.x in 0 until size && c.y in 0 until size

    /** Runs [program] step by step; [Run.trail] starts at the start and has one entry per move or turn. */
    fun run(program: List<Block>): Run {
        if (program.size > maxBlocks) return Run(listOf(start to facing), End.TOO_LONG)
        var pos = start
        var dir = facing
        val trail = mutableListOf(pos to dir)
        var i = 0
        while (i < program.size) {
            var times = 1
            var b = program[i]
            if (b is Block.Repeat) {
                times = b.times
                b = program.getOrNull(i + 1) ?: break
                i++
            }
            repeat(times) {
                when (b) {
                    Block.Forward -> {
                        val next = pos.step(dir)
                        if (!inside(next) || next in walls) return Run(trail, End.CRASHED)
                        pos = next
                    }
                    Block.Left -> dir = dir.left()
                    Block.Right -> dir = dir.right()
                    is Block.Repeat -> Unit
                }
                trail += pos to dir
                if (pos == battery) return Run(trail, End.REACHED)
            }
            i++
        }
        return Run(trail, if (pos == battery) End.REACHED else End.STOPPED_SHORT)
    }
}

object BotRouterTemplate {
    const val ID = "code.route"

    fun generate(grade: String, seed: Long): BotPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): BotPuzzle {
        val band = CurriculumBand.of(grade)
        val size = when (band) {
            CurriculumBand.EARLY_JK_1 -> 4
            CurriculumBand.PRIMARY_2_3 -> 5
            CurriculumBand.JUNIOR_4_6 -> 6
            CurriculumBand.INTERMEDIATE_7_8 -> 7
        }
        val turns = when (band) {
            CurriculumBand.EARLY_JK_1 -> if (grade == "1") 1 else 0
            CurriculumBand.PRIMARY_2_3 -> 1
            CurriculumBand.JUNIOR_4_6 -> 2
            CurriculumBand.INTERMEDIATE_7_8 -> 3
        }
        val loops = band != CurriculumBand.EARLY_JK_1
        val maxRepeat = minOf(size - 1, 5)
        while (true) {
            val start = Cell(r.nextInt(size), r.nextInt(size))
            val facing = Dir.entries[r.nextInt(4)]
            // Random path: straight runs joined by [turns] turns, never revisiting a cell.
            val path = mutableListOf(start)
            val program = mutableListOf<Block>()
            var dir = facing
            var ok = true
            for (leg in 0..turns) {
                if (leg > 0) {
                    val turn = if (r.nextBoolean()) Block.Left else Block.Right
                    dir = if (turn == Block.Left) dir.left() else dir.right()
                    program += turn
                }
                val room = generateSequence(path.last().step(dir)) { it.step(dir) }
                    .takeWhile { BotPuzzle(size, start, facing, start, emptySet(), 0, emptyList(), emptyList()).inside(it) && it !in path }
                    .count()
                if (room == 0) { ok = false; break }
                val len = r.nextInt(1, minOf(room, if (loops) maxRepeat else 3) + 1)
                repeat(len) { path += path.last().step(dir) }
                if (loops && len >= 2) program += listOf(Block.Repeat(len), Block.Forward)
                else repeat(len) { program += Block.Forward }
            }
            if (!ok || path.size < 3) continue
            val battery = path.last()
            val free = (0 until size).flatMap { x -> (0 until size).map { y -> Cell(x, y) } }.filter { it !in path }
            val walls = free.shuffled(r).take(size * size / 5).toSet()
            val palette = buildList {
                add(Block.Forward); add(Block.Left); add(Block.Right)
                if (loops) for (n in 2..maxRepeat) add(Block.Repeat(n))
            }
            val slack = if (band.ordinal >= CurriculumBand.JUNIOR_4_6.ordinal) 1 else 4
            val puzzle = BotPuzzle(size, start, facing, battery, walls, program.size + slack, palette, program)
            check(puzzle.run(program).end == BotPuzzle.End.REACHED)
            return puzzle
        }
    }

    /** Compact text of a program for the learning report, e.g. `F F R 3×F`. */
    fun text(program: List<Block>): String = buildList {
        var i = 0
        while (i < program.size) {
            when (val b = program[i]) {
                Block.Forward -> add("F")
                Block.Left -> add("L")
                Block.Right -> add("R")
                is Block.Repeat -> {
                    val next = program.getOrNull(i + 1)
                    add("${b.times}×" + (next?.let { text(listOf(it)) } ?: ""))
                    i++
                }
            }
            i++
        }
    }.joinToString(" ")
}

/**
 * Bot Router round rules: three failed runs end the round with no credit, and a run less than
 * [minGapMs] after the last one is refused (random block mashing).
 */
class RunGate(private val maxFails: Int = 3, private val minGapMs: Long = 1500) {
    var fails = 0
        private set
    private var lastRun = Long.MIN_VALUE / 2

    fun mayRun(nowMs: Long) = nowMs - lastRun >= minGapMs

    /** Records a run; true once the round is lost. */
    fun record(nowMs: Long, reached: Boolean): Boolean {
        lastRun = nowMs
        if (!reached) fails++
        return fails >= maxFails
    }
}
