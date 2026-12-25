package io.github.cerothen.themis.domain

import java.io.ByteArrayInputStream
import java.security.MessageDigest
import java.security.Signature
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.util.Base64
import kotlin.math.abs

/** Why an answer cannot be trusted to come from this device's server. */
class UntrustedServerException(message: String) : Exception(message)

/**
 * Checks the signature on every answer. The server's identity certificate must lead to the
 * certificate authority pinned at enrolment, directly or through the cross-signed certificate
 * after a rotation. The same check as `ca.VerifyResponse` on the server.
 */
object ServerTrust {
    const val MAX_SKEW_SECONDS = 5 * 60L

    fun sha256(b: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(b).joinToString("") { "%02x".format(it) }

    fun parse(der: ByteArray): X509Certificate =
        CertificateFactory.getInstance("X.509").generateCertificate(ByteArrayInputStream(der)) as X509Certificate

    /** A fingerprint as typed or scanned, without colons or case. */
    fun fingerprint(s: String): String = s.filter { it.isLetterOrDigit() }.lowercase()

    /**
     * The identity certificate at the head of [chain], once a path of valid signatures leads
     * from it to a certificate whose SHA-256 is [pin]. The same authority issues the
     * devices' certificates, so one with a stated use is refused: the server's own has none, and
     * a stolen device key must not be able to answer in the server's place. Validity dates are left to the caller:
     * a device's clock may be wrong.
     */
    fun identity(chain: List<ByteArray>, pin: String): X509Certificate {
        val certs = chain.map { runCatching { parse(it) }.getOrElse { throw UntrustedServerException("the server sent an unreadable certificate") } }
        val leaf = certs.firstOrNull() ?: throw UntrustedServerException("the server sent no certificate")
        if (!leaf.extendedKeyUsage.isNullOrEmpty()) throw UntrustedServerException("the server answered with a certificate for something else")
        val want = fingerprint(pin)
        var at = leaf
        val left = certs.drop(1).toMutableList()
        while (true) {
            if (sha256(at.encoded) == want) return leaf
            // Prefer the pinned certificate when two candidates carry the same key.
            val next = left.sortedByDescending { sha256(it.encoded) == want }.firstOrNull { c -> c.basicConstraints >= 0 && runCatching { at.verify(c.publicKey) }.isSuccess }
                ?: throw UntrustedServerException("the server is not the one this device was enrolled with")
            left -= next
            at = next
        }
    }

    fun message(method: String, path: String, bodySha256: String, nonce: String, time: Long): ByteArray =
        listOf("themis-response-v1", method, path, bodySha256, nonce, time.toString()).joinToString("\n").toByteArray()

    /**
     * Throws unless [signature] (base64) by [identity] covers this answer. [now] (epoch seconds)
     * is null when the device's clock is known to be wrong; the nonce still makes it fresh.
     */
    fun check(identity: X509Certificate, method: String, path: String, body: ByteArray, nonce: String, time: Long, signature: String, now: Long?) =
        checkHash(identity, method, path, sha256(body), nonce, time, signature, now)

    /** The same for a body that was hashed while it was written to a file. */
    fun checkHash(identity: X509Certificate, method: String, path: String, bodySha256: String, nonce: String, time: Long, signature: String, now: Long?) {
        val ok = runCatching {
            Signature.getInstance("SHA256withECDSA").run {
                initVerify(identity.publicKey)
                update(message(method, path, bodySha256, nonce, time))
                verify(Base64.getDecoder().decode(signature))
            }
        }.getOrDefault(false)
        if (!ok) throw UntrustedServerException("the answer was not signed by this device's server")
        if (now != null && abs(now - time) > MAX_SKEW_SECONDS) throw UntrustedServerException("the answer is too old")
    }
}
