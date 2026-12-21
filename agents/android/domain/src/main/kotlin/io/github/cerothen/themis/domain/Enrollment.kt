package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.io.File
import java.io.RandomAccessFile
import java.nio.ByteBuffer
import java.nio.ByteOrder

/**
 * Where to enroll: from the enrollment QR code, from the settings stamped into the APK, or
 * typed in by hand.
 */
@Serializable
data class EnrollmentTicket(
    @SerialName("server") val url: String,
    val token: String,
    /** SHA-256 of the server's certificate authority; every answer is checked against it. */
    @SerialName("ca") val caFingerprint: String = "",
    /** SHA-256 of the server's own TLS authority, when its certificate isn't publicly trusted. */
    @SerialName("tls") val tlsFingerprint: String = "",
    /** Accept any TLS certificate; answers are still checked against [caFingerprint]. */
    @SerialName("anyCert") val anyCertificate: Boolean = false,
) {
    companion object {
        private val json = Json { ignoreUnknownKeys = true }

        /** Parses a QR payload or stamped settings, or returns null if it isn't one. */
        fun parse(text: String): EnrollmentTicket? = runCatching {
            json.decodeFromString(serializer(), text.trim())
        }.getOrNull()?.takeIf { it.url.startsWith("https://") || it.url.startsWith("http://") }
    }
}

/**
 * Reads the configuration the server stamped into this APK's signing block (see the server's
 * `apkstamp` package for the layout). Returns null for an unstamped APK.
 */
object ApkStamp {
    const val CONFIG_ID: Int = 0x6b74636f
    private const val MAGIC = "APK Sig Block 42"
    private const val EOCD_SIG = 0x06054b50

    fun read(apk: File): String? = RandomAccessFile(apk, "r").use { f ->
        val len = f.length()
        val tailLen = minOf(len, 22L + 0xFFFF).toInt()
        val tail = ByteArray(tailLen).also { f.seek(len - tailLen); f.readFully(it) }
        val tb = ByteBuffer.wrap(tail).order(ByteOrder.LITTLE_ENDIAN)
        var eocd = -1
        for (i in tailLen - 22 downTo 0) if (tb.getInt(i) == EOCD_SIG) { eocd = i; break }
        if (eocd < 0) return null
        val cd = tb.getInt(eocd + 16).toLong() and 0xFFFFFFFFL
        if (cd < 32) return null
        val footer = ByteArray(24).also { f.seek(cd - 24); f.readFully(it) }
        if (String(footer, 8, 16, Charsets.US_ASCII) != MAGIC) return null
        val size = ByteBuffer.wrap(footer).order(ByteOrder.LITTLE_ENDIAN).getLong(0)
        if (size < 24 || size > cd) return null
        // Pairs sit between the leading size field and the trailing size + magic.
        val pairs = ByteArray((size - 24).toInt()).also { f.seek(cd - size); f.readFully(it) }
        val pb = ByteBuffer.wrap(pairs).order(ByteOrder.LITTLE_ENDIAN)
        while (pb.remaining() >= 12) {
            val pairLen = pb.long
            if (pairLen < 4 || pairLen > pb.remaining()) return null
            val id = pb.int
            val value = ByteArray((pairLen - 4).toInt()).also(pb::get)
            if (id == CONFIG_ID) return String(value, Charsets.UTF_8)
        }
        null
    }
}
