package io.github.cerothen.themis.agent

import android.content.Context
import android.os.Build
import android.os.SystemClock
import io.github.muntashirakon.adb.AbsAdbConnectionManager
import org.bouncycastle.asn1.x500.X500Name
import org.bouncycastle.cert.jcajce.JcaX509CertificateConverter
import org.bouncycastle.cert.jcajce.JcaX509v3CertificateBuilder
import org.bouncycastle.operator.jcajce.JcaContentSignerBuilder
import java.io.File
import java.math.BigInteger
import java.security.KeyFactory
import java.security.KeyPairGenerator
import java.security.PrivateKey
import java.security.cert.Certificate
import java.security.cert.CertificateFactory
import java.security.spec.PKCS8EncodedKeySpec
import java.util.Date
import java.util.concurrent.TimeUnit

/**
 * A client for this device's own ADB daemon (libadb-android). ADB authenticates clients with an
 * RSA key and a self-signed certificate; they are kept in app storage so the pairing survives
 * restarts, and are only useful while Wireless debugging is on.
 */
class LocalAdb(ctx: Context) : AbsAdbConnectionManager() {
    private val keyFile = File(ctx.filesDir, "adb/key.pk8")
    private val certFile = File(ctx.filesDir, "adb/cert.der")
    private val key: PrivateKey
    private val cert: Certificate

    init {
        setApi(Build.VERSION.SDK_INT)
        setTimeout(15, TimeUnit.SECONDS)
        if (keyFile.exists() && certFile.exists()) {
            key = KeyFactory.getInstance("RSA").generatePrivate(PKCS8EncodedKeySpec(keyFile.readBytes()))
            cert = certFile.inputStream().use { CertificateFactory.getInstance("X.509").generateCertificate(it) }
        } else {
            val pair = KeyPairGenerator.getInstance("RSA").apply { initialize(2048) }.generateKeyPair()
            val name = X500Name("CN=device-agent")
            val now = System.currentTimeMillis()
            val holder = JcaX509v3CertificateBuilder(
                name, BigInteger.valueOf(now), Date(now - 86_400_000L), Date(now + 10 * 365 * 86_400_000L), name, pair.public,
            ).build(JcaContentSignerBuilder("SHA256withRSA").build(pair.private))
            key = pair.private
            cert = JcaX509CertificateConverter().getCertificate(holder)
            keyFile.parentFile!!.mkdirs()
            keyFile.writeBytes(key.encoded)
            certFile.writeBytes(cert.encoded)
        }
    }

    override fun getPrivateKey(): PrivateKey = key
    override fun getCertificate(): Certificate = cert
    override fun getDeviceName(): String = "device-agent"

    companion object {
        /** Whether there is a key that wireless debugging may know. */
        fun hasKey(ctx: Context) = File(ctx.filesDir, "adb/key.pk8").exists()
        fun forgetKey(ctx: Context) { File(ctx.filesDir, "adb").deleteRecursively() }
    }

    /**
     * Connects to this device. Right after wireless debugging was switched off and on, Android may
     * still announce the port of the last time, so a refused try is followed by others.
     */
    fun connectHere(ctx: Context, millis: Long): Boolean {
        val end = SystemClock.elapsedRealtime() + millis
        while (true) {
            val left = end - SystemClock.elapsedRealtime()
            if (left <= 0) return false
            try {
                if (connectTls(ctx, left)) return true
            } catch (e: Exception) {
                DebugLog.w("LocalAdb", "no connection yet: ${e.javaClass.simpleName} ${e.message}")
            }
            Thread.sleep(1_000)
        }
    }

    /** Runs one shell command and returns its output (stdout and stderr together). */
    fun shell(command: String): String = openStream("shell:$command").use { s ->
        s.openInputStream().bufferedReader().readText().trim()
    }
}
