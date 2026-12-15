package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** How a map grid is labelled. */
enum class MapStyle {
    /** Columns A, B, C…, rows 1, 2, 3… from the top (Gr 1 to 3 map grids). */
    LETTER_NUMBER,
    /** x and y from 0 at the bottom left (Gr 4 to 5, first quadrant). */
    QUADRANT_ONE,
    /** x and y from -n to n (Gr 6 to 8, four quadrants). */
    FOUR_QUADRANTS,
}

/**
 * Map Pin (Ontario Math E, location; Social Studies maps): drop the pin on [target]. Cells are
 * in screen order, x right and y down from the top-left, `0 until size`; [label] gives what the
 * child sees.
 */
data class MapPuzzle(val size: Int, val style: MapStyle, val target: Cell) {
    private val half get() = size / 2

    fun label(c: Cell): String = when (style) {
        MapStyle.LETTER_NUMBER -> "${'A' + c.x}${c.y + 1}"
        MapStyle.QUADRANT_ONE -> "(${c.x}, ${size - 1 - c.y})"
        MapStyle.FOUR_QUADRANTS -> "(${c.x - half}, ${half - c.y})"
    }

    /** Axis labels: one per column (left to right) and one per row (top to bottom). */
    val columns: List<String> get() = (0 until size).map { x -> if (style == MapStyle.LETTER_NUMBER) "${'A' + x}" else if (style == MapStyle.QUADRANT_ONE) "$x" else "${x - half}" }
    val rows: List<String> get() = (0 until size).map { y -> if (style == MapStyle.LETTER_NUMBER) "${y + 1}" else if (style == MapStyle.QUADRANT_ONE) "${size - 1 - y}" else "${half - y}" }

    fun check(c: Cell) = c == target
}

object MapPinTemplate {
    const val ID = "map.grid"

    fun generate(grade: String, seed: Long): MapPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): MapPuzzle {
        val (size, style) = when (grade) {
            "JK", "SK" -> 3 to MapStyle.LETTER_NUMBER
            "1", "2" -> 4 to MapStyle.LETTER_NUMBER
            "3" -> 6 to MapStyle.LETTER_NUMBER
            "4", "5" -> 6 to MapStyle.QUADRANT_ONE
            else -> 9 to MapStyle.FOUR_QUADRANTS // -4..4
        }
        var c: Cell
        do {
            c = Cell(r.nextInt(size), r.nextInt(size))
            // Four quadrants: mostly points off the axes, so both signs matter.
        } while (style == MapStyle.FOUR_QUADRANTS && (c.x == size / 2 || c.y == size / 2) && r.nextInt(4) != 0)
        return MapPuzzle(size, style, c)
    }
}
