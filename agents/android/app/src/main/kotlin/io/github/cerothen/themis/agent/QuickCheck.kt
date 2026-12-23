package io.github.cerothen.themis.agent

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import java.security.MessageDigest
import javax.crypto.KeyGenerator
import javax.crypto.Mac
import javax.crypto.SecretKey

/**
 * Recognises a secret that was right before without the slow hash. What is kept is an HMAC under a
 * key that never leaves Android's key store, so a copy of the app's files is of no use for
 * guessing. Entries belong to one hash: a changed sign-in makes them worthless.
 */
object QuickCheck {
    private const val STORE = "AndroidKeyStore"
    private const val ALIAS = "quick-check"

    fun knows(store: Store, hash: String, secret: String): Boolean {
        val want = store.quickChecks[hash] ?: return false
        return MessageDigest.isEqual(want.toByteArray(), (seal(hash, secret) ?: return false).toByteArray())
    }

    fun keep(store: Store, hash: String, secret: String) {
        val sealed = seal(hash, secret) ?: return
        // Only for the sign-ins in force: this also drops those of old hashes.
        store.quickChecks = store.quickChecks.filterKeys { it in inForce(store) } + (hash to sealed)
    }

    /** After a sync: forgets what belongs to sign-ins that changed. */
    fun prune(store: Store) {
        val now = inForce(store)
        if (store.quickChecks.keys.any { it !in now }) store.quickChecks = store.quickChecks.filterKeys { it in now }
    }

    private fun inForce(store: Store): Set<String> =
        store.rules?.let { r -> (r.children.mapNotNull { it.credential?.hash } + r.device.overridePinHash).toSet() }.orEmpty()

    private fun seal(hash: String, secret: String): String? = runCatching {
        val mac = Mac.getInstance("HmacSHA256").apply { init(key()) }
        Base64.encodeToString(mac.doFinal("$hash\n$secret".toByteArray()), Base64.NO_WRAP)
    }.onFailure { DebugLog.w("SignIn", "no key store: the slow check is used", it) }.getOrNull()

    @Synchronized
    private fun key(): SecretKey {
        val ks = KeyStore.getInstance(STORE).apply { load(null) }
        (ks.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_HMAC_SHA256, STORE).run {
            init(KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_SIGN).build())
            generateKey()
        }
    }
}
