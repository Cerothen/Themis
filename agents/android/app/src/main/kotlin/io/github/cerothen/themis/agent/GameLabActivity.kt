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
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

object GameNames {
    /** A game's name by its key, as the server knows it. */
    fun title(app: AgentApp, key: String): String = app.store.rules?.customGames?.firstOrNull { it.key == key }?.name ?: key
}

/**
 * Debug builds only: every game in a list, started straight away at a chosen grade and seed
 * (blank = random). Nothing played here earns time or is logged, so it is only there while the
 * rules are paused, and closes when the pause ends.
 */
class GameLabActivity : ComponentActivity() {
    @OptIn(ExperimentalLayoutApi::class)
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = AgentApp.from(this)
        if (!open(app)) { finish(); return }
        closeWithPause(this)
        // Every game is in the bundle; ones still downloading are listed but greyed.
        val games = app.store.rules?.customGames.orEmpty()
        setContent {
            BrandTheme {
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
                            items(games) { p ->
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
                                Text("${p.name} ${p.version}  (${p.key}$note)", fontSize = 18.sp,
                                    color = if (ready) androidx.compose.ui.graphics.Color.Unspecified else androidx.compose.ui.graphics.Color.Gray,
                                    modifier = Modifier.fillMaxWidth().clickable {
                                        if (ready) start(p.key) else AgentService.checkinNow(this@GameLabActivity)
                                    }.padding(vertical = 12.dp))
                            }
                        }
                    }
                }
            }
        }
    }

    companion object {
        /** Whether the lab is there now: in a debug build whose rules are paused on this device. */
        fun open(app: AgentApp): Boolean = BuildConfig.DEBUG && app.enforcer.policy()?.paused == true

        /** Closes [a], a page of the lab, once the rules are back. */
        fun closeWithPause(a: ComponentActivity) {
            a.lifecycleScope.launch {
                while (open(AgentApp.from(a))) delay(2_000)
                a.finish()
            }
        }

        fun intent(ctx: Context) = Intent(ctx, GameLabActivity::class.java)
    }
}
