package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.github.cerothen.themis.domain.Chore
import kotlinx.coroutines.launch
import java.time.LocalDate

/** Today's chores: the child ticks one off, a parent checks it, and the bonus minutes arrive. */
class ChoresActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = AgentApp.from(this)
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    val scope = rememberCoroutineScope()
                    val childId = app.enforcer.childId()
                    val today = LocalDate.now()
                    val chores = dueToday(app, childId, today)
                    var status by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
                    var error by remember { mutableStateOf<String?>(null) }
                    LaunchedEffect(childId) {
                        if (childId != null) {
                            runCatching { app.client.choresDone(childId, today.toString()) }
                                .onSuccess { status = it }
                                .onFailure { error = "Couldn't reach the server, so ticks may not show yet." }
                        }
                    }
                    Column(
                        Modifier.padding(32.dp).fillMaxWidth().verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text("Chores", style = MaterialTheme.typography.headlineMedium)
                        when {
                            childId == null -> Text("Choose who is using this tablet first.")
                            chores.isEmpty() -> Text("No chores today.")
                            else -> chores.forEach { c ->
                                Card(Modifier.fillMaxWidth()) {
                                    Row(
                                        Modifier.padding(16.dp).fillMaxWidth(),
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Column(Modifier.weight(1f)) {
                                            Text(c.name, style = MaterialTheme.typography.titleMedium)
                                            Text("+${minutes(c.seconds)} min", style = MaterialTheme.typography.bodySmall)
                                        }
                                        when (status[c.id]) {
                                            "pending" -> Text("Waiting for a parent")
                                            "approved" -> Text("Done! ✓")
                                            "denied" -> Text("Not this time")
                                            else -> Button(onClick = {
                                                error = null
                                                scope.launch {
                                                    runCatching { app.client.choreDone(childId, c.id, today.toString()) }
                                                        .onSuccess { status = status + (c.id to it) }
                                                        .onFailure { error = "Couldn't reach the server. Check the Wi-Fi and try again." }
                                                }
                                            }) { Text("I did it") }
                                        }
                                    }
                                }
                            }
                        }
                        error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                        OutlinedButton(onClick = { finish() }) { Text("Close") }
                    }
                }
            }
        }
    }

    companion object {
        fun dueToday(app: AgentApp, childId: String?, today: LocalDate = LocalDate.now()): List<Chore> =
            childId?.let { app.store.rules?.child(it) }?.chores.orEmpty().filter { it.dueOn(today.dayOfWeek) }

        fun minutes(seconds: Long) = if (seconds % 60 == 0L) "${seconds / 60}" else "%.2f".format(java.util.Locale.ROOT, seconds / 60.0).trimEnd('0')

        fun intent(ctx: Context) = Intent(ctx, ChoresActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }
}
