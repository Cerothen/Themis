package io.github.cerothen.themis.domain

import java.nio.ByteBuffer
import java.nio.ByteOrder

/**
 * What a live view last sent of the screen, and which tiles changed since, so that only those are
 * sent. The format is described in docs/spec/api.md, "Pictures in parts". Not for several threads at once.
 */
class LiveScreen {
    var width = 0
        private set
    var height = 0
        private set
    private var shown = IntArray(0)
    private var spare = IntArray(0)
    private var dirty = BooleanArray(0)
    /** Another size, or nothing sent yet: parts have nothing that they could build on. */
    private var fresh = true
    val empty get() = shown.isEmpty()

    /** Where the pixels of the next picture go, which [take] is then given. */
    fun room(size: Int): IntArray = if (spare.size == size) spare else IntArray(size)

    /** The newest picture, row by row. True when there is something to send. */
    fun take(w: Int, h: Int, pixels: IntArray): Boolean {
        if (w != width || h != height) {
            width = w
            height = h
            dirty = BooleanArray(across(w) * across(h))
            fresh = true
            spare = IntArray(0)
        } else {
            mark(shown, pixels)
            spare = shown
        }
        shown = pixels
        return fresh || dirty.any { it }
    }

    private fun mark(old: IntArray, new: IntArray) {
        val columns = across(width)
        for (y in 0 until height) {
            val row = y / STEP * columns
            for (c in 0 until columns) {
                if (dirty[row + c]) continue
                val end = y * width + minOf((c + 1) * STEP, width)
                for (i in y * width + c * STEP until end) if (old[i] != new[i]) { dirty[row + c] = true; break }
            }
        }
    }

    /** Pixels for a JPEG: the [tiles] in rows, each with a little of what is around it. */
    class Sheet(val width: Int, val height: Int, val pixels: IntArray, val tiles: IntArray)

    /** What changed since [sent], perhaps nothing, or null when a whole picture is needed or not much larger. */
    fun changes(): Sheet? {
        if (fresh || width < CELL || height < CELL) return null
        val tiles = dirty.indices.filter { dirty[it] }.toIntArray()
        if (2 * tiles.size > dirty.size) return null
        val w = minOf(tiles.size, ROW) * CELL
        val sheet = Sheet(w, (tiles.size + ROW - 1) / ROW * CELL, IntArray(w * ((tiles.size + ROW - 1) / ROW * CELL)), tiles)
        val columns = across(width)
        tiles.forEachIndexed { i, t ->
            val x = cellAt(t % columns, width)
            val y = cellAt(t / columns, height)
            for (line in 0 until CELL) shown.copyInto(sheet.pixels, (i / ROW * CELL + line) * w + i % ROW * CELL, (y + line) * width + x, (y + line) * width + x + CELL)
        }
        return sheet
    }

    /** All of the screen as a copy, because [take] uses the memory again. */
    fun whole() = Sheet(width, height, shown.copyOf(), IntArray(0))

    /** What there is now is on its way. If it doesn't arrive, a whole picture must follow. */
    fun sent() {
        dirty.fill(false)
        fresh = false
    }

    companion object {
        /** The side of a tile, and of its place in the JPEG. */
        private const val STEP = 60
        private const val CELL = 64
        /** How many tiles stand in a row of the JPEG at most. */
        private const val ROW = 16

        private fun across(side: Int) = (side + STEP - 1) / STEP
        private fun cellAt(n: Int, side: Int) = (n * STEP - (CELL - STEP) / 2).coerceAtLeast(0).coerceAtMost(side - CELL)

        /** The [number]th message since the whole picture with the CRC-32 [sum]. Without [tiles] it says that nothing changed. */
        fun message(sum: Int, number: Int, w: Int, h: Int, tiles: IntArray, jpeg: ByteArray): ByteArray {
            val b = ByteBuffer.allocate(16 + if (tiles.isEmpty()) 0 else 6 + 2 * tiles.size + jpeg.size).order(ByteOrder.LITTLE_ENDIAN)
            b.put("TIL1".toByteArray()).putInt(sum).putInt(number).putShort(w.toShort()).putShort(h.toShort())
            if (tiles.isNotEmpty()) {
                b.putShort(tiles.size.toShort())
                tiles.forEach { b.putShort(it.toShort()) }
                b.putInt(jpeg.size).put(jpeg)
            }
            return b.array()
        }
    }
}
