package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class DnsTest {
    private fun ip(vararg b: Int) = ByteArray(b.size) { b[it].toByte() }

    /** A query for [name] of [type] with id 0x1234 and RD set. */
    private fun query(name: String, type: Int): ByteArray {
        val q = mutableListOf<Byte>(0x12, 0x34, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0)
        for (label in name.split('.')) { q += label.length.toByte(); q += label.toByteArray().toList() }
        q += 0; q += 0; q += type.toByte(); q += 0; q += 1
        return q.toByteArray()
    }

    private fun ipv4Udp(payload: ByteArray): ByteArray {
        val q = DnsPacket.Query(4, ip(10, 111, 222, 1), ip(10, 111, 222, 2), 53, 40000, payload)
        // Build a client→filter packet by "replying" from the client's side.
        return DnsPacket.reply(q, payload)
    }

    @Test
    fun firstGroupThatListsANameDecides() {
        val rules = ChildRules(
            domains = listOf(
                Rule(Rule.ALLOW, entries = listOf("good.example.com")),
                Rule(Rule.DENY, entries = listOf("example.com", "*.ads.net"), lists = listOf("h1")),
                Rule(Rule.ALLOW, entries = listOf("ads.net")),
            ),
        )
        val f = DomainFilter.of(rules) { if (it == "h1") listOf("casino.example") else emptyList() }
        assertTrue(f.blocks("example.com"))
        assertTrue(f.blocks("WWW.Example.com."))
        assertTrue(f.blocks("x.ads.net"))
        assertTrue(f.blocks("play.casino.example"))
        assertFalse(f.blocks("a.good.example.com"))
        assertFalse(f.blocks("notexample.com"))
        val strict = DomainFilter.of(rules.copy(settings = mapOf("web.unmatched" to kotlinx.serialization.json.JsonPrimitive("deny")))) { emptyList() }
        assertTrue(strict.blocks("notexample.com"))
        assertFalse(strict.blocks("good.example.com"))
    }

    @Test
    fun safeSearchAnswersWithTheSafeHost() {
        assertEquals("forcesafesearch.google.com", SafeSearch.target("www.google.co.uk", true, "off"))
        assertEquals("forcesafesearch.google.com", SafeSearch.target("google.ca", true, "off"))
        assertNull(SafeSearch.target("mail.google.com", true, "off"))
        assertNull(SafeSearch.target("www.google.com", false, "off"))
        assertEquals("restrict.youtube.com", SafeSearch.target("www.youtube.com", false, "strict"))
        assertNull(SafeSearch.target("www.youtube.com", true, "off"))

        val msg = query("www.google.com", DnsMessage.TYPE_A)
        val q = DnsMessage.question(msg)!!
        val upstream = DnsMessage.queryFor(msg, q, "forcesafesearch.google.com")
        val uq = DnsMessage.question(upstream)!!
        assertEquals("forcesafesearch.google.com", uq.name)
        val answer = DnsMessage.reply(upstream, uq, listOf(ip(216, 239, 38, 120)))
        val back = DnsMessage.reply(msg, q, DnsMessage.addresses(answer, DnsMessage.TYPE_A))
        assertContentEquals(ip(216, 239, 38, 120), back.copyOfRange(back.size - 4, back.size))
        assertEquals(1, DnsMessage.addresses(back, DnsMessage.TYPE_A).size)
    }

    @Test
    fun readsQuestionAndWritesBlockedReplies() {
        val msg = query("www.Example.com", DnsMessage.TYPE_A)
        val q = assertNotNull(DnsMessage.question(msg))
        assertEquals("www.example.com", q.name)
        assertEquals(DnsMessage.TYPE_A, q.type)
        assertEquals(msg.size, q.questionEnd)

        val a = DnsMessage.blockedReply(msg, q)
        assertEquals(0x12, a[0].toInt()); assertEquals(0x34, a[1].toInt())
        assertEquals(0x81, a[2].toInt() and 0xFF) // QR + RD
        assertEquals(0x80, a[3].toInt() and 0xFF) // RA, NOERROR
        assertEquals(1, a[7].toInt()) // one answer
        assertContentEquals(ByteArray(4), a.copyOfRange(a.size - 4, a.size)) // 0.0.0.0
        assertNull(DnsMessage.question(a)) // a response isn't a query

        val mx = query("example.com", 15)
        val nx = DnsMessage.blockedReply(mx, DnsMessage.question(mx)!!)
        assertEquals(0x83, nx[3].toInt() and 0xFF) // NXDOMAIN
        assertEquals(mx.size, nx.size)
        assertNull(DnsMessage.question(byteArrayOf(1, 2, 3)))
    }

    @Test
    fun ipv4PacketsRoundTripWithValidChecksums() {
        val payload = query("example.com", DnsMessage.TYPE_A)
        val pkt = ipv4Udp(payload)
        val q = assertNotNull(DnsPacket.parse(pkt))
        assertEquals(4, q.version); assertEquals(40000, q.srcPort); assertEquals(53, q.dstPort)
        assertContentEquals(payload, q.payload)
        assertContentEquals(ip(10, 111, 222, 2), q.src)
        // IPv4 header checksum verifies to zero.
        var s = 0L
        for (i in 0 until 20 step 2) s += ((pkt[i].toInt() and 0xFF) shl 8) or (pkt[i + 1].toInt() and 0xFF)
        while (s shr 16 != 0L) s = (s and 0xFFFF) + (s shr 16)
        assertEquals(0xFFFF, s.toInt())

        val back = DnsPacket.reply(q, byteArrayOf(9, 9, 9))
        assertNull(DnsPacket.parse(back)) // from port 53, not to it
        assertEquals(53, ((back[20].toInt() and 0xFF) shl 8) or (back[21].toInt() and 0xFF))
        assertContentEquals(ip(10, 111, 222, 2), back.copyOfRange(16, 20))
    }

    @Test
    fun ipv6PacketsParse() {
        val src = ByteArray(16).also { it[0] = 0xfd.toByte(); it[15] = 2 }
        val dst = ByteArray(16).also { it[0] = 0xfd.toByte(); it[15] = 1 }
        val payload = query("example.org", DnsMessage.TYPE_AAAA)
        val pkt = DnsPacket.reply(DnsPacket.Query(6, dst, src, 53, 5353, payload), payload)
        val q = assertNotNull(DnsPacket.parse(pkt))
        assertEquals(6, q.version); assertContentEquals(src, q.src); assertContentEquals(payload, q.payload)
    }

    @Test
    fun logCountsPerChildAndDay() {
        val log = DnsLog()
        log.record("2026-12-15", "c1", "Example.com.", blocked = false)
        log.record("2026-12-15", "c1", "example.com", blocked = true)
        log.record("2026-12-15", null, "example.com", blocked = true)
        val days = log.drainInto(listOf(DnsDay("2026-12-15", "c1", "example.com", 5, 1), DnsDay("2026-11-01", "c1", "old.example", 1, 0)), setOf("2026-12-15"))
        assertEquals(listOf(DnsDay("2026-12-15", "c1", "example.com", 7, 2)), days)
        assertEquals(days, log.drainInto(days, setOf("2026-12-15")))
        log.record("2026-12-15", "c1", "example.com", blocked = false, app = "org.example.game")
        val withApp = log.drainInto(days, setOf("2026-12-15"))
        assertEquals(setOf("", "org.example.game"), withApp.map { it.app }.toSet())
    }
}
