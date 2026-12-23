package io.github.cerothen.themis.domain

import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64
import javax.crypto.SecretKeyFactory
import javax.crypto.spec.PBEKeySpec

/** A stored secret: PBKDF2-HMAC-SHA256 with a random salt. Encodes as `pbkdf2-sha256$iter$salt$hash`. */
class PinHash(val iterations: Int, private val salt: ByteArray, private val hash: ByteArray) {
    fun encode(): String = listOf(SCHEME, iterations, b64.encodeToString(salt), b64.encodeToString(hash)).joinToString("$")

    fun matches(pin: String): Boolean = MessageDigest.isEqual(derive(pin, salt, iterations), hash)

    companion object {
        private val b64 = Base64.getEncoder().withoutPadding()
        private const val SCHEME = "pbkdf2-sha256"
        private const val ITERATIONS = 120_000

        fun create(pin: String, random: SecureRandom = SecureRandom()): PinHash {
            require(pin.isNotEmpty()) { "a secret is needed" }
            val salt = ByteArray(16).also(random::nextBytes)
            return PinHash(ITERATIONS, salt, derive(pin, salt, ITERATIONS))
        }

        fun decode(s: String): PinHash {
            val p = s.split('$')
            require(p.size == 4 && p[0] == SCHEME) { "not a hash this app knows" }
            val d = Base64.getDecoder()
            return PinHash(p[1].toInt(), d.decode(p[2]), d.decode(p[3]))
        }

        fun decodeOrNull(s: String): PinHash? = runCatching { decode(s) }.getOrNull()

        private fun derive(pin: String, salt: ByteArray, iterations: Int): ByteArray =
            SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256")
                .generateSecret(PBEKeySpec(pin.toCharArray(), salt, iterations, 256)).encoded
    }
}

/**
 * Limits guessing: 5 wrong tries a minute on the whole device, whoever's sign-in or PIN they were
 * for. A right one doesn't clear them, or a child could guess on after signing in as themselves.
 * Times come from the monotonic clock. [before] are wrong tries from before a restart; they count
 * from [start], so restarting doesn't help either.
 */
class TryLimit(before: Int = 0, start: Long = 0) {
    private val wrong = ArrayDeque(List(before.coerceIn(0, MOST)) { start })

    /** How long until the next try, 0 when it may be now. */
    @Synchronized
    fun waitMs(now: Long): Long {
        while (wrong.isNotEmpty() && now - wrong.first() >= MINUTE) wrong.removeFirst()
        return if (wrong.size < MOST) 0 else MINUTE - (now - wrong.first())
    }

    /** Notes a wrong try; returns how many count now. */
    @Synchronized
    fun wrong(now: Long): Int { waitMs(now); wrong.addLast(now); return wrong.size }

    companion object {
        const val MOST = 5
        private const val MINUTE = 60_000L
    }
}
