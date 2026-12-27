package io.github.cerothen.themis.agent

import android.app.ActivityManager
import android.app.ApplicationExitInfo
import android.app.usage.UsageStatsManager
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.BatteryManager
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.util.Log
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.app.NotificationManagerCompat
import java.io.File
import java.io.IOException
import java.time.Instant
import java.time.temporal.ChronoUnit

/**
 * What the app does and why, for finding problems on real devices: blocking decisions, check-ins,
 * commands, screen and battery events, setup, calls, live view, games and crashes. Every
 * build keeps it. In filesDir/debug.log, cut to the newest half at [MAX].
 * Read it in Admin info, or in the Logs tab of the web app ([LogStream]). PINs, passwords, tokens
 * and phone numbers are never written.
 */
object DebugLog {
    private const val MAX = 1024 * 1024
    private var file: File? = null
    private val changes = mutableMapOf<String, String>()

    /** Gets each new entry (one or more lines) while the log is being followed. */
    @Volatile private var follower: ((String) -> Unit)? = null

    fun init(ctx: Context) {
        file = File(ctx.filesDir, "debug.log")
        i("App", "started ${ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName} on Android ${Build.VERSION.RELEASE} (SDK ${Build.VERSION.SDK_INT}), ${Build.MANUFACTURER} ${Build.MODEL}")
        runCatching { lastExits(ctx) }
        val prev = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { t, e ->
            e("Crash", "uncaught on ${t.name}", e)
            prev?.uncaughtException(t, e)
        }
    }

    /** Detail, which Android's own log doesn't get. */
    inline fun d(tag: String, msg: () -> String) = write("D", tag, msg(), null)

    /** Like [d], but only when the text differs from the last one of [tag]. */
    inline fun change(tag: String, msg: () -> String) { msg().let { if (differs(tag, it)) write("D", tag, it, null) } }

    fun i(tag: String, msg: String) { Log.i(tag, msg); write("I", tag, msg, null) }
    fun w(tag: String, msg: String, t: Throwable? = null) { Log.w(tag, msg, t); write("W", tag, msg, t) }
    fun e(tag: String, msg: String, t: Throwable? = null) { Log.e(tag, msg, t); write("E", tag, msg, t) }

    @PublishedApi
    @Synchronized
    internal fun differs(tag: String, msg: String) = changes.put(tag, msg) != msg

    @PublishedApi
    @Synchronized
    internal fun write(level: String, tag: String, msg: String, t: Throwable?) {
        val f = file ?: return
        runCatching {
            val entry = buildString {
                append(Instant.now().truncatedTo(ChronoUnit.MILLIS)).append(' ').append(level).append(' ').append(tag).append(": ").append(msg)
                // No connection is everyday life, and where it was noticed says nothing: hours of it would push out the rest.
                if (t is IOException) append(": ").append(generateSequence<Throwable>(t) { it.cause }.take(4).joinToString(", by ") { "${it.javaClass.simpleName} ${it.message}" })
                else if (t != null) append('\n').append(Log.getStackTraceString(t).trimEnd().lines().take(25).joinToString("\n"))
            }
            f.appendText(entry + "\n")
            follower?.invoke(entry)
            if (f.length() > MAX) {
                val text = f.readText()
                f.writeText(text.substring(text.length / 2).substringAfter('\n'))
            }
        }
    }

    @Synchronized
    fun read(): String = file?.takeIf { it.isFile }?.readText() ?: ""

    @Synchronized
    fun clear() { file?.writeText("") }

    /** Returns the log so far and hands every later entry to [onEntry], with none lost between. */
    @Synchronized
    fun follow(onEntry: (String) -> Unit): String { follower = onEntry; return read() }

    fun unfollow() { follower = null }

    /** Why Android ended this app the last times: the first thing to look at when it doesn't stay alive. */
    private fun lastExits(ctx: Context) {
        if (Build.VERSION.SDK_INT < 30) return
        for (x in ctx.getSystemService(ActivityManager::class.java).getHistoricalProcessExitReasons(null, 0, 5)) {
            val why = when (x.reason) {
                ApplicationExitInfo.REASON_EXIT_SELF -> "it ended itself"
                ApplicationExitInfo.REASON_SIGNALED -> "killed by signal ${x.status}"
                ApplicationExitInfo.REASON_LOW_MEMORY -> "low memory"
                ApplicationExitInfo.REASON_CRASH -> "crash"
                ApplicationExitInfo.REASON_CRASH_NATIVE -> "native crash"
                ApplicationExitInfo.REASON_ANR -> "not responding"
                ApplicationExitInfo.REASON_PERMISSION_CHANGE -> "a permission changed"
                ApplicationExitInfo.REASON_EXCESSIVE_RESOURCE_USAGE -> "used too much battery or processor time"
                ApplicationExitInfo.REASON_USER_REQUESTED -> "stopped by a person, or by the maker's cleaner"
                ApplicationExitInfo.REASON_USER_STOPPED -> "the user was stopped"
                ApplicationExitInfo.REASON_DEPENDENCY_DIED -> "something it needs died"
                else -> "other (${x.reason})"
            }
            i("Exit", "${Instant.ofEpochMilli(x.timestamp)} $why${x.description?.let { ": $it" } ?: ""}")
        }
    }

    /** Everything about this device that decides whether blocking and staying alive can work. */
    fun state(ctx: Context) {
        fun line(name: String, value: () -> Any?) = d("State") { "$name: ${runCatching { value() }.getOrElse { "? (${it.message})" }}" }
        val app = AgentApp.from(ctx)
        val e = app.enforcer
        val power = ctx.getSystemService(PowerManager::class.java)
        line("device") { "${Build.MANUFACTURER} ${Build.MODEL} (${Build.PRODUCT}), build ${Build.DISPLAY}, security patch ${Build.VERSION.SECURITY_PATCH}" }
        line("control") { "${e.tier}; device owner ${e.isDeviceOwner}, admin ${e.isAdminActive}, accessibility on ${e.hasAccessibility} and running ${BlockerAccessibilityService.service() != null}, usage access ${e.hasUsageAccess}" }
        line("battery") { "optimisation off for this app ${power.isIgnoringBatteryOptimizations(ctx.packageName)}, saver ${power.isPowerSaveMode}, dozing ${power.isDeviceIdleMode}, ${ctx.getSystemService(BatteryManager::class.java).getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY)}%" }
        if (Build.VERSION.SDK_INT >= 28) line("background") {
            "restricted ${ctx.getSystemService(ActivityManager::class.java).isBackgroundRestricted}, standby bucket ${ctx.getSystemService(UsageStatsManager::class.java).appStandbyBucket} (10 active, 40 rare, 45 restricted)"
        }
        line("notices") { "shown ${NotificationManagerCompat.from(ctx).areNotificationsEnabled()}" }
        line("permissions refused") {
            val info = ctx.packageManager.getPackageInfo(ctx.packageName, PackageManager.GET_PERMISSIONS)
            info.requestedPermissions.orEmpty().filter { ctx.checkSelfPermission(it) != PackageManager.PERMISSION_GRANTED }.joinToString { it.substringAfterLast('.') }.ifEmpty { "none" }
        }
        line("network") {
            val cm = ctx.getSystemService(ConnectivityManager::class.java)
            cm.getNetworkCapabilities(cm.activeNetwork)?.let { "validated ${it.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)}, VPN ${it.hasTransport(NetworkCapabilities.TRANSPORT_VPN)}, Wi-Fi ${it.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)}" } ?: "none"
        }
        line("VPN wanted") { NetworkControl.modeNow(ctx) }
        line("rules") { app.store.rules?.let { "revision ${it.revision}, made ${it.generatedAt}" } ?: "none" }
        line("phone") { "telephony ${CallControl.hasTelephony(ctx)}" + if (Build.VERSION.SDK_INT >= 29) ", screening ${CallControl.holds(ctx, android.app.role.RoleManager.ROLE_CALL_SCREENING)}, redirection ${CallControl.holds(ctx, android.app.role.RoleManager.ROLE_CALL_REDIRECTION)}" else "" }
        line("not available") { e.capabilities().filter { !it.available }.joinToString("; ") { "${it.feature} (${it.reason})" } }
    }
}

/** Shows the log with Copy, Share and Clear, from the admin menu. */
class DebugLogActivity : ComponentActivity() {
    private var text by mutableStateOf("")

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        text = DebugLog.read()
        setContent {
            BrandTheme {
                Surface(Modifier.fillMaxSize()) {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Button(onClick = { share() }) { Text(stringResource(R.string.log_share)) }
                            OutlinedButton(onClick = { copy() }) { Text(stringResource(R.string.log_copy)) }
                            OutlinedButton(onClick = { text = DebugLog.read() }) { Text(stringResource(R.string.log_refresh)) }
                            OutlinedButton(onClick = { DebugLog.clear(); text = "" }) { Text(stringResource(R.string.log_clear)) }
                            OutlinedButton(onClick = { finish() }) { Text(stringResource(R.string.close)) }
                        }
                        val shown = text.takeLast(200_000)
                        SelectionContainer {
                            Text(
                                shown.ifEmpty { stringResource(R.string.log_empty) }, fontFamily = FontFamily.Monospace, fontSize = 11.sp,
                                modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState(Int.MAX_VALUE)).horizontalScroll(rememberScrollState()),
                            )
                        }
                    }
                }
            }
        }
    }

    private fun report() = "${SyncStatus.report()}\n\n--- log ---\n${DebugLog.read()}"

    private fun copy() {
        getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText(getString(R.string.log_title), report().takeLast(500_000)))
    }

    private fun share() {
        val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_SUBJECT, getString(R.string.log_title)).putExtra(Intent.EXTRA_TEXT, report().takeLast(400_000))
        startActivity(Intent.createChooser(send, getString(R.string.log_send)))
    }

    companion object {
        fun intent(ctx: Context) = Intent(ctx, DebugLogActivity::class.java)
    }
}
