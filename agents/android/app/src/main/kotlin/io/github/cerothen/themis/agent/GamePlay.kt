package io.github.cerothen.themis.agent

import android.app.Activity
import android.content.Context
import android.content.pm.ActivityInfo
import android.view.HapticFeedbackConstants
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.Insets
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import java.io.File
import java.time.Instant

object GameSeeds {
    /**
     * The seed of a child's next round of a game. It starts anywhere and then counts up: games deal
     * their words and questions by it, so that none comes back before its list was used.
     */
    @Synchronized
    fun next(ctx: Context, child: String, game: String): Long {
        val prefs = ctx.getSharedPreferences("game_seeds", Context.MODE_PRIVATE)
        val key = "$child|$game"
        val seed = if (prefs.contains(key)) prefs.getLong(key, 0) + 1 else java.security.SecureRandom().nextLong()
        prefs.edit().putLong(key, seed).apply()
        return seed
    }
}

/**
 * Saved game state (spec 2.0 saveState) per child and game, kept on the device and on the server so
 * all of the child's devices share it; the newest save wins.
 */
object GameStates {
    @Serializable
    data class Entry(val state: String, val updatedAt: String, val uploaded: Boolean = false)

    private val json = Json { ignoreUnknownKeys = true }
    private val ser = MapSerializer(String.serializer(), Entry.serializer())
    private fun file(ctx: Context) = File(ctx.filesDir, "game_states.json")
    private fun key(child: String, game: String) = "$child|$game"

    @Synchronized
    private fun all(ctx: Context): Map<String, Entry> = runCatching { json.decodeFromString(ser, file(ctx).readText()) }.getOrDefault(emptyMap())

    @Synchronized
    private fun put(ctx: Context, k: String, e: Entry) { file(ctx).writeText(json.encodeToString(ser, all(ctx) + (k to e))) }

    /** The saved state to pass to MDM.init (an empty object when there is none). */
    fun get(ctx: Context, child: String, game: String): JsonObject =
        all(ctx)[key(child, game)]?.let { runCatching { json.parseToJsonElement(it.state) as? JsonObject }.getOrNull() } ?: JsonObject(emptyMap())

    fun save(ctx: Context, child: String, game: String, state: String) {
        if (runCatching { json.parseToJsonElement(state) }.isFailure) return
        put(ctx, key(child, game), Entry(state, Instant.now().toString()))
    }

    /** Fetches newer saves for [games] from the server and sends this device's unsent ones. */
    suspend fun sync(ctx: Context, client: ServerClient, child: String, games: Collection<String>) {
        for (g in games) {
            val k = key(child, g)
            val local = all(ctx)[k]
            val remote = runCatching { client.gameState(g, child) }.getOrNull()
            if (remote != null && (local == null || Instant.parse(remote.updatedAt) > Instant.parse(local.updatedAt))) {
                put(ctx, k, Entry(remote.state, remote.updatedAt, uploaded = true))
            }
        }
        uploadPending(ctx, client)
    }

    suspend fun uploadPending(ctx: Context, client: ServerClient) {
        for ((k, e) in all(ctx)) {
            if (e.uploaded) continue
            val (child, game) = k.split('|', limit = 2).takeIf { it.size == 2 } ?: continue
            runCatching { client.putGameState(game, child, ServerClient.GameState(e.state, e.updatedAt)) }
                .onSuccess { if (all(ctx)[k] == e) put(ctx, k, e.copy(uploaded = true)) }
        }
    }
}

/** The screen orientation a package asks for (spec 2.0); 1.x packages run in any. */
fun orientationOf(pkg: CustomPackage): Int = when (pkg.orientation) {
    "LANDSCAPE" -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
    "PORTRAIT" -> ActivityInfo.SCREEN_ORIENTATION_SENSOR_PORTRAIT
    else -> ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
}

/** System bars and display cutout in CSS pixels, for safeAreaInsets. */
fun Activity.safeInsets(): Insets {
    val i = ViewCompat.getRootWindowInsets(window.decorView)?.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
        ?: return Insets()
    val d = resources.displayMetrics.density
    return Insets((i.top / d).toInt(), (i.bottom / d).toInt(), (i.left / d).toInt(), (i.right / d).toInt())
}

/** A tactile tick for the game's haptic(style) calls. */
fun Activity.gameHaptic(style: String) {
    val c = when {
        android.os.Build.VERSION.SDK_INT >= 30 && style == "SUCCESS" -> HapticFeedbackConstants.CONFIRM
        android.os.Build.VERSION.SDK_INT >= 30 && style == "ERROR" -> HapticFeedbackConstants.REJECT
        style == "LIGHT" -> HapticFeedbackConstants.CLOCK_TICK
        else -> HapticFeedbackConstants.KEYBOARD_TAP
    }
    window.decorView.performHapticFeedback(c)
}

/** State of one running game shown by [CustomGamePane]. */
class GamePaneState {
    var loading by mutableStateOf(true)
    /** A fatal error the game or the WebView reported; the child can retry or skip. */
    var failed by mutableStateOf<String?>(null)
    /** Why this round can be skipped for free: the game broke down, or never got going. */
    var trouble by mutableStateOf<String?>(null)
    var paused by mutableStateOf(false)
    var muted by mutableStateOf(false)
}

/**
 * A custom game with the host chrome its manifest asks for (Pause, Mute; Skip is the caller's),
 * a loading spinner, and a Retry / Skip panel when the game reports a fatal error.
 */
@Composable
fun CustomGamePane(
    pkg: CustomPackage,
    childId: String,
    config: String,
    bridge: GameBridge,
    controller: GameController,
    features: GameFeatures,
    state: GamePaneState,
    onRetry: () -> Unit,
    onSkip: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier) {
        if (pkg.showPause || pkg.showMute) Row(Modifier.padding(horizontal = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (pkg.showPause) TextButton(onClick = {
                state.paused = !state.paused
                if (state.paused) controller.pause() else controller.resume()
            }) { Text(if (state.paused) stringResource(R.string.resume) else stringResource(R.string.pause)) }
            if (pkg.showMute) TextButton(onClick = { state.muted = !state.muted; controller.muted = state.muted }) { Text(if (state.muted) stringResource(R.string.sound_on) else stringResource(R.string.mute)) }
        }
        Box(Modifier.weight(1f), contentAlignment = Alignment.Center) {
            val err = state.failed
            if (err == null) {
                CustomGameView(pkg, childId, config, bridge, controller, features, Modifier.fillMaxSize())
                if (state.loading) CircularProgressIndicator()
            } else {
                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text(stringResource(R.string.game_problem), fontSize = 20.sp, textAlign = TextAlign.Center)
                    Text(err, fontSize = 13.sp, color = Color(0xFFB0BEC5), textAlign = TextAlign.Center)
                    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        Button(onClick = onRetry) { Text(stringResource(R.string.try_again)) }
                        OutlinedButton(onClick = onSkip) { Text(stringResource(R.string.skip)) }
                    }
                }
            }
        }
    }
}
