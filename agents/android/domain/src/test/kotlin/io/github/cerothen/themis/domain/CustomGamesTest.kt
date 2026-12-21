package io.github.cerothen.themis.domain

import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.CustomReward
import io.github.cerothen.themis.domain.games.PackageException
import io.github.cerothen.themis.domain.games.TarPackage
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows
import java.io.ByteArrayOutputStream
import java.time.Instant

class CustomGamesTest {
    /** A minimal ustar writer for tests. */
    private fun tar(vararg files: Pair<String, String>, type: Char = '0', longName: String? = null): ByteArray {
        val out = ByteArrayOutputStream()
        fun entry(name: String, body: ByteArray, t: Char) {
            val h = ByteArray(512)
            name.toByteArray().copyInto(h, 0)
            "0000644".toByteArray().copyInto(h, 100)
            "%011o".format(body.size).toByteArray().copyInto(h, 124)
            "%011o".format(0).toByteArray().copyInto(h, 136)
            h[156] = t.code.toByte()
            "ustar".toByteArray().copyInto(h, 257)
            "00".toByteArray().copyInto(h, 263)
            "        ".toByteArray().copyInto(h, 148)
            val sum = h.sumOf { it.toInt() and 0xff }
            "%06o".format(sum).toByteArray().copyInto(h, 148)
            out.write(h)
            out.write(body)
            out.write(ByteArray((512 - body.size % 512) % 512))
        }
        if (longName != null) entry("././@LongLink", (longName + "\u0000").toByteArray(), 'L')
        files.forEachIndexed { i, (n, b) -> entry(n, b.toByteArray(), if (i == files.size - 1) type else '0') }
        out.write(ByteArray(1024))
        return out.toByteArray()
    }

    @Test
    fun unpacksAndStripsWrapper() {
        val files = TarPackage.unpack(tar("g/manifest.json" to "{}", "g/index.html" to "<p>", "g/assets/a.svg" to "<svg/>", "g/._junk" to "x"))
        assertEquals(listOf("manifest.json", "index.html", "assets/a.svg"), files.map { it.first })
        assertEquals("<svg/>", String(files[2].second))
    }

    @Test
    fun refusesUnsafeArchives() {
        assertThrows<PackageException> { TarPackage.unpack(tar("manifest.json" to "{}", "index.html" to "x", "../evil" to "x")) }
        assertThrows<PackageException> { TarPackage.unpack(tar("manifest.json" to "{}", "index.html" to "x", "/etc/x" to "x")) }
        assertThrows<PackageException> { TarPackage.unpack(tar("manifest.json" to "{}", "index.html" to "x", "link" to "", type = '2')) }
        assertThrows<PackageException> { TarPackage.unpack(tar("manifest.json" to "{}")) }
        assertThrows<PackageException> { TarPackage.unpack(tar("manifest.json" to "{}", "index.html" to "x", "big" to "x".repeat(2000)), maxUnpacked = 1000) }
        assertThrows<PackageException> { TarPackage.unpack(tar("manifest.json" to "{}", "index.html" to "x", "x" to "", longName = "a/../../b")) }
    }

    @Test
    fun hashAndGrades() {
        assertEquals("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", TarPackage.sha256("abc".toByteArray()))
        val p = CustomPackage("custom:g", "g", "1", "h", supportedGrades = listOf("JK", "G3"))
        assertTrue(p.supports("JK"))
        assertTrue(p.supports("3"))
        assertFalse(p.supports("4"))
    }

    @Test
    fun rewardNeedsMinSeconds() {
        val t0 = Instant.parse("2026-12-15T10:00:00Z")
        assertFalse(CustomReward.eligible(true, t0, t0.plusSeconds(9), 10, false))
        assertTrue(CustomReward.eligible(true, t0, t0.plusSeconds(10), 10, false))
        assertFalse(CustomReward.eligible(false, t0, t0.plusSeconds(60), 10, false))
        assertFalse(CustomReward.eligible(true, t0, t0.plusSeconds(60), 10, true))
    }
}

class CalculatorTest {
    private val C = io.github.cerothen.themis.domain.questions.Calculator

    @Test
    fun evaluates() {
        assertEquals("14", C.format(C.eval("2+3×4")!!))
        assertEquals("20", C.format(C.eval("(2+3)×4")!!))
        assertEquals("0.25", C.format(C.eval("1÷4")!!))
        assertEquals("9", C.format(C.eval("√81")!!))
        assertEquals("25", C.format(C.eval("5²")!!))
        assertEquals("15", C.format(C.eval("50%×30")!!))
        assertEquals("-3", C.format(C.eval("−5+2")!!))
        assertEquals(null, C.eval("5÷0"))
        assertEquals(null, C.eval("5+"))
    }

    @Test
    fun offeredByGameAndGrade() {
        assertFalse(C.offered("arithmetic", "5"))
        assertFalse(C.offered("measurement", "SK"))
        assertTrue(C.offered("measurement", "3"))
        assertEquals(listOf("+", "−"), C.keys("2"))
    }
}
