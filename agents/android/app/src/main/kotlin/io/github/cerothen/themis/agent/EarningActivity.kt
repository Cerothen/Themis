package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ButtonDefaults
import androidx.compose.runtime.remember
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.EarningConfig
import io.github.cerothen.themis.domain.EarningRules
import io.github.cerothen.themis.domain.LedgerKind
import io.github.cerothen.themis.domain.TimeAccount
import io.github.cerothen.themis.domain.questions.Attempt
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.Questions
import io.github.cerothen.themis.domain.games.ChildCustomGame
import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.CustomReward
import io.github.cerothen.themis.domain.games.CustomSession
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.launch
import java.security.SecureRandom
import java.time.Instant

/**
 * The earning screen: answer questions to earn minutes in a flexible window that allows it.
 * Time here never counts against the child (the app itself is always allowed).
 */
class EarningActivity : ComponentActivity() {
    private val app get() = AgentApp.from(this)
    private val random = SecureRandom()

    private var question by mutableStateOf<Question?>(null)
    /** A custom game round, shown instead of [question]. */
    private var custom by mutableStateOf<CustomRound?>(null)

    private class CustomRound(val pkg: CustomPackage, val game: ChildCustomGame, val grade: String, val seed: String, val config: String) {
        var loadedAt: Instant = Instant.now()
        var done = false
        val pane = GamePaneState()
        val controller = GameController()
        fun again() = CustomRound(pkg, game, grade, seed, config)
    }
    private var typed by mutableStateOf("")
    private var feedback by mutableStateOf<Pair<Boolean, String>?>(null)
    private var earnedHere by mutableStateOf(0L)
    private var earnable by mutableStateOf(0L)
    private var blockCap by mutableStateOf(0L)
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
    /** Future answering out loud; off until an offline recogniser is added. */
    private val speechInput: io.github.cerothen.themis.domain.questions.SpeechInputProvider = io.github.cerothen.themis.domain.questions.NoSpeechInput
    /** Whether non-reading questions get a "Read it" button (per child; default on for JK to 2). */
    private var readAloud by mutableStateOf(false)
    private var leftScreen = false

    /** Debug game lab: one game type at a grade, first seed given or random; nothing earned or logged. */
    private class Lab(val type: String, val grade: String, var seed: Long?)
    private var lab: Lab? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        tts = TtsSpeaker(this) { speak() }
        if (BuildConfig.DEBUG) intent.getStringExtra(EXTRA_LAB_TYPE)?.let { t ->
            lab = Lab(t, intent.getStringExtra(EXTRA_LAB_GRADE) ?: "3", intent.getStringExtra(EXTRA_LAB_SEED)?.toLongOrNull())
        }
        refresh()
        if (closedReason == null) nextQuestion()
        // Saved game progress is the child's on every device: fetch newer saves, send unsent ones.
        app.enforcer.policy()?.child?.let { c ->
            val games = c.customGames.map { it.gameId }
            if (games.isNotEmpty()) lifecycleScope.launch { runCatching { GameStates.sync(this@EarningActivity, app.client, c.id, games) } }
        }
        setContent {
            // Spec 2.0 games say which way the screen must face.
            androidx.compose.runtime.LaunchedEffect(custom?.pkg) { requestedOrientation = custom?.let { orientationOf(it.pkg) } ?: android.content.pm.ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED }
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    Box(Modifier.fillMaxSize()) {
                        Screen()
                        Marker(Modifier.align(Alignment.BottomStart).padding(6.dp))
                        if (lab != null) {
                            androidx.compose.material3.IconButton(onClick = { finish() }, modifier = Modifier.align(Alignment.TopEnd).padding(4.dp)) {
                                Text("✕", color = Color(0xFFFF5252), fontSize = 28.sp, fontWeight = androidx.compose.ui.text.font.FontWeight.Bold)
                            }
                        }
                    }
                }
            }
        }
    }

    override fun onDestroy() {
        tts.shutdown()
        super.onDestroy()
    }

    /** Reads the word aloud for spelling questions. */
    private fun speak() {
        val word = question?.speak ?: return
        tts.say(word)
    }

    /** Reads a question aloud; symbols become words so maths sounds right. */
    private fun readOut(text: String) = tts.read(text)

    override fun onPause() {
        super.onPause()
        // Leaving mid-question voids it, so answers can't be looked up elsewhere.
        if (feedback == null) leftScreen = true
        custom?.controller?.pause()
    }

    override fun onResume() {
        super.onResume()
        custom?.takeIf { !it.pane.paused }?.controller?.resume()
    }

    /** Reads the current window, the cap and the skip budget. */
    private fun refresh(): EarningConfig? {
        lab?.let { l ->
            closedReason = null
            readAloud = true
            skipsLeft = 99
            blockCap = 0
            return EarningConfig(grade = l.grade)
        }
        val p = app.enforcer.policy()
        val occ = p?.occurrence
        val cfg = p?.child?.earning
        closedReason = when {
            p == null || p.child == null -> "No one is signed in on this tablet."
            occ == null || !occ.window.earns -> "Earning isn't open right now."
            cfg == null -> "Earning isn't set up for you."
            else -> null
        }
        if (closedReason != null || cfg == null || occ == null) return null
        earnable = TimeAccount.earnable(occ, cfg, app.enforcer.entriesFor(p.child!!.id))
        blockCap = cfg.maxMinutesPerBlock * 60L
        readAloud = cfg.readAloud ?: (cfg.grade in setOf("JK", "SK", "1", "2"))
        skipsLeft = EarningRules.skipsLeft(cfg, app.store.skips, Instant.now())
        if (earnable <= 0) closedReason = "You've earned all the time you can in this window."
        return cfg
    }

    private fun nextQuestion() {
        lab?.let { l ->
            val seed = l.seed ?: random.nextLong()
            l.seed = null // later rounds get fresh seeds
            retries = 0
            typed = ""
            feedback = null
            leftScreen = false
            shownAt = Instant.now()
            if (l.type.startsWith(CUSTOM_PREFIX)) {
                val id = l.type.removePrefix(CUSTOM_PREFIX)
                val pkg = app.store.rules?.customGames?.firstOrNull { it.gameId == id } ?: return
                val game = app.enforcer.policy()?.child?.customGames?.firstOrNull { it.gameId == id } ?: ChildCustomGame(id)
                question = null
                custom = newRound(pkg, game, l.grade, seed)
            } else {
                custom = null
                question = Questions.generate(l.type, l.grade, seed)
                speak()
            }
            return
        }
        val child = app.enforcer.policy()?.child ?: return
        val cfg = child.earning ?: return
        val cells = app.store.rules?.gameGrades.orEmpty()
        val mix = io.github.cerothen.themis.domain.EarningMix.weights(Questions.TYPES, cfg.questionTypes, cfg.grade, cells)
        val pkgs = app.store.rules?.customGames.orEmpty().associateBy { it.gameId }
        // Custom games follow the Grades page too ("custom:" + id): off, weight and level shift.
        val customs = child.customGames.mapNotNull { g ->
            val type = CUSTOM_PREFIX + g.gameId
            val cell = cells.firstOrNull { it.type == type && it.grade == cfg.grade }
            if (cell != null && !cell.enabled) return@mapNotNull null
            val level = io.github.cerothen.themis.domain.EarningMix.level(type, cfg.grade, cells)
            pkgs[g.gameId]?.takeIf { g.weight > 0 && it.supports(level) && CustomGameFiles.ready(this, it) }
                ?.let { it to g.copy(weight = g.weight * (cell?.weight ?: 1)) to level }
        }
        val builtIn = mix.values.sum()
        if (DebugLog.enabled && customs.size < child.customGames.size) child.customGames.forEach { g ->
            val p = pkgs[g.gameId]
            val type = CUSTOM_PREFIX + g.gameId
            val why = when {
                p == null -> "not in the rules bundle (arcade, or not sent to this device)"
                g.weight <= 0 -> "weight 0"
                cells.firstOrNull { it.type == type && it.grade == cfg.grade }?.enabled == false -> "off on the Grades page for ${cfg.grade}"
                !p.supports(io.github.cerothen.themis.domain.EarningMix.level(type, cfg.grade, cells)) -> "does not support grade ${cfg.grade} (supports ${p.supportedGrades})"
                !CustomGameFiles.ready(this, p) -> "not downloaded yet (see Sync and status)"
                else -> null
            }
            if (why != null) DebugLog.i("Earning", "custom game ${g.gameId} skipped: $why")
        }
        if (child.customGames.isEmpty()) DebugLog.i("Earning", "child has no custom games turned on")
        val total = builtIn + customs.sumOf { it.first.second.weight }
        if (total <= 0) { closedReason = "No games are turned on for grade ${cfg.grade}. Ask a parent."; question = null; custom = null; return }
        typed = ""
        feedback = null
        leftScreen = false
        shownAt = Instant.now()
        retries = 0
        var roll = random.nextInt(total) - builtIn
        if (roll < 0) {
            custom = null
            question = Questions.next(cfg.grade, mix, random.nextLong()) { io.github.cerothen.themis.domain.EarningMix.level(it, cfg.grade, cells) }
            speak()
            return
        }
        val (picked, level) = customs.first { roll -= it.first.second.weight; roll < 0 }
        question = null
        custom = newRound(picked.first, picked.second, level)
    }

    private fun newRound(pkg: CustomPackage, game: ChildCustomGame, grade: String, seedValue: Long = random.nextLong()): CustomRound {
        val seed = java.lang.Long.toUnsignedString(seedValue)
        val pg = CustomPackage.packageGrade(grade)
        val dm = resources.displayMetrics
        val child = app.enforcer.policy()?.child
        val config = io.github.cerothen.themis.domain.games.CustomConfig.build(
            seed = seed, grade = pg, settings = game.settings,
            locale = io.github.cerothen.themis.domain.games.CustomConfig.locale(java.util.Locale.getDefault().toLanguageTag(), pkg.locales),
            widthDp = (dm.widthPixels / dm.density).toInt(), heightDp = (dm.heightPixels / dm.density).toInt(),
            savedState = child?.let { GameStates.get(this, it.id, pkg.gameId) } ?: kotlinx.serialization.json.JsonObject(emptyMap()),
            accessibility = child?.accessibility ?: io.github.cerothen.themis.domain.games.GameAccessibility(),
            insets = safeInsets(),
        )
        return CustomRound(pkg, game, pg, seed, config.toString())
    }

    /** The game reported a finished puzzle. The reward follows the child's settings, never the game. */
    private fun customSubmit(round: CustomRound, passed: Boolean, state: String) {
        val graded = io.github.cerothen.themis.domain.games.CustomResult.parse(state)
        if (round.done || custom !== round) return
        round.done = true
        if (lab != null) {
            feedback = (passed to if (passed) "Solved! (game lab: no time earned)" else "Not passed.")
            return
        }
        val now = Instant.now()
        val cfg = refresh()
        val occ = app.enforcer.policy()?.occurrence
        val ok = CustomReward.eligible(passed, round.loadedAt, now, round.game.minSeconds, leftScreen)
        val credit = if (cfg != null && occ != null) (EarningRules.credit(cfg, ok, round.loadedAt, now, false, earnable) * creditFactor).toLong() else 0L
        if (credit > 0 && occ != null) {
            app.enforcer.record(mapOf(occ.ref to credit), LedgerKind.EARNED)
            earnedHere += credit
            AgentService.poke(this)
        }
        app.enforcer.childId()?.let { child ->
            app.store.addCustomSession(
                CustomSession(
                    id = java.util.UUID.randomUUID().toString(), childId = child, gameId = round.pkg.gameId, version = round.pkg.version,
                    packageHash = round.pkg.packageHash, grade = round.grade, seed = round.seed, settings = round.game.settings,
                    replayStateJson = state, passed = passed, awardedSeconds = credit, playedAt = now.toString(),
                    score = graded.score, maxScore = graded.maxScore, stars = graded.stars, durationMs = graded.durationMs, telemetry = graded.telemetry,
                ),
            )
        }
        feedback = when {
            !passed -> false to "Not this time. Try the next one!"
            leftScreen -> true to "Solved, but you left the screen, so this one doesn't count."
            credit == 0L && retries >= 2 -> true to "Solved! Retried more than once, so no time this round."
            credit == 0L -> true to "Solved! Take a little more time on each puzzle to earn minutes."
            else -> true to "Solved! +" + listOfNotNull(
                (credit / 60).takeIf { it > 0 }?.let { "$it min" },
                (credit % 60).takeIf { it > 0 }?.let { "$it s" },
            ).joinToString(" ")
        }
        refresh()
    }

    private fun answer(input: String) {
        val q = question ?: return
        if (feedback != null) return
        if (lab != null) {
            val ok = q.check(input)
            feedback = if (ok) true to "Right! (game lab: no time earned)" else false to if (q.answer == "solved") "Not this time." else "Not quite. The answer is ${q.answer}."
            return
        }
        val cfg = refresh() ?: return
        val p = app.enforcer.policy() ?: return
        val occ = p.occurrence ?: return
        val correct = q.check(input)
        val credit = (EarningRules.credit(cfg, correct, shownAt, Instant.now(), leftScreen, earnable) * creditFactor).toLong()
        if (credit > 0) {
            app.enforcer.record(mapOf(occ.ref to credit), LedgerKind.EARNED)
            earnedHere += credit
            AgentService.poke(this)
        }
        log(q, if (correct) "correct" else "wrong", input, credit)
        feedback = when {
            !correct && q.mirror != null -> false to "Not this time. Each lit square should be the same distance from the mirror as its partner."
            !correct && q.bot != null -> false to "Not this time. One way: ${io.github.cerothen.themis.domain.questions.BotRouterTemplate.text(q.bot!!.solution)}"
            !correct && q.answer == "solved" -> false to "Not this time."
            !correct -> false to "Not quite. The answer is ${q.answer}."
            leftScreen -> true to "Right, but you left the screen, so this one doesn't count."
            credit == 0L && retries >= 2 -> true to "Right! Retried more than once, so no time this round."
            credit == 0L -> true to "Right! Take a little more time on each question to earn minutes."
            else -> true to "Right! +" + listOfNotNull(
                (credit / 60).takeIf { it > 0 }?.let { "$it min" },
                (credit % 60).takeIf { it > 0 }?.let { "$it s" },
            ).joinToString(" ")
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
        OutlinedButton(onClick = { retry() }) { Text(if (retries == 0) "Try again (half time)" else "Try again (no time)") }
    }

    private fun skip() {
        if (lab != null) { custom?.done = true; nextQuestion(); return }
        val cfg = refresh() ?: return
        if (EarningRules.skipsLeft(cfg, app.store.skips, Instant.now()) <= 0) return
        val cutoff = Instant.now().minusSeconds(cfg.skipWindowMinutes * 60L)
        app.store.skips = app.store.skips.filter { it.isAfter(cutoff) } + Instant.now()
        question?.let { log(it, "skipped", "", 0) }
        custom?.done = true
        refresh()
        nextQuestion()
    }

    /** Queues the attempt for the learning report. */
    private fun log(q: Question, outcome: String, given: String, credit: Long) {
        val now = Instant.now()
        app.enforcer.recordAttempt { seq, child ->
            Attempt(
                childId = child, deviceSeq = seq, type = q.type, grade = q.grade, seed = q.seed, prompt = q.prompt.take(500),
                expected = q.answer, given = given.take(50), outcome = outcome, creditedSeconds = credit,
                answerMs = java.time.Duration.between(shownAt, now).toMillis().coerceAtLeast(0), answeredAt = now.toString(),
            )
        }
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
                Text("Earn time", style = MaterialTheme.typography.titleLarge)
                if (closedReason == null && lab == null) EarnTank(blockCap - earnable, blockCap, skipsLeft, Modifier.weight(1f, fill = false).padding(start = 16.dp))
            }
            val reason = closedReason
            if (reason != null && (question == null || feedback != null)) {
                Spacer(Modifier.weight(1f))
                Text(reason, textAlign = TextAlign.Center)
                Button(onClick = { finish() }) { Text("Done") }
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
                if (q.speak != null) OutlinedButton(onClick = { speak() }, enabled = ttsReady) { Text(if (ttsReady) "🔊 Hear the word" else "No sound") }
                else if (readAloud && q.tts?.enabled != false) OutlinedButton(onClick = { readOut(q.tts?.text ?: title ?: q.prompt) }, enabled = ttsReady) { Text("🔊 Read it") }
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
                    Text(if (skipsLeft > 0) "Skip ($skipsLeft left)" else "No skips left for now")
                }
            } else {
                Spacer(Modifier.weight(1f))
                Text(fb.second, color = if (fb.first) Color(0xFF8BD17C) else Color(0xFFFF8A80), fontSize = 22.sp, textAlign = TextAlign.Center)
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    RetryButton(fb)
                    if (closedReason == null) Button(onClick = { nextQuestion() }) { Text("Next question") }
                    OutlinedButton(onClick = { finish() }) { Text("Done") }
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
        Text((if (lab != null) "LAB · " else "") + label, fontSize = 11.sp, color = Color(0x99B0BEC5), modifier = modifier)
    }

    @Composable
    private fun androidx.compose.foundation.layout.ColumnScope.CustomScreen(round: CustomRound) {
        val fb = feedback
        Text(round.pkg.name, fontSize = 22.sp, textAlign = TextAlign.Center)
        if (fb == null) {
            val bridge = remember(round) {
                GameBridge(object : GameHost {
                    override fun ready() { if (round.pane.loading) { round.pane.loading = false; round.loadedAt = Instant.now() } }
                    override fun speak(text: String) { if (round.pkg.ttsAllowed && readAloud) tts.read(text) }
                    override fun submit(passed: Boolean, result: String) = customSubmit(round, passed, result)
                    override fun skip() = this@EarningActivity.skip()
                    override fun save(state: String) {
                        val child = app.enforcer.childId() ?: return
                        if (lab != null) return
                        GameStates.save(this@EarningActivity, child, round.pkg.gameId, state)
                        lifecycleScope.launch { runCatching { GameStates.uploadPending(this@EarningActivity, app.client) } }
                    }
                    override fun haptic(style: String) = gameHaptic(style)
                    override fun error(message: String, fatal: Boolean) {
                        android.util.Log.w("CustomGame", "${round.pkg.gameId}: $message")
                        if (fatal && !round.done) round.pane.failed = message
                    }
                })
            }
            CustomGamePane(
                round.pkg, round.config, bridge, round.controller, round.pane,
                onRetry = { custom = round.again() },
                // A broken game costs no skip.
                onSkip = { nextQuestion() },
                modifier = Modifier.weight(1f).fillMaxWidth(),
            )
            if (round.pkg.showSkip) TextButton(onClick = { skip() }, enabled = skipsLeft > 0) {
                Text(if (skipsLeft > 0) "Skip ($skipsLeft left)" else "No skips left for now")
            }
        } else {
            Spacer(Modifier.weight(1f))
            Text(fb.second, color = if (fb.first) Color(0xFF8BD17C) else Color(0xFFFF8A80), fontSize = 22.sp, textAlign = TextAlign.Center)
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                RetryButton(fb)
                if (closedReason == null) Button(onClick = { nextQuestion() }) { Text("Next puzzle") }
                OutlinedButton(onClick = { finish() }) { Text("Done") }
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
        Text("Tap the first letter of a word, then its last letter.", style = MaterialTheme.typography.bodyMedium)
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
            Text("Check", fontSize = 20.sp)
        }
    }

    private fun minutes(sec: Long) = if (sec % 60 == 0L) "${sec / 60} min" else "${sec / 60} min ${sec % 60} s"

    companion object {
        fun intent(ctx: Context) = Intent(ctx, EarningActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)

        const val CUSTOM_PREFIX = "custom:"
        private const val EXTRA_LAB_TYPE = "lab_type"
        private const val EXTRA_LAB_GRADE = "lab_grade"
        private const val EXTRA_LAB_SEED = "lab_seed"

        /** Debug builds: play one game type at [grade], starting with [seed] (null = random). */
        fun labIntent(ctx: Context, type: String, grade: String, seed: String?) = Intent(ctx, EarningActivity::class.java)
            .putExtra(EXTRA_LAB_TYPE, type).putExtra(EXTRA_LAB_GRADE, grade).apply { seed?.let { putExtra(EXTRA_LAB_SEED, it) } }
    }
}
