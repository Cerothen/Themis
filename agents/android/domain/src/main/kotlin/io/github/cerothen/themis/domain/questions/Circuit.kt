package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/**
 * Circuit Builder (Ontario Science Gr 6 Electricity, Gr 4 and 9 prep; early grades: making
 * things work): tap wire tiles to turn them a quarter until the wires make one closed loop from
 * the battery through every bulb, then switch on. Cells run row by row, `0 until size*size`. A
 * tile is a mask of the sides it joins: 1 north, 2 east, 4 south, 8 west (0 is empty). The
 * battery and bulbs are fixed.
 */
data class CircuitPuzzle(val size: Int, val solution: List<Int>, val start: List<Int>, val battery: Int, val bulbs: List<Int>) {
    val fixed: Set<Int> get() = (bulbs + battery).toSet()

    /** The loop from the battery as far as the current tiles connect. */
    data class Trace(val path: List<Int>, val closed: Boolean)

    fun trace(tiles: List<Int>): Trace {
        val path = mutableListOf(battery)
        var dir = Wires.sides(tiles[battery]).firstOrNull() ?: return Trace(path, false)
        var cur = battery
        repeat(size * size + 1) {
            val next = Wires.step(cur, dir, size) ?: return Trace(path, false)
            val back = Wires.opposite(dir)
            if (tiles[next] and back == 0) return Trace(path, false)
            if (next == battery) return Trace(path, true)
            path += next
            dir = Wires.sides(tiles[next] and back.inv()).singleOrNull() ?: return Trace(path, false)
            cur = next
        }
        return Trace(path, false)
    }

    /** Lit when the loop is closed and passes through every bulb. */
    fun lit(tiles: List<Int>): Boolean = trace(tiles).let { t -> t.closed && bulbs.all { it in t.path } }
}

/** Wire-tile helpers shared by the generator and the screen. */
object Wires {
    const val N = 1
    const val E = 2
    const val S = 4
    const val W = 8

    fun rotate(mask: Int): Int = ((mask shl 1) or (mask shr 3)) and 15
    fun opposite(side: Int): Int = rotate(rotate(side))
    fun sides(mask: Int): List<Int> = listOf(N, E, S, W).filter { mask and it != 0 }

    fun step(cell: Int, side: Int, size: Int): Int? {
        val x = cell % size
        val y = cell / size
        return when (side) {
            N -> if (y > 0) cell - size else null
            S -> if (y < size - 1) cell + size else null
            E -> if (x < size - 1) cell + 1 else null
            W -> if (x > 0) cell - 1 else null
            else -> null
        }
    }

    fun sideTo(a: Int, b: Int, size: Int): Int = when (b - a) {
        -size -> N
        size -> S
        1 -> E
        else -> W
    }
}

object CircuitTemplate {
    const val ID = "science.circuit"

    fun generate(grade: String, seed: Long): CircuitPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): CircuitPuzzle {
        val g = Grade.of(grade)
        val size = when (g) { Grade.JK, Grade.SK -> 3; Grade.G1, Grade.G2 -> 4; Grade.G3, Grade.G4, Grade.G5 -> 5; else -> 6 }
        val bulbCount = if (g >= Grade.G6) 2 else 1
        val loop = loop(size, if (size == 3) 1 else size * 2, r)
        val solution = MutableList(size * size) { 0 }
        loop.forEachIndexed { i, c ->
            val prev = loop[(i + loop.size - 1) % loop.size]
            val next = loop[(i + 1) % loop.size]
            solution[c] = Wires.sideTo(c, prev, size) or Wires.sideTo(c, next, size)
        }
        val battery = loop[0]
        val bulbs = (1..bulbCount).map { loop[it * loop.size / (bulbCount + 1)] }
        val fixed = (bulbs + battery).toSet()
        val start = solution.toMutableList()
        // Spare wires in the empty cells from grade 3, so not every tile belongs to the loop.
        if (g >= Grade.G3) for (c in start.indices) if (start[c] == 0 && r.nextInt(5) < 3) start[c] = if (r.nextBoolean()) Wires.N or Wires.S else Wires.N or Wires.E
        val movable = loop.filter { it !in fixed }.shuffled(r)
        val scramble = when (g) { Grade.JK -> 2; Grade.SK -> 3; Grade.G1 -> 4; else -> movable.size }
        for (c in movable.take(scramble)) {
            var m = start[c]
            do m = Wires.rotate(m).let { if (r.nextBoolean()) Wires.rotate(it) else it } while (m == start[c])
            start[c] = m
        }
        for (c in start.indices) if (c !in loop) repeat(r.nextInt(4)) { start[c] = Wires.rotate(start[c]) }
        return CircuitPuzzle(size, solution, start, battery, bulbs)
    }

    /** A random simple loop: a rectangle, then edges pushed outward into free 2-cell bays. */
    internal fun loop(size: Int, bumps: Int, r: Random): List<Int> {
        val w = 2 + r.nextInt(size - 1)
        val h = 2 + r.nextInt(size - 1)
        val x0 = r.nextInt(size - w + 1)
        val y0 = r.nextInt(size - h + 1)
        val cyc = mutableListOf<Int>()
        for (x in x0 until x0 + w) cyc += y0 * size + x
        for (y in y0 + 1 until y0 + h) cyc += y * size + x0 + w - 1
        for (x in x0 + w - 2 downTo x0) cyc += (y0 + h - 1) * size + x
        for (y in y0 + h - 2 downTo y0 + 1) cyc += y * size + x0
        repeat(bumps * 4) {
            if (cyc.size >= size * size - 1) return cyc
            val i = r.nextInt(cyc.size)
            val a = cyc[i]
            val b = cyc[(i + 1) % cyc.size]
            val along = Wires.sideTo(a, b, size)
            val out = if (r.nextBoolean()) Wires.rotate(along) else Wires.rotate(Wires.rotate(Wires.rotate(along)))
            val c = Wires.step(a, out, size) ?: return@repeat
            val d = Wires.step(b, out, size) ?: return@repeat
            if (c in cyc || d in cyc) return@repeat
            cyc.addAll(i + 1, listOf(c, d))
        }
        return cyc
    }
}
