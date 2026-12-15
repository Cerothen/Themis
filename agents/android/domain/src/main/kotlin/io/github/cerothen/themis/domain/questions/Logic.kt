package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** A circus performer for the podiums: an animal in a coloured hat, small to big. */
data class Performer(val kind: String, val color: String, val size: Int) {
    fun name(byColor: Boolean) = if (byColor) "the one in the $color hat" else "the $kind"
}

/**
 * A rule about where performers stand. Positions are podium slots counted from 0 at the left; the
 * podiums are laid out like a real one, so each slot is also a place (see [LogicPuzzle.places]):
 * 1st in the middle on the tallest, 2nd to its left, 3rd to its right, then 4th and 5th outside.
 */
sealed class Clue {
    abstract fun holds(pos: Map<Int, Int>): Boolean
    abstract fun text(p: List<Performer>, byColor: Boolean, n: Int): String

    data class At(val a: Int, val at: Int) : Clue() {
        override fun holds(pos: Map<Int, Int>) = pos[a] == at
        override fun text(p: List<Performer>, byColor: Boolean, n: Int) = "${p[a].name(byColor).cap()} wins ${place(at, n)}."
    }
    data class NotAt(val a: Int, val at: Int) : Clue() {
        override fun holds(pos: Map<Int, Int>) = pos[a] != at
        override fun text(p: List<Performer>, byColor: Boolean, n: Int) = "${p[a].name(byColor).cap()} does not win ${place(at, n)}."
    }
    data class LeftOf(val a: Int, val b: Int) : Clue() {
        override fun holds(pos: Map<Int, Int>) = pos.getValue(a) < pos.getValue(b)
        override fun text(p: List<Performer>, byColor: Boolean, n: Int) = "${p[a].name(byColor).cap()} is somewhere left of ${p[b].name(byColor)}."
    }
    data class NextTo(val a: Int, val b: Int) : Clue() {
        override fun holds(pos: Map<Int, Int>) = kotlin.math.abs(pos.getValue(a) - pos.getValue(b)) == 1
        override fun text(p: List<Performer>, byColor: Boolean, n: Int) = "${p[a].name(byColor).cap()} is next to ${p[b].name(byColor)}."
    }
    data class NotNextTo(val a: Int, val b: Int) : Clue() {
        override fun holds(pos: Map<Int, Int>) = kotlin.math.abs(pos.getValue(a) - pos.getValue(b)) != 1
        override fun text(p: List<Performer>, byColor: Boolean, n: Int) = "${p[a].name(byColor).cap()} is not next to ${p[b].name(byColor)}."
    }
    data class Between(val a: Int, val b: Int, val c: Int) : Clue() {
        override fun holds(pos: Map<Int, Int>): Boolean {
            val x = pos.getValue(a); val l = minOf(pos.getValue(b), pos.getValue(c)); val r = maxOf(pos.getValue(b), pos.getValue(c))
            return x in (l + 1) until r
        }
        override fun text(p: List<Performer>, byColor: Boolean, n: Int) = "${p[a].name(byColor).cap()} is between ${p[b].name(byColor)} and ${p[c].name(byColor)}."
    }
    /** JK: the biggest wins 1st place, the next biggest 2nd, and so on. */
    data object BiggestWins : Clue() {
        override fun holds(pos: Map<Int, Int>) = true // checked by LogicPuzzle against sizes
        override fun text(p: List<Performer>, byColor: Boolean, n: Int) = "The biggest wins 1st place, the next biggest 2nd, the smallest ${LogicPuzzle.ordinal(n)}."
    }

    companion object {
        fun place(at: Int, n: Int) = LogicPuzzle.ordinal(LogicPuzzle.places(n)[at]) + " place"
        private fun String.cap() = replaceFirstChar { it.uppercase() }
    }
}

/**
 * Seal & Lion Podiums (Set → Run → Observe; Ontario Math C algebraic reasoning, Language
 * oral/visual clues): drag performers onto podiums, press Show time, and watch each clue light up
 * green or red. Exactly one line-up fits all [clues]; [byColor] names performers by hat colour.
 */
data class LogicPuzzle(val performers: List<Performer>, val clues: List<Clue>, val byColor: Boolean) {
    val n get() = performers.size

    /** [lineup] is performer index per podium. Returns the clue indexes that fail. */
    fun broken(lineup: List<Int?>): List<Int> {
        if (lineup.any { it == null }) return clues.indices.toList()
        val pos = lineup.withIndex().associate { (podium, perf) -> perf!! to podium }
        return clues.indices.filter { i ->
            val c = clues[i]
            if (c is Clue.BiggestWins) {
                val byPlace = lineup.indices.sortedBy { places(n)[it] }.map { performers[lineup[it]!!].size }
                byPlace.zipWithNext().any { (a, b) -> a < b }
            } else !c.holds(pos)
        }
    }

    fun check(lineup: List<Int?>) = lineup.size == n && lineup.toSet().size == n && broken(lineup).isEmpty()

    fun text(i: Int) = clues[i].text(performers, byColor, n)

    companion object {
        /** The place each podium slot stands for, left to right: 2, 1, 3 for three; 4, 2, 1, 3 and 4, 2, 1, 3, 5 for more. */
        fun places(n: Int): List<Int> = when (n) { 1 -> listOf(1); 2 -> listOf(2, 1); 3 -> listOf(2, 1, 3); 4 -> listOf(4, 2, 1, 3); else -> listOf(4, 2, 1, 3, 5) }

        fun ordinal(k: Int) = when (k) { 1 -> "1st"; 2 -> "2nd"; 3 -> "3rd"; else -> "${k}th" }

        fun permutations(n: Int): List<List<Int>> =
            if (n == 0) listOf(emptyList()) else permutations(n - 1).flatMap { p -> (0..p.size).map { i -> p.toMutableList().apply { add(i, n - 1) } } }
    }
}

object LogicTemplate {
    const val ID = "logic.podiums"
    private val KINDS = listOf("seal", "lion", "elephant", "bear", "monkey")
    private val COLORS = listOf("red", "blue", "yellow", "green", "purple")

    fun generate(grade: String, seed: Long): LogicPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): LogicPuzzle {
        val g = Grade.of(grade)
        val n = when (g) { Grade.JK, Grade.SK, Grade.G1, Grade.G2 -> 3; Grade.G3, Grade.G4, Grade.G5 -> 4; else -> 5 }
        val perf = KINDS.shuffled(r).take(n).zip(COLORS.shuffled(r).take(n)).mapIndexed { i, (k, c) -> Performer(k, c, i) }.shuffled(r)
        if (g == Grade.JK) return LogicPuzzle(perf, listOf(Clue.BiggestWins), byColor = false)
        val kinds: List<(Random, List<Int>) -> Clue> = buildList {
            add { rr, sol -> rr.nextInt(n).let { podium -> Clue.At(sol[podium], podium) } }
            if (g >= Grade.G1) add { rr, sol -> pair(rr, n).let { (i, j) -> if (i < j) Clue.LeftOf(sol[i], sol[j]) else Clue.LeftOf(sol[j], sol[i]) } }
            if (g >= Grade.G3) add { rr, sol -> rr.nextInt(n - 1).let { Clue.NextTo(sol[it], sol[it + 1]) } }
            if (g >= Grade.G5) {
                add { rr, sol -> pair(rr, n).let { (i, j) -> if (kotlin.math.abs(i - j) != 1) Clue.NotNextTo(sol[i], sol[j]) else Clue.NotAt(sol[i], (i + 2) % n) } }
                add { rr, sol -> rr.nextInt(1, n - 1).let { m -> Clue.Between(sol[m], sol[rr.nextInt(0, m)], sol[rr.nextInt(m + 1, n)]) } }
                add { rr, sol -> rr.nextInt(n).let { Clue.NotAt(sol[it], (it + 1 + rr.nextInt(n - 1)) % n) } }
            }
        }
        val all = LogicPuzzle.permutations(n)
        repeat(200) {
            val sol = (0 until n).shuffled(r) // sol[podium] = performer
            val clues = mutableListOf<Clue>()
            var tries = 0
            while (tries++ < 60) {
                val c = kinds[r.nextInt(kinds.size)](r, sol)
                if (c in clues) continue
                clues += c
                val fits = all.count { LogicPuzzle(perf, clues, false).broken(it).isEmpty() }
                if (fits == 1) {
                    // Drop clues that aren't needed, keeping the answer unique.
                    for (k in clues.toList()) {
                        val rest = clues - k
                        if (rest.isNotEmpty() && all.count { LogicPuzzle(perf, rest, false).broken(it).isEmpty() } == 1) clues.remove(k)
                    }
                    return LogicPuzzle(perf, clues.shuffled(r), byColor = g >= Grade.G7)
                }
            }
        }
        return LogicPuzzle(perf, listOf(Clue.At(0, 0), Clue.At(1, 1)) + (2 until n).map { Clue.At(it, it) }, byColor = false)
    }

    private fun pair(r: Random, n: Int): Pair<Int, Int> {
        val i = r.nextInt(n)
        var j = r.nextInt(n - 1)
        if (j >= i) j++
        return i to j
    }
}
