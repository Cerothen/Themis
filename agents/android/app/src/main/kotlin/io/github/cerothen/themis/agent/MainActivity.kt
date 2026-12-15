package io.github.cerothen.themis.agent

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.os.SystemClock
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import io.github.cerothen.themis.domain.ApkStamp
import io.github.cerothen.themis.domain.EnrollmentTicket
import io.github.cerothen.themis.domain.LocalTempWindow
import io.github.cerothen.themis.domain.TempWindow
import io.github.cerothen.themis.domain.PinGuard
import io.github.cerothen.themis.domain.PinHash
import kotlinx.coroutines.launch
import kotlinx.serialization.json.jsonPrimitive
import java.io.File

private enum class Screen { SETUP, STATUS, PIN, ADMIN, LICENSES, SYNC }

/** Setup before enrollment; afterwards a status page, the override PIN pad and admin mode. */
class MainActivity : ComponentActivity() {
    private val app get() = AgentApp.from(this)
    private var screen by mutableStateOf(Screen.STATUS)
    private var ticket by mutableStateOf<EnrollmentTicket?>(null)
    private var message by mutableStateOf<String?>(null)
    private var licenseText by mutableStateOf<String?>(null)

    /** Android's VPN consent for the DNS filter (tablets without Device Owner always-on). */
    private val vpnConsent = registerForActivityResult(androidx.activity.result.contract.ActivityResultContracts.StartActivityForResult()) {
        Thread { NetworkControl.reapply(applicationContext) }.start()
        screen = Screen.STATUS
    }

    private val scan = registerForActivityResult(ScanContract()) { r ->
        r.contents?.let { text ->
            ticket = EnrollmentTicket.parse(text)
            message = if (ticket == null) "That QR code isn't an enrollment code." else null
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        screen = if (app.store.enrolled) Screen.STATUS else Screen.SETUP
        // A preconfigured APK carries its enrollment ticket in the signing block.
        if (!app.store.enrolled) ticket = runCatching { ApkStamp.read(File(applicationInfo.sourceDir)) }.getOrNull()?.let(EnrollmentTicket::parse)
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    Column(Modifier.padding(24.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                        message?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                        when (screen) {
                            Screen.SETUP -> Setup()
                            Screen.STATUS -> Status()
                            Screen.PIN -> PinPad()
                            Screen.ADMIN -> Admin()
                            Screen.SYNC -> SyncPage()
                            Screen.LICENSES -> LicensesPage()
                        }
                    }
                }
            }
        }
    }

    /** Opening the app syncs at once (check-in, rules, uploads) when it is set up. */
    override fun onResume() {
        super.onResume()
        if (app.store.enrolled) runCatching { AgentService.checkinNow(this) }
    }

    @Composable
    private fun Setup() {
        val scope = rememberCoroutineScope()
        var url by remember { mutableStateOf(ticket?.url ?: "https://") }
        var token by remember { mutableStateOf(ticket?.token ?: "") }
        var ca by remember { mutableStateOf(ticket?.caFingerprint ?: "") }
        var busy by remember { mutableStateOf(false) }
        ticket?.let { url = it.url; token = it.token; ca = it.caFingerprint ?: "" }
        Text("Connect this device", style = MaterialTheme.typography.headlineSmall)
        Text("Scan the enrollment QR code from the admin console, or type the server address and token.")
        Button(onClick = { scan.launch(ScanOptions().setDesiredBarcodeFormats(ScanOptions.QR_CODE).setBeepEnabled(false)) }) { Text("Scan QR code") }
        OutlinedTextField(url, { url = it }, label = { Text("Server address") }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(token, { token = it }, label = { Text("Enrollment token") }, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(ca, { ca = it }, label = { Text("Self-signed CA fingerprint (optional)") }, modifier = Modifier.fillMaxWidth())
        if (ca.isNotBlank()) Text("The server's own certificate will be trusted only if its SHA-256 fingerprint matches.")
        Button(enabled = !busy && url.startsWith("http") && token.isNotBlank(), onClick = {
            busy = true
            scope.launch {
                message = enroll(url.trim(), token.trim(), ca.trim().ifBlank { null })
                busy = false
            }
        }) { Text(if (busy) "Connecting…" else "Connect") }
        if (BuildConfig.DEBUG) TextButton(onClick = { startActivity(GameLabActivity.intent(this@MainActivity)) }) { Text("Game lab (debug)") }
        TextButton(onClick = { screen = Screen.LICENSES }) { Text("Open-source licenses") }
    }

    private suspend fun enroll(url: String, token: String, ca: String?): String? {
        val s = app.store
        s.serverUrl = url
        s.caFingerprint = ca
        app.client.reconfigure()
        return try {
            DeviceKey.reset()
            val name = Settings.Global.getString(contentResolver, Settings.Global.DEVICE_NAME) ?: Build.MODEL
            val r = app.client.enroll(token, name)
            s.deviceId = r.deviceId
            s.checkinScreenOnSec = r.checkinScreenOnSec
            s.checkinScreenOffSec = r.checkinScreenOffSec
            (r.preset ?: ticket?.preset)?.get("childId")?.jsonPrimitive?.content?.let { s.childId = it }
            AgentService.start(this)
            screen = Screen.ADMIN // straight to the control-type setup
            null
        } catch (e: Exception) {
            s.serverUrl = null
            "Couldn't connect: ${e.message}"
        }
    }

    @Composable
    private fun Status() {
        val e = app.enforcer
        val p = remember { e.policy() }
        Text("This device is managed", style = MaterialTheme.typography.headlineSmall)
        Text("A guardian sets when apps can be used and can view the screen.")
        Text(
            when {
                p == null -> "Waiting for rules from the server."
                p.blockReason != null -> "Apps are locked right now."
                p.remainingSeconds != null -> "${(p.remainingSeconds!! + 59) / 60} minutes left."
                else -> "No time limit right now."
            },
        )
        if (!e.canBlock) {
            Text(
                "This tablet can't block apps yet (control level: ${e.tier.wire.replace('_', ' ')}). A guardian can fix this in Admin mode: set up Device Owner, or turn on the accessibility service.",
                color = MaterialTheme.colorScheme.error,
            )
        }
        val netMode = NetworkControl.mode(app.store.rules?.network)
        if (netMode != NetworkControl.Mode.NONE && NetworkControl.needsConsent(this@MainActivity)) {
            val what = if (netMode == NetworkControl.Mode.DNS) "the DNS filter" else "a VPN tunnel"
            Text("A guardian turned on $what. Android needs permission to start it.", color = MaterialTheme.colorScheme.error)
            Button(onClick = { NetworkControl.consentIntent(this@MainActivity)?.let { vpnConsent.launch(it) } }) { Text("Allow it") }
        }
        if (p?.occurrence?.window?.earns == true && p.child?.earning != null) {
            Button(onClick = { startActivity(EarningActivity.intent(this@MainActivity)) }) { Text("Earn more time") }
        }
        if (p?.child != null) {
            Button(onClick = { startActivity(TodayActivity.intent(this@MainActivity)) }) { Text("My time today") }
        }
        if (ChoresActivity.dueToday(app, p?.childId).isNotEmpty()) {
            Button(onClick = { startActivity(ChoresActivity.intent(this@MainActivity)) }) { Text("Chores") }
        }
        if (p?.child != null && (p.blockReason != null || (p.remainingSeconds ?: Long.MAX_VALUE) < 15 * 60)) {
            Button(onClick = { startActivity(AskTimeActivity.intent(this@MainActivity)) }) { Text("Ask for more time") }
        }
        OutlinedButton(onClick = { message = null; screen = Screen.PIN }) { Text("Enter override PIN") }
        if (BuildConfig.DEBUG) TextButton(onClick = { startActivity(GameLabActivity.intent(this@MainActivity)) }) { Text("Game lab (debug)") }
        TextButton(onClick = { screen = Screen.LICENSES }) { Text("Open-source licenses") }
    }

    @Composable
    private fun LicensesPage() {
        Text("Open-source licenses", style = MaterialTheme.typography.headlineSmall)
        Licenses.entries.forEach { e ->
            Text(e.name, style = MaterialTheme.typography.titleSmall)
            Text(e.license, style = MaterialTheme.typography.bodySmall)
            Text(e.source, style = MaterialTheme.typography.bodySmall, fontFamily = FontFamily.Monospace)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                e.texts.forEach { f -> TextButton(onClick = { licenseText = f }) { Text("Read ${f.removeSuffix(".txt")}") } }
            }
        }
        licenseText?.let { f ->
            Text(f.removeSuffix(".txt"), style = MaterialTheme.typography.titleSmall)
            Text(
                remember(f) { runCatching { assets.open("licenses/$f").bufferedReader().use { it.readText() } }.getOrDefault("Missing") },
                style = MaterialTheme.typography.bodySmall, fontFamily = FontFamily.Monospace,
            )
        }
        TextButton(onClick = { screen = if (app.store.enrolled) Screen.STATUS else Screen.SETUP }) { Text("Back") }
    }

    /** Admin mode is open while there are no rules yet (nothing to protect), otherwise PIN-gated. */
    private fun pinGuard(): PinGuard? {
        val hash = app.store.rules?.overridePinHash?.let { runCatching { PinHash.decode(it) }.getOrNull() } ?: return null
        return guard?.also { it.replace(hash) } ?: PinGuard(hash, app.store.pinFailures).also { guard = it }
    }
    private var guard: PinGuard? = null

    /** Starts a temporary window for [child] now, until [until]; uploaded with the next events. */
    private fun startTemp(child: String, mode: String, until: Long, limit: Int) {
        val now = System.currentTimeMillis()
        val w = TempWindow(java.util.UUID.randomUUID().toString(), mode, limit, allowEarning = mode == "flexible", startsAt = now, endsAt = until)
        app.store.addLocalTemp(LocalTempWindow(child, w))
        runCatching { AgentService.checkinNow(this) } // upload it now when online
    }

    /** "Temporary window": any mode for a number of minutes, above every schedule. */
    @Composable
    private fun TempWindowForm(child: String) {
        var mode by remember { mutableStateOf("unlimited") }
        var minutes by remember { mutableStateOf("60") }
        var limit by remember { mutableStateOf("30") }
        Text("Temporary window", style = MaterialTheme.typography.titleMedium)
        androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            listOf("unlimited" to "No limit", "fixed" to "Limit", "flexible" to "Earn", "no_access" to "No access", "pause" to "Pause").forEach { (k, label) ->
                FilterChip(selected = mode == k, onClick = { mode = k }, label = { Text(label) })
            }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(minutes, { minutes = it.filter(Char::isDigit).take(5) }, label = { Text("For minutes") },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
            if (mode == "fixed" || mode == "flexible") {
                OutlinedTextField(limit, { limit = it.filter(Char::isDigit).take(4) }, label = { Text("Limit minutes") },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
            }
        }
        val m = minutes.toIntOrNull()?.takeIf { it in 1..10080 }
        Button(enabled = m != null, onClick = {
            startTemp(child, mode, System.currentTimeMillis() + m!! * 60_000L, if (mode == "fixed" || mode == "flexible") limit.toIntOrNull()?.coerceIn(0, 1440) ?: 0 else 0)
            AgentService.poke(this@MainActivity); screen = Screen.STATUS
        }) { Text("Start now") }
    }

    /** Admin only: last sync, each step's result, downloads, pending uploads and the policy in force. */
    @Composable
    private fun SyncPage() {
        var tick by remember { mutableStateOf(0) }
        androidx.compose.runtime.LaunchedEffect(Unit) { while (true) { kotlinx.coroutines.delay(2000); tick++ } }
        @Suppress("UNUSED_EXPRESSION") tick
        val e = app.enforcer
        val s = app.store
        val b = s.rules
        val p = e.policy()
        fun ago(ms: Long) = if (ms <= 0) "not yet since the app started" else {
            val sec = (System.currentTimeMillis() - ms) / 1000
            when { sec < 60 -> "$sec s ago"; sec < 3600 -> "${sec / 60} min ago"; else -> "${sec / 3600} h ${sec % 3600 / 60} min ago" }
        }
        @Composable fun Head(t: String) = Text(t, style = MaterialTheme.typography.titleMedium)
        @Composable fun Row2(k: String, v: String, bad: Boolean = false) =
            Text("$k: $v", color = if (bad) MaterialTheme.colorScheme.error else androidx.compose.ui.graphics.Color.Unspecified)

        Text("Sync and status", style = MaterialTheme.typography.headlineSmall)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = { AgentService.checkinNow(this@MainActivity) }) { Text(if (SyncStatus.running) "Syncing…" else "Sync now") }
            OutlinedButton(onClick = {
                stopService(Intent(this@MainActivity, AgentService::class.java))
                AgentService.start(this@MainActivity)
            }) { Text("Restart the agent") }
        }

        Head("Server")
        Row2("Server", s.serverUrl ?: "not set", s.serverUrl == null)
        Row2("Device id", s.deviceId ?: "not enrolled", s.deviceId == null)
        Row2("Live connection", if (SyncStatus.socketConnected) "connected" else "not connected (commands arrive at check-in)", !SyncStatus.socketConnected)
        Row2("Last check-in", ago(SyncStatus.lastCheckinAt))
        Row2("Check-in every", "${s.checkinScreenOnSec / 60} min with the screen on, ${s.checkinScreenOffSec / 60} min off")
        Row2("Rules revision", b?.revision?.toString() ?: "none yet", b == null)
        Row2("Rules last changed", ago(SyncStatus.lastRulesChangeAt))
        Row2("Control level", e.tier.wire.replace('_', ' '))

        Head("Last sync, step by step")
        val steps = synchronized(SyncStatus.steps) { SyncStatus.steps.toList() }
        if (steps.isEmpty()) Text("No sync since the app started.")
        steps.forEach { (name, st) -> Row2(name, (if (st.ok) "OK" else "failed: ${st.message}") + ", " + ago(st.at), !st.ok) }

        Head("Downloads")
        val pkgs = b?.customGames.orEmpty()
        if (pkgs.isEmpty()) Text("No custom games in the rules.")
        pkgs.forEach { g ->
            val state = SyncStatus.downloads["${g.gameId} ${g.version}"] ?: if (CustomGameFiles.ready(this@MainActivity, g)) "Ready" else "Waiting for the next sync"
            Row2("${g.name.ifBlank { g.gameId }} ${g.version}", state, state.startsWith("Failed"))
        }

        Head("Waiting to upload")
        Row2("Time entries", s.ledger.count { it.deviceSeq > s.uploadedSeq }.toString())
        Row2("Question answers", s.attempts.size.toString())
        Row2("Web visits", s.web.size.toString())
        Row2("Custom game sessions", s.customSessions.size.toString())
        Row2("Temporary windows", s.localTemp.count { !it.uploaded }.toString())

        Head("Policy in force")
        val child = p?.child
        Row2("Child", child?.name ?: if (e.asksForChild) "waiting for someone to pick their name" else "none assigned", child == null)
        if (p != null) {
            Row2("Paused", if (p.paused) "yes" else "no")
            p.tempWindow?.let { t ->
                Row2("Temporary window", "${t.mode.replace('_', ' ')} until " +
                    java.time.format.DateTimeFormatter.ofPattern("EEE h:mm a").format(java.time.Instant.ofEpochMilli(t.endsAt).atZone(java.time.ZoneId.systemDefault())))
            }
            val occ = p.occurrence
            Row2("Window", occ?.let { "${it.schedule.name.ifBlank { "schedule" }}: ${it.window.mode.name.lowercase().replace('_', ' ')} until ${it.endsAt.toLocalTime()}" } ?: "none (no access)")
            Row2("Time left", p.remainingSeconds?.let { "${(it + 59) / 60} min" } ?: "no limit")
            Row2("Locked because", p.blockReason?.name?.lowercase()?.replace('_', ' ') ?: "not locked")
            child?.let { c ->
                Row2("Banked time (all devices)", "${app.enforcer.bankBalance(c.id) / 60} min")
                Row2("Time from other devices", s.shared?.child(c.id)?.let { sc -> "${sc.ledger.filter { it.ref == occ?.ref && it.kind == "used" }.sumOf { it.seconds } / 60} min used in this window" } ?: "not fetched yet")
                Row2("Always allowed / blocked apps", "${b?.alwaysAllowedFor(c)?.size ?: 0} / ${b?.alwaysBlockedFor(c)?.size ?: 0}")
                Row2("App limits", c.appLimits.size.toString())
                Row2("Call rules", c.calls?.let { "incoming ${if (it.restrictIncoming) "restricted" else "open"}, outgoing ${if (it.restrictOutgoing) "restricted" else "open"}" } ?: "none")
                Row2("Earning", c.earning?.let { "grade ${it.grade}, ${it.questionTypes.size.takeIf { n -> n > 0 } ?: "all"} game types" } ?: "off")
            }
        }
        Row2("Network", when (NetworkControl.mode(b?.network)) {
            NetworkControl.Mode.NONE -> "no filter"
            NetworkControl.Mode.DNS -> "DNS filter"
            NetworkControl.Mode.WIREGUARD -> "WireGuard tunnel"
        })
        Head("Capabilities")
        e.capabilities().forEach { c -> Row2(c.feature, if (c.available) "yes" else "no (${c.reason})", false) }
        TextButton(onClick = { screen = Screen.STATUS }) { Text("Done") }
    }

    @Composable
    private fun PinPad() {
        var pin by remember { mutableStateOf("") }
        var unlocked by remember { mutableStateOf(false) }
        if (unlocked) {
            Text("Restrictions", style = MaterialTheme.typography.headlineSmall)
            val child = app.enforcer.childId()
            fun pause(until: Long) {
                // With a child, a pause is a temporary window, so it syncs and guardians are told.
                if (child != null) startTemp(child, TempWindow.MODE_PAUSE, until, 0)
                else app.store.pausedUntil = until
                AgentService.poke(this); screen = Screen.STATUS
            }
            Button(onClick = { pause(System.currentTimeMillis() + 15 * 60_000) }) { Text("Pause 15 minutes") }
            Button(onClick = { pause(System.currentTimeMillis() + 60 * 60_000) }) { Text("Pause 1 hour") }
            Button(onClick = { pause(AgentService.tomorrowMillis()) }) { Text("Pause until tomorrow") }
            if (child != null) TempWindowForm(child)
            OutlinedButton(onClick = { screen = Screen.SYNC }) { Text("Sync and status") }
        if (BuildConfig.DEBUG) OutlinedButton(onClick = { startActivity(DebugLogActivity.intent(this@MainActivity)) }) { Text("Debug log") }
            if (BuildConfig.DEBUG) OutlinedButton(onClick = { startActivity(DebugLogActivity.intent(this@MainActivity)) }) { Text("Debug log") }
            OutlinedButton(onClick = { screen = Screen.ADMIN }) { Text("Admin mode") }
            TextButton(onClick = { screen = Screen.STATUS }) { Text("Back") }
            return
        }
        Text("Override PIN", style = MaterialTheme.typography.headlineSmall)
        OutlinedTextField(
            pin, { pin = it.filter(Char::isDigit).take(12) }, label = { Text("PIN") },
            visualTransformation = PasswordVisualTransformation(),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = {
                // Debug builds only: BuildConfig.DEV_ADMIN_PIN is empty in release.
                if (BuildConfig.DEV_ADMIN_PIN.isNotEmpty() && pin == BuildConfig.DEV_ADMIN_PIN) {
                    unlocked = true; BlockerAccessibilityService.adminGrace(); message = null; pin = ""; return@Button
                }
                val g = pinGuard()
                if (g == null && app.store.rules == null) { unlocked = true; return@Button }
                if (g == null) { message = "No PIN has reached this device yet. Sync with the server first."; return@Button }
                when (val r = g.check(pin, SystemClock.elapsedRealtime())) {
                    PinGuard.Result.Ok -> { unlocked = true; BlockerAccessibilityService.adminGrace(); message = null }
                    is PinGuard.Result.Wrong -> message = "Wrong PIN."
                    is PinGuard.Result.LockedOut -> message = "Too many tries. Wait ${(r.retryInMs + 999) / 1000} s."
                }
                app.store.pinFailures = g.failures
                pin = ""
            }) { Text("Unlock") }
            TextButton(onClick = { message = null; screen = Screen.STATUS }) { Text("Cancel") }
        }
    }

    @Composable
    private fun Admin() {
        val e = app.enforcer
        val adb by SelfPromotion.state.collectAsState()
        Text("Admin mode", style = MaterialTheme.typography.headlineSmall)
        Text("Control level: ${e.tier.wire.replace('_', ' ')}")
        if (!e.isDeviceOwner) {
            Text("Full control (recommended)", style = MaterialTheme.typography.titleMedium)
            Text("Remove all accounts from this device first, then either let the app set itself up over Wireless debugging (Android 11+), use the web console's USB wizard, or run these commands from a computer:")
            val cmds = SelfPromotion.commands(this@MainActivity).joinToString("\n") { "adb shell ${it.command}" }
            Text(cmds, fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.bodySmall)
            OutlinedButton(onClick = {
                getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("commands", cmds))
            }) { Text("Copy commands") }
            if (Build.VERSION.SDK_INT >= 30) {
                Button(onClick = {
                    SelfPromotion.start(this@MainActivity)
                    startActivity(Intent(Settings.ACTION_APPLICATION_DEVELOPMENT_SETTINGS))
                }) { Text("Set up over Wireless debugging") }
                Text(adb.step)
            }
            Text("Standard and Light control", style = MaterialTheme.typography.titleMedium)
            if (!e.hasUsageAccess) OutlinedButton(onClick = { startActivity(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)) }) { Text("Allow usage access") }
            if (!e.hasAccessibility) OutlinedButton(onClick = { startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)) }) { Text("Turn on accessibility service") }
            if (!e.isAdminActive) OutlinedButton(onClick = {
                startActivity(Intent(android.app.admin.DevicePolicyManager.ACTION_ADD_DEVICE_ADMIN).putExtra(android.app.admin.DevicePolicyManager.EXTRA_DEVICE_ADMIN, e.admin))
            }) { Text("Turn on device admin") }
        }
        if (e.isDeviceOwner) {
            // Extras a device owner can't grant itself (call roles, battery, VPN consent, accessibility).
            val missing = buildList {
                if (!e.hasAccessibility) add("accessibility service")
                if (!getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(packageName)) add("background running")
                if (Build.VERSION.SDK_INT >= 29 && CallControl.hasTelephony(this@MainActivity)) {
                    if (!CallControl.holds(this@MainActivity, android.app.role.RoleManager.ROLE_CALL_SCREENING)) add("incoming call screening")
                    if (!CallControl.holds(this@MainActivity, android.app.role.RoleManager.ROLE_CALL_REDIRECTION)) add("outgoing call checks")
                }
            }
            if (missing.isNotEmpty()) {
                Text("Finish setup", style = MaterialTheme.typography.titleMedium)
                Text("Not on yet: ${missing.joinToString(", ")}. Turn them all on at once over Wireless debugging (Android 11+), with the web console's USB wizard, or with these commands:")
                val cmds = SelfPromotion.commands(this@MainActivity).filter { !it.command.startsWith("dpm set-device-owner") }.joinToString("\n") { "adb shell ${it.command}" }
                Text(cmds, fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.bodySmall)
                OutlinedButton(onClick = {
                    getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("commands", cmds))
                }) { Text("Copy commands") }
                if (Build.VERSION.SDK_INT >= 30) {
                    Button(onClick = {
                        SelfPromotion.start(this@MainActivity)
                        startActivity(Intent(Settings.ACTION_APPLICATION_DEVELOPMENT_SETTINGS))
                    }) { Text("Turn them on over Wireless debugging") }
                    Text(adb.step)
                }
            }
        }
        val power = getSystemService(PowerManager::class.java)
        if (!power.isIgnoringBatteryOptimizations(packageName)) {
            @Suppress("BatteryLife")
            OutlinedButton(onClick = {
                startActivity(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:$packageName")))
            }) { Text("Keep running in the background") }
        }
        if (CallControl.hasTelephony(this@MainActivity)) {
            Text("Phone calls", style = MaterialTheme.typography.titleMedium)
            if (CallControl.PERMISSIONS.any { checkSelfPermission(it) != android.content.pm.PackageManager.PERMISSION_GRANTED }) {
                OutlinedButton(onClick = { requestPermissions(CallControl.PERMISSIONS.toTypedArray(), 7) }) { Text("Allow call log and phone number") }
            }
            if (Build.VERSION.SDK_INT >= 29) {
                CallControl.roleIntent(this@MainActivity, android.app.role.RoleManager.ROLE_CALL_SCREENING)?.let { i ->
                    OutlinedButton(onClick = { startActivityForResult(i, 8) }) { Text("Let the app screen incoming calls") }
                }
                CallControl.roleIntent(this@MainActivity, android.app.role.RoleManager.ROLE_CALL_REDIRECTION)?.let { i ->
                    OutlinedButton(onClick = { startActivityForResult(i, 9) }) { Text("Let the app check outgoing calls") }
                }
            }
        }
        OutlinedButton(onClick = { AgentService.checkinNow(this@MainActivity) }) { Text("Sync now") }
        OutlinedButton(onClick = { screen = Screen.SYNC }) { Text("Sync and status") }
        if (e.isDeviceOwner) OutlinedButton(onClick = { e.releaseDeviceOwner(); message = "Full control released. The app can now be uninstalled." }) { Text("Release full control") }
        OutlinedButton(onClick = {
            e.releaseDeviceOwner(); app.store.clear(); DeviceKey.reset(); app.client.reconfigure()
            stopService(Intent(this@MainActivity, AgentService::class.java)); ticket = null; screen = Screen.SETUP
        }) { Text("Disconnect from server") }
        TextButton(onClick = { SelfPromotion.stop(this@MainActivity); screen = if (app.store.enrolled) Screen.STATUS else Screen.SETUP }) { Text("Done") }
    }
}
