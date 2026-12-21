package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.Questions

/** Names of the built-in games, shown in the lab and on the in-game marker. */
object GameNames {
    private val names = mapOf(
        Questions.ARITHMETIC to "Arithmetic", Questions.MISSING_NUMBER to "Missing numbers", Questions.PATTERNS to "Number patterns",
        Questions.FRACTIONS to "Compare", Questions.WORD_PROBLEMS to "Word problems", Questions.SPELLING to "Spelling",
        Questions.MEASUREMENT to "Measurement", Questions.SHAPES to "Shapes", Questions.MATCHING to "Matching", Questions.WORD_SEARCH to "Word search",
        Questions.BALANCE to "Scale Balancer", Questions.CODING to "Bot Router", Questions.MONEY to "Market & Vault", Questions.SYMMETRY to "Laser Mirror",
        Questions.WORD_FORGE to "Word Forge", Questions.ROTATION to "Matrix Lock", Questions.MAP_GRID to "Map Pin", Questions.CANNON to "Cannon & Hoop",
        Questions.POTION to "Potion & Beaker", Questions.TIMING to "Traffic Timing", Questions.LOGIC to "Seal & Lion Podiums", Questions.BOLTS to "Scaffold Bolts",
        Questions.SENTENCES to "Sentence Track Switcher", Questions.LAB to "Habitat & Force Lab", Questions.TRACING to "Glyph & Cursive Tracer",
        Questions.DATA_BARS to "Data Bars", Questions.FOOD_CHAIN to "Food Chain", Questions.CIRCUIT to "Circuit Builder", Questions.TANGRAM to "Tangram",
    )

    fun of(type: String) = names[type] ?: type

    /** A game's name by its key, also for custom games. */
    fun title(app: AgentApp, key: String): String =
        app.store.rules?.customGames?.firstOrNull { it.key == key || "custom:" + it.gameId == key }?.name ?: of(key)
}

/**
 * Debug builds only: every game in a list, started straight away at a chosen grade and seed
 * (blank = random). Nothing played here earns time or is logged.
 */
class GameLabActivity : ComponentActivity() {
    @OptIn(ExperimentalLayoutApi::class)
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (!BuildConfig.DEBUG) { finish(); return }
        val app = AgentApp.from(this)
        // Every uploaded custom game is in the bundle; ones still downloading are listed but greyed.
        val customs = app.store.rules?.customGames.orEmpty()
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    var grade by remember { mutableStateOf(app.enforcer.policy()?.child?.grade?.ifEmpty { null } ?: "3") }
                    var seed by remember { mutableStateOf("") }
                    fun start(type: String) {
                        val s = seed.trim().takeIf { it.isNotEmpty() }
                        startActivity(EarningActivity.labIntent(this@GameLabActivity, type, grade, s))
                    }
                    Column(Modifier.fillMaxSize().padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text("Game lab (debug build)", style = MaterialTheme.typography.titleLarge)
                        Text("Nothing played here earns time or is logged.", fontSize = 14.sp)
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            listOf("JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8").forEach { g ->
                                FilterChip(selected = grade == g, onClick = { grade = g }, label = { Text(g) })
                            }
                        }
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            OutlinedTextField(seed, { v -> seed = v.filter { it.isDigit() || it == '-' }.take(20) }, label = { Text("Seed (blank = random)") },
                                singleLine = true, modifier = Modifier.weight(1f))
                            OutlinedButton(onClick = { seed = "" }) { Text("Random") }
                        }
                        HorizontalDivider()
                        LazyColumn(Modifier.fillMaxWidth().weight(1f)) {
                            items(Questions.TYPES) { t ->
                                Text(GameNames.of(t) + "  ($t)", fontSize = 18.sp, modifier = Modifier.fillMaxWidth().clickable { start(t) }.padding(vertical = 12.dp))
                            }
                            items(customs) { p ->
                                // Re-checked every 2 s, so a finished download shows without reopening.
                                var tick by remember { mutableStateOf(0) }
                                LaunchedEffect(p) { while (true) { kotlinx.coroutines.delay(2000); tick++ } }
                                val ready = tick >= 0 && CustomGameFiles.ready(this@GameLabActivity, p)
                                val state = SyncStatus.downloads["${p.gameId} ${p.version}"]
                                val note = when {
                                    ready -> ""
                                    state == null || state == "Ready" -> ", not downloaded yet: tap to sync now"
                                    state == "Downloading" -> ", downloading…"
                                    else -> ", ${state.lowercase()}: tap to retry"
                                }
                                Text("${p.name} ${p.version}  (custom$note)", fontSize = 18.sp,
                                    color = if (ready) androidx.compose.ui.graphics.Color.Unspecified else androidx.compose.ui.graphics.Color.Gray,
                                    modifier = Modifier.fillMaxWidth().clickable {
                                        if (ready) start(io.github.cerothen.themis.domain.games.CustomPackage.PREFIX + p.gameId) else AgentService.checkinNow(this@GameLabActivity)
                                    }.padding(vertical = 12.dp))
                            }
                        }
                    }
                }
            }
        }
    }

    companion object {
        fun intent(ctx: Context) = Intent(ctx, GameLabActivity::class.java)
    }
}
