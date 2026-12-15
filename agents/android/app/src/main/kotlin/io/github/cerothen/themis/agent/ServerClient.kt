package io.github.cerothen.themis.agent

import android.os.Build
import io.github.cerothen.themis.domain.LedgerEntry
import io.github.cerothen.themis.domain.RulesBundle
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.io.IOException
import java.security.KeyStore
import java.security.MessageDigest
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.time.Instant
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

class HttpException(val code: Int, message: String) : IOException("HTTP $code: $message")

@Serializable
data class Capability(val feature: String, val available: Boolean, val reason: String? = null)

@Serializable
data class DeviceStatus(
    val controlTier: String,
    val timezone: String? = null,
    val battery: Int? = null,
    val appVersion: String? = null,
    val osVersion: String? = null,
    val sdk: Int? = null,
    /** The SIM's number, "" when it has none; null leaves the server's value. */
    val phoneNumber: String? = null,
    val capabilities: List<Capability> = emptyList(),
)

/** Who uses the tablet, the rules state and time left, for the live dashboard. */
@Serializable
data class NowReport(
    val childId: String? = null,
    /** screen_off, choose_child, no_rules, paused, locked, limited or unlimited. */
    val state: String,
    val remainingSeconds: Long? = null,
    val `package`: String? = null,
)

@Serializable
data class Command(val id: String, val kind: String, val payload: JsonElement? = null)

@Serializable
data class Envelope(val type: String, val id: String? = null, val data: JsonElement? = null)

/** The device API (`/api/device/v1`, docs/spec/api.md). */
class ServerClient(private val store: Store, private val appVersion: String) {
    val json = Json { ignoreUnknownKeys = true; encodeDefaults = false; explicitNulls = false }
    private val jsonType = "application/json".toMediaType()
    private var token: String? = null
    private var tokenExpires: Instant = Instant.EPOCH

    @Volatile private var http: OkHttpClient = build(store.caFingerprint)

    /** Rebuilds the client after the server URL or CA pin changes. */
    fun reconfigure() { http = build(store.caFingerprint); token = null }

    private fun build(pin: String?): OkHttpClient {
        val b = OkHttpClient.Builder()
            .connectTimeout(20, TimeUnit.SECONDS)
            .readTimeout(30, TimeUnit.SECONDS)
            .pingInterval(60, TimeUnit.SECONDS)
        if (pin != null) {
            val tm = PinningTrustManager(pin)
            val ctx = SSLContext.getInstance("TLS").apply { init(null, arrayOf(tm), null) }
            b.sslSocketFactory(ctx.socketFactory, tm)
        }
        return b.build()
    }

    private fun base(): String = store.serverUrl!!.trimEnd('/') + "/api/device/v1"

    private suspend fun call(method: String, path: String, body: String?, auth: Boolean): String =
        callRaw(method, path, body?.toRequestBody(jsonType), auth)

    private suspend fun callRaw(method: String, path: String, body: RequestBody?, auth: Boolean): String =
        withContext(Dispatchers.IO) {
            fun req(): Request = Request.Builder().url(base() + path)
                .method(method, body)
                .apply { if (auth) header("Authorization", "Bearer ${bearer()}") }
                .build()
            var resp = http.newCall(req()).execute()
            if (auth && resp.code == 401) { resp.close(); token = null; resp = http.newCall(req()).execute() }
            resp.use { r ->
                val text = r.body.string()
                if (!r.isSuccessful) throw HttpException(r.code, text.take(300))
                text
            }
        }

    @Synchronized
    private fun bearer(): String {
        val t = token
        if (t != null && Instant.now().isBefore(tokenExpires.minusSeconds(60))) return t
        val id = store.deviceId ?: throw IOException("not enrolled")
        val nonce = post("/auth/challenge", """{"deviceId":${q(id)}}""").let { json.decodeFromString<Map<String, String>>(it)["nonce"]!! }
        val sig = DeviceKey.sign(nonce.toByteArray())
        val out = json.decodeFromString<Map<String, String>>(
            post("/auth/token", """{"deviceId":${q(id)},"nonce":${q(nonce)},"signature":${q(sig)}}"""),
        )
        token = out["token"]
        tokenExpires = Instant.parse(out["expiresAt"])
        return token!!
    }

    /** Blocking unauthenticated POST, used only while getting a token. */
    private fun post(path: String, body: String): String =
        http.newCall(Request.Builder().url(base() + path).post(body.toRequestBody(jsonType)).build()).execute().use { r ->
            val text = r.body.string()
            if (!r.isSuccessful) throw HttpException(r.code, text.take(300))
            text
        }

    private fun q(s: String) = json.encodeToString(String.serializer(), s)

    @Serializable
    data class EnrollResult(val deviceId: String, val preset: JsonObject? = null, val checkinScreenOnSec: Int = 300, val checkinScreenOffSec: Int = 1200)

    suspend fun enroll(token: String, name: String): EnrollResult {
        val body = buildString {
            append("""{"token":${q(token)},"publicKey":${q(DeviceKey.publicKey())},"name":${q(name)},"platform":"android",""")
            append(""""model":${q(Build.MODEL)},"manufacturer":${q(Build.MANUFACTURER)},"osVersion":${q(Build.VERSION.RELEASE)},""")
            append(""""sdk":${Build.VERSION.SDK_INT},"appVersion":${q(appVersion)}}""")
        }
        return json.decodeFromString(call("POST", "/enroll", body, auth = false))
    }

    @Serializable
    data class FcmOffer(val projectId: String, val appId: String, val apiKey: String, val senderId: String)

    @Serializable
    data class WakeOffer(val unifiedPushVapid: String? = null, val fcm: FcmOffer? = null, val registered: String? = null)

    @Serializable
    data class CheckinResult(
        val pendingCommands: Int = 0,
        val checkinScreenOnSec: Int = 300,
        val checkinScreenOffSec: Int = 1200,
        val wake: WakeOffer? = null,
    )

    @Serializable
    data class WakeTarget(val kind: String, val target: String, val p256dh: String? = null, val auth: String? = null)

    suspend fun putWake(t: WakeTarget) { call("PUT", "/wake", json.encodeToString(WakeTarget.serializer(), t), auth = true) }

    suspend fun deleteWake() { call("DELETE", "/wake", null, auth = true) }

    suspend fun checkin(status: DeviceStatus): CheckinResult =
        json.decodeFromString(call("POST", "/checkin", json.encodeToString(DeviceStatus.serializer(), status), auth = true))

    @Serializable
    private data class Commands(val items: List<Command> = emptyList())

    suspend fun pendingCommands(): List<Command> =
        json.decodeFromString<Commands>(call("GET", "/commands", null, auth = true)).items

    suspend fun ack(id: String, ok: Boolean, result: JsonElement? = null) {
        val r = if (result == null) "" else ""","result":${json.encodeToString(JsonElement.serializer(), result)}"""
        call("POST", "/commands/$id/ack", """{"ok":$ok$r}""", auth = true)
    }

    /** The rules bundle, or null when the server has none newer than [since] or no rules endpoint yet. */
    suspend fun rules(since: Long?): RulesBundle? = try {
        val text = call("GET", "/rules" + (since?.let { "?since=$it" } ?: ""), null, auth = true)
        if (text.isBlank()) null else RulesBundle.fromJson(text)
    } catch (e: HttpException) {
        if (e.code == 304 || e.code == 404) null else throw e
    }

    @Serializable
    data class InstalledApp(val `package`: String, val label: String, val version: String? = null, val system: Boolean = false, val launchable: Boolean)

    @Serializable
    private data class Apps(val apps: List<InstalledApp>)

    @Serializable
    private data class AppsAnswer(val missingIcons: List<String> = emptyList())

    /** Sends the installed-app list; returns the apps whose icon the server still needs. */
    suspend fun putApps(apps: List<InstalledApp>): List<String> {
        val text = call("PUT", "/apps", json.encodeToString(Apps.serializer(), Apps(apps)), auth = true)
        return runCatching { json.decodeFromString<AppsAnswer>(text).missingIcons }.getOrDefault(emptyList())
    }

    suspend fun putNow(now: NowReport) {
        call("PUT", "/now", json.encodeToString(NowReport.serializer(), now), auth = true)
    }

    suspend fun putIcon(pkg: String, png: ByteArray) {
        callRaw("PUT", "/apps/" + java.net.URLEncoder.encode(pkg, "UTF-8") + "/icon", png.toRequestBody("image/png".toMediaType()), auth = true)
    }

    @Serializable
    private data class Events(
        val ledger: List<LedgerEntry>,
        val attempts: List<io.github.cerothen.themis.domain.questions.Attempt> = emptyList(),
        val usage: List<io.github.cerothen.themis.domain.AppUsageDay> = emptyList(),
        val web: List<io.github.cerothen.themis.domain.WebVisit> = emptyList(),
        val dns: List<io.github.cerothen.themis.domain.DnsDay> = emptyList(),
        @kotlinx.serialization.SerialName("temp_windows") val temp: List<UploadTempWindow> = emptyList(),
        val calls: List<CallControl.Upload> = emptyList(),
        val overuse: List<io.github.cerothen.themis.domain.Overuse> = emptyList(),
    )

    /** A temporary window started on this tablet, as the server's events body takes it. */
    @Serializable
    data class UploadTempWindow(
        val id: String,
        @kotlinx.serialization.SerialName("child_id") val childId: String,
        val mode: String,
        @kotlinx.serialization.SerialName("limit_minutes") val limitMinutes: Int,
        @kotlinx.serialization.SerialName("allow_earning") val allowEarning: Boolean,
        @kotlinx.serialization.SerialName("starts_at") val startsAt: String,
        @kotlinx.serialization.SerialName("ends_at") val endsAt: String,
    ) {
        companion object {
            fun of(l: io.github.cerothen.themis.domain.LocalTempWindow) = UploadTempWindow(
                l.window.id, l.childId, l.window.mode, l.window.limitMinutes, l.window.allowEarning,
                java.time.Instant.ofEpochMilli(l.window.startsAt).toString(), java.time.Instant.ofEpochMilli(l.window.endsAt).toString(),
            )
        }
    }

    /** Uploads ledger entries and earning attempts; the server ignores ones it already has (same device_seq). */
    suspend fun uploadLedger(
        entries: List<LedgerEntry>,
        attempts: List<io.github.cerothen.themis.domain.questions.Attempt> = emptyList(),
        usage: List<io.github.cerothen.themis.domain.AppUsageDay> = emptyList(),
        web: List<io.github.cerothen.themis.domain.WebVisit> = emptyList(),
        dns: List<io.github.cerothen.themis.domain.DnsDay> = emptyList(),
        temp: List<UploadTempWindow> = emptyList(),
        calls: List<CallControl.Upload> = emptyList(),
        overuse: List<io.github.cerothen.themis.domain.Overuse> = emptyList(),
    ) {
        call("POST", "/events", json.encodeToString(Events.serializer(), Events(entries, attempts, usage, web, dns, temp, calls, overuse)), auth = true)
    }

    @Serializable
    data class GameState(val state: String, val updatedAt: String)

    /** A child's saved state for a custom game (spec 2.0 saveState), or null when there is none. */
    suspend fun gameState(gameId: String, childId: String): GameState? = try {
        json.decodeFromString(GameState.serializer(), call("GET", "/custom-games/${enc(gameId)}/state?child=${enc(childId)}", null, auth = true))
    } catch (e: HttpException) {
        if (e.code == 404) null else throw e
    }

    suspend fun putGameState(gameId: String, childId: String, s: GameState) {
        call("PUT", "/custom-games/${enc(gameId)}/state?child=${enc(childId)}", json.encodeToString(GameState.serializer(), s), auth = true)
    }


    /** The children's time from their other devices; limits and the bank are shared. */
    suspend fun sharedTime(): io.github.cerothen.themis.domain.SharedTime? = try {
        io.github.cerothen.themis.domain.SharedTime.fromJson(call("GET", "/shared-time", null, auth = true))
    } catch (e: HttpException) {
        if (e.code == 404) null else throw e // an older server
    }

    @Serializable
    data class UploadedScreenshot(val id: String)

    /** Uploads a JPEG answering screenshot command [commandId]; returns the server's id for it. */
    /** Reports the latest location (see [LocationReporter]). */
    suspend fun reportLocation(lat: Double, lon: Double, accuracyM: Float?, provider: String, at: String) {
        val acc = accuracyM?.let { ",\"accuracyM\":$it" } ?: ""
        call("POST", "/location", """{"lat":$lat,"lon":$lon$acc,"provider":${q(provider)},"at":${q(at)}}""", auth = true)
    }

    /** A child's profile picture as PNG, or null when there is none. */
    suspend fun avatar(childId: String): ByteArray? = withContext(Dispatchers.IO) {
        fun req() = Request.Builder().url(base() + "/children/" + java.net.URLEncoder.encode(childId, "UTF-8") + "/avatar")
            .header("Authorization", "Bearer ${bearer()}").build()
        http.newCall(req()).execute().use { r ->
            when {
                r.code == 404 -> null
                !r.isSuccessful -> throw HttpException(r.code, "avatar")
                else -> r.body.bytes()
            }
        }
    }

    suspend fun uploadScreenshot(commandId: String, jpeg: ByteArray): String {
        val path = "/screenshots?command=" + java.net.URLEncoder.encode(commandId, "UTF-8")
        val text = callRaw("POST", path, jpeg.toRequestBody("image/jpeg".toMediaType()), auth = true)
        return json.decodeFromString<UploadedScreenshot>(text).id
    }

    @Serializable
    data class LatestApp(
        val `package`: String,
        val versionCode: Long,
        val versionName: String = "",
        val sha256: String,
        val size: Long = 0,
        val minSdk: Int = 0,
    )

    /** The release the server offers, or null when it has none. */
    suspend fun latestApp(): LatestApp? = try {
        json.decodeFromString<LatestApp>(call("GET", "/app/latest", null, auth = true))
    } catch (e: HttpException) {
        if (e.code == 404) null else throw e
    }

    /** Streams the release APK to [dest]. */
    suspend fun downloadApp(dest: java.io.File) = download("/app/apk", dest)

    suspend fun downloadCustomGame(id: String, version: String, dest: java.io.File) =
        download("/custom-games/" + enc(id) + "/versions/" + enc(version) + "/package", dest)

    private fun enc(s: String) = java.net.URLEncoder.encode(s, "UTF-8").replace("+", "%20")

    @Serializable
    private data class CustomSessions(val items: List<io.github.cerothen.themis.domain.games.CustomSession>)

    suspend fun uploadCustomSessions(items: List<io.github.cerothen.themis.domain.games.CustomSession>) {
        call("POST", "/custom-games/sessions", json.encodeToString(CustomSessions.serializer(), CustomSessions(items)), auth = true)
    }

    /** Downloads an APK a guardian uploaded, for an install_app command. */
    suspend fun downloadLibraryApk(id: String, dest: java.io.File) = download("/apks/" + java.net.URLEncoder.encode(id, "UTF-8"), dest)

    private suspend fun download(path: String, dest: java.io.File) = withContext(Dispatchers.IO) {
        fun req() = Request.Builder().url(base() + path).header("Authorization", "Bearer ${bearer()}").build()
        val client = http.newBuilder().readTimeout(120, TimeUnit.SECONDS).build()
        client.newCall(req()).execute().use { r ->
            if (!r.isSuccessful) throw HttpException(r.code, "download failed")
            dest.outputStream().use { out -> r.body.byteStream().copyTo(out) }
        }
    }

    @Serializable
    private data class LiveAck(val keepSharing: Boolean = false)

    /** Sends one live-share frame; false means nobody is watching and sharing should stop. */
    suspend fun sendLiveFrame(jpeg: ByteArray): Boolean =
        json.decodeFromString<LiveAck>(callRaw("POST", "/live/frame", jpeg.toRequestBody("image/jpeg".toMediaType()), auth = true)).keepSharing

    suspend fun stopLive() { call("DELETE", "/live/frame", null, auth = true) }

    @Serializable
    data class TimeRequestReply(val id: String, val status: String = "pending")

    /** "Ask for more time"; returns the request (an earlier pending one if there is one). */
    suspend fun askTime(childId: String, minutes: Int, reason: String): TimeRequestReply =
        json.decodeFromString(
            call("POST", "/time-requests", """{"child_id":${q(childId)},"minutes":$minutes,"reason":${q(reason)}}""", auth = true),
        )

    @Serializable
    data class ChoreTick(@SerialName("chore_id") val choreId: String, val status: String)

    @Serializable
    private data class ChoreTicks(val items: List<ChoreTick> = emptyList())

    /** The child ticks a chore done on [day] (local date); returns its status. */
    suspend fun choreDone(childId: String, choreId: String, day: String): String =
        json.decodeFromString<TimeRequestReply>(
            call("POST", "/chores/${java.net.URLEncoder.encode(choreId, "UTF-8")}/done", """{"child_id":${q(childId)},"day":${q(day)}}""", auth = true),
        ).status

    /** Status of each chore ticked on [day], by chore id. */
    suspend fun choresDone(childId: String, day: String): Map<String, String> =
        json.decodeFromString<ChoreTicks>(
            call("GET", "/chores/done?child_id=${java.net.URLEncoder.encode(childId, "UTF-8")}&day=$day", null, auth = true),
        ).items.associate { it.choreId to it.status }

    suspend fun openSocket(listener: WebSocketListener): WebSocket = withContext(Dispatchers.IO) {
        val url = base().replaceFirst("http", "ws") + "/ws"
        http.newWebSocket(Request.Builder().url(url).header("Authorization", "Bearer ${bearer()}").build(), listener)
    }
}

/**
 * Trusts the system CAs, and also a server whose chain contains the certificate with the pinned
 * SHA-256 fingerprint (the server's self-signed CA, trusted in admin mode during enrollment).
 */
private class PinningTrustManager(fingerprint: String) : X509TrustManager {
    private val pin = fingerprint.replace(":", "").lowercase()
    private val system: X509TrustManager = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
        .apply { init(null as KeyStore?) }.trustManagers.filterIsInstance<X509TrustManager>().first()

    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) = system.checkClientTrusted(chain, authType)
    override fun getAcceptedIssuers(): Array<X509Certificate> = system.acceptedIssuers

    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {
        if (chain.any { sha256(it.encoded) == pin }) return
        try { system.checkServerTrusted(chain, authType) } catch (e: CertificateException) {
            throw CertificateException("server certificate is neither publicly trusted nor the pinned CA", e)
        }
    }

    private fun sha256(b: ByteArray) = MessageDigest.getInstance("SHA-256").digest(b).joinToString("") { "%02x".format(it) }
}
