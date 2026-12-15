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
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

/** "Ask for more time": the child picks how long and why; a parent answers from the web app. */
class AskTimeActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = AgentApp.from(this)
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    val scope = rememberCoroutineScope()
                    var minutes by remember { mutableStateOf(15) }
                    var reason by remember { mutableStateOf("") }
                    var state by remember { mutableStateOf(if (waiting(app)) "sent" else "choose") }
                    var error by remember { mutableStateOf<String?>(null) }
                    Column(
                        Modifier.padding(32.dp).fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(20.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text("Ask for more time", style = MaterialTheme.typography.headlineMedium)
                        val child = app.enforcer.childId()
                        when {
                            child == null -> Text("Choose who is using this tablet first.")
                            state == "sent" -> {
                                Text("Asked! You'll get a notification when a parent answers.", textAlign = TextAlign.Center)
                                Button(onClick = { finish() }) { Text("OK") }
                            }
                            else -> {
                                Text("How much?")
                                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                    listOf(15, 30, 60).forEach { m ->
                                        FilterChip(selected = minutes == m, onClick = { minutes = m }, label = { Text("$m min") })
                                    }
                                }
                                Text("Why? (optional)")
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    listOf("Homework", "Finishing a game", "Reading", "Talking to family").forEach { r ->
                                        FilterChip(selected = reason == r, onClick = { reason = if (reason == r) "" else r }, label = { Text(r) })
                                    }
                                }
                                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                    Button(onClick = {
                                        error = null
                                        scope.launch {
                                            runCatching { app.client.askTime(child, minutes, reason) }
                                                .onSuccess {
                                                    app.store.pendingTimeRequest = "${it.id}|${System.currentTimeMillis()}"
                                                    state = "sent"
                                                }
                                                .onFailure { error = "Couldn't reach the server. Check the Wi-Fi and try again." }
                                        }
                                    }) { Text("Ask") }
                                    OutlinedButton(onClick = { finish() }) { Text("Cancel") }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    companion object {
        /** A request sent in the last 30 minutes is still waiting for an answer. */
        fun waiting(app: AgentApp): Boolean {
            val at = app.store.pendingTimeRequest?.substringAfter('|')?.toLongOrNull() ?: return false
            return System.currentTimeMillis() - at < 30 * 60_000L
        }

        fun intent(ctx: Context) = Intent(ctx, AskTimeActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }
}
