package io.github.cerothen.themis.agent

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import org.bouncycastle.asn1.x500.X500Name
import org.bouncycastle.asn1.x509.AlgorithmIdentifier
import org.bouncycastle.asn1.x9.X9ObjectIdentifiers
import org.bouncycastle.operator.ContentSigner
import org.bouncycastle.pkcs.jcajce.JcaPKCS10CertificationRequestBuilder
import java.io.ByteArrayOutputStream
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.PrivateKey
import java.security.Signature
import java.security.spec.ECGenParameterSpec

/**
 * The device's identity: an EC P-256 key in the Android Keystore that never leaves the device.
 * The server issues a certificate for it and tokens for signed challenges.
 */
object DeviceKey {
    private const val ALIAS = "device-identity"
    private val ks: KeyStore get() = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }

    /** A PKCS#10 certificate request (base64 DER), creating the key on first use. */
    fun csr(): String {
        if (!ks.containsAlias(ALIAS)) generate()
        val signer = object : ContentSigner {
            private val out = ByteArrayOutputStream()
            override fun getAlgorithmIdentifier() = AlgorithmIdentifier(X9ObjectIdentifiers.ecdsa_with_SHA256)
            override fun getOutputStream() = out
            override fun getSignature() = signRaw(out.toByteArray())
        }
        val request = JcaPKCS10CertificationRequestBuilder(X500Name("CN=device"), ks.getCertificate(ALIAS).publicKey).build(signer)
        return Base64.encodeToString(request.encoded, Base64.NO_WRAP)
    }

    /** ASN.1 ECDSA signature over SHA-256 of [data], base64. */
    fun sign(data: ByteArray): String = Base64.encodeToString(signRaw(data), Base64.NO_WRAP)

    private fun signRaw(data: ByteArray): ByteArray =
        Signature.getInstance("SHA256withECDSA").apply { initSign(ks.getKey(ALIAS, null) as PrivateKey); update(data) }.sign()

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
