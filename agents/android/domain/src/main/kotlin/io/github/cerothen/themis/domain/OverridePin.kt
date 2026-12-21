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
 * Checks PIN entries. Every 5th failure locks entry for a time that doubles each round
 * (30 s, 60 s, 2 min, ... capped at 1 h). Times come from the monotonic clock. Persist
 * [failures] so a restart doesn't reset the count.
 */
class PinGuard(private var hash: PinHash, failures: Int = 0) {
    var failures: Int = failures
        private set
    private var lockedUntilMs = 0L

    sealed interface Result {
        data object Ok : Result
        data class Wrong(val attemptsBeforeLock: Int) : Result
        data class LockedOut(val retryInMs: Long) : Result
    }

    fun replace(newHash: PinHash) {
        hash = newHash
        failures = 0
        lockedUntilMs = 0
    }

    fun check(pin: String, elapsedMs: Long): Result {
        if (elapsedMs < lockedUntilMs) return Result.LockedOut(lockedUntilMs - elapsedMs)
        if (hash.matches(pin)) {
            failures = 0
            return Result.Ok
        }
        failures++
        if (failures % 5 == 0) {
            val round = (failures / 5 - 1).coerceAtMost(7)
            val wait = (30_000L shl round).coerceAtMost(3_600_000L)
            lockedUntilMs = elapsedMs + wait
            return Result.LockedOut(wait)
        }
        return Result.Wrong(5 - failures % 5)
    }
}
