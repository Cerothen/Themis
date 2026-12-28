package io.github.cerothen.themis.domain

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.io.File
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/** The examples that shared/screentime (server, Windows, iPhone) is held to. */
class TimeAccountTest {
    @Serializable internal class Window(val ref: String, val start: String, val end: String, val mode: Mode = Mode.TIME_LIMITED, val limitMinutes: Long = 0, val begins: String? = null)
    @Serializable internal class Entry(val at: String, val kind: LedgerKind, val ref: String, val minutes: Long)
    @Serializable internal class Expect(val at: String, val ref: String, val leftMinutes: Long, val usedMinutes: Long? = null, val poolMinutes: Long? = null, val overMinutes: Long? = null, val returnedMinutes: Long? = null)
    @Serializable internal class Case(val name: String, val windows: List<Window>, val entries: List<Entry>, val expect: List<Expect>)
    @Serializable internal class Cases(val description: String, val cases: List<Case>)

    private fun at(t: String): Instant = Instant.parse("2026-12-28T$t:00Z")

    @Test
    fun examples() {
        val file = generateSequence(File("").absoluteFile) { it.parentFile }.map { File(it, "shared/fixtures/time/overlap.json") }.first { it.exists() }
        val cases = Json.decodeFromString(Cases.serializer(), file.readText()).cases
        assertTrue(cases.size > 20)
        for (c in cases) for (x in c.expect) {
            val a = TimeAccount.replay(
                c.windows.map { TimeWindow(it.ref, at(it.start), at(it.end), it.mode, it.limitMinutes * 60, it.begins?.let(::at)) },
                c.entries.filter { at(it.at) <= at(x.at) }.map { LedgerEntry(it.kind, it.minutes * 60, it.ref, "kid", 0, at(it.at).toString()) }, at(x.at))
            val got = Expect(x.at, x.ref, a.left(x.ref) / 60, a.used(x.ref) / 60, a.pool / 60, a.over(x.ref) / 60, a.returns.sumOf { it.second } / 60)
            val what = "${c.name}, ${x.at} ${x.ref}"
            assertEquals(x.leftMinutes, got.leftMinutes, "$what: left")
            x.usedMinutes?.let { assertEquals(it, got.usedMinutes, "$what: used") }
            x.poolMinutes?.let { assertEquals(it, got.poolMinutes, "$what: pool") }
            x.overMinutes?.let { assertEquals(it, got.overMinutes, "$what: over") }
            x.returnedMinutes?.let { assertEquals(it, got.returnedMinutes, "$what: returned") }
        }
    }
}
