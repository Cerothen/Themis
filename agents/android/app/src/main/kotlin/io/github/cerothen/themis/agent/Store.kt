package io.github.cerothen.themis.agent

import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit
import io.github.cerothen.themis.domain.AppTime
import io.github.cerothen.themis.domain.AppUsageDay
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.DnsDay
import io.github.cerothen.themis.domain.Answer
import io.github.cerothen.themis.domain.Played
import io.github.cerothen.themis.domain.LedgerEntry
import io.github.cerothen.themis.domain.LocalTempWindow
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.Segment
import io.github.cerothen.themis.domain.SharedState
import io.github.cerothen.themis.domain.SilentClock
import io.github.cerothen.themis.domain.WifiHelp
import io.github.cerothen.themis.domain.during
import io.github.cerothen.themis.domain.games.CustomSession
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.nullable
import kotlinx.serialization.builtins.serializer
import java.io.File
import java.time.Instant
import kotlin.properties.ReadWriteProperty
import kotlin.reflect.KProperty

/** The window a child was last in, so its unused banked time can be returned when it ends. */
@Serializable
data class LastWindow(val childId: String, val ref: String, val segment: Segment)

/** The store page is open for one app until [until] (epoch ms) after a parent approved it. */
@Serializable
data class InstallWindow(val childId: String?, val packageName: String, val until: Long)

/** Everything the agent keeps between runs: small values in preferences, the rest in files. */
class Store(private val context: Context) {
    private val prefs = context.getSharedPreferences("agent", Context.MODE_PRIVATE)
    private val files = mutableListOf<JsonFile<*>>()

    private fun text() = Pref(SharedPreferences::getString, SharedPreferences.Editor::putString, null)
    private fun long(default: Long = 0) = Pref(SharedPreferences::getLong, SharedPreferences.Editor::putLong, default)
    private fun int(default: Int = 0) = Pref(SharedPreferences::getInt, SharedPreferences.Editor::putInt, default)
    private fun flag() = Pref(SharedPreferences::getBoolean, SharedPreferences.Editor::putBoolean, false)

    private inner class Pref<T>(val read: SharedPreferences.(String, T) -> T, val write: SharedPreferences.Editor.(String, T) -> SharedPreferences.Editor, val default: T) : ReadWriteProperty<Store, T> {
        override fun getValue(thisRef: Store, property: KProperty<*>): T = prefs.read(property.name, default)
        override fun setValue(thisRef: Store, property: KProperty<*>, value: T) = prefs.edit { write(property.name, value) }
    }

    /** A value kept in memory and written to one JSON file, whole and atomically. */
    private inner class JsonFile<T>(name: String, private val ser: KSerializer<T>, private val empty: T) : ReadWriteProperty<Store, T> {
        private val file = File(context.filesDir, name)
        private var cached: T? = null
        init { files += this }

        @Synchronized
        override fun getValue(thisRef: Store, property: KProperty<*>): T =
            cached ?: (runCatching { RulesBundle.json.decodeFromString(ser, file.readText()) }.getOrNull() ?: empty).also { cached = it }

        @Synchronized
        override fun setValue(thisRef: Store, property: KProperty<*>, value: T) {
            cached = value
            val tmp = File(file.path + ".tmp")
            tmp.writeText(RulesBundle.json.encodeToString(ser, value))
            tmp.renameTo(file)
        }

        @Synchronized
        fun clear() { file.delete(); cached = null }
    }

    private fun <T> list(name: String, ser: KSerializer<T>) = JsonFile(name, ListSerializer(ser), emptyList())

    // --- Server link ----------------------------------------------------------------------

    var serverUrl: String? by text()
    var deviceId: String? by text()
    /** SHA-256 of the certificate authority every answer must lead back to. */
    var caFingerprint: String? by text()
    /** SHA-256 of the server's own TLS authority, or null when its certificate is public. */
    var tlsFingerprint: String? by text()
    /** Accept any TLS certificate, chosen at enrolment or by the server's settings. */
    var anyCertificate: Boolean by flag()
    /** This device's certificate, base64 DER. */
    var certificate: String? by text()
    /** The server's identity chain, base64 DER, comma separated. */
    var serverChain: String? by text()
    /** Why the server doesn't accept the device now: "", "reconnect_pending" or "cert_rejected". */
    var linkProblem: String? by text()
    /** The last version handshake: "", "update_agent" or "update_server". */
    var handshake: String? by text()
    /** When the child was last told that the server can't be verified. */
    var untrustedToldAt: Long by long()
    /** An unverifiable server was met and parents haven't been told yet. */
    var untrustedUnreported: Boolean by flag()
    var clock: SilentClock by JsonFile("silent_clock.json", SilentClock.serializer(), SilentClock())
    var wifiHelp: WifiHelp by JsonFile("wifi_help.json", WifiHelp.serializer(), WifiHelp())
    /** In another user account of a device: the id of that device. */
    var accountOf: String? by text()
    /** What the Device Owner handed this account to enrol with, until that worked (JSON). */
    var pendingAccount: String? by text()
    /** User accounts this app made on the device: Android's serial number to the name. */
    var accounts: Map<String, String> by JsonFile("accounts.json", MapSerializer(String.serializer(), String.serializer()), emptyMap())
    /** Another user account is on the screen (Android 11 and older, where it can't be asked). */
    var behind: Boolean by flag()
    val enrolled: Boolean get() = deviceId != null && serverUrl != null

    /** Device Owner screen lock reset token (base64), registered by [LockPassword]. */
    var lockResetToken: String? by text()
    /** What wake method was last registered with the server ("fcm:<project>", "unifiedpush:<distributor>"), or null. */
    var wakeRegistered: String? by text()
    /** The server takes UnifiedPush addresses, so a push app that isn't registered yet is worth keeping too. */
    var wakeOffered: Boolean by flag()
    /** The last wake-ups didn't arrive, so check-ins don't count on them. */
    var wakeUnreliable: Boolean by flag()
    /** When [SelfHelp] last tried, in wall-clock millis. */
    var selfHelpAt: Long by long()
    /** The push app this device protects from being uninstalled or stopped, as Device Owner. */
    var wakeGuarded: String? by text()
    /** The device's screen timeout (ms) from before the rules set one. */
    var screenTimeoutBefore: String? by text()
    /** The Firebase app values from the server (JSON), so FCM can start before the first check-in. */
    var wakeFcm: String? by text()
    /** Why the last update of this app didn't work. */
    var updateProblem: UpdateProblem? by JsonFile("update_problem.json", UpdateProblem.serializer().nullable, null)
    /** A parent gave this app root and it hasn't been refused since ([Root]). */
    var root: Boolean by flag()
    /** Other apps of this kind that this one, as Device Owner, switched off ([OtherAgents]). */
    var otherAgentsOff: List<String> by list("other_agents_off.json", String.serializer())

    // --- Who and what now -----------------------------------------------------------------

    /** The child who signed in; forgotten at screen off, so that the device's own child is back. */
    var sessionChildId: String? by text()
    /** Wall-clock millis until which restrictions are paused by the override PIN or a command. */
    var pausedUntil: Long by long()

    /** This app turned wireless debugging on and has to turn it off again. */
    var debuggingOn: Boolean by flag()
    /** Wrong sign-ins and PINs of the last minute, so a restart doesn't clear them. */
    var wrongTries: Int by int()
    /** Where the child moved the [CountdownBar]: the shares of the free room beside and above it. */
    var countdownAt: String? by text()
    /** Sign-in hash to what [QuickCheck] keeps of the secret behind it. */
    var quickChecks: Map<String, String> by JsonFile("quick_checks.json", MapSerializer(String.serializer(), String.serializer()), emptyMap())
    /** Apps a parent suspended by command, on top of the rules. */
    var manualSuspended: Set<String>
        get() = prefs.getStringSet("manualSuspended", emptySet())!!
        set(v) = prefs.edit { putStringSet("manualSuspended", v) }
    var installWindow: InstallWindow? by JsonFile("install_window.json", InstallWindow.serializer().nullable, null)
    /** The home screen Android was told to open always; null when the person decides. */
    var homePinned: String? by text()
    /** The person wants this app's home screen although no policy asks for it. */
    var homeOffered: Boolean by flag()
    /** Launchers and other apps Android refused to block, so the home screen shows them only when a parent chose them. */
    var unblockable: Set<String>
        get() = prefs.getStringSet("unblockable", emptySet())!!
        set(v) = prefs.edit { putStringSet("unblockable", v) }
    /** Wi-Fi networks this app added: SSID to a hash of its settings. */
    var wifiAdded: Map<String, Int> by JsonFile("wifi_added.json", MapSerializer(String.serializer(), Int.serializer()), emptyMap())
    /** Which places the device is inside. */
    var insidePlaces: Map<String, Boolean> by JsonFile("places.json", MapSerializer(String.serializer(), kotlinx.serialization.serializer<Boolean>()), emptyMap())
    /** Sign-in hash to the picture it was made from, found once because it is slow. */
    var symbols: Map<String, String> by JsonFile("symbols.json", MapSerializer(String.serializer(), String.serializer()), emptyMap())

    // --- Rules and time -------------------------------------------------------------------

    /** The rules as the server sent them. */
    var received: RulesBundle? by JsonFile("rules.json", RulesBundle.serializer().nullable, null)
    /** The policies with triggers that apply now, found by [TriggerWatch]; none after a restart. */
    @Volatile var active: Set<String> = emptySet()
    private var effective: Triple<RulesBundle, Set<String>, RulesBundle>? = null

    /** The rules in force: [received], with the policies in [active]. */
    val rules: RulesBundle?
        @Synchronized get() {
            val b = received ?: return null
            val now = active
            effective?.let { (from, with, made) -> if (from === b && with == now) return made }
            return b.during(now).also { effective = Triple(b, now, it) }
        }
    /** The version of this app that fetched [received]. An older one left out what it didn't know. */
    var rulesBy: String? by text()

    /** Whether to fetch the rules again: they changed, the app was updated, or they run out soon (they cover a week). */
    fun rulesOutdated(revision: Long, app: String?, now: Instant = Instant.now()): Boolean {
        val r = received ?: return true
        val made = runCatching { Instant.parse(r.generatedAt) }.getOrNull() ?: return true
        return r.revision != revision || rulesBy != app || made < now.minusSeconds(12 * 3600)
    }
    /** Every child's time from their other devices, as last fetched. */
    var shared: SharedState by JsonFile("shared.json", SharedState.serializer(), SharedState())
    /** Temporary windows started here, until the bundle carries them. */
    var localTemp: List<LocalTempWindow> by list("temp_windows.json", LocalTempWindow.serializer())
    var ledger: List<LedgerEntry> by list("ledger.json", LedgerEntry.serializer())
    /** Highest ledger seq the server has accepted. */
    var uploadedSeq: Long by long()
    var nextSeq: Long by long(1)
    var lastWindow: LastWindow? by JsonFile("last_window.json", LastWindow.serializer().nullable, null)
    /** Banked time the child chose to use in a window: "child|ref|seconds". */
    var bankChoice: String? by text()
    /** The window ("child|ref") the bank question was last shown for, so it is asked once. */
    var bankAsked: String? by text()
    /** The window ("child|ref") whose overuse was last reported. */
    var overuseTold: String? by text()
    /** When the child skipped earning questions ("child|time"), for the skip budget. */
    var skips: List<String> by list("skips.json", String.serializer())

    /** Each child's answers in their latest earning window. */
    var answers: List<Answer> by list("answers.json", Answer.serializer())
    /** The games that came up in each child's latest earning window. */
    var played: List<Played> by list("played.json", Played.serializer())

    // --- Waiting to upload ----------------------------------------------------------------

    /** Foreground time per app, child and day for the last few days (absolute totals). */
    var usage: List<AppUsageDay> by list("usage.json", AppUsageDay.serializer())
    /** When apps were in front, until the server has it. */
    var appTimes: List<AppTime> by list("app_times.json", AppTime.serializer())
    /** The one in front now, so that a restart doesn't lose it. */
    var appTimeOpen: AppTime? by JsonFile("app_time_open.json", AppTime.serializer().nullable, null)
    /** DNS lookups per domain, child and day for the last few days (absolute totals). */
    var dns: List<DnsDay> by list("dns.json", DnsDay.serializer())
    /** Everything else that happened, oldest first. */
    var events: List<DeviceEvent> by list("events.json", DeviceEvent.serializer())
    var customSessions: List<CustomSession> by list("custom_sessions.json", CustomSession.serializer())
    /** Ids of rounds that were clicked through, until the server knows. */
    var revokedSessions: List<String> by list("revoked_sessions.json", String.serializer())
    /** The newest call-log id uploaded; -1 before the first look. */
    var uploadedCallId: Long by long(-1)
    /** When this device last placed an emergency call (call rules stay off 2 hours). */
    var lastEmergencyCallAt: Long by long()
    /** Hash of the installed-app list last sent to the server. */
    var appsHash: Int by int()

    @Synchronized
    fun takeSeq(): Long = nextSeq.also { nextSeq = it + 1 }

    @Synchronized
    fun addEvent(e: DeviceEvent) { events = (events + e).takeLast(5000) }

    @Synchronized
    fun addAppTime(t: AppTime) { appTimes = (appTimes + t).takeLast(5000) }

    @Synchronized
    fun dropAppTimes(sent: List<AppTime>) { val gone = sent.toSet(); appTimes = appTimes.filterNot { it in gone } }

    @Synchronized
    fun dropEvents(sent: List<DeviceEvent>) { val gone = sent.toSet(); events = events.filterNot { it in gone } }

    @Synchronized
    fun addCustomSession(s: CustomSession) { customSessions = (customSessions + s).takeLast(2000) }

    @Synchronized
    fun dropCustomSessions(ids: Set<String>) { customSessions = customSessions.filterNot { it.id in ids } }

    @Synchronized
    fun revokeSessions(ids: List<String>) { revokedSessions = revokedSessions + ids }

    @Synchronized
    fun dropRevoked(sent: Set<String>) { revokedSessions = revokedSessions.filterNot { it in sent } }

    /** The games that came up in a child's earning window, oldest first. */
    fun playedIn(child: String, ref: String): List<String> = played.firstOrNull { it.childId == child && it.ref == ref }?.games.orEmpty()

    /** Adds a game to those; a new window starts afresh. */
    @Synchronized
    fun addPlayed(child: String, ref: String, key: String) {
        played = played.filter { it.childId != child } + Played(child, ref, (playedIn(child, ref) + key).takeLast(1000))
    }

    /** Adds a window, in place of the child's others. */
    @Synchronized
    fun addLocalTemp(w: LocalTempWindow) {
        val now = java.time.Instant.now()
        localTemp = localTemp.filter { it.childId != w.childId && Segment.parseInstant(it.endsAt) > now } + w
    }

    @Synchronized
    fun markTempUploaded(ids: Set<String>) { localTemp = localTemp.map { if (it.id in ids) it.copy(uploaded = true) else it } }

    fun clear() {
        val given = root // by the device's owner, whatever server it belongs to
        prefs.edit { clear() }
        root = given
        active = emptySet()
        files.forEach { it.clear() }
        File(context.filesDir, "lists").deleteRecursively()
        File(context.filesDir, "avatars").deleteRecursively()
    }
}
