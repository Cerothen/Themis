package io.github.cerothen.themis.agent

import android.content.Context
import android.provider.Settings
import android.content.Intent
import android.os.Build
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Slider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.cerothen.themis.domain.ArcadeGame
import io.github.cerothen.themis.domain.Chore
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.Credential
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.EarningMix
import io.github.cerothen.themis.domain.PinHash
import io.github.cerothen.themis.domain.Policy
import io.github.cerothen.themis.domain.SecretRules
import io.github.cerothen.themis.domain.Symbols
import io.github.cerothen.themis.domain.TimeAccount
import io.github.cerothen.themis.domain.TodaySummary
import io.github.cerothen.themis.domain.games.CustomPackage
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import kotlin.math.roundToInt

/** Chores due today with their status: null (to do), pending, approved or denied. */
object Chores {
    /** A tick not uploaded yet counts, also after a parent refused an earlier one. */
    fun status(known: String?, ticked: Boolean): String? = if (ticked && known != "approved") "pending" else known

    /** A chore a parent refused can be done again and ticked again. */
    fun canTick(status: String?): Boolean = status == null || status == "denied"

    fun today(app: AgentApp, policy: Policy?): List<Pair<Chore, String?>> {
        val child = policy?.child ?: return emptyList()
        if (!policy.rules.flag("time.chores", true)) return emptyList()
        val day = policy.today.toString()
        val known = app.store.shared.child(child.id)?.chores.orEmpty().filter { it.day == day }.associate { it.choreId to it.status }
        val waiting = app.store.events.filter { it.type == DeviceEvent.CHORE_DONE && it.childId == child.id && it.day == day }.mapTo(mutableSetOf()) { it.choreId }
        return child.chores.filter { it.dueOn(policy.today.dayOfWeek, policy.now) }.map { it to status(known[it.id], it.id in waiting) }
    }
}

fun clock(at: Instant): String = DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).format(at.atZone(ZoneId.systemDefault()))

/** The free-time games of [child] that this device can run, downloaded or not. */
fun freeTimeGames(ctx: Context, app: AgentApp, child: ChildRules?): List<ArcadeGame> {
    if (child == null || !child.flag("games.arcade")) return emptyList()
    val chrome = WebEngine.version(ctx)
    val packages = app.store.rules?.customGames.orEmpty().associateBy { it.key }
    return EarningMix.freeTime(child.arcade) { packages[it]?.runsOn(chrome) != false }
}

fun freeGames(ctx: Context, app: AgentApp, child: ChildRules?): List<ArcadeGame> {
    val packages = app.store.rules?.customGames.orEmpty().associateBy { it.key }
    // A game of this server's that isn't here yet shows up once it is downloaded.
    return freeTimeGames(ctx, app, child).filter { g -> packages[g.key]?.let { CustomGameFiles.ready(ctx, it) } ?: !g.key.startsWith(CustomPackage.PREFIX) }
}

@Composable
fun MainActivity.HomePage() {
    val tick = rememberTick()
    val e = app.enforcer
    val p = remember(tick) { e.policy() }
    val child = p?.child
    BrandLine()
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        TextButton(onClick = { go(Page.PIN) }) { Text(stringResource(R.string.admin)) }
        if (child != null) {
            ChildAvatar(child, 48.dp)
            Text(stringResource(R.string.hi, child.name), style = MaterialTheme.typography.headlineSmall, modifier = Modifier.weight(1f))
        }
    }
    if (app.store.handshake == "update_agent") Section(stringResource(R.string.update_needed)) {
        val scope = rememberCoroutineScope()
        Text(stringResource(R.string.update_needed_text))
        Button(onClick = { inMainUser(MainUser.UPDATE) { scope.launch { runCatching { Updater.check(this@HomePage, force = true) }.onFailure { message = it.message } } } }) { Text(stringResource(R.string.update_now)) }
    }
    if (p == null) { Waiting(stringResource(R.string.waiting_for_rules)); return }
    if (!e.canBlock) Text(stringResource(R.string.notice_cannot_block), color = MaterialTheme.colorScheme.error)
    if (!e.hasUsageAccess && !e.hasAccessibility) Section(stringResource(R.string.usage_title)) {
        Text(stringResource(R.string.usage_text))
        // The rules block Android's settings for a child: then a parent opens them with the device PIN.
        val open = remember(tick) { e.settingsOpen }
        if (!open) Text(stringResource(R.string.usage_parent))
        Button(onClick = { if (open) runCatching { startActivity(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)) } else go(Page.CONTROL) }) { Text(stringResource(R.string.allow)) }
    }
    if (app.home.needsChoice(p)) Section(stringResource(R.string.home_choose_title)) {
        Text(stringResource(R.string.home_choose_text))
        Button(onClick = { app.home.choose(this@HomePage) }) { Text(stringResource(R.string.choose)) }
    }
    if (NetworkControl.modeNow(this) != NetworkControl.Mode.NONE && NetworkControl.needsConsent(this)) Section(stringResource(R.string.vpn_title)) {
        Text(stringResource(R.string.vpn_text))
        Button(onClick = { NetworkControl.consentIntent(this@HomePage)?.let { vpnConsent.launch(it) } }) { Text(stringResource(R.string.allow)) }
    }
    if (child == null) {
        if (e.asksForChild) {
            Text(stringResource(R.string.choose_who))
            Button(onClick = { ChildPickerActivity.show(this@HomePage) }) { Text(stringResource(R.string.choose)) }
        } else Text(stringResource(R.string.no_child_here))
        HomeFooter(null)
        return
    }
    val day = remember(tick) { today(p) } ?: return
    Section(stringResource(R.string.time_left)) {
        val banked = !day.paused && day.blockReason == null && day.bankedSeconds > 0
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(
                when {
                    day.paused -> stringResource(R.string.paused)
                    day.blockReason != null -> stringResource(R.string.locked_now)
                    day.remainingSeconds != null -> duration(day.remainingSeconds!!)
                    else -> stringResource(R.string.no_limit_now)
                },
                style = MaterialTheme.typography.displaySmall,
            )
            if (banked) PiggyBank(36.dp)
        }
        if (banked) Text(stringResource(R.string.with_banked, duration(day.bankedSeconds)))
        if (!day.paused && day.blockReason != null) {
            val source = p.slot?.segment?.source?.label?.takeIf { p.rules.flag("device.show_block_reason", true) }
            Text(Notices.why(this@HomePage, day.blockReason, source))
        }
        day.windowEnds?.let { Text(stringResource(if (day.blockReason == null) R.string.until else R.string.changes_at, clock(it))) }
        BankLines(day)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (p.earning != null) Button(onClick = { startActivity(EarningActivity.intent(this@HomePage)) }) { Text(stringResource(R.string.earn_time)) }
            if (!day.paused && TimeAccount.usesBank(p.slot)) {
                if (day.bankSeconds > 0) Button(onClick = { go(Page.BANK) }) { Text(stringResource(R.string.use_bank)) }
                if (day.returnableSeconds > 0) OutlinedButton(onClick = { go(Page.BANK) }) { Text(stringResource(R.string.bank_return)) }
            }
            if (p.rules.flag("time.allow_requests", true)) OutlinedButton(onClick = { go(Page.ASK) }) { Text(stringResource(R.string.ask_time)) }
        }
        AskStatus(child.id)
    }
    val games = freeGames(this, app, child)
    if (games.isNotEmpty()) FilledTonalButton(onClick = { go(Page.GAMES) }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.free_games)) }
    val chores = Chores.today(app, p)
    if (chores.isNotEmpty()) FilledTonalButton(onClick = { go(Page.CHORES) }, modifier = Modifier.fillMaxWidth()) {
        Text(stringResource(R.string.chores) + " · " + chores.count { it.second == "approved" || it.second == "pending" } + "/" + chores.size)
    }
    Section(stringResource(R.string.used_today)) {
        Text(duration(day.usedSeconds), style = MaterialTheme.typography.headlineSmall)
        if (day.perDevice.size > 1) day.perDevice.forEach { (name, s) -> Line(name, duration(s)) }
        day.topApps.forEach { (pkg, s) -> Line(appLabel(pkg), duration(s)) }
        if (day.earnedSeconds > 0) Line(stringResource(R.string.earned_today), duration(day.earnedSeconds))
        if (day.bonusSeconds >= 60) Line(stringResource(R.string.bonus_today), duration(day.bonusSeconds))
    }
    HomeFooter(child)
}

@Composable
private fun MainActivity.HomeFooter(child: ChildRules?) {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        TextButton(onClick = { go(Page.PRIVACY) }) { Text(stringResource(R.string.privacy)) }
        if (child != null && app.enforcer.canSwitchChild) {
            if (child.flag("login.child_can_change", true)) TextButton(onClick = { go(Page.SIGN_IN) }) { Text(stringResource(R.string.my_sign_in)) }
            TextButton(onClick = {
                // A device that asks belongs to nobody until somebody signs in.
                if (app.enforcer.asksForChild) { app.store.sessionChildId = null; AgentService.poke(this@HomeFooter) }
                ChildPickerActivity.show(this@HomeFooter)
            }) { Text(stringResource(R.string.switch_child)) }
        }
        val accounts = remember { DeviceUsers.others(this@HomeFooter) }
        accounts.forEach { (name, open) ->
            TextButton(onClick = { runCatching { open() }.onFailure { message = it.message } }) { Text(stringResource(R.string.open_account, name)) }
        }
        if (app.home.offers) TextButton(onClick = { app.home.choose(this@HomeFooter) }) { Text(stringResource(R.string.home_use)) }
        TextButton(onClick = { go(Page.LICENSES) }) { Text(stringResource(R.string.licenses)) }
        if (GameLabActivity.open(app)) TextButton(onClick = { startActivity(GameLabActivity.intent(this@HomeFooter)) }) { Text("Game lab (debug)") }
    }
}

/** Whether a request for more time is waiting, here or on the server. */
private fun MainActivity.asking(child: String): Int? =
    app.store.events.lastOrNull { it.type == DeviceEvent.TIME_REQUEST && it.childId == child }?.minutes
        ?: app.store.shared.child(child)?.request?.takeIf { it.status == "pending" }?.minutes

@Composable
private fun MainActivity.AskStatus(child: String) {
    asking(child)?.let { Text(stringResource(R.string.ask_waiting, it), color = MaterialTheme.colorScheme.tertiary) }
}

/** Ask a parent for 1 to 60 more minutes (both ends are settings). */
@Composable
fun MainActivity.AskPage() {
    PageHeader(stringResource(R.string.ask_time)) { back() }
    val p = app.enforcer.policy()
    val child = p?.childId
    if (p == null || child == null) { Text(stringResource(R.string.nobody_signed_in)); return }
    if (!p.rules.flag("time.allow_requests", true)) { Text(stringResource(R.string.ask_off)); return }
    rememberTick()
    if (asking(child) != null) { AskStatus(child); return }
    val step = p.rules.int("time.request_step_minutes", 1).coerceAtLeast(1)
    val steps = (p.rules.int("time.request_max_minutes", 60) / step).coerceAtLeast(1)
    var at by remember { mutableFloatStateOf(minOf(steps, (15 / step).coerceAtLeast(1)).toFloat()) }
    var reason by remember { mutableStateOf("") }
    val minutes = at.roundToInt() * step
    Text(stringResource(R.string.minutes, minutes), style = MaterialTheme.typography.displaySmall)
    if (steps > 1) Slider(at, { at = it }, valueRange = 1f..steps.toFloat(), steps = (steps - 2).coerceAtLeast(0))
    OutlinedTextField(reason, { reason = it.take(200) }, label = { Text(stringResource(R.string.ask_why)) }, modifier = Modifier.fillMaxWidth())
    Button(onClick = {
        app.store.addEvent(DeviceEvent(DeviceEvent.TIME_REQUEST, child, Instant.now().toString(), minutes = minutes, reason = reason.trim().ifEmpty { null }))
        AgentService.uploadNow(this)
        go(Page.HOME)
    }) { Text(stringResource(R.string.ask_parent)) }
}

/** The child ticks a chore; a parent approves it on the web. */
@Composable
fun MainActivity.ChoresPage() {
    PageHeader(stringResource(R.string.chores)) { back() }
    val tick = rememberTick()
    var ticks by remember { mutableIntStateOf(0) }
    val p = remember(tick, ticks) { app.enforcer.policy() }
    val list = Chores.today(app, p)
    if (list.isEmpty()) Text(stringResource(R.string.no_chores))
    list.forEach { (c, status) ->
        Section(c.name) {
            if (c.rewardSeconds > 0) Text(stringResource(R.string.reward, duration(c.rewardSeconds)))
            when (status) {
                "approved" -> Text("✓ " + stringResource(R.string.chore_approved))
                "pending" -> Text(stringResource(R.string.chore_pending))
                "denied" -> Text(stringResource(R.string.chore_denied))
            }
            if (Chores.canTick(status)) Button(onClick = {
                app.store.addEvent(DeviceEvent(DeviceEvent.CHORE_DONE, p!!.childId, Instant.now().toString(), day = p.today.toString(), choreId = c.id))
                AgentService.uploadNow(this@ChoresPage)
                ticks++
            }) { Text(stringResource(R.string.chore_done)) }
        }
    }
}

internal fun MainActivity.today(p: Policy): TodaySummary? {
    val child = p.childId ?: return null
    return TodaySummary.of(p, app.enforcer.entriesFor(child), app.store.shared, getString(R.string.this_device), app.store.localTemp)
}

/** Stands beside a time that holds banked time. */
@Composable
fun PiggyBank(size: Dp) = Icon(painterResource(R.drawable.ic_home_bank), stringResource(R.string.dock_bank), Modifier.size(size), tint = MaterialTheme.colorScheme.tertiary)

/** Banked time added to a window, and how much of it is left. */
@Composable
fun MainActivity.added(all: Long, left: Long): String =
    if (left in 1..<all) stringResource(R.string.bank_added_left, duration(all), duration(left)) else if (left == 0L) stringResource(R.string.bank_added_used, duration(all)) else duration(all)

/** What is in the bank, what was added from it to this window, and how much can still be earned. */
@Composable
private fun MainActivity.BankLines(day: TodaySummary) {
    if (day.bankSeconds > 0 || day.addedSeconds > 0 || day.earnCap > 0) Line(stringResource(R.string.in_bank), duration(day.bankSeconds))
    if (day.addedSeconds > 0) Line(stringResource(R.string.bank_added), added(day.addedSeconds, day.bankedSeconds))
    if (day.earnCap > 0) {
        Line(stringResource(R.string.earn_more), duration(day.earnableSeconds))
        EarnTank(day.earnCap - day.earnableSeconds, day.earnCap, Modifier.fillMaxWidth())
    }
}

/** Choose how much banked time to use in this window, or put some back. It is drawn only as it is used. */
@Composable
fun MainActivity.BankPage() {
    PageHeader(stringResource(R.string.dock_bank)) { back() }
    val tick = rememberTick()
    val p = remember(tick) { app.enforcer.policy() }
    val child = p?.childId
    val slot = p?.slot
    val day = p?.let { today(it) }
    if (child == null || slot == null || day == null) { Text(stringResource(R.string.nobody_signed_in)); return }
    BankLines(day)
    if (p.paused || !TimeAccount.usesBank(slot)) { Text(stringResource(R.string.bank_not_now)); return }
    fun change(seconds: Long) {
        app.enforcer.changeBank(child, slot.ref, seconds)
        AgentService.poke(this)
        go(Page.HOME)
    }
    Section(stringResource(R.string.use_bank)) {
        if (day.bankSeconds <= 0) Text(stringResource(R.string.bank_empty))
        else {
            BankSlider(day.bankSeconds, 0f, stringResource(R.string.use_it)) { change(it) }
            Text(stringResource(R.string.bank_hint))
        }
    }
    if (day.returnableSeconds > 0) Section(stringResource(R.string.bank_return)) {
        BankSlider(day.returnableSeconds, Float.MAX_VALUE, stringResource(R.string.bank_return_it)) { change(-it) }
        Text(stringResource(R.string.bank_return_hint))
    }
    TextButton(onClick = { go(Page.HOME) }) { Text(stringResource(R.string.close)) }
}

/** Whole minutes up to [most] seconds; the last one may be a part of a minute. */
@Composable
private fun BankSlider(most: Long, start: Float, action: String, onDone: (Long) -> Unit) {
    val top = ((most + 59) / 60).toInt()
    var at by remember { mutableFloatStateOf(start) }
    val chosen = at.coerceAtMost(top.toFloat()).roundToInt()
    Text(stringResource(R.string.minutes, chosen), style = MaterialTheme.typography.displaySmall)
    Slider(chosen.toFloat(), { at = it }, valueRange = 0f..top.toFloat(), steps = (top - 1).coerceIn(0, 200))
    Button(enabled = chosen > 0, onClick = { onDone(minOf(chosen * 60L, most)) }) { Text(action) }
}

/** Free-time games: pick a game and how hard it is. They use screen time and never earn it. */
@Composable
fun MainActivity.GamesPage() {
    PageHeader(stringResource(R.string.free_games)) { back() }
    val p = app.enforcer.policy()
    val child = p?.child
    Text(stringResource(R.string.free_games_text))
    p?.blockReason?.let { Text(Notices.why(this, it, null), color = MaterialTheme.colorScheme.error) }
    val games = freeGames(this, app, child)
    if (games.isEmpty()) { Text(stringResource(R.string.no_games)); return }
    var picked by remember { mutableStateOf<ArcadeGame?>(null) }
    var grade by remember { mutableIntStateOf(EarningMix.number(child?.grade.orEmpty().ifEmpty { "1" })) }
    games.forEach { g ->
        val open = picked?.key == g.key
        FilledTonalButton(onClick = { picked = g; grade = grade.coerceIn(g.gradeMin, maxOf(g.gradeMin, g.gradeMax)) }, modifier = Modifier.fillMaxWidth()) { Text(g.name.ifBlank { GameNames.title(app, g.key) }) }
        if (open) Section(stringResource(R.string.pick_grade)) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                (g.gradeMin..maxOf(g.gradeMin, g.gradeMax)).forEach { n -> FilterChip(selected = grade == n, onClick = { grade = n }, label = { Text(EarningMix.grade(n)) }) }
            }
            Button(enabled = p?.blockReason == null, onClick = { startActivity(EarningActivity.playIntent(this@GamesPage, g.key, EarningMix.grade(grade))) }) { Text(stringResource(R.string.play)) }
        }
    }
}

/** The child changes how they sign in: first the old way, then the new one twice. */
@Composable
fun MainActivity.SignInPage() {
    PageHeader(stringResource(R.string.my_sign_in)) { back() }
    val child = app.enforcer.policy()?.child
    if (child == null || !child.flag("login.child_can_change", true)) { Text(stringResource(R.string.ask_parent_change)); return }
    val scope = rememberCoroutineScope()
    val current = child.credential?.kind ?: Credential.NONE
    var proven by remember { mutableStateOf(current == Credential.NONE) }
    var kind by remember { mutableStateOf<String?>(null) }
    var first by remember { mutableStateOf<String?>(null) }
    var round by remember { mutableIntStateOf(0) }
    var busy by remember { mutableStateOf(false) }
    var note by remember { mutableStateOf<String?>(null) }
    note?.let { Text(it, color = MaterialTheme.colorScheme.error) }

    fun save(kind: String, secret: String) {
        busy = true
        scope.launch {
            val hash = if (kind == Credential.NONE) "" else withContext(Dispatchers.Default) { PinHash.create(secret).encode() }
            runCatching { app.client.putCredential(child.id, kind, hash) }
                .onSuccess {
                    // The rules with the new sign-in arrive in a moment; use it at once.
                    app.store.rules = app.store.rules?.let { r -> r.copy(children = r.children.map { if (it.id == child.id) it.copy(credential = Credential(kind, hash)) else it }) }
                    if (kind == Credential.SYMBOL) app.store.symbols += hash to secret
                    if (hash.isNotEmpty()) QuickCheck.keep(app.store, hash, secret)
                    go(Page.HOME)
                }
                .onFailure { note = getString(R.string.needs_server); first = null; round++ }
            busy = false
        }
    }

    when (val k = kind) {
        null -> if (!proven) {
            Text(stringResource(R.string.sign_in_now))
            var pictures by remember { mutableStateOf(emptyList<String>()) }
            if (current == Credential.SYMBOL) androidx.compose.runtime.LaunchedEffect(round) {
                SignIn.symbolOf(app.store, child)?.let { pictures = Symbols.choices(it, kotlin.random.Random.Default) }
            }
            SecretInput(current, pictures, round, !busy) { secret ->
                busy = true
                scope.launch {
                    when (val r = SignIn.check(app, child, secret)) {
                        SignIn.Result.Ok, null -> { proven = true; note = null }
                        SignIn.Result.Wrong -> note = getString(R.string.wrong_try)
                        is SignIn.Result.Wait -> note = getString(R.string.too_many, (r.ms + 999) / 1000)
                    }
                    round++
                    busy = false
                }
            }
        } else {
            Text(stringResource(R.string.choose_sign_in))
            Credential.KINDS.forEach { k2 ->
                OutlinedButton(enabled = !busy, onClick = { if (k2 == Credential.NONE) save(k2, "") else { kind = k2; note = null; round++ } }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(kindName(k2))) }
            }
        }
        else -> {
            Text(stringResource(if (first == null) R.string.new_sign_in else R.string.new_sign_in_again))
            SecretInput(k, Symbols.ALL.keys.toList(), round, !busy) { secret ->
                val before = first
                when {
                    !SecretRules.acceptable(k, secret) -> note = getString(if (k == Credential.PATTERN) R.string.pattern_short else R.string.secret_short)
                    before == null -> { first = secret; note = null }
                    before != secret -> { first = null; note = getString(R.string.not_the_same) }
                    else -> { note = null; save(k, secret) }
                }
                round++
            }
            TextButton(onClick = { kind = null; first = null }) { Text(stringResource(R.string.back)) }
        }
    }
}

private fun kindName(kind: String) = when (kind) {
    Credential.PIN -> R.string.pin
    Credential.PASSWORD -> R.string.password
    Credential.SYMBOL -> R.string.kind_symbol
    Credential.PATTERN -> R.string.kind_pattern
    else -> R.string.kind_none
}

/** What this device collects, and for how long the server keeps it. */
@Composable
fun MainActivity.PrivacyPage() {
    PageHeader(stringResource(R.string.privacy)) { back() }
    val b = app.store.rules ?: return Text(stringResource(R.string.waiting_for_rules))
    val r = app.enforcer.rulesNow() ?: return
    Text(stringResource(R.string.privacy_text))
    @Composable fun item(name: Int, on: Boolean, kind: String?) {
        val days = kind?.let { b.device.retention[it] }
        Line(
            stringResource(name),
            when {
                !on -> stringResource(R.string.not_collected)
                days == null -> stringResource(R.string.collected)
                days == 0 -> stringResource(R.string.kept_forever)
                else -> stringResource(R.string.kept_days, days)
            },
        )
    }
    val phone = CallControl.hasTelephony(this)
    Section(stringResource(R.string.privacy_kept)) {
        item(R.string.data_usage, r.flag("software.report_usage", true), "usage")
        item(R.string.data_web, r.flag("web.history", true), "web_history")
        item(R.string.data_dns, r.flag("web.history", true) && r.text("web.network_mode") == "dns_filter", "dns_lookups")
        if (phone) item(R.string.data_calls, r.flag("calling.log", true), "calls")
        item(R.string.data_location, r.flag("device.location", true), null)
        item(R.string.data_location_history, r.flag("device.location_history"), "locations")
        if (r.places.isNotEmpty()) item(R.string.data_places, true, "place_events")
        item(R.string.data_games, true, "game_sessions")
        item(R.string.data_screenshots, true, "screenshots")
        item(R.string.data_files, DeviceFiles.allowed(this@PrivacyPage), "file_transfers")
    }
    Section(stringResource(R.string.privacy_live)) {
        Text(stringResource(R.string.privacy_live_text))
    }
    if (Build.VERSION.SDK_INT >= 26 && phone) OutlinedButton(onClick = { dial() }) { Text(stringResource(R.string.emergency_call)) }
}
