package io.github.cerothen.themis.agent

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.PrivateKey
import java.security.Signature
import java.security.spec.ECGenParameterSpec

/**
 * The device's identity: an EC P-256 key in the Android Keystore that never leaves the device.
 * The server keeps the public key from enrollment and issues tokens for signed challenges.
 */
object DeviceKey {
    private const val ALIAS = "device-identity"
    private val ks: KeyStore get() = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }

    /** Base64 DER SubjectPublicKeyInfo, creating the key on first use. */
    fun publicKey(): String {
        val cert = ks.getCertificate(ALIAS) ?: run { generate(); ks.getCertificate(ALIAS) }
        return Base64.encodeToString(cert.publicKey.encoded, Base64.NO_WRAP)
    }

    /** ASN.1 ECDSA signature over SHA-256 of [data], base64. */
    fun sign(data: ByteArray): String {
        val key = ks.getKey(ALIAS, null) as PrivateKey
        val sig = Signature.getInstance("SHA256withECDSA").apply { initSign(key); update(data) }.sign()
        return Base64.encodeToString(sig, Base64.NO_WRAP)
    }

    /** Drops the key, for a fresh enrollment. */
    fun reset() = ks.deleteEntry(ALIAS)

    private fun generate() {
        KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, "AndroidKeyStore").apply {
            initialize(
                KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_SIGN)
                    .setAlgorithmParameterSpec(ECGenParameterSpec("secp256r1"))
                    .setDigests(KeyProperties.DIGEST_SHA256)
                    .build(),
            )
        }.generateKeyPair()
    }
}
