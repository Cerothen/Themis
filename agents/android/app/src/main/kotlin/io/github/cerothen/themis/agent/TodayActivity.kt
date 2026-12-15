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
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import io.github.cerothen.themis.domain.BlockReason
import io.github.cerothen.themis.domain.TodaySummary
import kotlinx.coroutines.delay
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

/** "My time today": time left, when it changes, and where today's time went. */
class TodayActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = AgentApp.from(this)
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    var tick by remember { mutableLongStateOf(0L) }
                    LaunchedEffect(Unit) { while (true) { delay(30_000); tick++ } }
                    val p = remember(tick) { app.enforcer.policy() }
                    val s = remember(tick) { p?.let { it.child?.let { c -> TodaySummary.of(it, app.enforcer.entriesFor(c.id), ZoneId.systemDefault(), app.enforcer.bankBalance(c.id)) } } }
                    Column(
                        Modifier.padding(32.dp).fillMaxWidth().verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        if (s == null) {
                            Text("My time today", style = MaterialTheme.typography.headlineMedium)
                            Text(if (p == null) "Waiting for rules from the server." else "Choose who is using this tablet first.")
                            if (p != null) Button(onClick = { ChildPickerActivity.show(this@TodayActivity) }) { Text("Choose") }
                        } else {
                            Today(s, p!!.child?.earning != null && p.occurrence?.window?.earns == true, app)
                        }
                        TextButton(onClick = { startActivity(Intent(this@TodayActivity, MainActivity::class.java)); finish() }) {
                            Text("Tablet settings")
                        }
                    }
                }
            }
        }
    }

    @Composable
    private fun Today(s: TodaySummary, canEarn: Boolean, app: AgentApp) {
        val time = DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT)
        fun at(t: LocalDateTime): String =
            if (t.toLocalDate() == LocalDateTime.now().toLocalDate()) t.format(time) else t.dayOfWeek.name.lowercase().replaceFirstChar { it.uppercase() } + " " + t.format(time)
        Text("${s.childName.ifEmpty { "My" }}${if (s.childName.isEmpty()) "" else "'s"} time today", style = MaterialTheme.typography.headlineMedium)
        val left = s.remainingSeconds
        val ends = s.windowEnds
        val next = s.nextChange
        val headline = when {
            s.paused -> "Rules are paused by a parent."
            s.blockReason == BlockReason.NO_ACCESS -> "No apps right now."
            s.blockReason == BlockReason.OUTSIDE_WINDOWS -> "No apps right now."
            s.blockReason == BlockReason.TIME_UP -> "Time's up for now."
            left != null -> "${(left + 59) / 60} minutes left"
            else -> "No time limit right now."
        }
        Text(headline, style = MaterialTheme.typography.displaySmall, textAlign = TextAlign.Center)
        when {
            left != null && ends != null -> Text("This time ends at ${at(ends)}.")
            next != null -> Text("Next change: ${at(next)}.")
        }
        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Used today: ${hm(s.usedSeconds)}", style = MaterialTheme.typography.titleMedium)
                val top = s.topApps.firstOrNull()?.second ?: 1L
                s.topApps.forEach { (pkg, secs) ->
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text(label(pkg), Modifier.weight(1f))
                        Text(hm(secs))
                    }
                    LinearProgressIndicator(progress = { secs.toFloat() / top }, modifier = Modifier.fillMaxWidth())
                }
                if (s.earnedSeconds > 0) Text("Earned with questions: ${hm(s.earnedSeconds)}")
                if (s.bankSeconds > 0) Text("In your bank: ${hm(s.bankSeconds)}")
                if (s.bonusSeconds != 0L) Text((if (s.bonusSeconds > 0) "Extra from a parent: " else "Taken away: ") + hm(Math.abs(s.bonusSeconds)))
            }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            if (canEarn) Button(onClick = { startActivity(EarningActivity.intent(this@TodayActivity)) }) { Text("Earn time") }
            if (ArcadeActivity.available(this@TodayActivity)) OutlinedButton(onClick = { startActivity(ArcadeActivity.intent(this@TodayActivity)) }) { Text("Games") }
            if (ChoresActivity.dueToday(app, app.enforcer.childId()).isNotEmpty()) {
                Button(onClick = { startActivity(ChoresActivity.intent(this@TodayActivity)) }) { Text("Chores") }
            }
            if (!s.paused) OutlinedButton(onClick = { startActivity(AskTimeActivity.intent(this@TodayActivity)) }) { Text("Ask for more time") }
        }
    }

    private fun label(pkg: String): String =
        runCatching { packageManager.getApplicationLabel(packageManager.getApplicationInfo(pkg, 0)).toString() }.getOrDefault(pkg)

    private fun hm(secs: Long): String {
        val m = secs / 60
        return if (m < 60) "$m min" else "${m / 60} h ${m % 60} min"
    }

    companion object {
        fun intent(ctx: Context) = Intent(ctx, TodayActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }
}
