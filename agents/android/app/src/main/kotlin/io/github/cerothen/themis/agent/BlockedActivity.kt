package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import io.github.cerothen.themis.domain.BlockReason
import io.github.cerothen.themis.domain.Verdict

/**
 * Shown over a blocked app on devices without Device Owner (the accessibility service sent the
 * child home and opens this). Device Owner devices show the system's own dialog instead, whose
 * button leads to Home, except for the push app that wakes the device: that one is never suspended.
 */
class BlockedActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = AgentApp.from(this)
        val reason = runCatching { BlockReason.valueOf(intent.getStringExtra(EXTRA_REASON) ?: "") }.getOrNull()
        val label = intent.getStringExtra(EXTRA_LABEL).orEmpty()
        val policy = app.enforcer.policy()
        val source = intent.getStringExtra(EXTRA_SOURCE)?.takeIf { policy?.rules?.flag("device.show_block_reason", true) == true }
        // More time doesn't help with an app that is off, or whose own limit is used up.
        val timed = policy?.child != null && reason !in setOf(null, BlockReason.NO_CHILD, BlockReason.ALWAYS_BLOCKED, BlockReason.APP_LIMIT, BlockReason.NOT_IN_ACCOUNT)
        fun go(i: Intent) { startActivity(i); finish() }
        setContent {
            Themed {
                Column(Modifier.fillMaxWidth().padding(vertical = 48.dp), verticalArrangement = Arrangement.spacedBy(20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(stringResource(R.string.locked), style = MaterialTheme.typography.headlineMedium)
                    if (label.isNotEmpty()) Text(label, style = MaterialTheme.typography.titleLarge)
                    Text(Notices.why(this@BlockedActivity, reason, source), textAlign = TextAlign.Center)
                    if (reason == BlockReason.NO_CHILD) Button(onClick = { ChildPickerActivity.show(this@BlockedActivity); finish() }) { Text(stringResource(R.string.choose)) }
                    if (timed) {
                        if (app.enforcer.offersBank(policy)) Button(onClick = { go(MainActivity.intent(this@BlockedActivity, Page.BANK)) }) { Text(stringResource(R.string.use_bank)) }
                        if (policy?.earning != null) Button(onClick = { go(EarningActivity.intent(this@BlockedActivity)) }) { Text(stringResource(R.string.earn_time)) }
                        if (Chores.today(app, policy).any { Chores.canTick(it.second) }) Button(onClick = { go(MainActivity.intent(this@BlockedActivity, Page.CHORES)) }) { Text(stringResource(R.string.chores)) }
                        if (policy?.rules?.flag("time.allow_requests", true) == true) OutlinedButton(onClick = { go(MainActivity.intent(this@BlockedActivity, Page.ASK)) }) { Text(stringResource(R.string.ask_time)) }
                    }
                    OutlinedButton(onClick = { finish() }) { Text(stringResource(R.string.ok)) }
                }
            }
        }
    }

    companion object {
        private const val EXTRA_REASON = "reason"
        private const val EXTRA_LABEL = "label"
        private const val EXTRA_SOURCE = "source"

        fun show(ctx: Context, why: Verdict.Block?, label: String?) = ctx.startActivity(
            Intent(ctx, BlockedActivity::class.java)
                .putExtra(EXTRA_REASON, why?.reason?.name)
                .putExtra(EXTRA_LABEL, label)
                .putExtra(EXTRA_SOURCE, why?.source?.label)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP),
        )
    }
}
