package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class LiveScreenTest {
    private val w = 1280
    private val h = 790
    private fun picture(vararg changed: Pair<Int, Int>) = IntArray(w * h) { it }.also { p -> changed.forEach { (x, y) -> p[y * w + x] = -1 } }

    @Test
    fun `only the tiles that changed are sent`() {
        val s = LiveScreen()
        assertTrue(s.empty)
        assertTrue(s.take(w, h, picture()))
        assertNull(s.changes(), "begins with a whole picture")
        assertContentEquals(picture(), s.whole().pixels)
        s.sent()
        assertFalse(s.take(w, h, picture()))
        assertEquals(0, assertNotNull(s.changes()).tiles.size)
        // On both sides of the edge between two tiles, and in the last one, which is cut off.
        assertTrue(s.take(w, h, picture(119 to 70, 120 to 70, 1279 to 789)))
        val c = assertNotNull(s.changes())
        assertContentEquals(intArrayOf(23, 24, 307), c.tiles)
        assertEquals(192 to 64, c.width to c.height)
        // Tile 24 begins at 120, 60 and its place shows what begins at 118, 58; the last ends with the screen.
        assertEquals(-1, c.pixels[12 * 192 + 64 + 2])
        assertEquals(58 * w + 118, c.pixels[64])
        assertEquals(-1, c.pixels.last())
    }

    @Test
    fun `changes add up until they are sent`() {
        val s = LiveScreen()
        s.take(w, h, picture()); s.sent()
        s.take(w, h, picture(5 to 5))
        assertTrue(s.take(w, h, picture(100 to 5)))
        assertContentEquals(intArrayOf(0, 1), assertNotNull(s.changes()).tiles)
        assertTrue(s.take(w, h, picture(100 to 5)), "still to be sent")
        s.sent()
        assertFalse(s.take(w, h, picture(100 to 5)))
    }

    @Test
    fun `much that changed or another size needs a whole picture`() {
        val s = LiveScreen()
        s.take(w, h, picture()); s.sent()
        assertTrue(s.take(w, h, IntArray(w * h)))
        assertNull(s.changes())
        s.sent()
        assertTrue(s.take(h, w, IntArray(w * h)))
        assertNull(s.changes())
    }

    @Test
    fun `a message has the bytes the server expects`() {
        assertContentEquals(byteArrayOf(0x54, 0x49, 0x4c, 0x31, 4, 3, 2, 1, 9, 0, 0, 0, 0, 5, 0x16, 3), LiveScreen.message(0x01020304, 9, w, h, IntArray(0), ByteArray(0)))
        assertContentEquals(byteArrayOf(2, 0, 1, 0, 0, 1, 1, 0, 0, 0, 7), LiveScreen.message(0, 1, w, h, intArrayOf(1, 256), byteArrayOf(7)).drop(16).toByteArray())
    }
}
