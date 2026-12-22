package io.github.cerothen.themis.domain

import java.io.ByteArrayOutputStream
import java.io.File
import java.nio.ByteBuffer
import java.nio.ByteOrder
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class EnrollmentTest {
    private fun le(n: Int) = ByteBuffer.allocate(n).order(ByteOrder.LITTLE_ENDIAN)

    /** Builds a minimal ZIP-shaped file with a signing block holding [pairs]. */
    private fun apk(pairs: List<Pair<Int, ByteArray>>): File {
        val out = ByteArrayOutputStream()
        out.write(ByteArray(64)) // stand-in for the entries
        val body = ByteArrayOutputStream()
        for ((id, v) in pairs) body.write(le(12).putLong(v.size + 4L).putInt(id).array()).also { body.write(v) }
        val size = body.size() + 24L
        out.write(le(8).putLong(size).array()); out.write(body.toByteArray())
        out.write(le(8).putLong(size).array()); out.write("APK Sig Block 42".toByteArray())
        val cd = out.size()
        out.write(ByteArray(10)) // stand-in central directory
        out.write(le(22).putInt(0x06054b50).putShort(0).putShort(0).putShort(0).putShort(0).putInt(10).putInt(cd).putShort(0).array())
        return File.createTempFile("stamp", ".apk").apply { writeBytes(out.toByteArray()); deleteOnExit() }
    }

    @Test
    fun readsStampedConfig() {
        val cfg = """{"v":2,"server":"https://t.example","token":"abc","ca":"AA:BB"}"""
        val f = apk(listOf(0x7109871a to ByteArray(32), ApkStamp.CONFIG_ID to cfg.toByteArray()))
        val text = ApkStamp.read(f)
        assertEquals(cfg, text)
        val t = EnrollmentTicket.parse(text!!)!!
        assertEquals("https://t.example", t.url)
        assertEquals("AA:BB", t.caFingerprint)
    }

    @Test
    fun unstampedIsNull() {
        assertNull(ApkStamp.read(apk(listOf(0x7109871a to ByteArray(32)))))
        assertNull(EnrollmentTicket.parse("hello"))
        assertNull(EnrollmentTicket.parse("""{"server":"ftp://x","token":"t"}"""))
    }
}
