package io.github.cerothen.themis.agent

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Build
import android.os.SystemClock
import android.provider.Settings
import io.github.muntashirakon.adb.AbsAdbConnectionManager
import io.github.muntashirakon.adb.AdbPairingRequiredException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.bouncycastle.asn1.x500.X500Name
import org.bouncycastle.cert.jcajce.JcaX509CertificateConverter
import org.bouncycastle.cert.jcajce.JcaX509v3CertificateBuilder
import org.bouncycastle.operator.jcajce.JcaContentSignerBuilder
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException
import java.math.BigInteger
import java.security.KeyFactory
import java.security.KeyPairGenerator
import java.security.PrivateKey
import java.security.cert.Certificate
import java.security.cert.CertificateFactory
import java.security.spec.PKCS8EncodedKeySpec
import java.util.Date
import java.util.concurrent.TimeUnit

/** Why the device's own adb can't be used now. The [code] goes to the server; web/src/locales has a text for each. */
class AdbUnavailable(val reason: Reason, cause: Throwable? = null) : IOException(reason.text, cause) {
    enum class Reason(val code: String, val text: String) {
        ANDROID("adb_android", "needs Android 11 or later"),
        UNPAIRED("adb_unpaired", "this app was never approved for wireless debugging"),
        NO_WIFI("adb_no_wifi", "the device is not on Wi-Fi"),
        NETWORK("adb_network", "Android doesn't allow wireless debugging on this Wi-Fi network"),
        REFUSED("adb_refused", "wireless debugging no longer trusts this app"),
        TIMEOUT("adb_timeout", "wireless debugging didn't answer in time"),
    }
}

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

    /** Why the last try to connect failed. */
    private var failure: Exception? = null
    private var holds: Context? = null

    @Synchronized
    override fun close() {
        try { super.close() } finally { holds?.let { holds = null; release(it) } }
    }

    companion object {
        private const val TAG = "LocalAdb"
        private const val WIFI_DEBUGGING = "adb_wifi_enabled"
        private var holders = 0

        /** Whether this device's own wireless debugging may be tried at all. */
        private fun usable(ctx: Context) {
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) throw AdbUnavailable(AdbUnavailable.Reason.ANDROID)
            if (!Offboarding.canRemoveSilently(ctx)) throw AdbUnavailable(AdbUnavailable.Reason.UNPAIRED)
            val cm = ctx.getSystemService(ConnectivityManager::class.java)
            @Suppress("DEPRECATION")
            if (cm.allNetworks.none { cm.getNetworkCapabilities(it)?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true }) throw AdbUnavailable(AdbUnavailable.Reason.NO_WIFI)
        }

        /**
         * Connects to this device's own adb whatever the rules say about debugging: their block is
         * lifted and wireless debugging on until the connection is closed. Several may be open at
         * once; the last one puts everything back. Throws [AdbUnavailable]. Not on the main thread.
         */
        fun open(ctx: Context, millis: Long = 20_000): LocalAdb {
            val app = ctx.applicationContext
            usable(app)
            val adb = LocalAdb(app)
            hold(app)
            adb.holds = app
            try {
                if (adb.connectHere(app, millis)) return adb
                throw AdbUnavailable(
                    when {
                        // Android switches it off again on a network that nobody approved.
                        Settings.Global.getInt(app.contentResolver, WIFI_DEBUGGING, 0) == 0 -> AdbUnavailable.Reason.NETWORK
                        adb.failure is AdbPairingRequiredException -> AdbUnavailable.Reason.REFUSED
                        else -> AdbUnavailable.Reason.TIMEOUT
                    },
                    adb.failure,
                )
            } catch (e: Throwable) {
                runCatching { adb.close() }
                throw e
            }
        }

        /** [open] for the time of [block]. */
        suspend fun <T> session(ctx: Context, millis: Long = 20_000, block: (LocalAdb) -> T): T =
            withContext(Dispatchers.IO) { open(ctx, millis).use(block) }

        @Synchronized
        private fun hold(ctx: Context) {
            val app = AgentApp.from(ctx)
            if (holders++ == 0) {
                if (Settings.Global.getInt(ctx.contentResolver, WIFI_DEBUGGING, 0) == 0) app.store.debuggingOn = true
                if (app.enforcer.ownsUser) app.enforcer.device.freeDebugging(true)
            }
            runCatching { Settings.Global.putInt(ctx.contentResolver, WIFI_DEBUGGING, 1) }.onFailure { DebugLog.w(TAG, "could not turn wireless debugging on", it) }
        }

        @Synchronized
        private fun release(ctx: Context) {
            if (--holders > 0) return
            putBack(ctx)
            val enforcer = AgentApp.from(ctx).enforcer
            if (enforcer.ownsUser) enforcer.device.freeDebugging(false)
        }

        /**
         * Turns wireless debugging off if this app had turned it on. Also called when the app
         * starts: it may have been ended meanwhile. The block comes back with the first pass over the rules.
         */
        @Synchronized
        fun putBack(ctx: Context) {
            val store = AgentApp.from(ctx).store
            if (holders > 0 || !store.debuggingOn) return
            runCatching { Settings.Global.putInt(ctx.contentResolver, WIFI_DEBUGGING, 0) }.onFailure { DebugLog.w(TAG, "could not turn wireless debugging off", it) }
            store.debuggingOn = false
        }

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
                failure = e
                DebugLog.w(TAG, "no connection yet: ${e.javaClass.simpleName} ${e.message}")
            }
            Thread.sleep(1_000)
        }
    }

    /** Runs one shell command and returns its output (stdout and stderr together). */
    fun shell(command: String): String = openStream("shell:$command").use { s ->
        val out = ByteArrayOutputStream()
        // When the command has ended, the library may say so with an exception after the last bytes.
        try { s.openInputStream().copyTo(out) } catch (e: IOException) { DebugLog.d(TAG) { "the output ended: ${e.message}" } }
        out.toString().trim()
    }
}
