package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.content.pm.ActivityInfo
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.lifecycleScope
import io.github.cerothen.themis.domain.DeviceEvent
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
import io.github.cerothen.themis.domain.questions.BotRouterTemplate
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.Questions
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
 * Plays the built-in and custom games: to earn time in a window that allows it, or as a
 * free-time game, which uses screen time and never earns. Time spent earning isn't counted.
 */
class EarningActivity : ComponentActivity() {
    private val app get() = AgentApp.from(this)
    private val random = SecureRandom()

    private var question by mutableStateOf<Question?>(null)
    /** A custom game round, shown instead of [question]. */
    private var custom by mutableStateOf<CustomRound?>(null)

    private class CustomRound(val pkg: CustomPackage, val grade: String, val seed: String, val config: String, val features: GameFeatures) {
        var loadedAt: Instant = Instant.now()
        var done = false
        val pane = GamePaneState()
        val controller = GameController()
        fun again() = CustomRound(pkg, grade, seed, config, features)
    }
    private var typed by mutableStateOf("")
    private var feedback by mutableStateOf<Pair<Boolean, String>?>(null)
    private var earnable by mutableStateOf(0L)
    private var windowCap by mutableStateOf(0L)
    private var skipsLeft by mutableStateOf(0)
    private var closedReason by mutableStateOf<String?>(null)

    private var shownAt = Instant.now()
    /** How many times the current puzzle was retried after a miss: 1 earns half, 2 or more nothing. */
    private var retries by mutableStateOf(0)
    /** Bumped on retry so the game starts over with the same puzzle. */
    private var attempt by mutableStateOf(0)
    private val creditFactor get() = when (retries) { 0 -> 1.0; 1 -> 0.5; else -> 0.0 }
    private lateinit var tts: TtsSpeaker
    private val ttsReady get() = tts.ready
    /** Whether non-reading questions get a "Read it" button. */
    private var readAloud by mutableStateOf(false)
    private var leftScreen = false
    private var lastGame: String? = null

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
        if (!have() && app.enforcer.isDeviceOwner) runCatching { app.enforcer.grantSelf(name) }
        if (have()) return true
        if (permissionAnswer != null) return false
        return suspendCancellableCoroutine { c ->
            permissionAnswer = { if (c.isActive) c.resume(it) }
            permissionQuestion.launch(name)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        tts = TtsSpeaker(this) { speak() }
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
        // Screen time keeps running in a free-time game: leave when it runs out.
        if (free) lifecycleScope.launch {
            while (true) {
                delay(2_000)
                freeBlocked()?.let { closedReason = it; custom?.controller?.pause(); custom = null; question = null; playing = null }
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

    /** Reads the word aloud for spelling questions. */
    private fun speak() { question?.speak?.let(tts::say) }

    /** Reads a question aloud; symbols become words so maths sounds right. */
    private fun readOut(text: String) = tts.read(text)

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
            !p.rules.flag("games.arcade") || child.arcade.none { it.key == single?.key } -> getString(R.string.games_off)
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
        closedReason = if (earnable <= 0) getString(R.string.earn_full) else null
    }

    private fun skips(child: String) = app.store.skips.mapNotNull { s -> s.split('|').takeIf { it.size == 2 && it[0] == child }?.let { runCatching { Instant.parse(it[1]) }.getOrNull() } }

    private fun packageFor(key: String): CustomPackage? = app.store.rules?.customGames?.firstOrNull { it.key == key }

    /** Whether this device can play [key] at [grade] now. */
    private fun playable(key: String, grade: String, profile: EarningProfile): Boolean {
        val pkg = packageFor(key)
        if (pkg == null && key in Questions.TYPES) return true
        val why = when {
            pkg == null -> "not on this device"
            pkg.arcade && !profile.arcadeToLearning -> "a free-time game, which this earning profile doesn't pay for"
            !pkg.supports(grade) -> "doesn't support grade $grade (supports ${pkg.supportedGrades})"
            !CustomGameFiles.ready(this, pkg) -> "not downloaded yet"
            else -> return true
        }
        DebugLog.i("Earning", "$key skipped: $why")
        return false
    }

    private fun nextQuestion() {
        typed = ""
        feedback = null
        leftScreen = false
        retries = 0
        shownAt = Instant.now()
        val one = single
        val (key, grade) = if (one != null) one.key to one.grade else {
            val (_, _, profile) = earning() ?: return
            val own = app.enforcer.policy()?.child?.grade.orEmpty().ifEmpty { "1" }
            val g = EarningMix.pick(EarningMix.games(profile, own, Questions.TYPES) { k, at -> playable(k, at, profile) }, random.asKotlinRandom(), lastGame)
            if (g == null) { closedReason = getString(R.string.earn_no_games); question = null; custom = null; return }
            g.key to EarningMix.level(own, g.gradeOffset)
        }
        lastGame = key
        val seed = one?.seed ?: random.nextLong()
        one?.seed = null // later rounds get new seeds
        if (key.startsWith(CustomPackage.PREFIX) || packageFor(key) != null) {
            question = null
            custom = packageFor(key)?.takeIf { CustomGameFiles.ready(this, it) }?.let { newRound(it, grade, seed) }
            if (custom == null) closedReason = getString(R.string.game_not_ready)
        } else {
            custom = null
            question = Questions.generate(key, grade, seed)
            speak()
        }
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
        if (!lab) app.enforcer.childId()?.let { child ->
            app.store.addCustomSession(
                CustomSession(
                    id = java.util.UUID.randomUUID().toString(), childId = child, gameId = round.pkg.gameId, version = round.pkg.version,
                    packageHash = round.pkg.packageHash, grade = round.grade, seed = round.seed, settings = round.pkg.settings,
                    replayStateJson = state, passed = passed, awardedSeconds = credit, playedAt = now.toString(),
                    score = graded.score, maxScore = graded.maxScore, stars = graded.stars, durationMs = graded.durationMs, telemetry = graded.telemetry,
                ),
            )
        }
        val score = if (single == null) null else listOfNotNull(
            graded.score?.let { s -> getString(R.string.score, s.toLong().toString() + (graded.maxScore?.let { " / ${it.toLong()}" } ?: "")) },
            graded.stars?.let { "★".repeat(it.coerceIn(0, 10)) },
        ).joinToString("  ").ifEmpty { null }
        val miss = graded.answer?.let { getString(R.string.wrong_answer, it) } ?: getString(R.string.not_this_time)
        feedback = passed to listOfNotNull(if (passed) praise(credit) else miss, score).joinToString("\n")
        refresh()
    }

    private fun answer(input: String) {
        val q = question ?: return
        if (feedback != null) return
        val correct = q.check(input)
        val credit = if (single == null) pay(correct, shownAt, Instant.now()) else 0L
        if (!lab) log(q, if (correct) "correct" else "wrong", input, credit)
        feedback = when {
            correct -> true to praise(credit)
            q.bot != null -> false to getString(R.string.not_this_time) + "\n" + BotRouterTemplate.text(q.bot!!.solution)
            q.answer == "solved" -> false to getString(R.string.not_this_time)
            else -> false to getString(R.string.wrong_answer, q.answer)
        }
        refresh()
    }

    /** Plays the same puzzle again after a miss: half credit the first time, none after that. */
    private fun retry() {
        retries++
        attempt++
        typed = ""
        feedback = null
        leftScreen = false
        shownAt = Instant.now()
        custom?.let { c -> custom = c.again() }
        question?.let { speak() }
    }

    @Composable
    private fun RetryButton(fb: Pair<Boolean, String>) {
        if (fb.first || closedReason != null) return
        OutlinedButton(onClick = { retry() }) { Text(stringResource(if (single != null) R.string.try_again else if (retries == 0) R.string.try_again_half else R.string.try_again_none)) }
    }

    private fun skip() {
        custom?.done = true
        if (single != null) return nextQuestion()
        val (child, _, profile) = earning() ?: return refresh()
        if (EarningRules.skipsLeft(profile, skips(child), Instant.now()) <= 0) return
        app.store.skips = app.store.skips.takeLast(200) + "$child|${Instant.now()}"
        question?.let { log(it, "skipped", "", 0) }
        refresh()
        nextQuestion()
    }

    /** Queues the answer for the learning report. */
    private fun log(q: Question, outcome: String, given: String, credit: Long) {
        val child = app.enforcer.childId() ?: return
        val now = Instant.now()
        app.store.addEvent(
            DeviceEvent(
                DeviceEvent.ATTEMPT, child, now.toString(), seq = app.store.takeSeq(), question = q.type, grade = q.grade, seed = q.seed,
                prompt = q.prompt.take(500), expected = q.answer.take(200), given = given.take(50), outcome = outcome, arcade = free,
                creditedSeconds = credit, answerMs = java.time.Duration.between(shownAt, now).toMillis().coerceAtLeast(0),
            ),
        )
    }

    @Composable
    private fun Screen() {
        // Everything fits on one screen: the game gets the space left after the header and skip row,
        // and sizes itself to it (GameLayout), in portrait or landscape.
        Column(
            Modifier.fillMaxSize().padding(horizontal = 24.dp, vertical = 16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                Text(if (single == null) stringResource(R.string.earn_time) else GameNames.title(app, single!!.key), style = MaterialTheme.typography.titleLarge)
                if (closedReason == null && single == null) EarnTank(windowCap - earnable, windowCap, skipsLeft, Modifier.weight(1f, fill = false).padding(start = 16.dp))
                if (single != null) TextButton(onClick = { finish() }) { Text(stringResource(R.string.close)) }
            }
            val reason = closedReason
            if (reason != null && (question == null && custom == null || feedback != null)) {
                feedback?.let { Text(it.second, fontSize = 22.sp, textAlign = TextAlign.Center) }
                Spacer(Modifier.weight(1f))
                Text(reason, textAlign = TextAlign.Center)
                Button(onClick = { finish() }) { Text(stringResource(R.string.done)) }
                Spacer(Modifier.weight(1f))
                return@Column
            }
            custom?.let { round ->
                CustomScreen(round)
                return@Column
            }
            val q = question ?: return@Column
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                val title = when {
                    q.balance != null -> "Balance the scale!"
                    q.bot != null -> "Get the robot to the battery!"
                    q.mirror != null -> "Mirror the pattern across the laser!"
                    q.forge != null -> "Build the word you hear!"
                    q.matrix != null -> "Turn and flip to open the lock!"
                    q.map != null -> "Drop the pin on the map!"
                    q.cannon != null -> "Launch the ball into the hoop!"
                    q.potion != null -> io.github.cerothen.themis.domain.questions.Questions.potionText(q.potion!!)
                    q.timing != null -> "Time the drive so every light is green!"
                    q.logic != null -> "Line up the circus performers!"
                    q.bolts != null -> "Bolt the scaffold together!"
                    q.sentence != null -> "Switch the tracks to build the sentence!"
                    q.lab != null -> io.github.cerothen.themis.domain.questions.Questions.labText(q.lab!!)
                    q.trace != null -> q.prompt
                    q.bars != null -> q.bars!!.text()
                    q.foodChain != null -> "Build the ${q.foodChain!!.habitat} food chain!"
                    q.circuit != null -> q.prompt + "!"
                    q.tangram != null -> q.prompt + "!"
                    q.market != null -> q.market!!.let { if (it.price > 0) "Give ${io.github.cerothen.themis.domain.questions.MarketPuzzle.cents(it.target)} change" else it.text }
                    else -> null
                }
                if (title != null) Text(title, fontSize = 26.sp, textAlign = TextAlign.Center, modifier = Modifier.weight(1f, fill = false))
                else Text(q.prompt, fontSize = if (q.prompt.length > 40) 24.sp else 40.sp, textAlign = TextAlign.Center, lineHeight = 46.sp, modifier = Modifier.weight(1f, fill = false))
                if (q.speak != null) OutlinedButton(onClick = { speak() }, enabled = ttsReady) { Text(if (ttsReady) "🔊 " + stringResource(R.string.hear_word) else stringResource(R.string.no_sound)) }
                else if (readAloud && q.tts?.enabled != false) OutlinedButton(onClick = { readOut(q.tts?.text ?: title ?: q.prompt) }, enabled = ttsReady) { Text("🔊 " + stringResource(R.string.read_it)) }
                if (io.github.cerothen.themis.domain.questions.Calculator.offered(q.type, q.grade)) {
                    var calc by remember { mutableStateOf(false) }
                    OutlinedButton(onClick = { calc = true }) { Text("🧮") }
                    if (calc) CalculatorDialog(q.grade) { calc = false }
                }
            }
            val fb = feedback
            if (fb == null) {
                Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                    when {
                        q.balance != null -> BalanceGame(q) { answer(it) }
                        q.bot != null -> BotRouterGame(q) { answer(it) }
                        q.market != null -> MarketGame(q) { answer(it) }
                        q.mirror != null -> MirrorGame(q) { answer(it) }
                        q.forge != null -> WordForgeGame(q) { answer(it) }
                        q.matrix != null -> MatrixLockGame(q) { answer(it) }
                        q.map != null -> MapPinGame(q) { answer(it) }
                        q.cannon != null -> CannonGame(q) { answer(it) }
                        q.potion != null -> PotionGame(q) { answer(it) }
                        q.timing != null -> TimingGame(q) { answer(it) }
                        q.logic != null -> LogicGame(q) { answer(it) }
                        q.bolts != null -> BoltsGame(q) { answer(it) }
                        q.sentence != null -> SentenceGame(q) { answer(it) }
                        q.lab != null -> LabGame(q) { answer(it) }
                        q.trace != null -> TraceGame(q) { answer(it) }
                        q.bars != null -> DataBarsGame(q) { answer(it) }
                        q.foodChain != null -> FoodChainGame(q) { answer(it) }
                        q.circuit != null -> CircuitGame(q) { answer(it) }
                        q.tangram != null -> TangramGame(q) { answer(it) }
                        q.pairs.isNotEmpty() -> MatchingGame(q) { answer(it) }
                        else -> Column(Modifier.verticalScroll(rememberScrollState()), horizontalAlignment = Alignment.CenterHorizontally) {
                            q.figure?.let { FigureView(it) }
                            when {
                                q.grid.isNotEmpty() -> WordSearch(q)
                                q.choices.isNotEmpty() -> Choices(q.choices)
                                else -> Keypad()
                            }
                        }
                    }
                }
                TextButton(onClick = { skip() }, enabled = skipsLeft > 0) {
                    Text(if (single != null) stringResource(R.string.other_question) else if (skipsLeft > 0) stringResource(R.string.skip_left, skipsLeft) else stringResource(R.string.no_skips))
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
    }

    /** Small game name and seed in the corner, so a puzzle can be reported and replayed. */
    @Composable
    private fun Marker(modifier: Modifier) {
        val c = custom
        val q = question
        val label = when {
            c != null -> "${c.pkg.name} ${c.pkg.version} · ${c.grade} · seed ${c.seed}"
            q != null -> "${GameNames.of(q.type)} · ${q.grade} · seed ${q.seed}"
            else -> return
        }
        Text((if (lab) "LAB · " else "") + label, fontSize = 11.sp, color = Color(0x99B0BEC5), modifier = modifier)
    }

    @Composable
    private fun androidx.compose.foundation.layout.ColumnScope.CustomScreen(round: CustomRound) {
        val fb = feedback
        Text(round.pkg.name, fontSize = 22.sp, textAlign = TextAlign.Center)
        if (fb == null) {
            val bridge = remember(round) {
                GameBridge(round.controller, object : GameHost {
                    override fun ready() { if (round.pane.loading) { round.pane.loading = false; round.loadedAt = Instant.now() } }
                    override fun request(name: String, args: JsonObject, reply: (Result<JsonElement>) -> Unit) = round.features.request(name, args, reply)
                    override fun submit(passed: Boolean, result: String) = customSubmit(round, passed, result)
                    override fun skip() = this@EarningActivity.skip()
                    override fun save(state: String) {
                        val child = app.enforcer.childId() ?: return
                        if (lab) return
                        GameStates.save(this@EarningActivity, child, round.pkg.gameId, state)
                        lifecycleScope.launch { runCatching { GameStates.uploadPending(this@EarningActivity, app.client) } }
                    }
                    override fun haptic(style: String) { if (GamePermission.VIBRATE in round.pkg.permissions) gameHaptic(style) }
                    override fun error(message: String, fatal: Boolean) {
                        DebugLog.w("CustomGame", "${round.pkg.gameId}: $message")
                        if (fatal && !round.done) round.pane.failed = message
                    }
                })
            }
            CustomGamePane(
                round.pkg, app.enforcer.childId().orEmpty(), round.config, bridge, round.controller, round.features, round.pane,
                onRetry = { custom = round.again() },
                // A broken game costs no skip.
                onSkip = { nextQuestion() },
                modifier = Modifier.weight(1f).fillMaxWidth(),
            )
            if (round.pkg.showSkip) TextButton(onClick = { skip() }, enabled = skipsLeft > 0) {
                Text(if (single != null) stringResource(R.string.other_question) else if (skipsLeft > 0) stringResource(R.string.skip_left, skipsLeft) else stringResource(R.string.no_skips))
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

    @Composable
    private fun Choices(choices: List<String>) {
        if (choices.any { it.length > 3 }) {
            // Words and longer answers: one wide button per row.
            Column(verticalArrangement = Arrangement.spacedBy(12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                choices.forEach { c ->
                    FilledTonalButton(onClick = { answer(c) }, modifier = Modifier.fillMaxWidth(0.7f).height(72.dp)) { Text(c, fontSize = 28.sp) }
                }
            }
            return
        }
        Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
            choices.forEach { c ->
                FilledTonalButton(onClick = { answer(c) }, modifier = Modifier.size(96.dp)) { Text(c, fontSize = 32.sp) }
            }
        }
    }

    /** Tap the first letter of a word, then its last letter. Done when every word is found. */
    @Composable
    private fun WordSearch(q: Question) {
        var start by remember(q) { mutableStateOf<Pair<Int, Int>?>(null) }
        var found by remember(q) { mutableStateOf(mapOf<String, List<Pair<Int, Int>>>()) }
        val foundCells = found.values.flatten().toSet()
        val n = q.grid.size
        val cell = if (n > 8) 44.dp else 52.dp
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            q.grid.forEachIndexed { r, row ->
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    row.forEachIndexed { c, ch ->
                        val here = r to c
                        val bg = when {
                            start == here -> MaterialTheme.colorScheme.primary
                            here in foundCells -> Color(0xFF2E6B3A)
                            else -> MaterialTheme.colorScheme.surfaceVariant
                        }
                        Box(
                            Modifier.size(cell).background(bg, RoundedCornerShape(6.dp)).clickable {
                                val s0 = start
                                if (s0 == null || s0 == here) { start = if (s0 == here) null else here; return@clickable }
                                start = null
                                val word = Questions.lineWord(q.grid, s0.first, s0.second, r, c) ?: return@clickable
                                if (word in q.hidden && word !in found) {
                                    val len = word.length
                                    val dr = Integer.signum(r - s0.first); val dc = Integer.signum(c - s0.second)
                                    found = found + (word to (0 until len).map { i -> (s0.first + dr * i) to (s0.second + dc * i) })
                                    if (found.size == q.hidden.size) answer(q.answer)
                                }
                            },
                            contentAlignment = Alignment.Center,
                        ) { Text(ch.toString(), fontSize = 22.sp) }
                    }
                }
            }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
            q.hidden.forEach { w ->
                Text(w, fontSize = 20.sp, textDecoration = if (w in found) TextDecoration.LineThrough else null, color = if (w in found) Color(0xFF8BD17C) else Color.Unspecified)
            }
        }
        Text(stringResource(R.string.word_search_hint), style = MaterialTheme.typography.bodyMedium)
    }

    @Composable
    private fun Keypad() {
        Text(typed.ifEmpty { " " }, fontSize = 40.sp)
        val rows = listOf(listOf("1", "2", "3"), listOf("4", "5", "6"), listOf("7", "8", "9"), listOf("−", "0", "⌫"))
        rows.forEach { row ->
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                row.forEach { k ->
                    FilledTonalButton(
                        onClick = {
                            typed = when (k) {
                                "⌫" -> typed.dropLast(1)
                                "−" -> if (typed.startsWith("-")) typed.drop(1) else "-$typed"
                                else -> (typed + k).take(9)
                            }
                        },
                        modifier = Modifier.size(width = 88.dp, height = 64.dp),
                    ) { Text(k, fontSize = 26.sp) }
                }
            }
        }
        Button(onClick = { answer(typed) }, enabled = typed.isNotEmpty() && typed != "-", modifier = Modifier.height(56.dp)) {
            Text(stringResource(R.string.check), fontSize = 20.sp)
        }
    }

    companion object {
        /** Free-time games are counted under this prefix, like an app. */
        const val ARCADE_PREFIX = "arcade:"
        private const val EXTRA_KEY = "key"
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
