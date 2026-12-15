package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.content.pm.ActivityInfo
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.lifecycleScope
import io.github.cerothen.themis.domain.Verdict
import io.github.cerothen.themis.domain.games.CustomConfig
import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.CustomResult
import io.github.cerothen.themis.domain.games.CustomSession
import io.github.cerothen.themis.domain.games.GameAccessibility
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import java.security.SecureRandom
import java.time.Instant

/**
 * Arcade games (custom games marked ARCADE_REWARD): played during screen time like any app, never
 * earning time. While one runs, the agent counts it as the app "arcade:<game id>", so it uses the
 * child's time and stops when the time is up.
 */
class ArcadeActivity : ComponentActivity() {
    private val app get() = AgentApp.from(this)
    private val random = SecureRandom()

    private class Round(val pkg: CustomPackage, val seed: String, val config: String) {
        val pane = GamePaneState()
        val controller = GameController()
        var startedAt: Instant = Instant.now()
        var done by mutableStateOf<String?>(null)
        fun again() = Round(pkg, seed, config)
    }

    private var round by mutableStateOf<Round?>(null)
    private var stopped by mutableStateOf<String?>(null)

    private fun games(): List<CustomPackage> {
        val grade = app.enforcer.policy()?.child?.earning?.grade
        return app.store.rules?.customGames.orEmpty()
            .filter { it.arcade && CustomGameFiles.ready(this, it) && (grade == null || it.supportedGrades.isEmpty() || it.supports(grade)) }
            .sortedBy { it.name.lowercase() }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        app.enforcer.policy()?.child?.let { c ->
            val ids = games().map { it.gameId }
            if (ids.isNotEmpty()) lifecycleScope.launch { runCatching { GameStates.sync(this@ArcadeActivity, app.client, c.id, ids) } }
        }
        // Time keeps running while a game is open; leave when it runs out or the rules block it.
        lifecycleScope.launch {
            while (true) {
                delay(2_000)
                val r = round ?: continue
                val why = blockedReason(r.pkg)
                if (why != null) { r.controller.pause(); round = null; stopped = why }
            }
        }
        setContent {
            androidx.compose.runtime.LaunchedEffect(round?.pkg) {
                requestedOrientation = round?.let { orientationOf(it.pkg) } ?: ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
                playing = round?.pkg?.gameId
            }
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    val r = round
                    if (r == null) Picker() else Play(r)
                }
            }
        }
    }

    /** Why the child can't play [pkg] now, or null when they can. */
    private fun blockedReason(pkg: CustomPackage): String? {
        val p = app.enforcer.policy() ?: return "This device has no rules yet."
        if (p.child == null) return "No one is signed in on this device."
        return when (val v = p.verdict(packageOf(pkg.gameId))) {
            is Verdict.Block -> when (v.reason.name) {
                "TIME_UP" -> "Your screen time is used up."
                "OUTSIDE_WINDOWS", "NO_ACCESS" -> "Games aren't allowed right now."
                else -> "Games are blocked right now."
            }
            else -> null
        }
    }

    @androidx.compose.runtime.Composable
    private fun Picker() {
        val list = remember { games() }
        Column(Modifier.fillMaxSize().padding(24.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text("Games", style = MaterialTheme.typography.headlineMedium)
            Text("These use your screen time.", color = MaterialTheme.colorScheme.onSurfaceVariant)
            stopped?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            if (list.isEmpty()) Text("No games here yet. A parent can add some.")
            LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.weight(1f)) {
                items(list, key = { it.gameId }) { g ->
                    FilledTonalButton(onClick = { start(g) }, modifier = Modifier.fillMaxWidth().height(64.dp)) { Text(g.name.ifBlank { g.gameId }, fontSize = 20.sp) }
                }
            }
            TextButton(onClick = { finish() }) { Text("Close") }
        }
    }

    private fun start(pkg: CustomPackage) {
        blockedReason(pkg)?.let { stopped = it; return }
        stopped = null
        val child = app.enforcer.policy()?.child
        val dm = resources.displayMetrics
        val seed = java.lang.Long.toUnsignedString(random.nextLong())
        val config = CustomConfig.build(
            seed = seed, grade = CustomPackage.packageGrade(child?.earning?.grade ?: pkg.supportedGrades.firstOrNull() ?: "G3"),
            settings = child?.customGames?.firstOrNull { it.gameId == pkg.gameId }?.settings ?: JsonObject(emptyMap()),
            locale = CustomConfig.locale(java.util.Locale.getDefault().toLanguageTag(), pkg.locales),
            widthDp = (dm.widthPixels / dm.density).toInt(), heightDp = (dm.heightPixels / dm.density).toInt(),
            savedState = child?.let { GameStates.get(this, it.id, pkg.gameId) } ?: JsonObject(emptyMap()),
            accessibility = child?.accessibility ?: GameAccessibility(), insets = safeInsets(),
        )
        round = Round(pkg, seed, config.toString())
    }

    @androidx.compose.runtime.Composable
    private fun Play(r: Round) {
        val bridge = remember(r) {
            GameBridge(object : GameHost {
                override fun ready() { r.pane.loading = false; r.startedAt = Instant.now() }
                override fun speak(text: String) {}
                override fun submit(passed: Boolean, result: String) = submitted(r, passed, result)
                override fun skip() { round = null }
                override fun save(state: String) {
                    val child = app.enforcer.childId() ?: return
                    GameStates.save(this@ArcadeActivity, child, r.pkg.gameId, state)
                    lifecycleScope.launch { runCatching { GameStates.uploadPending(this@ArcadeActivity, app.client) } }
                }
                override fun haptic(style: String) = gameHaptic(style)
                override fun error(message: String, fatal: Boolean) { if (fatal) r.pane.failed = message }
            })
        }
        Column(Modifier.fillMaxSize()) {
            val done = r.done
            if (done == null) {
                CustomGamePane(r.pkg, r.config, bridge, r.controller, r.pane, onRetry = { round = r.again() }, onSkip = { round = null }, modifier = Modifier.weight(1f))
                if (r.pkg.showSkip) TextButton(onClick = { round = null }, modifier = Modifier.align(Alignment.CenterHorizontally)) { Text("Quit game") }
            } else {
                Spacer(Modifier.weight(1f))
                Text(done, fontSize = 22.sp, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth())
                Row(Modifier.align(Alignment.CenterHorizontally).padding(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Button(onClick = { start(r.pkg) }) { Text("Play again") }
                    OutlinedButton(onClick = { round = null }) { Text("Other games") }
                }
                Spacer(Modifier.weight(1f))
            }
        }
    }

    /** A round ended: logged for parents like any custom game session, with no time earned. */
    private fun submitted(r: Round, passed: Boolean, result: String) {
        if (r.done != null) return
        val graded = CustomResult.parse(result)
        app.enforcer.childId()?.let { child ->
            app.store.addCustomSession(
                CustomSession(
                    id = java.util.UUID.randomUUID().toString(), childId = child, gameId = r.pkg.gameId, version = r.pkg.version,
                    packageHash = r.pkg.packageHash, grade = r.config.let { CustomPackage.packageGrade(app.enforcer.policy()?.child?.earning?.grade ?: "G3") },
                    seed = r.seed, settings = JsonObject(emptyMap()), replayStateJson = result, passed = passed, awardedSeconds = 0,
                    playedAt = Instant.now().toString(), score = graded.score, maxScore = graded.maxScore, stars = graded.stars,
                    durationMs = graded.durationMs, telemetry = graded.telemetry,
                ),
            )
        }
        r.done = listOfNotNull(
            if (passed) "Well played!" else "Game over.",
            graded.score?.let { s -> "Score ${s.toLong()}" + (graded.maxScore?.let { " / ${it.toLong()}" } ?: "") },
            graded.stars?.let { "★".repeat(it) },
        ).joinToString("  ")
    }

    override fun onPause() {
        super.onPause()
        round?.controller?.pause()
        playing = null
    }

    override fun onResume() {
        super.onResume()
        round?.let { r -> if (!r.pane.paused) r.controller.resume(); playing = r.pkg.gameId }
    }

    override fun onDestroy() {
        playing = null
        super.onDestroy()
    }

    companion object {
        /** The arcade game in front right now, counted as the app "arcade:<id>". */
        @Volatile var playing: String? = null

        fun packageOf(gameId: String) = "arcade:$gameId"

        fun intent(ctx: Context) = Intent(ctx, ArcadeActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)

        /** Whether any arcade game is ready on this device. */
        fun available(ctx: Context): Boolean = AgentApp.from(ctx).store.rules?.customGames.orEmpty().any { it.arcade && CustomGameFiles.ready(ctx, it) }
    }
}
