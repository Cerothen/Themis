package io.github.cerothen.themis.agent

import android.Manifest
import android.app.admin.DevicePolicyManager
import android.app.role.RoleManager
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.provider.Settings
import android.view.WindowManager
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.lifecycleScope
import io.github.cerothen.themis.domain.Credential
import io.github.cerothen.themis.domain.LocalTempWindow
import io.github.cerothen.themis.domain.Mode
import io.github.cerothen.themis.domain.UntrustedServerException
import io.github.cerothen.themis.domain.triggered
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

/** A button that asks once more before it acts. */
@Composable
private fun ConfirmButton(label: String, question: String, onYes: () -> Unit) {
    var asking by remember { mutableStateOf(false) }
    OutlinedButton(onClick = { asking = true }) { Text(label) }
    if (asking) AlertDialog(
        onDismissRequest = { asking = false },
        title = { Text(label) },
        text = { Text(question) },
        confirmButton = { Button(onClick = { asking = false; onYes() }) { Text(label) } },
        dismissButton = { TextButton(onClick = { asking = false }) { Text(stringResource(R.string.cancel)) } },
    )
}

/** Lets go of the device: from any of its users, all of it. */
private fun MainActivity.offboard() = inMainUser(MainUser.OFFBOARD) { Thread { Offboarding.offboard(applicationContext) }.start(); finish() }

private fun MainActivity.erase() = inMainUser(MainUser.WIPE) {
    if (app.store.accountOf == null) message = Offboarding.wipe(this)?.let { getString(R.string.erase_failed) }
}

/** Has the copy in the main user do [what] first when this is another user, and goes on with [then] if it could. */
fun MainActivity.inMainUser(what: String, then: () -> Unit) {
    if (app.store.accountOf == null) return then()
    lifecycleScope.launch { runCatching { MainUser.ask(this@inMainUser, what) }.onSuccess { if (it.isNotEmpty()) message = it; then() }.onFailure { message = it.message } }
}

// --- Setup ----------------------------------------------------------------------------------------

@Composable
fun MainActivity.SetupPage() {
    val scope = rememberCoroutineScope()
    val t = ticket
    var url by remember(t) { mutableStateOf(t?.url ?: "https://") }
    var token by remember(t) { mutableStateOf(t?.token ?: "") }
    var ca by remember(t) { mutableStateOf(t?.caFingerprint ?: "") }
    var any by remember(t) { mutableStateOf(t?.anyCertificate ?: false) }
    var busy by remember { mutableStateOf(false) }
    BrandLine()
    if (busy) { Waiting(stringResource(R.string.connecting)); return }
    Text(stringResource(R.string.setup_title), style = MaterialTheme.typography.headlineSmall)
    Text(stringResource(R.string.setup_text))
    Button(onClick = { scan() }) { Text(stringResource(R.string.setup_scan)) }
    OutlinedTextField(url, { url = it }, label = { Text(stringResource(R.string.server_address)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
    OutlinedTextField(token, { token = it }, label = { Text(stringResource(R.string.setup_code)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
    OutlinedTextField(ca, { ca = it; if (it.isBlank()) any = false }, label = { Text(stringResource(R.string.setup_ca)) }, modifier = Modifier.fillMaxWidth())
    // Only with a fingerprint: it is what proves the server when its certificate can't.
    if (ca.isBlank()) Text(stringResource(R.string.setup_no_ca)) else Row(verticalAlignment = Alignment.CenterVertically) {
        Checkbox(any, { any = it })
        Text(stringResource(R.string.setup_any_cert))
    }
    Button(enabled = url.startsWith("http") && token.isNotBlank(), onClick = {
        busy = true
        scope.launch {
            message = enroll(url.trim(), token.trim(), ca.trim(), t?.tlsFingerprint.orEmpty(), any)
            busy = false
        }
    }) { Text(stringResource(R.string.connect)) }
    TextButton(onClick = { go(Page.LICENSES) }) { Text(stringResource(R.string.licenses)) }
}

private suspend fun MainActivity.enroll(url: String, token: String, ca: String, tls: String, any: Boolean): String? {
    val s = app.store
    s.clear()
    s.serverUrl = url
    s.caFingerprint = ca.ifEmpty { null }
    s.tlsFingerprint = tls.ifEmpty { null }
    s.anyCertificate = any
    app.client.reconfigure()
    return try {
        app.client.enroll(token, Settings.Global.getString(contentResolver, Settings.Global.DEVICE_NAME) ?: Build.MODEL)
        AgentService.start(this)
        unlock() // nothing to protect yet, and full control still has to be set up
        go(Page.CONTROL)
        null
    } catch (e: Exception) {
        s.clear()
        getString(R.string.setup_failed, if (e is UntrustedServerException) getString(R.string.setup_untrusted) else e.message ?: e.javaClass.simpleName)
    }
}

// --- PIN and Admin info -----------------------------------------------------------------------------

@Composable
fun MainActivity.PinPage() {
    PageHeader(stringResource(R.string.admin)) { back() }
    // Without rules there is no PIN yet and nothing to protect.
    if (app.store.rules == null) { Button(onClick = { unlock() }) { Text(stringResource(R.string.admin_info)) }; return }
    // A screen recorder left running must not see which keys are pressed. While a parent looks
    // at this screen from the web app the picture has to stay.
    if (AgentService.current?.live?.active != true) {
        DisposableEffect(Unit) {
            window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
            onDispose { window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE) }
        }
    }
    val scope = rememberCoroutineScope()
    var round by remember { mutableIntStateOf(0) }
    var busy by remember { mutableStateOf(false) }
    Text(stringResource(R.string.pin_text))
    SecretInput(Credential.PIN, emptyList(), round, !busy) { pin ->
        busy = true
        scope.launch {
            when (val r = SignIn.checkDevicePin(app, pin)) {
                SignIn.Result.Ok -> unlock()
                SignIn.Result.Wrong -> message = getString(R.string.wrong_try)
                is SignIn.Result.Wait -> message = getString(R.string.too_many, (r.ms + 999) / 1000)
                null -> message = getString(R.string.no_pin_yet)
            }
            round++
            busy = false
        }
    }
}

@Composable
private fun MainActivity.ago(ms: Long): String {
    if (ms <= 0) return stringResource(R.string.never)
    return stringResource(R.string.ago, duration(((System.currentTimeMillis() - ms) / 1000).coerceAtLeast(0)))
}

@Composable
fun MainActivity.AdminPage() {
    rememberTick()
    PageHeader(stringResource(R.string.admin_info)) { back() }
    val s = app.store
    val e = app.enforcer
    Section(stringResource(R.string.server)) {
        Text(s.serverUrl.orEmpty())
        Line(stringResource(R.string.last_contact), ago(s.clock.contactAt))
        s.linkProblem?.let { Text(stringResource(if (it == "reconnect_pending") R.string.link_pending else R.string.link_rejected), color = MaterialTheme.colorScheme.error) }
        when (s.handshake) {
            "update_agent" -> Text(stringResource(R.string.update_needed_text), color = MaterialTheme.colorScheme.error)
            "update_server" -> Text(stringResource(R.string.server_old), color = MaterialTheme.colorScheme.error)
        }
        if (e.policy()?.slot?.stale == true) Text(stringResource(R.string.stale), color = MaterialTheme.colorScheme.error)
        // Only parents see how long is left.
        Lockout.daysLeft(s)?.let { days ->
            Text(stringResource(if (s.rules?.device?.lockout?.wipeOnExpiry == true) R.string.lockout_days_wipe else R.string.lockout_days, days))
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = { AgentService.checkinNow(this@AdminPage) }) { Text(stringResource(if (SyncStatus.running) R.string.syncing else R.string.sync_now)) }
            OutlinedButton(onClick = { go(Page.RECONNECT) }) { Text(stringResource(R.string.change_address)) }
        }
    }
    Section(stringResource(R.string.control)) {
        Line(stringResource(R.string.control_level), e.tier.wire.replace('_', ' '), bad = !e.canBlock)
        OutlinedButton(onClick = { go(Page.CONTROL) }) { Text(stringResource(R.string.control_setup)) }
    }
    OutlinedButton(onClick = { go(Page.PAUSE) }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.pause_title)) }
    OutlinedButton(onClick = { go(Page.STATUS) }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.status_title)) }
    OutlinedButton(onClick = { startActivity(DebugLogActivity.intent(this)) }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.log_title)) }
    ConfirmButton(stringResource(R.string.offboard), stringResource(R.string.offboard_admin_q)) { offboard() }
}

// --- Pausing and temporary windows --------------------------------------------------------------------

/** Starts a temporary window for [child] now; it is uploaded with the next sync. */
private fun MainActivity.startTemp(child: String, mode: Mode, until: Long, limit: Int = 0, earn: Boolean = false, bank: Boolean = false) {
    val now = Instant.now()
    app.store.addLocalTemp(LocalTempWindow(java.util.UUID.randomUUID().toString(), child, mode, limit, earn, bank, now.toString(), Instant.ofEpochMilli(until).toString()))
    AgentService.uploadNow(this)
    go(Page.ADMIN)
}

@Composable
fun MainActivity.PausePage() {
    PageHeader(stringResource(R.string.pause_title)) { back() }
    val child = app.enforcer.policy()?.child
    fun pause(until: Long) {
        // With a child, a pause is a temporary window, so it syncs and parents see it.
        if (child != null) startTemp(child.id, Mode.PAUSE, until)
        else { app.store.pausedUntil = until; AgentService.poke(this); go(Page.ADMIN) }
    }
    Section(stringResource(R.string.pause_all)) {
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf(5, 15, 30, 60, 90).forEach { m -> Button(onClick = { pause(System.currentTimeMillis() + m * 60_000L) }) { Text(stringResource(R.string.minutes, m)) } }
            Button(onClick = { pause(AgentService.tomorrowMillis()) }) { Text(stringResource(R.string.until_tomorrow)) }
        }
        if (app.enforcer.pausedNow()) OutlinedButton(onClick = {
            app.store.pausedUntil = 0
            app.enforcer.pausedLive = false
            val now = Instant.now()
            // Local windows not on the server yet are simply dropped; the rest end there.
            val mine = app.store.localTemp.filter { it.childId == child?.id && it.mode == Mode.PAUSE }
            app.store.localTemp -= mine.toSet()
            val onServer = child?.segments.orEmpty().filter { it.mode == Mode.PAUSE && it.windowRef.startsWith("temp/") && it.startsAt <= now && it.endsAt > now }
            Thread { kotlinx.coroutines.runBlocking { onServer.forEach { runCatching { app.client.endTemp(it.windowRef.removePrefix("temp/")) } } }; runCatching { AgentService.checkinNow(applicationContext) } }.start()
            go(Page.ADMIN)
        }) { Text(stringResource(R.string.rules_on)) }
    }
    if (child == null) return
    Section(stringResource(R.string.temp_title, child.name)) {
        var mode by remember { mutableStateOf(Mode.UNLIMITED) }
        var minutes by remember { mutableStateOf("60") }
        var limit by remember { mutableStateOf("30") }
        var earn by remember { mutableStateOf(false) }
        var bank by remember { mutableStateOf(false) }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf(Mode.UNLIMITED to R.string.mode_unlimited, Mode.TIME_LIMITED to R.string.mode_limited, Mode.NO_ACCESS to R.string.mode_none)
                .forEach { (m, label) -> FilterChip(selected = mode == m, onClick = { mode = m }, label = { Text(stringResource(label)) }) }
        }
        @Composable fun number(value: String, label: Int, set: (String) -> Unit) = OutlinedTextField(
            value, { set(it.filter(Char::isDigit).take(5)) }, label = { Text(stringResource(label)) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
        )
        number(minutes, R.string.temp_for) { minutes = it }
        if (mode == Mode.TIME_LIMITED) number(limit, R.string.temp_limit) { limit = it }
        if (mode != Mode.NO_ACCESS) Row(verticalAlignment = Alignment.CenterVertically) { Checkbox(earn, { earn = it }); Text(stringResource(R.string.temp_earn)) }
        if (mode == Mode.TIME_LIMITED) Row(verticalAlignment = Alignment.CenterVertically) { Checkbox(bank, { bank = it }); Text(stringResource(R.string.temp_bank)) }
        val m = minutes.toIntOrNull()?.takeIf { it in 1..10_080 }
        val l = if (mode == Mode.TIME_LIMITED) limit.toIntOrNull()?.takeIf { it in 0..1440 } else 0
        Button(enabled = m != null && l != null, onClick = {
            startTemp(child.id, mode, System.currentTimeMillis() + m!! * 60_000L, l!!, earn && mode != Mode.NO_ACCESS, bank && mode == Mode.TIME_LIMITED)
        }) { Text(stringResource(R.string.start_now)) }
    }
}

// --- Status -------------------------------------------------------------------------------------------

/** Last sync step by step, what waits to go up, and the policy in force. */
@Composable
fun MainActivity.StatusPage() {
    rememberTick()
    PageHeader(stringResource(R.string.status_title)) { back() }
    val e = app.enforcer
    val s = app.store
    val b = s.rules
    val p = e.policy()
    val yes = stringResource(R.string.yes)
    val no = stringResource(R.string.no)
    Section(stringResource(R.string.last_sync)) {
        Line(stringResource(R.string.step_checkin), ago(SyncStatus.lastCheckinAt))
        Line(stringResource(R.string.live_link), if (SyncStatus.socketConnected) yes else no)
        synchronized(SyncStatus.steps) { SyncStatus.steps.toList() }.forEach { (name, st) -> Line(name, (if (st.ok) "✓ " else "✗ ${st.message} · ") + ago(st.at), !st.ok) }
        Line(stringResource(R.string.waiting_up), (s.ledger.count { it.seq > s.uploadedSeq } + s.events.size + s.customSessions.size + s.localTemp.count { !it.uploaded }).toString())
        Line(stringResource(R.string.device_id), s.deviceId.orEmpty())
        Line(stringResource(R.string.app_version), packageManager.getPackageInfo(packageName, 0).versionName.orEmpty())
        OutlinedButton(onClick = {
            stopService(Intent(this@StatusPage, AgentService::class.java))
            AgentService.start(this@StatusPage)
        }) { Text(stringResource(R.string.restart_agent)) }
    }
    if (!b?.customGames.isNullOrEmpty()) Section(stringResource(R.string.step_custom_games)) {
        b!!.customGames.forEach { g ->
            val state = if (!g.runsOn(WebEngine.version(this@StatusPage))) stringResource(R.string.needs_newer_browser, g.minChrome) else SyncStatus.downloads["${g.gameId} ${g.version}"] ?: if (CustomGameFiles.ready(this@StatusPage, g)) "Ready" else "…"
            Line("${g.name.ifBlank { g.gameId }} ${g.version}", state, state.startsWith("Failed"))
        }
    }
    if (p != null) Section(stringResource(R.string.rules_now)) {
        Line(stringResource(R.string.child), p.child?.name ?: "–")
        Line(stringResource(R.string.paused), if (p.paused) yes else no)
        p.slot?.let { slot ->
            val name = slot.segment.source?.label?.ifEmpty { null } ?: slot.mode.name.lowercase().replace('_', ' ')
            Line(stringResource(R.string.window), name + " → " + DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).format(slot.endsAt.atZone(ZoneId.systemDefault())))
        }
        Line(stringResource(R.string.time_left), p.remainingSeconds?.let { duration(it) } ?: "–")
        p.childId?.let { Line(stringResource(R.string.in_bank), duration(p.freeBank)) }
        if (p.bankAdded > 0) Line(stringResource(R.string.bank_added), added(p.bankAdded, p.bankedSeconds))
        Line(stringResource(R.string.vpn), when (NetworkControl.modeNow(this@StatusPage)) {
            NetworkControl.Mode.NONE -> "–"
            NetworkControl.Mode.DNS -> "DNS"
            NetworkControl.Mode.WIREGUARD -> "WireGuard"
        })
        val watch = AgentService.current?.triggers
        for (t in b?.triggers.orEmpty().filter { it.policyId in p.rules.triggered }) {
            Line(t.name, stringResource(if (t.policyId in s.active) R.string.trigger_active else R.string.trigger_waiting) + (watch?.last?.let { " · " + ago(it.at) } ?: ""))
        }
        if (p.rules.notApplied > 0) Line(stringResource(R.string.not_applied), p.rules.notApplied.toString(), bad = true)
    }
    Section(stringResource(R.string.capabilities)) {
        val list = remember { e.capabilities() }
        list.forEach { c -> Line(c.feature, if (c.available) "✓" else "✗ ${c.reason.orEmpty()}") }
    }
}

// --- Full control --------------------------------------------------------------------------------------

@Composable
fun MainActivity.ControlPage() {
    rememberTick()
    val e = app.enforcer
    PageHeader(stringResource(R.string.control_setup)) { SelfPromotion.stop(this); back() }
    Line(stringResource(R.string.control_level), e.tier.wire.replace('_', ' '))
    val background = getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(packageName)
    val calls = Build.VERSION.SDK_INT >= 29 && CallControl.hasTelephony(this)
    val screening = !calls || CallControl.holds(this, RoleManager.ROLE_CALL_SCREENING)
    val redirection = !calls || CallControl.holds(this, RoleManager.ROLE_CALL_REDIRECTION)
    val files = DeviceFiles.allowed(this)
    if (!e.ownsUser || !e.hasAccessibility || !background || !screening || !redirection || !files) {
        val adb by SelfPromotion.state.collectAsState()
        Section(stringResource(if (e.ownsUser) R.string.control_finish else R.string.control_full)) {
            val account = app.store.accountOf != null
            Text(stringResource(if (account) R.string.control_account_text else if (e.ownsUser) R.string.control_finish_text else R.string.control_full_text))
            // Android keeps Wireless debugging to the main user, whose copy can use it for this one.
            if (account) Button(onClick = { inMainUser(MainUser.GRANT) {} }) { Text(stringResource(R.string.control_by_main)) }
            if (Build.VERSION.SDK_INT >= 30 && !account) {
                Button(onClick = {
                    SelfPromotion.start(this@ControlPage)
                    runCatching { startActivity(Intent(Settings.ACTION_APPLICATION_DEVELOPMENT_SETTINGS)) }.onFailure { message = it.message }
                }) { Text(stringResource(R.string.control_wireless)) }
                Text(adb.step)
            }
            val cmds = remember(e.ownsUser) {
                (if (account) SelfPromotion.commands(this@ControlPage, DeviceUsers.myId)
                else SelfPromotion.commands(this@ControlPage).map { it.command }.filter { !e.ownsUser || !it.startsWith("dpm set-device-owner") }).joinToString("\n") { "adb shell $it" }
            }
            Text(cmds, fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.bodySmall)
            OutlinedButton(onClick = { getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("commands", cmds)) }) { Text(stringResource(R.string.copy)) }
        }
    }
    Section(stringResource(R.string.control_one_by_one)) {
        @Composable fun ask(label: Int, done: Boolean, act: () -> Unit) =
            if (done) Text("✓ " + stringResource(label)) else OutlinedButton(onClick = { runCatching(act).onFailure { message = it.message } }) { Text(stringResource(label)) }
        ask(R.string.perm_usage, e.hasUsageAccess) { startActivity(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)) }
        ask(R.string.perm_accessibility, e.hasAccessibility) { startActivity(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)) }
        if (!e.ownsUser) ask(R.string.perm_admin, e.isAdminActive) {
            startActivity(Intent(DevicePolicyManager.ACTION_ADD_DEVICE_ADMIN).putExtra(DevicePolicyManager.EXTRA_DEVICE_ADMIN, e.admin))
        }
        @Suppress("BatteryLife")
        ask(R.string.perm_background, background) { startActivity(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:$packageName"))) }
        if (app.store.accountOf == null && remember { Root.given(this@ControlPage) || Root.likely(this@ControlPage) }) {
            val scope = rememberCoroutineScope()
            ask(R.string.perm_root, Root.given(this@ControlPage)) { scope.launch { Root.ask(this@ControlPage)?.let { message = getString(R.string.no_root, it) } } }
        }
        val push = remember { WakePush.keep(this@ControlPage)?.let { p -> p to runCatching { packageManager.getApplicationLabel(packageManager.getApplicationInfo(p, 0)).toString() }.getOrDefault(p) } }
        if (push != null) {
            val free = getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(push.first)
            val label = stringResource(R.string.perm_push, push.second)
            if (free) Text("✓ $label")
            else OutlinedButton(onClick = { runCatching { startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${push.first}"))) }.onFailure { message = it.message } }) { Text(label) }
        }
        ask(R.string.perm_location, checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED) {
            permission.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
        }
        if (!e.ownsUser && app.home.owner(e.policy()) !is io.github.cerothen.themis.domain.HomeOwner.Free) ask(R.string.home_use, app.home.isHome) { app.home.choose(this@ControlPage) }
        if (Build.VERSION.SDK_INT >= 31) ask(R.string.perm_nearby, Surroundings.PERMISSIONS.all { checkSelfPermission(it) == PackageManager.PERMISSION_GRANTED }) { permission.launch(Surroundings.PERMISSIONS.toTypedArray()) }
        if (Build.VERSION.SDK_INT >= 29 && !e.ownsUser) ask(R.string.perm_sound, ScreenSound.permitted(this@ControlPage)) { permission.launch(arrayOf(Manifest.permission.RECORD_AUDIO)) }
        ask(R.string.perm_files, files) {
            if (Build.VERSION.SDK_INT >= 30) startActivity(Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, Uri.parse("package:$packageName")))
            else permission.launch(arrayOf(Manifest.permission.READ_EXTERNAL_STORAGE, Manifest.permission.WRITE_EXTERNAL_STORAGE))
        }
        if (Build.VERSION.SDK_INT >= 33) ask(R.string.perm_notifications, checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED) {
            permission.launch(arrayOf(Manifest.permission.POST_NOTIFICATIONS))
        }
        if (CallControl.hasTelephony(this@ControlPage)) {
            ask(R.string.perm_calls, CallControl.PERMISSIONS.all { checkSelfPermission(it) == PackageManager.PERMISSION_GRANTED }) { permission.launch(CallControl.PERMISSIONS.toTypedArray()) }
            if (Build.VERSION.SDK_INT >= 29) {
                ask(R.string.perm_screening, screening) { CallControl.roleIntent(this@ControlPage, RoleManager.ROLE_CALL_SCREENING)?.let { startActivityForResult(it, 8) } }
                ask(R.string.perm_redirection, redirection) { CallControl.roleIntent(this@ControlPage, RoleManager.ROLE_CALL_REDIRECTION)?.let { startActivityForResult(it, 9) } }
            }
        }
    }
    if (e.isDeviceOwner) ConfirmButton(stringResource(R.string.release), stringResource(R.string.release_q)) { e.releaseDeviceOwner(); message = getString(R.string.released) }
}

// --- Anti-lockout -----------------------------------------------------------------------------------

/** The server has been out of reach for too long. No PIN is needed here: it may be lost with the server. */
@Composable
fun MainActivity.LockoutPage(state: Lockout.State) {
    rememberTick()
    BrandLogo(64.dp)
    Text(stringResource(R.string.lockout_title), style = MaterialTheme.typography.headlineSmall)
    if (state == Lockout.State.RELEASED) {
        Text(stringResource(R.string.lockout_released))
        ConfirmButton(stringResource(R.string.offboard), stringResource(R.string.offboard_q)) { offboard() }
    } else {
        Text(stringResource(R.string.lockout_locked))
        ConfirmButton(stringResource(R.string.erase), stringResource(R.string.erase_q)) { erase() }
    }
    Button(onClick = { go(Page.RECONNECT) }) { Text(stringResource(R.string.reconnect)) }
    // The PIN is kept on the device, so it works however long the server has been away.
    OutlinedButton(onClick = { go(Page.PIN) }) { Text(stringResource(R.string.admin)) }
    OutlinedButton(onClick = { dial() }) { Text(stringResource(R.string.emergency_call)) }
}

/** The same server at another address. It has to prove itself, so no PIN is needed. */
@Composable
fun MainActivity.ReconnectPage() {
    PageHeader(stringResource(R.string.reconnect)) { back() }
    val scope = rememberCoroutineScope()
    var url by remember { mutableStateOf(app.store.serverUrl ?: "https://") }
    var busy by remember { mutableStateOf(false) }
    if (busy) { Waiting(stringResource(R.string.connecting)); return }
    Text(stringResource(R.string.reconnect_text))
    OutlinedTextField(url, { url = it }, label = { Text(stringResource(R.string.server_address)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
    Button(enabled = url.startsWith("http"), onClick = {
        busy = true
        scope.launch {
            val e = app.client.moveTo(url.trim())
            busy = false
            if (e == null) { AgentService.checkinNow(this@ReconnectPage); back() }
            else message = when (e) {
                is NotAcceptedException -> getString(if (e.reason == "reconnect_pending") R.string.link_pending else R.string.link_rejected)
                is UntrustedServerException -> getString(R.string.reconnect_other)
                else -> getString(R.string.setup_failed, e.message ?: e.javaClass.simpleName)
            }
        }
    }) { Text(stringResource(R.string.connect)) }
}

// --- Licences -----------------------------------------------------------------------------------------

@Composable
fun MainActivity.LicensesPage() {
    var open by remember { mutableStateOf<String?>(null) }
    PageHeader(stringResource(R.string.licenses)) { if (open != null) open = null else back() }
    open?.let { f ->
        Text(
            remember(f) { runCatching { assets.open("licenses/$f").bufferedReader().use { it.readText() } }.getOrDefault("Missing") },
            style = MaterialTheme.typography.bodySmall, fontFamily = FontFamily.Monospace,
        )
        return
    }
    Licenses.entries.forEach { e ->
        Text(e.name, style = MaterialTheme.typography.titleSmall)
        Text(e.license, style = MaterialTheme.typography.bodySmall)
        Text(e.source, style = MaterialTheme.typography.bodySmall, fontFamily = FontFamily.Monospace)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) { e.texts.forEach { f -> TextButton(onClick = { open = f }) { Text(f.removeSuffix(".txt")) } } }
    }
}
