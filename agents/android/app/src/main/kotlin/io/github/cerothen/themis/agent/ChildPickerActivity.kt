package io.github.cerothen.themis.agent

import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.app.NotificationCompat
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.Credential
import io.github.cerothen.themis.domain.Symbols
import kotlinx.coroutines.launch
import java.security.SecureRandom
import kotlin.random.asKotlinRandom

/** "Who's using this device?" on shared devices. Apps stay blocked until a child signs in. */
class ChildPickerActivity : ComponentActivity() {
    private val app get() = AgentApp.from(this)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val children = app.store.rules?.children.orEmpty()
        setContent {
            Themed {
                var chosen by remember { mutableStateOf<ChildRules?>(null) }
                BackHandler { if (chosen != null) chosen = null else if (!SignInHold.held) moveTaskToBack(true) }
                Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(16.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    val c = chosen
                    if (c == null) People(children) { if ((it.credential?.kind ?: Credential.NONE) == Credential.NONE) pick(it) else chosen = it }
                    else Secret(c) { chosen = null }
                }
            }
        }
    }

    override fun onStart() {
        super.onStart()
        inFront = true
        hush(this)
    }

    override fun onStop() {
        inFront = false
        super.onStop()
    }

    @OptIn(ExperimentalLayoutApi::class) // fillMaxRowHeight
    @Composable
    private fun People(children: List<ChildRules>, onPick: (ChildRules) -> Unit) {
        Text(stringResource(R.string.who_uses), style = MaterialTheme.typography.headlineMedium, textAlign = TextAlign.Center)
        // Picture cards that wrap: one column on a small phone, a row on a tablet. Those in a row are as high as the
        // one with the longest name.
        FlowRow(horizontalArrangement = Arrangement.spacedBy(16.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            children.forEach { child ->
                Column(
                    Modifier.width(150.dp).fillMaxRowHeight().clip(RoundedCornerShape(20.dp)).clickable { onPick(child) }.background(MaterialTheme.colorScheme.surfaceVariant).padding(14.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    ChildAvatar(child, 110.dp)
                    Text(child.name, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center, maxLines = 2, overflow = TextOverflow.Ellipsis)
                }
            }
        }
        // A parent can still reach Admin info, and anyone the phone app.
        TextButton(onClick = { startActivity(MainActivity.intent(this, Page.PIN)); finish() }) { Text(stringResource(R.string.admin)) }
        TextButton(onClick = { startActivity(Intent(Intent.ACTION_DIAL)) }) { Text(stringResource(R.string.emergency_call)) }
    }

    @Composable
    private fun Secret(c: ChildRules, onBack: () -> Unit) {
        val scope = rememberCoroutineScope()
        var round by remember { mutableIntStateOf(0) }
        var error by remember { mutableStateOf<String?>(null) }
        var busy by remember { mutableStateOf(false) }
        var symbols by remember { mutableStateOf(emptyList<String>()) }
        val kind = c.credential?.kind ?: Credential.NONE
        if (kind == Credential.SYMBOL) LaunchedEffect(c.id, round) {
            SignIn.symbolOf(app.store, c)?.let { symbols = Symbols.choices(it, SecureRandom().asKotlinRandom()) }
        }
        ChildAvatar(c, 96.dp)
        Text(stringResource(R.string.hi, c.name), style = MaterialTheme.typography.headlineMedium)
        if (kind == Credential.SYMBOL) Text(stringResource(R.string.pick_picture))
        SecretInput(kind, symbols, round, !busy) { secret ->
            busy = true
            scope.launch {
                when (val r = SignIn.check(app, c, secret)) {
                    SignIn.Result.Ok -> pick(c)
                    SignIn.Result.Wrong -> error = getString(R.string.wrong_try)
                    is SignIn.Result.Wait -> error = getString(R.string.too_many, (r.ms + 999) / 1000)
                    null -> error = getString(R.string.sign_in_broken)
                }
                round++
                busy = false
            }
        }
        error?.let { Text(it, color = MaterialTheme.colorScheme.error, textAlign = TextAlign.Center) }
        TextButton(onClick = onBack) { Text(stringResource(R.string.not_me)) }
    }

    private fun pick(child: ChildRules) {
        app.store.sessionChildId = child.id
        SignInHold.leave(this)
        AgentService.poke(this)
        finish()
    }

    companion object {
        private const val NOTIFY_ID = 20

        /** Whether the question is on the screen now, where a notification would only ask it again. */
        @Volatile private var inFront = false

        /** Takes the notification away once it is answered or asks for nothing any more. */
        fun hush(ctx: Context) = ctx.getSystemService(NotificationManager::class.java).cancel(NOTIFY_ID)

        /**
         * Opens the picker. A Device Owner or an accessibility service may start activities from the
         * background; without either Android may block that, so a notification opens it as well. It never uses a
         * full-screen intent: Android pins such a notification over the apps until it is answered.
         */
        fun show(ctx: Context) {
            val intent = Intent(ctx, ChildPickerActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            runCatching { ctx.startActivity(intent) }
            if (inFront || AgentApp.from(ctx).enforcer.canBlock) return hush(ctx)
            val pi = PendingIntent.getActivity(ctx, 3, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            val n = NotificationCompat.Builder(ctx, AgentApp.CH_ALERTS)
                .setSmallIcon(R.drawable.ic_shield)
                .setContentTitle(ctx.getString(R.string.who_uses))
                .setContentText(ctx.getString(R.string.tap_name))
                .setContentIntent(pi)
                .setCategory(NotificationCompat.CATEGORY_REMINDER)
                .setAutoCancel(true)
                .setOnlyAlertOnce(true)
                .setTimeoutAfter(60_000)
                .build()
            ctx.getSystemService(NotificationManager::class.java).notify(NOTIFY_ID, n)
        }
    }
}
