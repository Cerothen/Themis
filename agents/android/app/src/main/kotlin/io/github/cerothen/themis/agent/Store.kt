package io.github.cerothen.themis.agent

import android.content.Context
import androidx.core.content.edit
import io.github.cerothen.themis.domain.LedgerEntry
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.withLocalTempWindows
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json
import java.io.File

/** Everything the agent keeps between runs. Small values in preferences, lists in files. */
class Store(private val context: Context) {
    private val prefs = context.getSharedPreferences("agent", Context.MODE_PRIVATE)
    private val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }

    var serverUrl: String?
        get() = prefs.getString("serverUrl", null)
        set(v) = prefs.edit { putString("serverUrl", v) }
    /** Device Owner screen lock reset token (base64), registered by [LockPassword]. */
    var lockResetToken: String?
        get() = prefs.getString("lockResetToken", null)
        set(v) = prefs.edit { putString("lockResetToken", v) }
    /** What wake method was last registered with the server ("fcm:<project>", "unifiedpush:<distributor>"), or null. */
    var wakeRegistered: String?
        get() = prefs.getString("wakeRegistered", null)
        set(v) = prefs.edit { putString("wakeRegistered", v) }
    /** The Firebase app values from the server (JSON), so FCM can start before the first check-in. */
    var wakeFcm: String?
        get() = prefs.getString("wakeFcm", null)
        set(v) = prefs.edit { putString("wakeFcm", v) }
    var caFingerprint: String?
        get() = prefs.getString("ca", null)
        set(v) = prefs.edit { putString("ca", v) }
    var deviceId: String?
        get() = prefs.getString("deviceId", null)
        set(v) = prefs.edit { putString("deviceId", v) }
    var childId: String?
        get() = prefs.getString("childId", null)
        set(v) = prefs.edit { putString("childId", v) }
    /** The child who picked themselves on a shared tablet (login mode `ask`); cleared at screen off. */
    var sessionChildId: String?
        get() = prefs.getString("sessionChildId", null)
        set(v) = prefs.edit { putString("sessionChildId", v) }
    var checkinScreenOnSec: Int
        get() = prefs.getInt("checkinOn", 5 * 60)
        set(v) = prefs.edit { putInt("checkinOn", v) }
    var checkinScreenOffSec: Int
        get() = prefs.getInt("checkinOff", 20 * 60)
        set(v) = prefs.edit { putInt("checkinOff", v) }
    /** Wall-clock millis until which restrictions are paused by the override PIN or a command. */
    var pausedUntil: Long
        get() = prefs.getLong("pausedUntil", 0)
        set(v) = prefs.edit { putLong("pausedUntil", v) }
    var pinFailures: Int
        get() = prefs.getInt("pinFailures", 0)
        set(v) = prefs.edit { putInt("pinFailures", v) }
    /** Hash of the installed-app list last sent to the server. */
    var appsHash: Int
        get() = prefs.getInt("appsHash", 0)
        set(v) = prefs.edit { putInt("appsHash", v) }
    /** Highest ledger device_seq the server has accepted. */
    var uploadedSeq: Long
        get() = prefs.getLong("uploadedSeq", 0)
        set(v) = prefs.edit { putLong("uploadedSeq", v) }
    /** Highest app versionCode already downloaded and offered for install. */
    var offeredVersion: Long
        get() = prefs.getLong("offeredVersion", 0)
        set(v) = prefs.edit { putLong("offeredVersion", v) }
    /** When the child skipped earning questions, for the skip budget. */
    var skips: List<java.time.Instant>
        get() = prefs.getString("skips", "").orEmpty().split(',').filter { it.isNotBlank() }.mapNotNull { runCatching { java.time.Instant.parse(it) }.getOrNull() }
        set(v) = prefs.edit { putString("skips", v.joinToString(",")) }
    /** "requestId|epochMillis" of the child's pending "Ask for more time", if any. */
    var pendingTimeRequest: String?
        get() = prefs.getString("pendingTimeRequest", null)
        set(v) = prefs.edit { putString("pendingTimeRequest", v) }
    /** The window the child was last in ("child|ref"), so the tablet can bank it when it ends. */
    var lastOccurrence: String?
        get() = prefs.getString("lastOcc", null)
        set(v) = prefs.edit { putString("lastOcc", v) }
    /** Banked time the child chose to use in a window: "child|ref|seconds". */
    var bankChoice: String?
        get() = prefs.getString("bankChoice", null)
        set(v) = prefs.edit { putString("bankChoice", v) }
    /** The window ("child|ref") the bank question was last shown for, so it is asked once. */
    var bankAsked: String?
        get() = prefs.getString("bankAsked", null)
        set(v) = prefs.edit { putString("bankAsked", v) }
    /** The newest call-log id uploaded. */
    var uploadedCallId: Long
        get() = prefs.getLong("uploadedCallId", -1)
        set(v) = prefs.edit { putLong("uploadedCallId", v) }
    /** When this device last placed an emergency call (call rules stay off 2 hours). */
    var lastEmergencyCallAt: Long
        get() = prefs.getLong("lastSos", 0)
        set(v) = prefs.edit { putLong("lastSos", v) }
    var nextSeq: Long
        get() = prefs.getLong("seq", 1)
        set(v) = prefs.edit { putLong("seq", v) }
    /** Packages a guardian suspended by command, on top of the schedule. */
    var manualSuspended: Set<String>
        get() = prefs.getStringSet("manualSuspended", emptySet())!!
        set(v) = prefs.edit { putStringSet("manualSuspended", v) }

    val enrolled: Boolean get() = deviceId != null && serverUrl != null

    private val rulesFile get() = File(context.filesDir, "rules.json")
    private val usageFile get() = File(context.filesDir, "usage.json")
    private val usageSer = ListSerializer(io.github.cerothen.themis.domain.AppUsageDay.serializer())

    /** Foreground time per app, child and day for the last few days (absolute totals). */
    var usage: List<io.github.cerothen.themis.domain.AppUsageDay>
        get() = runCatching { json.decodeFromString(usageSer, usageFile.readText()) }.getOrDefault(emptyList())
        set(v) = usageFile.writeText(json.encodeToString(usageSer, v))

    private val dnsFile get() = File(context.filesDir, "dns.json")
    private val dnsSer = ListSerializer(io.github.cerothen.themis.domain.DnsDay.serializer())

    /** DNS filter lookups per domain, child and day for the last few days (absolute totals). */
    var dns: List<io.github.cerothen.themis.domain.DnsDay>
        get() = runCatching { json.decodeFromString(dnsSer, dnsFile.readText()) }.getOrDefault(emptyList())
        set(v) = dnsFile.writeText(json.encodeToString(dnsSer, v))

    private val attemptsFile get() = File(context.filesDir, "attempts.json")
    private val attemptsSer = ListSerializer(io.github.cerothen.themis.domain.questions.Attempt.serializer())

    /** Earning attempts not yet accepted by the server. */
    var attempts: List<io.github.cerothen.themis.domain.questions.Attempt>
        get() = runCatching { json.decodeFromString(attemptsSer, attemptsFile.readText()) }.getOrDefault(emptyList())
        set(v) = attemptsFile.writeText(json.encodeToString(attemptsSer, v))

    private val customSessionsFile get() = File(context.filesDir, "custom_sessions.json")
    private val customSessionsSer = ListSerializer(io.github.cerothen.themis.domain.games.CustomSession.serializer())

    /** Custom game sessions not yet accepted by the server. */
    var customSessions: List<io.github.cerothen.themis.domain.games.CustomSession>
        @Synchronized get() = runCatching { json.decodeFromString(customSessionsSer, customSessionsFile.readText()) }.getOrDefault(emptyList())
        @Synchronized set(v) = customSessionsFile.writeText(json.encodeToString(customSessionsSer, v))

    @Synchronized
    fun addCustomSession(s: io.github.cerothen.themis.domain.games.CustomSession) { customSessions = (customSessions + s).takeLast(2000) }

    @Synchronized
    fun dropCustomSessions(ids: Set<String>) { customSessions = customSessions.filterNot { it.id in ids } }

    private val sharedFile get() = File(context.filesDir, "shared_time.json")

    /** Each child's time from their other devices, as last fetched. */
    var shared: io.github.cerothen.themis.domain.SharedTime?
        get() = runCatching { io.github.cerothen.themis.domain.SharedTime.fromJson(sharedFile.readText()) }.getOrNull()
        set(v) { if (v == null) sharedFile.delete() else sharedFile.writeText(v.toJson()) }

    private val overuseFile get() = File(context.filesDir, "overuse.json")
    private val overuseSer = ListSerializer(io.github.cerothen.themis.domain.Overuse.serializer())

    /** Limits gone past (devices offline), largest amount per window; sent with uploads. */
    var overuse: List<io.github.cerothen.themis.domain.Overuse>
        @Synchronized get() = runCatching { json.decodeFromString(overuseSer, overuseFile.readText()) }.getOrDefault(emptyList())
        @Synchronized set(v) = overuseFile.writeText(json.encodeToString(overuseSer, v))

    /** Ledger seq the server held when [shared] was fetched. */
    val sharedSeq: Long get() = shared?.ledgerSeq ?: 0

    private val localTempFile get() = File(context.filesDir, "temp_windows.json")
    private val localTempSer = ListSerializer(io.github.cerothen.themis.domain.LocalTempWindow.serializer())

    /** Temporary windows started from the admin menu; kept a day after they end. */
    var localTemp: List<io.github.cerothen.themis.domain.LocalTempWindow>
        @Synchronized get() = runCatching { json.decodeFromString(localTempSer, localTempFile.readText()) }.getOrDefault(emptyList())
        @Synchronized set(v) = localTempFile.writeText(json.encodeToString(localTempSer, v))

    @Synchronized
    fun addLocalTemp(w: io.github.cerothen.themis.domain.LocalTempWindow) {
        val cutoff = System.currentTimeMillis() - 86_400_000L
        localTemp = localTemp.filter { it.window.endsAt > cutoff } + w
    }

    @Synchronized
    fun markTempUploaded(ids: Set<String>) {
        localTemp = localTemp.map { if (it.window.id in ids) it.copy(uploaded = true) else it }
    }

    private val webFile get() = File(context.filesDir, "web.json")
    private val webSer = ListSerializer(io.github.cerothen.themis.domain.WebVisit.serializer())

    /** Browser visits not yet accepted by the server. */
    var web: List<io.github.cerothen.themis.domain.WebVisit>
        get() = runCatching { json.decodeFromString(webSer, webFile.readText()) }.getOrDefault(emptyList())
        set(v) = webFile.writeText(json.encodeToString(webSer, v))

    private val ledgerFile get() = File(context.filesDir, "ledger.json")
    private val ledgerSer = ListSerializer(LedgerEntry.serializer())

    /** The rules bundle, with temporary windows started here that the server doesn't list yet. */
    var rules: RulesBundle?
        get() = runCatching { RulesBundle.fromJson(rulesFile.readText()) }.getOrNull()?.withLocalTempWindows(localTemp)
        set(v) { if (v == null) rulesFile.delete() else rulesFile.writeText(v.toJson()) }

    /** Ledger entries kept for 30 days (retention); the server holds the full history. */
    var ledger: List<LedgerEntry>
        get() = runCatching { json.decodeFromString(ledgerSer, ledgerFile.readText()) }.getOrDefault(emptyList())
        set(v) = ledgerFile.writeText(json.encodeToString(ledgerSer, v))

    fun clear() {
        prefs.edit { clear() }
        rulesFile.delete()
        ledgerFile.delete()
        sharedFile.delete()
        overuseFile.delete()
        attemptsFile.delete()
        usageFile.delete()
        dnsFile.delete()
        webFile.delete()
    }
}
