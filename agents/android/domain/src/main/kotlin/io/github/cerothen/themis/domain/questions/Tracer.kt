package io.github.cerothen.themis.domain.questions

import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.sin
import kotlin.random.Random

/** A point on a tracing path, in letter units: cap height 0 to 1, x to the right, y down. */
data class P2(val x: Double, val y: Double)

/**
 * A procedural stroke font for tracing: every letter is a few polylines and arcs in a box with
 * the cap line at y = 0, the x-height at 0.45, the baseline at 1 and descenders to 1.35. No
 * image assets. Strokes are in writing order and direction.
 */
object StrokeFont {
    private fun l(vararg p: Double) = (p.indices step 2).map { P2(p[it], p[it + 1]) }

    /** Points along an ellipse from [a0] to [a1] degrees (screen angles: 90 is down). */
    private fun arc(cx: Double, cy: Double, rx: Double, ry: Double, a0: Double, a1: Double): List<P2> {
        val n = maxOf(6, (kotlin.math.abs(a1 - a0) / 15).toInt())
        return (0..n).map { i -> val a = (a0 + (a1 - a0) * i / n) * PI / 180; P2(cx + rx * cos(a), cy + ry * sin(a)) }
    }

    private val upper: Map<Char, List<List<P2>>> = mapOf(
        'A' to listOf(l(0.0, 1.0, 0.4, 0.0, 0.8, 1.0), l(0.18, 0.55, 0.62, 0.55)),
        'B' to listOf(l(0.0, 0.0, 0.0, 1.0), l(0.0, 0.0, 0.4, 0.0) + arc(0.4, 0.25, 0.25, 0.25, -90.0, 90.0) + l(0.0, 0.5) + l(0.45, 0.5) + arc(0.45, 0.75, 0.25, 0.25, -90.0, 90.0) + l(0.0, 1.0)),
        'C' to listOf(arc(0.5, 0.5, 0.45, 0.5, -45.0, -315.0)),
        'D' to listOf(l(0.0, 0.0, 0.0, 1.0), l(0.0, 0.0, 0.3, 0.0) + arc(0.3, 0.5, 0.45, 0.5, -90.0, 90.0) + l(0.0, 1.0)),
        'E' to listOf(l(0.7, 0.0, 0.0, 0.0, 0.0, 1.0, 0.7, 1.0), l(0.0, 0.5, 0.55, 0.5)),
        'F' to listOf(l(0.7, 0.0, 0.0, 0.0, 0.0, 1.0), l(0.0, 0.5, 0.55, 0.5)),
        'G' to listOf(arc(0.5, 0.5, 0.45, 0.5, -45.0, -315.0) + l(0.85, 0.55, 0.55, 0.55)),
        'H' to listOf(l(0.0, 0.0, 0.0, 1.0), l(0.7, 0.0, 0.7, 1.0), l(0.0, 0.5, 0.7, 0.5)),
        'I' to listOf(l(0.3, 0.0, 0.3, 1.0), l(0.0, 0.0, 0.6, 0.0), l(0.0, 1.0, 0.6, 1.0)),
        'J' to listOf(l(0.6, 0.0, 0.6, 0.72) + arc(0.32, 0.72, 0.28, 0.28, 0.0, 180.0)),
        'K' to listOf(l(0.0, 0.0, 0.0, 1.0), l(0.7, 0.0, 0.0, 0.55), l(0.22, 0.4, 0.7, 1.0)),
        'L' to listOf(l(0.0, 0.0, 0.0, 1.0, 0.6, 1.0)),
        'M' to listOf(l(0.0, 1.0, 0.0, 0.0, 0.4, 0.6, 0.8, 0.0, 0.8, 1.0)),
        'N' to listOf(l(0.0, 1.0, 0.0, 0.0, 0.7, 1.0, 0.7, 0.0)),
        'O' to listOf(arc(0.45, 0.5, 0.45, 0.5, -90.0, -450.0)),
        'P' to listOf(l(0.0, 1.0, 0.0, 0.0, 0.4, 0.0) + arc(0.4, 0.25, 0.25, 0.25, -90.0, 90.0) + l(0.0, 0.5)),
        'Q' to listOf(arc(0.45, 0.5, 0.45, 0.5, -90.0, -450.0), l(0.55, 0.7, 0.9, 1.05)),
        'R' to listOf(l(0.0, 1.0, 0.0, 0.0, 0.4, 0.0) + arc(0.4, 0.25, 0.25, 0.25, -90.0, 90.0) + l(0.0, 0.5), l(0.3, 0.5, 0.7, 1.0)),
        'S' to listOf(arc(0.4, 0.25, 0.35, 0.25, -30.0, -270.0) + arc(0.4, 0.75, 0.35, 0.25, -90.0, 150.0)),
        'T' to listOf(l(0.0, 0.0, 0.8, 0.0), l(0.4, 0.0, 0.4, 1.0)),
        'U' to listOf(l(0.0, 0.0, 0.0, 0.65) + arc(0.35, 0.65, 0.35, 0.35, 180.0, 0.0) + l(0.7, 0.0)),
        'V' to listOf(l(0.0, 0.0, 0.4, 1.0, 0.8, 0.0)),
        'W' to listOf(l(0.0, 0.0, 0.2, 1.0, 0.45, 0.3, 0.7, 1.0, 0.9, 0.0)),
        'X' to listOf(l(0.0, 0.0, 0.7, 1.0), l(0.7, 0.0, 0.0, 1.0)),
        'Y' to listOf(l(0.0, 0.0, 0.4, 0.5, 0.8, 0.0), l(0.4, 0.5, 0.4, 1.0)),
        'Z' to listOf(l(0.0, 0.0, 0.7, 0.0, 0.0, 1.0, 0.7, 1.0)),
    )

    private fun bowl(cx: Double) = arc(cx, 0.72, 0.27, 0.27, -20.0, -380.0)

    private val lower: Map<Char, List<List<P2>>> = mapOf(
        'a' to listOf(bowl(0.3), l(0.57, 0.45, 0.57, 1.0)),
        'b' to listOf(l(0.0, 0.0, 0.0, 1.0), arc(0.28, 0.72, 0.27, 0.27, 180.0, -180.0)),
        'c' to listOf(arc(0.3, 0.72, 0.27, 0.27, -45.0, -315.0)),
        'd' to listOf(bowl(0.3), l(0.57, 0.0, 0.57, 1.0)),
        'e' to listOf(l(0.05, 0.72, 0.57, 0.72) + arc(0.31, 0.72, 0.27, 0.27, 0.0, -300.0)),
        'f' to listOf(arc(0.45, 0.15, 0.15, 0.15, -10.0, -180.0) + l(0.3, 1.0), l(0.1, 0.45, 0.5, 0.45)),
        'g' to listOf(bowl(0.3), l(0.57, 0.45, 0.57, 1.15) + arc(0.3, 1.15, 0.27, 0.2, 0.0, 160.0)),
        'h' to listOf(l(0.0, 0.0, 0.0, 1.0), arc(0.27, 0.65, 0.27, 0.2, 180.0, 360.0) + l(0.54, 1.0)),
        'i' to listOf(l(0.15, 0.45, 0.15, 1.0), l(0.15, 0.24, 0.15, 0.27)),
        'j' to listOf(l(0.35, 0.45, 0.35, 1.15) + arc(0.15, 1.15, 0.2, 0.2, 0.0, 160.0), l(0.35, 0.24, 0.35, 0.27)),
        'k' to listOf(l(0.0, 0.0, 0.0, 1.0), l(0.45, 0.45, 0.0, 0.75, 0.45, 1.0)),
        'l' to listOf(l(0.1, 0.0, 0.1, 1.0)),
        'm' to listOf(l(0.0, 0.45, 0.0, 1.0), arc(0.2, 0.62, 0.2, 0.17, 180.0, 360.0) + l(0.4, 1.0), arc(0.6, 0.62, 0.2, 0.17, 180.0, 360.0) + l(0.8, 1.0)),
        'n' to listOf(l(0.0, 0.45, 0.0, 1.0), arc(0.25, 0.65, 0.25, 0.2, 180.0, 360.0) + l(0.5, 1.0)),
        'o' to listOf(arc(0.3, 0.72, 0.27, 0.27, -90.0, -450.0)),
        'p' to listOf(l(0.0, 0.45, 0.0, 1.35), arc(0.28, 0.72, 0.27, 0.27, 180.0, -180.0)),
        'q' to listOf(bowl(0.3), l(0.57, 0.45, 0.57, 1.35)),
        'r' to listOf(l(0.0, 0.45, 0.0, 1.0), arc(0.25, 0.65, 0.25, 0.2, 180.0, 300.0)),
        's' to listOf(arc(0.25, 0.58, 0.22, 0.13, -30.0, -270.0) + arc(0.25, 0.85, 0.22, 0.14, -90.0, 150.0)),
        't' to listOf(l(0.2, 0.1, 0.2, 1.0, 0.4, 1.0), l(0.0, 0.45, 0.4, 0.45)),
        'u' to listOf(l(0.0, 0.45, 0.0, 0.8) + arc(0.25, 0.8, 0.25, 0.2, 180.0, 0.0), l(0.5, 0.45, 0.5, 1.0)),
        'v' to listOf(l(0.0, 0.45, 0.27, 1.0, 0.54, 0.45)),
        'w' to listOf(l(0.0, 0.45, 0.18, 1.0, 0.36, 0.6, 0.54, 1.0, 0.72, 0.45)),
        'x' to listOf(l(0.0, 0.45, 0.5, 1.0), l(0.5, 0.45, 0.0, 1.0)),
        'y' to listOf(l(0.0, 0.45, 0.27, 1.0), l(0.54, 0.45, 0.15, 1.35)),
        'z' to listOf(l(0.0, 0.45, 0.5, 0.45, 0.0, 1.0, 0.5, 1.0)),
    )

    fun glyph(c: Char): List<List<P2>>? = upper[c] ?: lower[c]

    /** Lays out [text] left to right; cursive slants it and joins each letter to the next. */
    fun layout(text: String, cursive: Boolean): List<List<P2>> {
        val out = mutableListOf<List<P2>>()
        var x = 0.0
        var prevEnd: P2? = null
        for (ch in text) {
            if (ch == ' ') { x += 0.5; prevEnd = null; continue }
            val g = glyph(ch) ?: continue
            val strokes = g.map { s -> s.map { P2(it.x + x, it.y) } }
            if (cursive) {
                val start = strokes.first().first()
                // A join from the last letter's exit to this letter's entry, like a cursive tail.
                prevEnd?.let { e -> out += listOf(e, P2((e.x + start.x) / 2, maxOf(e.y, start.y) - 0.05), start) }
                prevEnd = strokes.last().last()
            }
            out += strokes
            x += g.flatten().maxOf { it.x } + 0.3
        }
        return if (cursive) out.map { s -> s.map { P2(it.x + (1.0 - it.y) * 0.22, it.y) } } else out
    }
}

/**
 * Glyph & Cursive Tracer (Ontario Language: printing JK to 1, cursive from grade 2 or 3): trace
 * the path with a finger. Checkpoints along each stroke must be hit in order (so direction and
 * stroke order count), and most of the trace must stay near the path.
 */
data class TracePuzzle(val text: String, val cursive: Boolean, val strokes: List<List<P2>>, val tolerance: Double) {
    /** Points to hit, in order, about every 0.15 units along each stroke. */
    val checkpoints: List<P2> by lazy {
        strokes.flatMap { s ->
            val out = mutableListOf(s.first())
            var since = 0.0
            for ((a, b) in s.zipWithNext()) {
                since += hypot(b.x - a.x, b.y - a.y)
                if (since >= 0.15) { out += b; since = 0.0 }
            }
            if (out.last() != s.last()) out += s.last()
            out
        }
    }

    /** How many checkpoints [trace] hits in order. */
    fun progress(trace: List<P2>): Int {
        var i = 0
        for (p in trace) {
            if (i < checkpoints.size && hypot(p.x - checkpoints[i].x, p.y - checkpoints[i].y) <= tolerance) i++
        }
        return i
    }

    /** Share of trace points near the path. */
    fun accuracy(trace: List<P2>): Double {
        if (trace.isEmpty()) return 0.0
        val segs = strokes.flatMap { it.zipWithNext() }
        return trace.count { p -> segs.any { (a, b) -> dist(p, a, b) <= tolerance * 1.5 } || segs.isEmpty() }.toDouble() / trace.size
    }

    fun passes(trace: List<P2>) = progress(trace) == checkpoints.size && accuracy(trace) >= 0.7

    companion object {
        fun dist(p: P2, a: P2, b: P2): Double {
            val dx = b.x - a.x; val dy = b.y - a.y
            val len = dx * dx + dy * dy
            val t = if (len == 0.0) 0.0 else (((p.x - a.x) * dx + (p.y - a.y) * dy) / len).coerceIn(0.0, 1.0)
            return hypot(p.x - (a.x + t * dx), p.y - (a.y + t * dy))
        }
    }
}

object TracerTemplate {
    const val ID = "language.trace"

    fun generate(grade: String, seed: Long): TracePuzzle = generate(grade, Random(seed))

    private fun lines(r: Random): Pair<String, List<List<P2>>> = when (r.nextInt(6)) {
        0 -> "down" to listOf(listOf(P2(0.5, 0.0), P2(0.5, 1.0)))
        1 -> "across" to listOf(listOf(P2(0.0, 0.5), P2(1.4, 0.5)))
        2 -> "slide" to listOf(listOf(P2(0.0, 0.0), P2(1.0, 1.0)))
        3 -> "zigzag" to listOf(listOf(P2(0.0, 1.0), P2(0.35, 0.0), P2(0.7, 1.0), P2(1.05, 0.0), P2(1.4, 1.0)))
        4 -> "wave" to listOf((0..24).map { P2(it * 0.07, 0.5 + 0.35 * sin(it * PI / 6)) })
        else -> "circle" to listOf((0..24).map { P2(0.5 + 0.5 * cos(-PI / 2 - it * PI / 12), 0.5 + 0.5 * sin(-PI / 2 - it * PI / 12)) })
    }

    private fun word(grade: String, r: Random, maxLen: Int): String {
        val pool = (Questions.words[grade].orEmpty() + Questions.words.getValue("SK") + Questions.words.getValue("JK"))
            .filter { w -> w.length <= maxLen && w.all { it in 'a'..'z' } }
        return pool.random(r)
    }

    internal fun generate(grade: String, r: Random): TracePuzzle {
        val g = Grade.of(grade)
        return when (g) {
            Grade.JK -> lines(r).let { (name, s) -> TracePuzzle(name, false, s, 0.2) }
            Grade.SK -> ('A' + r.nextInt(26)).toString().let { TracePuzzle(it, false, StrokeFont.layout(it, false), 0.17) }
            Grade.G1 -> (if (r.nextBoolean()) ('a' + r.nextInt(26)).toString() else word(grade, r, 3)).let { TracePuzzle(it, false, StrokeFont.layout(it, false), 0.15) }
            Grade.G2 -> ('a' + r.nextInt(26)).toString().let { TracePuzzle(it, true, StrokeFont.layout(it, true), 0.15) }
            Grade.G3 -> word(grade, r, 4).let { TracePuzzle(it, true, StrokeFont.layout(it, true), 0.14) }
            Grade.G4, Grade.G5 -> word(grade, r, 6).let { TracePuzzle(it, true, StrokeFont.layout(it, true), 0.13) }
            else -> "${word(grade, r, 5)} ${word("3", r, 4)}".let { TracePuzzle(it, true, StrokeFont.layout(it, true), 0.12) }
        }
    }
}
