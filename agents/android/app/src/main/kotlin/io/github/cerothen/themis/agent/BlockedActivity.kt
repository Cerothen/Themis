package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import io.github.cerothen.themis.domain.BlockReason

/**
 * Shown over a blocked app on tablets without Device Owner (the accessibility service sent the
 * child home and opens this). Device Owner tablets use the system's suspended-app dialog instead.
 */
class BlockedActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = AgentApp.from(this)
        val reason = intent.getStringExtra(EXTRA_REASON)
        val label = intent.getStringExtra(EXTRA_LABEL) ?: "This app"
        val policy = app.enforcer.policy()
        val text = when (reason) {
            BlockReason.TIME_UP.name -> "$label is locked: your time is used up for now."
            BlockReason.NO_ACCESS.name, BlockReason.OUTSIDE_WINDOWS.name -> "$label can't be used right now."
            BlockReason.NO_CHILD.name -> "Choose who is using this tablet first."
            BlockReason.ALWAYS_BLOCKED.name -> "$label has been turned off by a parent."
            BlockReason.APP_LIMIT.name -> "$label's time for today is used up. Try again tomorrow."
            else -> "$label has been blocked by a parent."
        }
        val turnedOff = reason == BlockReason.ALWAYS_BLOCKED.name || reason == BlockReason.APP_LIMIT.name
        val bank = !turnedOff && policy?.child != null &&
            io.github.cerothen.themis.domain.TimeAccount.shouldOfferBank(policy.occurrence, app.enforcer.entriesFor(policy.child!!.id), app.enforcer.bankBalance(policy.child!!.id))
        val earn = !turnedOff && policy?.occurrence?.window?.earns == true && policy.child?.earning != null
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    Column(
                        Modifier.padding(32.dp).fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(20.dp, Alignment.CenterVertically),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text("Locked", style = MaterialTheme.typography.headlineMedium)
                        Text(text, textAlign = TextAlign.Center)
                        if (reason == BlockReason.NO_CHILD.name) {
                            Button(onClick = { ChildPickerActivity.show(this@BlockedActivity); finish() }) { Text("Choose") }
                        }
                        if (bank) Button(onClick = { startActivity(BankActivity.intent(this@BlockedActivity)); finish() }) { Text("Use banked time") }
                        if (earn) Button(onClick = { startActivity(EarningActivity.intent(this@BlockedActivity)); finish() }) { Text("Earn time") }
                        if (!turnedOff && ChoresActivity.dueToday(app, policy?.childId).isNotEmpty()) {
                            Button(onClick = { startActivity(ChoresActivity.intent(this@BlockedActivity)); finish() }) { Text("Do a chore") }
                        }
                        if (policy?.child != null && reason != BlockReason.NO_CHILD.name && !turnedOff) {
                            OutlinedButton(onClick = { startActivity(AskTimeActivity.intent(this@BlockedActivity)); finish() }) { Text("Ask for more time") }
                        }
                        OutlinedButton(onClick = { finish() }) { Text("OK") }
                    }
                }
            }
        }
    }

    companion object {
        private const val EXTRA_REASON = "reason"
        private const val EXTRA_LABEL = "label"

        fun show(ctx: Context, reason: BlockReason?, label: String?) {
            ctx.startActivity(
                Intent(ctx, BlockedActivity::class.java)
                    .putExtra(EXTRA_REASON, reason?.name)
                    .putExtra(EXTRA_LABEL, label)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP),
            )
        }
    }
}
