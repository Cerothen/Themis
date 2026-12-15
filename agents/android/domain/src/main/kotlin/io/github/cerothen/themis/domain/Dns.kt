package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * The DNS filter's decision for one name: blocked when it or a parent domain is on a block list
 * and neither it nor a parent domain is on an allow list. Lists apply for every child plus the
 * current child's own.
 */
class DomainFilter(blocked: Collection<String>, allowed: Collection<String>) {
    private val blocked = blocked.map { it.lowercase().trimEnd('.') }.toHashSet()
    private val allowed = allowed.map { it.lowercase().trimEnd('.') }.toHashSet()

    fun blocks(name: String): Boolean {
        val suffixes = suffixes(name.lowercase().trimEnd('.'))
        if (suffixes.any { it in allowed }) return false
        return suffixes.any { it in blocked }
    }

    companion object {
        fun forChild(bundle: RulesBundle, child: ChildRules?) = DomainFilter(
            bundle.blockedDomains + (child?.blockedDomains ?: emptySet()),
            bundle.allowedDomains + (child?.allowedDomains ?: emptySet()),
        )

        /** "a.b.example" → ["a.b.example", "b.example", "example"]. */
        fun suffixes(name: String): List<String> {
            if (name.isEmpty()) return emptyList()
            val out = mutableListOf(name)
            var i = name.indexOf('.')
            while (i >= 0) {
                out += name.substring(i + 1)
                i = name.indexOf('.', i + 1)
            }
            return out
        }
    }
}

/**
 * Lookups of one domain by one child on one local day, from one app ([app] is the package name,
 * empty when the tablet could not tell, as before Android 10); uploaded as absolute totals.
 */
@Serializable
data class DnsDay(
    val day: String,
    @SerialName("child_id") val childId: String,
    val domain: String,
    val queries: Long,
    val blocked: Long,
    val app: String = "",
)

/** Counts lookups per (day, child, domain, app) between uploads. Lookups with no child aren't kept. */
class DnsLog {
    private data class Key(val day: String, val child: String, val domain: String, val app: String)
    private val counts = linkedMapOf<Key, LongArray>()

    @Synchronized
    fun record(day: String, childId: String?, domain: String, blocked: Boolean, app: String? = null) {
        if (childId == null || domain.isEmpty()) return
        val c = counts.getOrPut(Key(day, childId, domain.lowercase().trimEnd('.'), app.orEmpty())) { LongArray(2) }
        c[0]++
        if (blocked) c[1]++
    }

    /** Merges the counts into [days], keeping only [keepDays], and clears them. */
    @Synchronized
    fun drainInto(days: List<DnsDay>, keepDays: Set<String>): List<DnsDay> {
        val totals = days.filter { it.day in keepDays }
            .associateBy({ Key(it.day, it.childId, it.domain, it.app) }, { longArrayOf(it.queries, it.blocked) }).toMutableMap()
        for ((k, v) in counts) {
            val t = totals.getOrPut(k) { LongArray(2) }
            t[0] += v[0]
            t[1] += v[1]
        }
        counts.clear()
        return totals.filterKeys { it.day in keepDays }.map { (k, v) -> DnsDay(k.day, k.child, k.domain, v[0], v[1], k.app) }
    }
}

/**
 * Just enough DNS (RFC 1035) for the filter: read the question of a query and write the refusal
 * for a blocked name. Everything else is forwarded untouched.
 */
object DnsMessage {
    const val TYPE_A = 1
    const val TYPE_AAAA = 28

    data class Question(val id: Int, val name: String, val type: Int, val questionEnd: Int)

    /** The first question of a standard query, or null when [msg] isn't one. */
    fun question(msg: ByteArray): Question? {
        if (msg.size < 12) return null
        val flags = u16(msg, 2)
        if (flags and 0x8000 != 0 || (flags shr 11) and 0xF != 0) return null // a response, or not QUERY
        if (u16(msg, 4) < 1) return null
        val labels = mutableListOf<String>()
        var i = 12
        while (true) {
            if (i >= msg.size) return null
            val len = msg[i].toInt() and 0xFF
            if (len == 0) { i++; break }
            if (len and 0xC0 != 0 || i + 1 + len > msg.size) return null // no compression in a question
            labels += String(msg, i + 1, len, Charsets.US_ASCII)
            i += 1 + len
            if (i > 12 + 255) return null
        }
        if (i + 4 > msg.size) return null
        return Question(u16(msg, 0), labels.joinToString(".").lowercase(), u16(msg, i), i + 4)
    }

    /**
     * The answer for a blocked name: 0.0.0.0 or :: for A/AAAA (apps give up at once), NXDOMAIN for
     * other types.
     */
    fun blockedReply(query: ByteArray, q: Question): ByteArray {
        val answer = when (q.type) {
            TYPE_A -> ByteArray(4)
            TYPE_AAAA -> ByteArray(16)
            else -> null
        }
        val head = query.copyOf(q.questionEnd)
        head[2] = (0x80 or (query[2].toInt() and 0x79)).toByte() // QR, keep opcode and RD
        head[3] = (0x80 or if (answer == null) 3 else 0).toByte() // RA, NOERROR or NXDOMAIN
        put16(head, 4, 1)
        put16(head, 6, if (answer == null) 0 else 1)
        put16(head, 8, 0)
        put16(head, 10, 0)
        if (answer == null) return head
        val rr = ByteArray(12 + answer.size)
        put16(rr, 0, 0xC00C) // pointer to the question name
        put16(rr, 2, q.type)
        put16(rr, 4, 1) // IN
        rr[9] = 60 // TTL 60 s
        put16(rr, 10, answer.size)
        return head + rr
    }

    private fun u16(b: ByteArray, i: Int) = ((b[i].toInt() and 0xFF) shl 8) or (b[i + 1].toInt() and 0xFF)
    private fun put16(b: ByteArray, i: Int, v: Int) { b[i] = (v shr 8).toByte(); b[i + 1] = v.toByte() }
}

/**
 * The IP and UDP layers of the filter's tunnel: pull a DNS query out of a packet the system sent
 * to the filter's address, and wrap the reply so it goes back the same way.
 */
object DnsPacket {
    data class Query(val version: Int, val src: ByteArray, val dst: ByteArray, val srcPort: Int, val dstPort: Int, val payload: ByteArray)

    /** The UDP payload of an IPv4 or IPv6 packet to port 53, or null for anything else. */
    fun parse(p: ByteArray, len: Int = p.size): Query? {
        if (len < 1) return null
        return when ((p[0].toInt() and 0xFF) shr 4) {
            4 -> {
                val ihl = (p[0].toInt() and 0x0F) * 4
                if (len < ihl + 8 || p[9].toInt() != 17) return null
                val frag = ((p[6].toInt() and 0x3F) shl 8) or (p[7].toInt() and 0xFF)
                if (frag != 0) return null
                udp(4, p.copyOfRange(12, 16), p.copyOfRange(16, 20), p, ihl, len)
            }
            6 -> {
                if (len < 48 || p[6].toInt() != 17) return null // no extension headers expected
                udp(6, p.copyOfRange(8, 24), p.copyOfRange(24, 40), p, 40, len)
            }
            else -> null
        }
    }

    private fun udp(v: Int, src: ByteArray, dst: ByteArray, p: ByteArray, off: Int, len: Int): Query? {
        val dstPort = u16(p, off + 2)
        val udpLen = u16(p, off + 4)
        if (dstPort != 53 || udpLen < 8 || off + udpLen > len) return null
        return Query(v, src, dst, u16(p, off), dstPort, p.copyOfRange(off + 8, off + udpLen))
    }

    /** A packet carrying [payload] back from the query's destination to its source. */
    fun reply(q: Query, payload: ByteArray): ByteArray {
        val udpLen = 8 + payload.size
        val headLen = if (q.version == 4) 20 else 40
        val out = ByteArray(headLen + udpLen)
        if (q.version == 4) {
            out[0] = 0x45
            put16(out, 2, out.size)
            out[8] = 64
            out[9] = 17
            q.dst.copyInto(out, 12)
            q.src.copyInto(out, 16)
            put16(out, 10, checksum(out, 0, 20, 0))
        } else {
            out[0] = 0x60
            put16(out, 4, udpLen)
            out[6] = 17
            out[7] = 64
            q.dst.copyInto(out, 8)
            q.src.copyInto(out, 24)
        }
        put16(out, headLen, q.dstPort)
        put16(out, headLen + 2, q.srcPort)
        put16(out, headLen + 4, udpLen)
        payload.copyInto(out, headLen + 8)
        // UDP checksum over the pseudo-header (required for IPv6).
        var pseudo = sum(q.dst, 0, q.dst.size) + sum(q.src, 0, q.src.size) + 17 + udpLen
        pseudo = fold(pseudo)
        val c = checksum(out, headLen, udpLen, pseudo)
        put16(out, headLen + 6, if (c == 0) 0xFFFF else c)
        return out
    }

    private fun sum(b: ByteArray, off: Int, len: Int): Long {
        var s = 0L
        var i = off
        while (i + 1 < off + len) { s += u16(b, i); i += 2 }
        if (i < off + len) s += (b[i].toInt() and 0xFF) shl 8
        return s
    }

    private fun fold(v: Long): Long { var s = v; while (s shr 16 != 0L) s = (s and 0xFFFF) + (s shr 16); return s }

    private fun checksum(b: ByteArray, off: Int, len: Int, initial: Long): Int = (fold(sum(b, off, len) + initial).inv() and 0xFFFF).toInt()

    private fun u16(b: ByteArray, i: Int) = ((b[i].toInt() and 0xFF) shl 8) or (b[i + 1].toInt() and 0xFF)
    private fun put16(b: ByteArray, i: Int, v: Int) { b[i] = (v shr 8).toByte(); b[i + 1] = v.toByte() }
}
