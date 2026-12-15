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
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import io.github.cerothen.themis.domain.TimeAccount

/**
 * "Use banked time?": when a window that allows the bank is about to run out (or has), the
 * child picks how much of the bank to use, from none to all. Nothing is taken now: the tablet
 * draws from the bank only as the time is used (see docs/spec/rules-and-time.md).
 */
class BankActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = AgentApp.from(this)
        val policy = app.enforcer.policy()
        val child = policy?.child
        val occ = policy?.occurrence
        val bank = child?.let { TimeAccount.bankOf(it.id, app.store.ledger) } ?: 0L
        val chosen = if (child != null) app.enforcer.bankAllowance(child.id, occ?.ref) else 0L
        // What the child can still add: the bank minus what they already chose and haven't used yet.
        val drawn = if (child != null && occ != null) app.store.ledger
            .filter { it.childId == child.id && it.ref == occ.ref && it.kind == io.github.cerothen.themis.domain.LedgerKind.BANK_SPENT }
            .sumOf { it.seconds } else 0L
        val maxMin = ((bank - (chosen - drawn).coerceAtLeast(0)) / 60).toInt().coerceAtLeast(0)
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    var pick by remember { mutableFloatStateOf(minOf(15, maxMin).toFloat()) }
                    Column(
                        Modifier.padding(32.dp).fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(20.dp, Alignment.CenterVertically),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text("Use banked time?", style = MaterialTheme.typography.headlineMedium)
                        if (child == null || occ == null || !TimeAccount.usesBank(occ) || maxMin < 1) {
                            Text("There's no banked time to use right now.", textAlign = TextAlign.Center)
                            Button(onClick = { finish() }) { Text("OK") }
                            return@Column
                        }
                        val left = policy.remainingSeconds ?: 0
                        Text(
                            (if (left > 0) "Your time ends in ${(left + 59) / 60} min. " else "Your time is up. ") +
                                "You have ${bank / 60} min in your bank. Pick how much to use; it only comes out of the bank as you use it.",
                            textAlign = TextAlign.Center,
                        )
                        Text("${pick.toInt()} min", style = MaterialTheme.typography.displaySmall)
                        Slider(
                            value = pick,
                            onValueChange = { pick = it },
                            valueRange = 0f..maxMin.toFloat(),
                            steps = (maxMin - 1).coerceIn(0, 200),
                            modifier = Modifier.widthIn(max = 480.dp),
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            Button(enabled = pick >= 1f, onClick = {
                                app.enforcer.chooseBank(child.id, occ.ref, pick.toInt() * 60L)
                                AgentService.poke(this@BankActivity); finish()
                            }) { Text("Use ${pick.toInt()} min") }
                            OutlinedButton(onClick = { app.enforcer.chooseBank(child.id, occ.ref, 0); finish() }) { Text("Not now") }
                        }
                    }
                }
            }
        }
    }

    companion object {
        fun intent(ctx: Context) = Intent(ctx, BankActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }
}
