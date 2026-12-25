package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class LiveSoundTest {
    private val head = byteArrayOf('S'.code.toByte(), 'N'.code.toByte(), 'D'.code.toByte(), '1'.code.toByte(), 0xC0.toByte(), 0x5D, 0, 0)

    @Test
    fun `samples go out lowest byte first, only as many as were read`() {
        val m = LiveSound().message(shortArrayOf(1, -2, 0x1234, 77), 3, 0)
        assertContentEquals(head + byteArrayOf(1, 0, 0xFE.toByte(), 0xFF.toByte(), 0x34, 0x12), m)
    }

    @Test
    fun `silence is told every two seconds and not sent`() {
        val s = LiveSound()
        val quiet = ShortArray(LiveSound.CHUNK)
        assertContentEquals(head, s.message(quiet, quiet.size, 5_000))
        assertNull(s.message(quiet, quiet.size, 5_100))
        assertEquals(10, assertNotNull(s.message(shortArrayOf(5), 1, 6_000)).size)
        assertNull(s.message(quiet, quiet.size, 7_900))
        assertContentEquals(head, s.message(quiet, quiet.size, 8_000))
    }
}
