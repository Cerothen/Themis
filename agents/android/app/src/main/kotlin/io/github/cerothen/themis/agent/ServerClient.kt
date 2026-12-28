package io.github.cerothen.themis.agent

import android.annotation.SuppressLint
import android.os.Build
import android.os.SystemClock
import android.util.Base64
import io.github.cerothen.themis.domain.Cooldown
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.LedgerEntry
import io.github.cerothen.themis.domain.LocalTempWindow
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.ServerTrust
import io.github.cerothen.themis.domain.SharedState
import io.github.cerothen.themis.domain.UntrustedServerException
import io.github.cerothen.themis.domain.games.CustomSession
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.decodeFromJsonElement
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString.Companion.toByteString
import java.io.File
import java.io.IOException
import java.security.KeyStore
import java.security.MessageDigest
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.time.Instant
import java.util.UUID
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

/** An answer the server signed that says no. */
class HttpException(val code: Int, val detail: String, val body: String = "") : IOException("HTTP $code: $detail")

/** The server ended this device's enrolment; the device must let go. */
class RevokedException : IOException("this device was removed from the server")

/** The server doesn't accept the device for now; [reason] is what [Store.linkProblem] holds. */
class NotAcceptedException(val reason: String) : IOException(reason)

@Serializable
data class Capability(val feature: String, val available: Boolean, val reason: String? = null)

@Serializable
data class ReportedUser(val key: String, val name: String, val kind: String, val managed: Boolean)

@Serializable
data class PushApp(val name: String, /** Battery saving may cut it off in deep sleep. */ val limited: Boolean)

/** Another app of this kind on the device, and whether this one could switch it [off]. */
@Serializable
data class OtherAgent(val `package`: String, val label: String? = null, val off: Boolean)

@Serializable
data class ReportedUpdateProblem(val version: String, val reason: String, val adb: String? = null, val message: String? = null)

@Serializable
data class DeviceStatus(
    val controlTier: String,
    val timezone: String? = null,
    val battery: Int? = null,
    val agentVersion: String? = null,
    val osVersion: String? = null,
    val sdk: Int? = null,
    /** The SIM's number, "" when it has none; null leaves the server's value. */
    val phoneNumber: String? = null,
    val capabilities: List<Capability> = emptyList(),
    val debug: Boolean = false,
    /** This app keeps a log that it can send. */
    val logs: Boolean = false,
    /** Certificate (hex SHA-256) this app is signed with. */
    val signedBy: String? = null,
    /** Chrome version of the web view that runs games, 0 when unknown. */
    val webEngine: Int = 0,
    /** Every user account this app can see; only from the device's main one. */
    val users: List<ReportedUser>? = null,
    /** So the server knows how long silence is normal. */
    val nextCheckinMinutes: Int? = null,
    /** The app that receives wake-ups by push. */
    val pushApp: PushApp? = null,
    /** What Android calls this app: each server gives it a name of its own. */
    val packageName: String? = null,
    /** A parent gave this app root. */
    val root: Boolean = false,
    val updateProblem: ReportedUpdateProblem? = null,
    val otherAgents: List<OtherAgent> = emptyList(),
    /** The oldest server this app can use. */
    val minServer: String = BuildConfig.MIN_SERVER,
)

/** Who uses the device, the rules state and time left, for the dashboard. */
@Serializable
data class NowReport(
    val childId: String? = null,
    /** screen_off, choose_child, no_rules, paused, locked, limited, unlimited or released. */
    val state: String,
    val remainingSeconds: Long? = null,
    val `package`: String? = null,
    /** Another user account of the device is on its screen. */
    val away: Boolean? = null,
    /** How much of [remainingSeconds] is banked time that is still in the bank. */
    val bankedSeconds: Long? = null,
    /** What was used so far of the time that [remainingSeconds] is the rest of. */
    val usedSeconds: Long? = null,
    /** How loud the rules let it get on the output in use, in percent, and whether that is headphones. */
    val volumeMax: Int? = null,
    val headphones: Boolean? = null,
    /** Policies whose triggers are met. */
    val activePolicies: List<String>? = null,
    /** The triggers that make them apply. */
    val metTriggers: List<MetTrigger>? = null,
)

/** One thing the device noticed that makes a policy apply. */
@Serializable
data class MetTrigger(val policyId: String, val kind: String, val name: String? = null)

@Serializable
data class Command(val id: String, val kind: String, val payload: JsonElement? = null)

@Serializable
data class Envelope(val type: String, val id: String? = null, val data: JsonElement? = null)

/**
 * The device API (`/api/device/v1`, docs/spec/api.md). Every answer is checked against the
 * certificate authority pinned at enrolment; one that fails the check is treated as if the
 * server had not answered.
 */
class ServerClient(private val store: Store, private val appVersion: String) {
    val json = Json { ignoreUnknownKeys = true; encodeDefaults = true; explicitNulls = false }
    private val jsonType = "application/json".toMediaType()
    private var token: String? = null
    private var tokenExpires: Instant = Instant.EPOCH
    @Volatile private var identity: X509Certificate? = null

    @Volatile private var http: OkHttpClient = build()

    /** Rebuilds the client after the server address, a pin or a trust setting changes. */
    fun reconfigure() { http = build(); token = null; identity = null; cooldown.reset() }

    private val cooldown = Cooldown()

    /** The device has a network again, so the server may be in reach at once. */
    fun networkBack() = cooldown.reset()

    private fun build(): OkHttpClient {
        val b = OkHttpClient.Builder()
            .connectTimeout(20, TimeUnit.SECONDS)
            .readTimeout(30, TimeUnit.SECONDS)
            .pingInterval(60, TimeUnit.SECONDS)
        val any = anyCertificate()
        val pin = store.tlsFingerprint
        if (any || pin != null) {
            val tm = ServerTrustManager(pin, any)
            val ctx = SSLContext.getInstance("TLS").apply { init(null, arrayOf(tm), null) }
            b.sslSocketFactory(ctx.socketFactory, tm)
            // Only when a parent chose to accept any certificate; signed answers still prove the server.
            if (any) b.hostnameVerifier { _, _ -> true }
        }
        return b.build()
    }

    private fun anyCertificate() = store.anyCertificate || store.rules?.device?.allowUntrustedCerts == true

    // --- Transport -------------------------------------------------------------------------

    private class Answer(val code: Int, val bytes: ByteArray) {
        val text get() = bytes.toString(Charsets.UTF_8)
    }

    /** One request with its signed answer checked. The body goes to [sink] when the answer is a success. */
    private fun exchange(method: String, path: String, body: ByteArray?, type: String, bearer: String?, sink: File? = null): Answer {
        val base = store.serverUrl?.trimEnd('/') ?: throw IOException("not enrolled")
        val url = (base + PREFIX + path).toHttpUrl()
        val nonce = UUID.randomUUID().toString()
        val needsBody = method == "POST" || method == "PUT"
        val req = Request.Builder().url(url)
            .method(method, body?.toRequestBody(type.toMediaType()) ?: if (needsBody) ByteArray(0).toRequestBody() else null)
            .header("X-Request-Nonce", nonce)
            .apply { bearer?.let { header("Authorization", "Bearer $it") } }
            .build()
        val client = if (sink == null) http else http.newBuilder().readTimeout(120, TimeUnit.SECONDS).build()
        val sent = SystemClock.elapsedRealtime()
        if (!cooldown.allows(sent)) throw IOException("the server could not be reached; the next try waits")
        val answer = try { client.newCall(req).execute() } catch (e: IOException) { cooldown.failed(SystemClock.elapsedRealtime()); throw e }
        answer.use { r ->
            // Only a signed answer is the server's; another comes from what stands in front of it.
            val now = SystemClock.elapsedRealtime()
            when {
                r.header("X-Themis-Signature") != null -> cooldown.answered(sent)
                r.code == 425 || r.code == 429 -> {
                    cooldown.slower(now, (r.header("Retry-After")?.toLongOrNull() ?: 0) * 1000)
                    throw IOException("asked to slow down (HTTP ${r.code})")
                }
                else -> cooldown.failed(now)
            }
            val md = MessageDigest.getInstance("SHA-256")
            var bytes = ByteArray(0)
            if (sink != null && r.isSuccessful) {
                sink.outputStream().use { out ->
                    val input = r.body.byteStream()
                    val buf = ByteArray(64 * 1024)
                    while (true) { val n = input.read(buf); if (n < 0) break; md.update(buf, 0, n); out.write(buf, 0, n) }
                }
            } else {
                bytes = r.body.bytes()
                md.update(bytes)
            }
            val sha = md.digest().joinToString("") { "%02x".format(it) }
            val signature = r.header("X-Themis-Signature")
            // A reverse proxy answers for a stopped server; that is no answer, not a wrong one.
            if (signature == null && r.code >= 500) throw IOException("the server can't be reached (HTTP ${r.code})")
            val time = r.header("X-Themis-Time")?.toLongOrNull()
            if (signature == null || time == null) { sink?.delete(); throw UntrustedServerException("the answer was not signed") }
            val signedPath = "/" + url.pathSegments.joinToString("/")
            try {
                verify(method, signedPath.substring(signedPath.indexOf(PREFIX)), sha, nonce, time, signature)
            } catch (e: UntrustedServerException) { sink?.delete(); throw e }
            store.clock = store.clock.contact(time * 1000, System.currentTimeMillis(), SystemClock.elapsedRealtime())
            return Answer(r.code, bytes)
        }
    }

    /** The nonce makes an answer fresh, so a wrong clock on the device doesn't matter. */
    private fun verify(method: String, path: String, sha: String, nonce: String, time: Long, signature: String) {
        fun check(id: X509Certificate) = ServerTrust.checkHash(id, method, path, sha, nonce, time, signature, null)
        val known = identity ?: runCatching { identityOf(store.serverChain?.split(',').orEmpty()) }.getOrNull()
        if (known != null && runCatching { check(known) }.isSuccess) { identity = known; return }
        // The server's certificate was renewed, or its authority rotated: ask for the new chain.
        val base = store.serverUrl!!.trimEnd('/')
        val chain = http.newCall(Request.Builder().url("$base$PREFIX/server-identity").build()).execute().use { r ->
            if (!r.isSuccessful) throw IOException("HTTP ${r.code}")
            runCatching { json.decodeFromString<List<String>>(r.body.string()) }.getOrElse { throw UntrustedServerException("no server identity") }
        }
        val fresh = identityOf(chain)
        check(fresh)
        identity = fresh
        store.serverChain = chain.joinToString(",")
        // After a rotation, follow the old authority's signature over to the new one.
        chain.getOrNull(1)?.let(::der)?.let { ca -> if (runCatching { fresh.verify(ServerTrust.parse(ca).publicKey) }.isSuccess) store.caFingerprint = ServerTrust.sha256(ca) }
    }

    private fun identityOf(chain: List<String>): X509Certificate =
        ServerTrust.identity(chain.map(::der), store.caFingerprint ?: throw UntrustedServerException("no certificate authority is pinned"))

    private fun der(b64: String): ByteArray = Base64.decode(b64, Base64.DEFAULT)

    private suspend fun call(method: String, path: String, body: ByteArray? = null, type: String = "application/json", sink: File? = null): Answer = withContext(Dispatchers.IO) {
        try {
            var a = exchange(method, path, body, type, bearer(), sink)
            if (a.code == 401) { token = null; a = exchange(method, path, body, type, bearer(), sink) }
            if (path != "/logs") DebugLog.d("Server") { "$method ${path.substringBefore('?')}: HTTP ${a.code}, ${a.bytes.size} bytes" }
            if (a.code !in 200..299) throw refused(a)
            a
        } catch (e: UntrustedServerException) {
            store.untrustedUnreported = true
            DebugLog.w("Server", "not trusted: ${e.message}")
            throw e
        }
    }

    private fun refused(a: Answer): HttpException {
        val detail = runCatching { json.parseToJsonElement(a.text).jsonObject["detail"]!!.jsonPrimitive.content }.getOrDefault(a.text.take(300))
        return HttpException(a.code, detail, a.text)
    }

    private suspend inline fun <reified T> get(path: String): T = json.decodeFromString(call("GET", path).text)
    private suspend inline fun <reified B> send(method: String, path: String, body: B): String = call(method, path, json.encodeToString(body).toByteArray()).text

    /** The same as [block], with null for "there is none". */
    private suspend inline fun <T> orNull(block: () -> T): T? = try { block() } catch (e: HttpException) { if (e.code == 404) null else throw e }

    // --- Enrolment and session ----------------------------------------------------------------

    @Serializable
    private data class Info(
        val name: String, val os: String = "android", val model: String = Build.MODEL.take(100), val manufacturer: String = Build.MANUFACTURER.take(100),
        val osVersion: String = Build.VERSION.RELEASE.take(50), val sdk: Int = Build.VERSION.SDK_INT, val agentVersion: String,
        val userKey: String? = null, val userName: String? = null,
    )
    private fun info(name: String = Build.MODEL) = Info(name.take(100), agentVersion = appVersion)

    @Serializable
    private data class EnrollBody(val token: String, val csr: String, val info: Info)

    @Serializable
    private data class Identity(val deviceId: String, val certificate: String, val ca: String, val serverChain: List<String>, val preset: JsonObject? = null)

    /**
     * Enrols with a one-time [ticket] and pins the server's authority. With a fingerprint in the
     * enrolment code the server must prove itself with it; without one the first answer is trusted.
     * [account] is the key of the user account this app runs in, with a ticket from [accountTicket].
     */
    suspend fun enroll(ticket: String, name: String, account: String? = null): JsonObject? = withContext(Dispatchers.IO) {
        if (store.caFingerprint.isNullOrBlank()) {
            val base = store.serverUrl!!.trimEnd('/')
            val chain = http.newCall(Request.Builder().url("$base$PREFIX/server-identity").build()).execute().use { r ->
                if (!r.isSuccessful) throw IOException("HTTP ${r.code}")
                json.decodeFromString<List<String>>(r.body.string())
            }
            store.caFingerprint = ServerTrust.sha256(der(chain[1]))
        }
        DeviceKey.reset()
        val a = exchange("POST", "/enroll", json.encodeToString(EnrollBody(ticket, DeviceKey.csr(), info(name).copy(userKey = account, userName = name.take(100).takeIf { account != null }))).toByteArray(), "application/json", null)
        if (a.code !in 200..299) throw refused(a)
        val id = json.decodeFromString<Identity>(a.text)
        keep(id)
        store.deviceId = id.deviceId
        id.preset
    }

    @Serializable
    private data class AccountTicket(val token: String)

    /** A single-use token for the app in another user account of this device. */
    suspend fun accountTicket(): String = json.decodeFromString<AccountTicket>(call("POST", "/users/ticket").text).token

    private fun keep(id: Identity) {
        store.certificate = id.certificate
        store.serverChain = id.serverChain.joinToString(",")
        store.caFingerprint = ServerTrust.sha256(der(id.ca))
        identity = null
    }

    @Serializable
    private data class SessionBody(val certificate: String, val nonce: String? = null, val signature: String? = null, val info: Info)

    @Serializable
    data class Handshake(val server: String = "", val minAgent: String = "", val updateAgent: Boolean = false, val updateServer: Boolean = false, val bankedNow: Boolean = false, val usedNow: Boolean = false, val volumeNow: Boolean = false, val triggersNow: Boolean = false, val triggersMet: Boolean = false, val appTimes: Boolean = false)

    /** The server knows [NowReport.bankedSeconds]. One from before it refuses the whole report. */
    @Volatile var takesBanked = false
        private set

    /** The same for [NowReport.usedSeconds]. */
    @Volatile var takesUsed = false
    @Volatile var takesVolume = false
        private set
    @Volatile var takesTriggers = false
        private set
    @Volatile var takesMet = false
        private set
    /** The server knows events of the type [DeviceEvent.APP_TIME]. */
    @Volatile var takesAppTimes = false
        private set

    @Serializable
    private data class Session(val nonce: String? = null, val token: String? = null, val expiresAt: String? = null, val renewCert: Boolean = false, val handshake: Handshake = Handshake())

    private fun session(nonce: String?): Answer {
        val body = SessionBody(store.certificate ?: throw IOException("not enrolled"), nonce, nonce?.let { DeviceKey.sign(it.toByteArray()) }, info())
        return exchange("POST", "/session", json.encodeToString(body).toByteArray(), "application/json", null)
    }

    @Synchronized
    private fun bearer(): String {
        token?.let { if (Instant.now().isBefore(tokenExpires.minusSeconds(60))) return it }
        var a = session(null)
        // The server lost this device (restored from an old backup): prove the key and ask back in.
        if (a.code == 409) a = session((store.clock.contactAt / 1000).toString())
        when (a.code) {
            in 200..299 -> {}
            403 -> throw RevokedException()
            409 -> { store.linkProblem = "reconnect_pending"; throw NotAcceptedException("reconnect_pending") }
            401 -> { store.linkProblem = "cert_rejected"; throw NotAcceptedException("cert_rejected") }
            else -> throw refused(a)
        }
        val nonce = json.decodeFromString<Session>(a.text).nonce ?: throw IOException("no challenge")
        a = session(nonce)
        if (a.code == 403) throw RevokedException()
        if (a.code !in 200..299) throw refused(a)
        val s = json.decodeFromString<Session>(a.text)
        token = s.token ?: throw IOException("no token")
        tokenExpires = s.expiresAt?.let { runCatching { java.time.OffsetDateTime.parse(it).toInstant() }.getOrNull() } ?: Instant.now().plusSeconds(300)
        store.linkProblem = null
        noteHandshake(s.handshake)
        if (s.renewCert) runCatching { renew(token!!) }.onFailure { DebugLog.w("Server", "certificate renewal failed", it) }
        return token!!
    }

    @Serializable
    private data class RenewBody(val certificate: String, val csr: String)

    private fun renew(bearer: String) {
        val a = exchange("POST", "/cert/renew", json.encodeToString(RenewBody(store.certificate!!, DeviceKey.csr())).toByteArray(), "application/json", bearer)
        if (a.code !in 200..299) throw refused(a)
        keep(json.decodeFromString(a.text))
    }

    fun noteHandshake(h: Handshake) {
        takesBanked = h.bankedNow
        takesUsed = h.usedNow
        takesVolume = h.volumeNow
        takesTriggers = h.triggersNow
        takesMet = h.triggersMet
        takesAppTimes = h.appTimes
        store.handshake = when { h.updateAgent -> "update_agent"; h.updateServer -> "update_server"; else -> null }
    }

    /** Tries another address for the same server. The old one stays unless the new one proves itself. */
    suspend fun moveTo(url: String): Throwable? {
        val old = store.serverUrl
        store.serverUrl = url
        reconfigure()
        val e = runCatching { withContext(Dispatchers.IO) { bearer() } }.exceptionOrNull()
        // "Waiting for approval" came from the right server, so its address is kept.
        if (e == null || e is NotAcceptedException) return e
        store.serverUrl = old
        reconfigure()
        return e
    }

    // --- Check-in, rules and time ---------------------------------------------------------------

    @Serializable
    data class FcmOffer(val projectId: String, val appId: String, val apiKey: String, val senderId: String)

    @Serializable
    data class WakeOffer(val unifiedPushVapid: String? = null, val fcm: FcmOffer? = null, val registered: String? = null, val unreliable: Boolean = false)

    @Serializable
    data class CheckinResult(val pendingCommands: Int = 0, val revision: Long = 0, val handshake: Handshake = Handshake(), val wake: WakeOffer? = null)

    suspend fun checkin(status: DeviceStatus): CheckinResult = json.decodeFromString<CheckinResult>(send("POST", "/checkin", status)).also { noteHandshake(it.handshake) }

    @Serializable
    data class WakeTarget(val kind: String, val target: String, val p256dh: String? = null, val auth: String? = null)

    suspend fun putWake(t: WakeTarget) { send("PUT", "/wake", t) }
    suspend fun deleteWake() { call("DELETE", "/wake") }

    suspend fun bundle(): RulesBundle = RulesBundle.fromJson(call("GET", "/bundle").text)

    suspend fun domainList(hash: String, dest: File) { call("GET", "/lists/" + enc(hash), sink = dest) }

    suspend fun shared(): SharedState = SharedState.fromJson(call("GET", "/shared").text)

    @Serializable
    private data class LedgerBody(val entries: List<LedgerEntry>)

    suspend fun uploadLedger(entries: List<LedgerEntry>) { send("POST", "/ledger", LedgerBody(entries)) }

    @Serializable
    private data class EventsBody(val events: List<DeviceEvent>)

    @Serializable
    data class EventsResult(val accepted: Int = 0, val rejected: Int = 0)

    suspend fun sendEvents(events: List<DeviceEvent>): EventsResult = json.decodeFromString(send("POST", "/events", EventsBody(events)))

    @Serializable
    private data class TempBody(
        val id: String, val childId: String, val mode: io.github.cerothen.themis.domain.Mode, val limitMinutes: Int, val earningAllowed: Boolean, val allowBank: Boolean,
        val startsAt: String, val endsAt: String,
    )

    suspend fun putTemp(w: LocalTempWindow) { send("PUT", "/temp-windows", TempBody(w.id, w.childId, w.mode, w.limitMinutes, w.earningAllowed, w.allowBank, w.startsAt, w.endsAt)) }
    suspend fun endTemp(id: String) { call("DELETE", "/temp-windows/" + enc(id)) }

    @Serializable
    private data class CredentialBody(val kind: String, val hash: String)

    suspend fun putCredential(childId: String, kind: String, hash: String) { send("PUT", "/children/${enc(childId)}/credential", CredentialBody(kind, hash)) }

    @Serializable
    private data class SecretBody(val childId: String, val secret: String)
    @Serializable
    private data class SecretAnswer(val ok: Boolean = false)

    /** Whether a child's sign-in, or with an empty [childId] the device PIN, is right by what the server knows now. */
    suspend fun checkSecret(childId: String, secret: String): Boolean = json.decodeFromString<SecretAnswer>(send("POST", "/sign-in/check", SecretBody(childId, secret))).ok

    suspend fun gamePreview(id: String): ByteArray? = orNull { call("GET", "/custom-games/${enc(id)}/preview").bytes }
    suspend fun avatar(childId: String): ByteArray? = orNull { call("GET", "/children/${enc(childId)}/avatar").bytes }

    suspend fun logo(): ByteArray? = orNull { call("GET", "/logo").bytes }

    /** The server's own "wordmark" or "background". */
    suspend fun brandPicture(kind: String): ByteArray? = orNull { call("GET", "/branding/$kind").bytes }

    // --- Apps and what is on screen ---------------------------------------------------------------

    @Serializable
    data class InstalledApp(val `package`: String, val label: String, val version: String? = null, val system: Boolean = false, val launchable: Boolean, val state: String? = null, /** The push app that wakes the device. */ val wakes: Boolean? = null, val category: String? = null, /** Can be the home screen. */ val home: Boolean? = null)

    @Serializable
    private data class Apps(val apps: List<InstalledApp>)

    @Serializable
    private data class AppsAnswer(val missingIcons: List<String> = emptyList())

    /** Sends the installed-app list; returns the apps whose icon the server still needs. */
    suspend fun putApps(apps: List<InstalledApp>): List<String> = json.decodeFromString<AppsAnswer>(send("PUT", "/apps", Apps(apps))).missingIcons

    suspend fun putIcon(pkg: String, png: ByteArray) { call("PUT", "/apps/${enc(pkg)}/icon", png, "image/png") }
    suspend fun putNow(now: NowReport) { send("PUT", "/now", now) }

    // --- Commands and files -----------------------------------------------------------------------

    suspend fun pendingCommands(): List<Command> = get("/commands")

    @Serializable
    private data class ResultBody(val ok: Boolean, val result: JsonObject)

    suspend fun commandResult(id: String, ok: Boolean, result: JsonObject) { send("POST", "/commands/${enc(id)}/result", ResultBody(ok, result)) }

    @Serializable
    private data class Received(val received: Long)

    /** Sends part of a file; returns the offset the server wants next. */
    suspend fun putChunk(id: String, offset: Long, total: Long, bytes: ByteArray): Long = try {
        json.decodeFromString<Received>(call("PUT", "/transfers/${enc(id)}?offset=$offset&total=$total", bytes, "application/octet-stream").text).received
    } catch (e: HttpException) {
        if (e.code != 409) throw e
        json.parseToJsonElement(e.body).jsonObject["errors"]!!.jsonArray[0].jsonObject["value"]!!.jsonPrimitive.long
    }

    /** Sends the next part of the installer that a backup_app command asks for; answers how much the server has. */
    suspend fun putBackup(commandId: String, offset: Long, total: Long, bytes: ByteArray): Long =
        json.decodeFromString<Received>(call("PUT", "/app-backups/${enc(commandId)}?offset=$offset&total=$total", bytes, "application/octet-stream").text).received

    suspend fun getChunk(id: String, offset: Long): ByteArray = call("GET", "/transfers/${enc(id)}?offset=$offset").bytes

    // --- Screen ---------------------------------------------------------------------------------

    @Serializable
    private data class WithId(val id: String)

    suspend fun uploadScreenshot(commandId: String, jpeg: ByteArray): String =
        json.decodeFromString<WithId>(call("POST", "/screenshots?command=" + enc(commandId), jpeg, "image/jpeg").text).id

    @Serializable
    data class LiveAnswer(
        /** False when nobody is watching and sharing should stop. */
        val keepSharing: Boolean = false,
        val socket: Boolean = false,
        /** The server takes only what changed ([io.github.cerothen.themis.domain.LiveScreen]). */
        val tiles: Boolean = false,
        /** The next has to be a whole picture. */
        val whole: Boolean = false,
    )

    /** The open web socket, and its answers to live pictures. */
    @Volatile private var socket: WebSocket? = null
    private val pictureAnswers = Channel<LiveAnswer>(Channel.CONFLATED)
    /** Until when pictures may go over the socket: its answers aren't signed, so every few seconds one goes as a request. */
    @Volatile private var socketUntil = 0L
    /** What the last signed answer said. */
    @Volatile private var takesTiles = false

    /** Sends one live-share frame as JPEG, or what changed in it. */
    suspend fun sendLiveFrame(bytes: ByteArray): LiveAnswer {
        val ws = socket
        if (ws != null && bytes.size < SOCKET_BYTES && SystemClock.elapsedRealtime() < socketUntil) {
            pictureAnswers.tryReceive() // one that came too late for the last picture
            val answer = if (ws.send(bytes.toByteString())) withTimeoutOrNull(SOCKET_ANSWER_MS) { pictureAnswers.receive() } else null
            if (answer != null) return answer.copy(tiles = takesTiles)
        }
        val a = json.decodeFromString<LiveAnswer>(call("POST", "/live/frame", bytes, if (bytes[0] == 0xff.toByte()) "image/jpeg" else "application/octet-stream").text)
        takesTiles = a.tiles
        socketUntil = if (a.socket) SystemClock.elapsedRealtime() + SIGNED_EVERY_MS else 0
        return a
    }

    /**
     * Sends sound of a live view, which goes over the socket or not at all. It has no answer; whether
     * anyone watches is known from the pictures. What a slow connection can't carry is left out.
     */
    fun sendLiveSound(message: ByteArray) {
        val ws = socket ?: return
        // While the signed answer to a picture is under way, sound goes on for a moment.
        if (SystemClock.elapsedRealtime() > socketUntil + SOCKET_ANSWER_MS || ws.queueSize() > SOUND_QUEUE) return
        ws.send(message.toByteString())
    }

    @Serializable
    private data class LogLines(val restart: Boolean, val lines: List<String>)

    @Serializable
    private data class LogsAnswer(val keepSending: Boolean)

    /** False when nobody reads the log any more. */
    suspend fun sendLogs(restart: Boolean, lines: List<String>): Boolean = json.decodeFromString<LogsAnswer>(send("POST", "/logs", LogLines(restart, lines))).keepSending
    suspend fun stopLive() { socketUntil = 0; call("DELETE", "/live/frame") }

    // --- Terminal ------------------------------------------------------------------------------------

    @Serializable
    data class TerminalInput(val data: String = "", val next: Long = 0, val cols: Int = 80, val rows: Int = 24, val ended: Boolean = false)

    @Serializable
    private data class TerminalOutput(val data: String, val line: Boolean, val ended: Boolean, val why: String? = null, val rights: String? = null)

    @Serializable
    private data class TerminalAnswer(val keepOpen: Boolean)

    /** What a parent typed after a position; the server waits up to 20 s for something new. */
    suspend fun terminalInput(id: String, after: Long, cols: Int, rows: Int): TerminalInput = get("/terminals/${enc(id)}/input?after=$after&cols=$cols&rows=$rows")

    /** Sends what the shell shows. False when the parent has left. */
    suspend fun terminalOutput(id: String, data: ByteArray, line: Boolean, ended: Boolean = false, why: String? = null, rights: String? = null): Boolean =
        json.decodeFromString<TerminalAnswer>(send("POST", "/terminals/${enc(id)}/output", TerminalOutput(Base64.encodeToString(data, Base64.NO_WRAP), line, ended, why?.take(500), rights))).keepOpen

    // --- App updates and games ----------------------------------------------------------------------

    @Serializable
    data class LatestApp(val packageName: String = "", val versionCode: Long = 0, val version: String = "", val sha256: String, val size: Long = 0, val minSdk: Int = 0, val signedBy: String = "",
        /** Every certificate whose apps Android updates to this release. */
        val signers: List<String> = emptyList())

    /** The release the server offers, or null when it has none. */
    suspend fun latestApp(): LatestApp? = orNull { get("/app/latest") }
    suspend fun downloadApp(dest: File) { call("GET", "/app/package", sink = dest) }

    /** An installer that an install_app command names. */
    suspend fun downloadAppFile(id: String, dest: File) { call("GET", "/app-files/${enc(id)}", sink = dest) }
    suspend fun downloadCustomGame(id: String, version: String, dest: File) { call("GET", "/custom-games/${enc(id)}/versions/${enc(version)}/package", sink = dest) }

    @Serializable
    private data class Sessions(val sessions: List<CustomSession>, val revoked: List<String>? = null)

    /** Sends played rounds, and the ids of rounds sent now or before that were [revoked]. */
    suspend fun uploadCustomSessions(items: List<CustomSession>, revoked: List<String> = emptyList()) { send("POST", "/custom-games/sessions", Sessions(items, revoked.ifEmpty { null })) }

    @Serializable
    data class GameState(val state: String, val updatedAt: String)

    @Serializable
    data class SavedGame(val gameId: String, val state: String, val updatedAt: String)

    /** A child's saved states of all games. A server from before 2026-12-25 can't tell them together. */
    suspend fun gameStates(childId: String): List<SavedGame> = orNull { get("/custom-games/states?childId=${enc(childId)}") } ?: emptyList()
    suspend fun putGameState(gameId: String, childId: String, s: GameState) { send("PUT", "/custom-games/${enc(gameId)}/state?childId=${enc(childId)}", s) }

    /** Only tells the device that something changed; what changed is fetched with signed answers. */
    suspend fun openSocket(listener: WebSocketListener): WebSocket = withContext(Dispatchers.IO) {
        val url = store.serverUrl!!.trimEnd('/').replaceFirst("http", "ws") + "$PREFIX/ws"
        // A connection that died without a word is noticed within 40 seconds.
        http.newBuilder().pingInterval(20, TimeUnit.SECONDS).build().newWebSocket(Request.Builder().url(url).header("Authorization", "Bearer ${bearer()}").build(), Listening(listener))
    }

    /** Keeps the answers to live pictures here and passes everything else on. */
    private inner class Listening(private val to: WebSocketListener) : WebSocketListener() {
        override fun onOpen(webSocket: WebSocket, response: Response) { socket = webSocket; to.onOpen(webSocket, response) }
        override fun onMessage(webSocket: WebSocket, text: String) {
            val env = if ("live_ack" in text) runCatching { json.decodeFromString<Envelope>(text) }.getOrNull() else null
            if (env?.type == "live_ack") pictureAnswers.trySend(env.data?.let { json.decodeFromJsonElement<LiveAnswer>(it) } ?: LiveAnswer())
            else to.onMessage(webSocket, text)
        }
        override fun onClosed(webSocket: WebSocket, code: Int, reason: String) { gone(webSocket); to.onClosed(webSocket, code, reason) }
        override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) { gone(webSocket); to.onFailure(webSocket, t, response) }
        private fun gone(ws: WebSocket) { if (socket === ws) socket = null }
    }

    private fun enc(s: String) = java.net.URLEncoder.encode(s, "UTF-8").replace("+", "%20")

    companion object {
        private const val PREFIX = "/api/device/v1"
        private const val SIGNED_EVERY_MS = 10_000L
        private const val SOCKET_ANSWER_MS = 10_000L
        /** The server takes messages of up to 1 MiB. */
        private const val SOCKET_BYTES = 1_000_000
        /** More than this waiting, a picture included, and sound would only come later and later. */
        private const val SOUND_QUEUE = 300_000L
    }
}

/**
 * Trusts the system's certificate authorities, a chain with the pinned SHA-256 [pin] (the server's
 * own TLS authority), or with [any] every certificate. Who the server is, is proven by its signed answers.
 */
@SuppressLint("CustomX509TrustManager")
private class ServerTrustManager(pin: String?, private val any: Boolean) : X509TrustManager {
    private val pin = pin?.let(ServerTrust::fingerprint)
    private val system: X509TrustManager = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
        .apply { init(null as KeyStore?) }.trustManagers.filterIsInstance<X509TrustManager>().first()

    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) = system.checkClientTrusted(chain, authType)
    override fun getAcceptedIssuers(): Array<X509Certificate> = system.acceptedIssuers

    @SuppressLint("TrustAllX509TrustManager")
    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {
        if (any) return
        val at = chain.indexOfFirst { ServerTrust.sha256(it.encoded) == pin }
        // Each certificate up to the pinned one must be signed by the next, or anyone could append it.
        if (at >= 0 && (0 until at).all { i -> runCatching { chain[i].verify(chain[i + 1].publicKey) }.isSuccess }) return
        try { system.checkServerTrusted(chain, authType) } catch (e: CertificateException) {
            throw CertificateException("the server's certificate is neither publicly trusted nor the pinned one", e)
        }
    }
}
