package io.github.cerothen.themis.agent

import org.bouncycastle.asn1.x500.X500Name
import org.bouncycastle.cert.jcajce.JcaX509CertificateConverter
import org.bouncycastle.cert.jcajce.JcaX509v3CertificateBuilder
import org.bouncycastle.operator.jcajce.JcaContentSignerBuilder
import java.io.InputStream
import java.io.OutputStream
import java.math.BigInteger
import java.security.Key
import java.security.KeyPair
import java.security.KeyPairGenerator
import java.security.KeyPairGeneratorSpi
import java.security.KeyStoreSpi
import java.security.Provider
import java.security.SecureRandom
import java.security.Security
import java.security.cert.Certificate
import java.security.spec.AlgorithmParameterSpec
import java.security.spec.ECGenParameterSpec
import java.util.Collections
import java.util.Date
import java.util.Enumeration

/** Stands in for the Android Keystore, which the simulated Android doesn't have. Keys live in memory. */
class FakeKeystore : Provider("AndroidKeyStore", 1.0, "test") {
    init {
        put("KeyStore.AndroidKeyStore", Store::class.java.name)
        put("KeyPairGenerator.EC", Generator::class.java.name)
    }

    class Generator : KeyPairGeneratorSpi() {
        private var alias = ""
        override fun initialize(keysize: Int, random: SecureRandom?) = Unit
        override fun initialize(params: AlgorithmParameterSpec, random: SecureRandom?) {
            alias = (params as android.security.keystore.KeyGenParameterSpec).keystoreAlias
        }
        override fun generateKeyPair(): KeyPair {
            val pair = KeyPairGenerator.getInstance("EC", "SunEC").apply { initialize(ECGenParameterSpec("secp256r1")) }.generateKeyPair()
            val name = X500Name("CN=fake")
            val now = System.currentTimeMillis()
            val cert = JcaX509v3CertificateBuilder(name, BigInteger.ONE, Date(now), Date(now + 86_400_000), name, pair.public)
                .build(JcaContentSignerBuilder("SHA256withECDSA").build(pair.private))
            keys[alias] = pair.private to JcaX509CertificateConverter().getCertificate(cert)
            return pair
        }
    }

    class Store : KeyStoreSpi() {
        override fun engineGetKey(alias: String, password: CharArray?): Key? = keys[alias]?.first
        override fun engineGetCertificate(alias: String): Certificate? = keys[alias]?.second
        override fun engineGetCertificateChain(alias: String): Array<Certificate>? = keys[alias]?.let { arrayOf(it.second) }
        override fun engineGetCreationDate(alias: String) = Date()
        override fun engineSetKeyEntry(alias: String, key: Key, password: CharArray?, chain: Array<out Certificate>?) = Unit
        override fun engineSetKeyEntry(alias: String, key: ByteArray, chain: Array<out Certificate>?) = Unit
        override fun engineSetCertificateEntry(alias: String, cert: Certificate) = Unit
        override fun engineDeleteEntry(alias: String) { keys.remove(alias) }
        override fun engineAliases(): Enumeration<String> = Collections.enumeration(keys.keys)
        override fun engineContainsAlias(alias: String) = alias in keys
        override fun engineSize() = keys.size
        override fun engineIsKeyEntry(alias: String) = alias in keys
        override fun engineIsCertificateEntry(alias: String) = false
        override fun engineGetCertificateAlias(cert: Certificate): String? = keys.entries.firstOrNull { it.value.second == cert }?.key
        override fun engineStore(stream: OutputStream?, password: CharArray?) = Unit
        override fun engineLoad(stream: InputStream?, password: CharArray?) = Unit
    }

    companion object {
        private val keys = mutableMapOf<String, Pair<Key, Certificate>>()
        /** Replaces any earlier one: each simulated Android version loads its own copy of these classes. */
        fun install() { Security.removeProvider("AndroidKeyStore"); Security.addProvider(FakeKeystore()) }
    }
}
