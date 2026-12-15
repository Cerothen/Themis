package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** A tangram piece placed at whole-unit [x], [y] after [rot] quarter turns clockwise. */
data class Placement(val piece: Int, val rot: Int, val x: Int, val y: Int)

/** One of the four triangles a unit square splits into along its diagonals: q 0 north, 1 east, 2 south, 3 west. */
data class Quarter(val x: Int, val y: Int, val q: Int)

/**
 * Tangram (Ontario Math E1, geometric reasoning; composing shapes): drag the pieces into the
 * silhouette and tap to turn them. The classic set comes from a 4×4 square, so every corner sits
 * on whole units and every edge is straight or at 45°; turning by quarters keeps it that way.
 * Coverage is compared on quarter triangles, which makes the check exact and lets the two large
 * (or small) triangles swap places. Screen coordinates: y grows downward.
 */
data class TangramPuzzle(val pieces: List<Int>, val solution: List<Placement>, val width: Int, val height: Int, val hints: Boolean) {
    val silhouette: Set<Quarter> by lazy { solution.flatMap { Tangram.quarters(it) }.toSet() }

    /** Solved when the placed pieces cover the silhouette exactly, without overlapping. */
    fun check(placed: List<Placement>): Boolean {
        if (placed.size != pieces.size) return false
        val all = placed.flatMap { Tangram.quarters(it) }
        return all.size == silhouette.size && all.toSet() == silhouette
    }
}

object Tangram {
    const val LARGE = 0
    const val MEDIUM = 1
    const val SMALL = 2
    const val SQUARE = 3
    const val PARALLELOGRAM = 4

    val names = listOf("large triangle", "medium triangle", "small triangle", "square", "parallelogram")

    /** Corners of each piece in its own frame (the classic 4×4 square, moved to start at 0). */
    private val shapes: List<List<Pair<Int, Int>>> = listOf(
        listOf(0 to 0, 4 to 0, 2 to 2),
        listOf(2 to 0, 2 to 2, 0 to 2),
        listOf(1 to 0, 1 to 2, 0 to 1),
        listOf(0 to 1, 1 to 0, 2 to 1, 1 to 2),
        listOf(0 to 1, 1 to 0, 3 to 0, 2 to 1),
    )

    /** The corners of a placed piece, in board units. */
    fun corners(p: Placement): List<Pair<Int, Int>> {
        var pts = shapes[p.piece]
        repeat(((p.rot % 4) + 4) % 4) {
            pts = pts.map { (x, y) -> -y to x }
            val mx = pts.minOf { it.first }
            val my = pts.minOf { it.second }
            pts = pts.map { (x, y) -> x - mx to y - my }
        }
        return pts.map { (x, y) -> x + p.x to y + p.y }
    }

    /** The quarter triangles a placed piece covers. */
    fun quarters(p: Placement): List<Quarter> {
        val c = corners(p)
        val out = mutableListOf<Quarter>()
        for (x in c.minOf { it.first } until c.maxOf { it.first }) for (y in c.minOf { it.second } until c.maxOf { it.second }) {
            for (q in 0..3) {
                val (px, py) = when (q) { 0 -> 0.5 to 0.2; 1 -> 0.8 to 0.5; 2 -> 0.5 to 0.8; else -> 0.2 to 0.5 }
                if (inside(c, x + px, y + py)) out += Quarter(x, y, q)
            }
        }
        return out
    }

    /** Point in a convex polygon given in either winding. */
    private fun inside(c: List<Pair<Int, Int>>, px: Double, py: Double): Boolean {
        var sign = 0
        for (i in c.indices) {
            val (ax, ay) = c[i]
            val (bx, by) = c[(i + 1) % c.size]
            val cross = (bx - ax) * (py - ay) - (by - ay) * (px - ax)
            val s = if (cross > 0) 1 else if (cross < 0) -1 else 0
            if (s == 0) continue
            if (sign == 0) sign = s else if (s != sign) return false
        }
        return true
    }

    /** Quarters sharing an edge with [t]. */
    internal fun neighbours(t: Quarter): List<Quarter> = when (t.q) {
        0 -> listOf(Quarter(t.x, t.y - 1, 2), Quarter(t.x, t.y, 1), Quarter(t.x, t.y, 3))
        1 -> listOf(Quarter(t.x + 1, t.y, 3), Quarter(t.x, t.y, 0), Quarter(t.x, t.y, 2))
        2 -> listOf(Quarter(t.x, t.y + 1, 0), Quarter(t.x, t.y, 1), Quarter(t.x, t.y, 3))
        else -> listOf(Quarter(t.x - 1, t.y, 1), Quarter(t.x, t.y, 0), Quarter(t.x, t.y, 2))
    }
}

object TangramTemplate {
    const val ID = "spatial.tangram"

    fun generate(grade: String, seed: Long): TangramPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): TangramPuzzle {
        val g = Grade.of(grade)
        val pieces = when (g) {
            Grade.JK -> listOf(Tangram.LARGE, Tangram.LARGE)
            Grade.SK -> listOf(Tangram.LARGE, Tangram.LARGE, Tangram.MEDIUM)
            Grade.G1, Grade.G2 -> listOf(Tangram.LARGE, Tangram.SQUARE, Tangram.SMALL, Tangram.SMALL)
            Grade.G3, Grade.G4 -> listOf(Tangram.LARGE, Tangram.LARGE, Tangram.MEDIUM, Tangram.SQUARE, Tangram.PARALLELOGRAM)
            else -> listOf(Tangram.LARGE, Tangram.LARGE, Tangram.MEDIUM, Tangram.SMALL, Tangram.SMALL, Tangram.SQUARE, Tangram.PARALLELOGRAM)
        }
        val placed = mutableListOf<Placement>()
        val covered = mutableSetOf<Quarter>()
        for (piece in pieces) {
            var best: Pair<Placement, Int>? = null
            if (placed.isEmpty()) best = Placement(piece, r.nextInt(4), 0, 0) to 0
            var tries = 0
            while (placed.isNotEmpty() && tries++ < 400) {
                val c = Placement(piece, r.nextInt(4), r.nextInt(-4, 8), r.nextInt(-4, 8))
                val qs = Tangram.quarters(c)
                if (qs.any { it in covered }) continue
                // Touch along at least a whole edge, not just a corner.
                if (qs.sumOf { t -> Tangram.neighbours(t).count { it in covered } } < 2) continue
                val all = placed.flatMap { Tangram.corners(it) } + Tangram.corners(c)
                val area = (all.maxOf { it.first } - all.minOf { it.first }) * (all.maxOf { it.second } - all.minOf { it.second })
                // Compact shapes, with a little randomness so they are not always squares.
                val score = area * 4 + r.nextInt(6)
                if (best == null || score < best.second) best = c to score
            }
            val p = best?.first ?: return generate(grade, r)
            placed += p
            covered += Tangram.quarters(p)
        }
        val corners = placed.flatMap { Tangram.corners(it) }
        val mx = corners.minOf { it.first }
        val my = corners.minOf { it.second }
        val solution = placed.map { it.copy(x = it.x - mx, y = it.y - my) }
        val w = corners.maxOf { it.first } - mx
        val h = corners.maxOf { it.second } - my
        return TangramPuzzle(pieces, solution, w, h, hints = g <= Grade.G2)
    }
}
