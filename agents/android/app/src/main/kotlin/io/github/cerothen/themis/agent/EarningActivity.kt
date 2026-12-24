package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.content.pm.ActivityInfo
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.lifecycleScope
import io.github.cerothen.themis.domain.Answer
import io.github.cerothen.themis.domain.EarningMix
import io.github.cerothen.themis.domain.EarningProfile
import io.github.cerothen.themis.domain.EarningRules
import io.github.cerothen.themis.domain.Policy
import io.github.cerothen.themis.domain.Slot
import io.github.cerothen.themis.domain.TimeAccount
import io.github.cerothen.themis.domain.games.CustomConfig
import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.GamePermission
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import android.content.pm.PackageManager
import io.github.cerothen.themis.domain.games.CustomResult
import io.github.cerothen.themis.domain.games.CustomReward
import io.github.cerothen.themis.domain.games.CustomSession
import io.github.cerothen.themis.domain.games.GameAccessibility
import java.security.SecureRandom
import java.time.Instant
import kotlin.random.asKotlinRandom
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlin.coroutines.resume

/**
 * Plays game packages: to earn time in a window that allows it, or as a free-time game, which
 * uses screen time and never earns. Time spent earning isn't counted.
 */
class EarningActivity : ComponentActivity() {
    private val app get() = AgentApp.from(this)
    private val random = SecureRandom()

    private var custom by mutableStateOf<CustomRound?>(null)

    private class CustomRound(val pkg: CustomPackage, val grade: String, val seed: String, val config: String, val features: GameFeatures) {
        var loadedAt: Instant = Instant.now()
        var done = false
        val pane = GamePaneState()
        val controller = GameController()
        /** The same puzzle again; what went wrong before still makes skipping it free. */
        fun again() = CustomRound(pkg, grade, seed, config, features).also { it.pane.trouble = pane.trouble }
    }
    private var feedback by mutableStateOf<Pair<Boolean, String>?>(null)
    private var earnable by mutableStateOf(0L)
    private var windowCap by mutableStateOf(0L)
    private var skipsLeft by mutableStateOf(0)
    private var closedReason by mutableStateOf<String?>(null)

    /** How many times the current puzzle was retried after a miss: 1 earns half, 2 or more nothing. */
    private var retries by mutableStateOf(0)
    private val creditFactor get() = when (retries) { 0 -> 1.0; 1 -> 0.5; else -> 0.0 }
    private lateinit var tts: TtsSpeaker
    /** Whether games may read their tasks aloud. */
    private var readAloud by mutableStateOf(false)
    private var leftScreen = false
    private var lastGame: String? = null
    /** Games that broke down since this screen was opened. */
    private val broken = mutableSetOf<String>()

    /** One game at one grade: a free-time game, or with [lab] a debug try-out that isn't logged. */
    private class Single(val key: String, val grade: String, var seed: Long?, val lab: Boolean)
    private var single: Single? = null
    private val free get() = single?.lab == false
    private val lab get() = single?.lab == true

    /** Answers one Android permission question a game's feature needs. */
    private var permissionAnswer: ((Boolean) -> Unit)? = null
    private val permissionQuestion = registerForActivityResult(ActivityResultContracts.RequestPermission()) { ok -> permissionAnswer?.invoke(ok); permissionAnswer = null }

    /** Device Owner grants it silently; otherwise Android asks. */
    private suspend fun androidPermission(name: String): Boolean {
        fun have() = ContextCompat.checkSelfPermission(this, name) == PackageManager.PERMISSION_GRANTED
        if (!have() && app.enforcer.ownsUser) runCatching { app.enforcer.grantSelf(name) }
        if (have()) return true
        if (permissionAnswer != null) return false
        return suspendCancellableCoroutine { c ->
            permissionAnswer = { if (c.isActive) c.resume(it) }
            permissionQuestion.launch(name)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        tts = TtsSpeaker(this)
        intent.getStringExtra(EXTRA_KEY)?.let { key ->
            val lab = BuildConfig.DEBUG && intent.getBooleanExtra(EXTRA_LAB, false)
            single = Single(key, intent.getStringExtra(EXTRA_GRADE) ?: "3", intent.getStringExtra(EXTRA_SEED)?.toLongOrNull(), lab)
        }
        refresh()
        if (closedReason == null) nextQuestion()
        // Saved game progress is the child's on every device: fetch newer saves, send unsent ones.
        app.enforcer.childId()?.let { child ->
            val games = app.store.rules?.customGames.orEmpty().map { it.gameId }
            if (games.isNotEmpty()) lifecycleScope.launch { runCatching { GameStates.sync(this@EarningActivity, app.client, child, games) } }
        }
        // The games come after the first rules: start as soon as one is here.
        lifecycleScope.launch {
            while (true) {
                delay(2_000)
                if (downloading) { refresh(); if (closedReason == null) nextQuestion() }
            }
        }
        // Screen time keeps running in a free-time game: leave when it runs out.
        if (free) lifecycleScope.launch {
            while (true) {
                delay(2_000)
                freeBlocked()?.let { closedReason = it; custom?.controller?.pause(); custom = null; playing = null }
            }
        }
        setContent {
            // Spec 2.0 games say which way the screen must face.
            LaunchedEffect(custom?.pkg) { requestedOrientation = custom?.let { orientationOf(it.pkg) } ?: ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED }
            Themed(scroll = false) {
                Box(Modifier.fillMaxSize()) {
                    Screen()
                    Marker(Modifier.align(Alignment.BottomStart).padding(6.dp))
                }
            }
        }
    }

    override fun onDestroy() {
        tts.shutdown()
        super.onDestroy()
    }

    override fun onPause() {
        super.onPause()
        // Leaving mid-question voids it, so answers can't be looked up elsewhere.
        if (feedback == null && permissionAnswer == null) leftScreen = true
        custom?.run { controller.pause(); features.release() }
        playing = null
    }

    override fun onResume() {
        super.onResume()
        custom?.takeIf { !it.pane.paused }?.controller?.resume()
        if (free && closedReason == null) playing = ARCADE_PREFIX + single!!.key
        AgentService.poke(this)
    }

    /** Why free-time games can't be played now, or null. */
    private fun freeBlocked(): String? {
        val p = app.enforcer.policy() ?: return getString(R.string.waiting_for_rules)
        val child = p.child ?: return getString(R.string.nobody_signed_in)
        return when {
            p.paused -> null
            !p.rules.flag("games.arcade") || freeTimeGames(this, app, child).none { it.key == single?.key } -> getString(R.string.games_off)
            p.blockReason != null -> Notices.why(this, p.blockReason, null)
            else -> null
        }
    }

    /** Where answers earn time now: the policy with its open window and profile, or null. */
    private fun earning(p: Policy? = app.enforcer.policy()): Triple<String, Slot, EarningProfile>? {
        val child = p?.childId ?: return null
        return Triple(child, p.slot ?: return null, p.earning ?: return null)
    }

    /** Reads the current window, the cap and the skip budget. */
    private fun refresh() {
        val p = app.enforcer.policy()
        val grade = single?.grade ?: p?.child?.grade ?: "1"
        readAloud = when (p?.rules?.text("games.read_aloud", "auto")) { "on" -> true; "off" -> false; else -> lab || grade in setOf("JK", "SK", "1", "2") }
        if (single != null) {
            skipsLeft = 99
            windowCap = 0
            closedReason = if (lab) null else freeBlocked()
            return
        }
        val e = earning(p)
        if (e == null) {
            closedReason = getString(if (p?.child == null) R.string.nobody_signed_in else R.string.earn_closed)
            return
        }
        val (child, slot, profile) = e
        earnable = TimeAccount.earnable(slot, profile, app.enforcer.entriesFor(child))
        windowCap = profile.maxMinutesPerWindow * 60L
        skipsLeft = EarningRules.skipsLeft(profile, skips(child), Instant.now())
        closedReason = when {
            TimeAccount.earningRevoked(slot, app.enforcer.entriesFor(child)) -> getString(R.string.earn_revoked)
            earnable <= 0 -> getString(R.string.earn_full)
            else -> null
        }
    }

    private fun skips(child: String) = app.store.skips.mapNotNull { s -> s.split('|').takeIf { it.size == 2 && it[0] == child }?.let { runCatching { Instant.parse(it[1]) }.getOrNull() } }

    private fun packageFor(key: String): CustomPackage? = app.store.rules?.customGames?.firstOrNull { it.key == key }

    /** Whether this device can play [key] at [grade]; [soon] also counts games it still has to download. */
    private fun playable(key: String, grade: String, profile: EarningProfile, soon: Boolean = false): Boolean {
        val pkg = packageFor(key)
        val why = when {
            pkg == null -> "not on this device"
            pkg.arcade && !profile.arcadeToLearning -> "a free-time game, which this earning profile doesn't pay for"
            !pkg.runsOn(WebEngine.version(this)) -> "needs Chrome ${pkg.minChrome}, the web view here is ${WebEngine.version(this)}"
            !pkg.supports(grade) -> "doesn't support grade $grade (supports ${pkg.supportedGrades})"
            !soon && !CustomGameFiles.ready(this, pkg) -> "not downloaded yet"
            else -> return true
        }
        DebugLog.i("Earning", "$key skipped: $why")
        return false
    }

    /** There are games, but none of them is on the device yet. */
    private var downloading = false

    private fun close(reason: Int, soon: Boolean) {
        if (soon && !downloading) AgentService.checkinNow(this)
        downloading = soon
        custom = null
        closedReason = getString(if (soon) R.string.games_loading else reason)
    }

    private fun nextQuestion() {
        feedback = null
        leftScreen = false
        retries = 0
        val one = single
        val (key, grade) = if (one != null) one.key to one.grade else {
            val (child, slot, profile) = earning() ?: return
            val own = app.enforcer.policy()?.child?.grade.orEmpty().ifEmpty { "1" }
            val basic = packageFor(EarningMix.BASIC)?.let { CustomGameFiles.ready(this, it) } == true
            val games = EarningMix.offer(EarningMix.games(profile, own) { k, at -> playable(k, at, profile) }, broken, basic)
            val g = EarningMix.pick(EarningMix.varied(profile, games, app.store.playedIn(child, slot.ref)), random.asKotlinRandom(), lastGame)
                ?: return close(R.string.earn_no_games, packageFor(EarningMix.BASIC) != null || EarningMix.games(profile, own) { k, at -> playable(k, at, profile, soon = true) }.isNotEmpty())
            g.key to EarningMix.level(own, g.gradeOffset)
        }
        lastGame = key
        val pkg = packageFor(key)
        if (pkg == null || !CustomGameFiles.ready(this, pkg)) return close(R.string.game_not_ready, pkg != null)
        downloading = false
        if (one == null) earning()?.let { (child, slot) -> app.store.addPlayed(child, slot.ref, key) }
        custom = newRound(pkg, grade, one?.seed ?: GameSeeds.next(this, app.enforcer.policy()?.child?.id.orEmpty(), key))
        one?.seed = null // later rounds count on
    }

    private fun newRound(pkg: CustomPackage, grade: String, seedValue: Long): CustomRound {
        val seed = java.lang.Long.toUnsignedString(seedValue)
        val pg = CustomPackage.packageGrade(grade)
        val dm = resources.displayMetrics
        val child = app.enforcer.policy()?.child
        custom?.features?.release()
        val features = GameFeatures(this, pkg, tts, readAloud, lifecycleScope, ::androidPermission)
        val config = CustomConfig.build(
            seed = seed, grade = pg, settings = pkg.settings,
            locale = CustomConfig.locale(java.util.Locale.getDefault().toLanguageTag(), pkg.locales),
            widthDp = (dm.widthPixels / dm.density).toInt(), heightDp = (dm.heightPixels / dm.density).toInt(),
            savedState = child?.let { GameStates.get(this, it.id, pkg.gameId) } ?: JsonObject(emptyMap()),
            accessibility = child?.accessibility ?: GameAccessibility(),
            insets = safeInsets(),
            permissions = features.available(),
        )
        return CustomRound(pkg, pg, seed, config.toString(), features)
    }

    /** Records what [seconds] a right answer earns now and returns them. */
    private fun pay(correct: Boolean, since: Instant, now: Instant): Long {
        val (child, slot, profile) = earning() ?: return 0
        earnable = TimeAccount.earnable(slot, profile, app.enforcer.entriesFor(child))
        val credit = (EarningRules.credit(profile, correct, since, now, leftScreen, earnable) * creditFactor).toLong()
        if (credit > 0) {
            app.enforcer.earn(child, slot, profile, credit)
            AgentService.poke(this)
        }
        return credit
    }

    private fun praise(credit: Long): String = when {
        single != null -> getString(R.string.solved)
        leftScreen -> getString(R.string.solved_left)
        credit == 0L && retries >= 2 -> getString(R.string.solved_retried)
        credit == 0L -> getString(R.string.solved_fast)
        else -> getString(R.string.solved) + " +" + duration(credit)
    }

    /** The game reported a finished puzzle. The reward follows the child's settings, never the game. */
    private fun customSubmit(round: CustomRound, passed: Boolean, state: String) {
        if (round.done || custom !== round) return
        round.done = true
        round.features.release()
        val graded = CustomResult.parse(state)
        val now = Instant.now()
        val credit = if (single == null && CustomReward.eligible(passed, round.loadedAt, now, round.pkg.minSeconds, leftScreen)) pay(true, round.loadedAt, now) else 0L
        val id = log(round, passed, state, credit, graded)
        val score = if (single == null) null else listOfNotNull(
            graded.score?.let { s -> getString(R.string.score, s.toLong().toString() + (graded.maxScore?.let { " / ${it.toLong()}" } ?: "")) },
            graded.stars?.let { "★".repeat(it.coerceIn(0, 10)) },
        ).joinToString("  ").ifEmpty { null }
        val miss = graded.answer?.let { getString(R.string.wrong_answer, it) } ?: getString(R.string.not_this_time)
        feedback = passed to listOfNotNull(if (passed) praise(credit) else miss, score).joinToString("\n")
        if (id != null && single == null && !round.pane.loading && round.pane.trouble == null) earning()?.let { (child, slot, profile) ->
            val ms = java.time.Duration.between(round.loadedAt, now).toMillis().coerceAtLeast(0)
            if (app.enforcer.clickedThrough(slot, profile, Answer(id, child, slot.ref, passed, ms, credit))) {
                feedback = false to "" // the reason earning closed says it all
                AgentService.checkinNow(this)
            }
        }
        refresh()
    }

    /** Queues a round for the learning report, with what it takes to replay it, and returns its id. */
    private fun log(round: CustomRound, passed: Boolean, state: String, credit: Long, graded: CustomResult, skipped: Boolean = false): String? {
        val child = app.enforcer.childId() ?: return null
        if (lab) return null
        val id = java.util.UUID.randomUUID().toString()
        app.store.addCustomSession(
            CustomSession(
                id = id, childId = child, gameId = round.pkg.gameId, version = round.pkg.version,
                packageHash = round.pkg.packageHash, grade = round.grade, seed = round.seed, settings = round.pkg.settings,
                replayStateJson = state, passed = passed, awardedSeconds = credit, playedAt = Instant.now().toString(),
                score = graded.score, maxScore = graded.maxScore, stars = graded.stars, durationMs = graded.durationMs, telemetry = graded.telemetry,
                skipped = skipped, arcade = free,
            ),
        )
        return id
    }

    /** Plays the same puzzle again after a miss: half credit the first time, none after that. */
    private fun retry() {
        retries++
        feedback = null
        leftScreen = false
        custom?.let { c -> custom = c.again() }
    }

    @Composable
    private fun RetryButton(fb: Pair<Boolean, String>) {
        if (fb.first || closedReason != null) return
        OutlinedButton(onClick = { retry() }) { Text(stringResource(if (single != null) R.string.try_again else if (retries == 0) R.string.try_again_half else R.string.try_again_none)) }
    }

    /** Skips that cost nothing: free-time games, games a parent set so, and games that broke down. */
    private fun freeSkip(round: CustomRound) = single != null || round.pkg.freeSkips || round.pane.trouble != null

    /** The game broke down in a way that shows: the round costs no skip, and other games go first. */
    private fun trouble(round: CustomRound, why: String) {
        if (round.done || custom !== round || round.pane.trouble != null) return
        DebugLog.w("Earning", "${round.pkg.key} broke down: $why; skipping is free")
        round.pane.trouble = why
        broken += round.pkg.key
    }

    private fun skip() {
        val round = custom ?: return
        if (round.done) return
        if (!freeSkip(round)) {
            val (child, _, profile) = earning() ?: return refresh()
            if (EarningRules.skipsLeft(profile, skips(child), Instant.now()) <= 0) return
            app.store.skips = app.store.skips.takeLast(200) + "$child|${Instant.now()}"
        }
        round.done = true
        // The learning report shows what went wrong.
        val why = round.pane.trouble?.let { JsonObject(mapOf("crash" to kotlinx.serialization.json.JsonPrimitive(it))) }
        log(round, passed = false, state = "{}", credit = 0, graded = CustomResult(telemetry = why), skipped = true)
        refresh()
        if (closedReason == null) nextQuestion()
    }

    @Composable
    private fun Screen() {
        // Everything fits on one screen: the game gets the space left after the header and skip row.
        Column(
            Modifier.fillMaxSize().padding(horizontal = 24.dp, vertical = 16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                Text(if (single == null) stringResource(R.string.earn_time) else GameNames.title(app, single!!.key), style = MaterialTheme.typography.titleLarge)
                if (closedReason == null && single == null) EarnTank(windowCap - earnable, windowCap, Modifier.weight(1f, fill = false).padding(start = 16.dp))
                if (single != null) TextButton(onClick = { finish() }) { Text(stringResource(R.string.close)) }
            }
            val reason = closedReason
            if (reason != null && (custom == null || feedback != null)) {
                feedback?.let { Text(it.second, fontSize = 22.sp, textAlign = TextAlign.Center) }
                Spacer(Modifier.weight(1f))
                Text(reason, textAlign = TextAlign.Center)
                Button(onClick = { finish() }) { Text(stringResource(R.string.done)) }
                Spacer(Modifier.weight(1f))
                return@Column
            }
            // Every round gets a web view of its own: without the key, a skip would leave the old game in place.
            custom?.let { key(it) { CustomScreen(it) } }
        }
    }

    /** Small game name and seed in the corner, so a puzzle can be reported and replayed. */
    @Composable
    private fun Marker(modifier: Modifier) {
        val c = custom ?: return
        Text((if (lab) "LAB · " else "") + "${c.pkg.name} ${c.pkg.version} · ${c.grade} · seed ${c.seed}", fontSize = 11.sp, color = Color(0x99B0BEC5), modifier = modifier)
    }

    @Composable
    private fun androidx.compose.foundation.layout.ColumnScope.CustomScreen(round: CustomRound) {
        val fb = feedback
        Text(round.pkg.name, fontSize = 22.sp, textAlign = TextAlign.Center)
        if (fb == null) {
            val bridge = remember(round) {
                GameBridge(round.controller, object : GameHost {
                    override fun ready() { if (round.pane.loading) { round.pane.loading = false; round.loadedAt = Instant.now() } }
                    override fun request(name: String, args: JsonObject, word: (Int, Int) -> Unit, reply: (Result<JsonElement>) -> Unit) = round.features.request(name, args, word, reply)
                    override fun submit(passed: Boolean, result: String) = customSubmit(round, passed, result)
                    override fun skip() = this@EarningActivity.skip()
                    override fun save(state: String) {
                        val child = app.enforcer.childId() ?: return
                        if (lab) return
                        GameStates.save(this@EarningActivity, child, round.pkg.gameId, state)
                        lifecycleScope.launch { runCatching { GameStates.uploadPending(this@EarningActivity, app.client) } }
                    }
                    override fun haptic(style: String) { if (GamePermission.VIBRATE in round.pkg.permissions) gameHaptic(style) }
                    override fun error(message: String, fatal: Boolean, crash: Boolean) {
                        DebugLog.w("CustomGame", "${round.pkg.gameId}: $message")
                        if (fatal || crash) trouble(round, message)
                        if (fatal && !round.done) round.pane.failed = message
                    }
                })
            }
            CustomGamePane(
                round.pkg, app.enforcer.childId().orEmpty(), round.config, bridge, round.controller, round.features, round.pane,
                onRetry = { custom = round.again() },
                onSkip = { skip() },
                modifier = Modifier.weight(1f).fillMaxWidth(),
            )
            LaunchedEffect(round) {
                delay(START_SECONDS * 1000L)
                if (round.pane.loading) trouble(round, "Not ready after $START_SECONDS seconds")
            }
            if (round.pane.trouble != null && round.pane.failed == null && !round.pkg.freeSkips && single == null)
                Text(stringResource(R.string.trouble_free_skip), color = Color(0xFFFFD27A), textAlign = TextAlign.Center)
            val free = freeSkip(round)
            if (round.pane.failed == null && (round.pkg.showSkip || free)) TextButton(onClick = { skip() }, enabled = free || skipsLeft > 0) {
                Text(if (single != null) stringResource(R.string.other_question) else if (free) stringResource(R.string.skip) else if (skipsLeft > 0) stringResource(R.string.skip_left, skipsLeft) else stringResource(R.string.no_skips))
            }
        } else {
            Spacer(Modifier.weight(1f))
            Text(fb.second, color = if (fb.first) Color(0xFF8BD17C) else Color(0xFFFF8A80), fontSize = 22.sp, textAlign = TextAlign.Center)
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                RetryButton(fb)
                if (closedReason == null) Button(onClick = { nextQuestion() }) { Text(stringResource(R.string.next_question)) }
                OutlinedButton(onClick = { finish() }) { Text(stringResource(R.string.done)) }
            }
            Spacer(Modifier.weight(1f))
        }
    }

    companion object {
        /** Free-time games are counted under this prefix, like an app. */
        const val ARCADE_PREFIX = "arcade:"
        private const val EXTRA_KEY = "key"
        /** A game that shows nothing for this long can be skipped for free. */
        private const val START_SECONDS = 15
        private const val EXTRA_GRADE = "grade"
        private const val EXTRA_SEED = "seed"
        private const val EXTRA_LAB = "lab"

        /** The free-time game in front right now, counted as the app "arcade:<key>". */
        @Volatile var playing: String? = null
            private set

        fun intent(ctx: Context) = Intent(ctx, EarningActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)

        /** A free-time game at the grade the child chose. */
        fun playIntent(ctx: Context, key: String, grade: String) = intent(ctx).putExtra(EXTRA_KEY, key).putExtra(EXTRA_GRADE, grade)

        /** Debug builds: play one game at [grade], starting with [seed] (null = random). Nothing is logged. */
        fun labIntent(ctx: Context, key: String, grade: String, seed: String?) =
            playIntent(ctx, key, grade).putExtra(EXTRA_LAB, true).apply { seed?.let { putExtra(EXTRA_SEED, it) } }
    }
}
