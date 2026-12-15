package io.github.cerothen.themis.agent

import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.os.SystemClock
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.core.app.NotificationCompat
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.PinGuard
import io.github.cerothen.themis.domain.PinHash

/** "Who's using this tablet?" for shared tablets. Apps stay blocked until a child is chosen. */
class ChildPickerActivity : ComponentActivity() {
    private val guards = mutableMapOf<String, PinGuard>()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = AgentApp.from(this)
        getSystemService(NotificationManager::class.java).cancel(NOTIFY_ID)
        val children = app.store.rules?.children.orEmpty()
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    var chosen by remember { mutableStateOf<ChildRules?>(null) }
                    var secret by remember { mutableStateOf("") }
                    var error by remember { mutableStateOf<String?>(null) }
                    BackHandler { if (chosen != null) chosen = null else moveTaskToBack(true) }
                    Column(
                        Modifier.padding(32.dp).verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        val c = chosen
                        if (c == null) {
                            Text("Who's using this tablet?", style = MaterialTheme.typography.headlineMedium)
                            // Picture cards that wrap: one column on a small phone, a row on a tablet.
                            @OptIn(ExperimentalLayoutApi::class)
                            FlowRow(horizontalArrangement = Arrangement.spacedBy(16.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(16.dp)) {
                                children.forEach { child ->
                                    Column(
                                        Modifier.width(150.dp).clip(RoundedCornerShape(20.dp))
                                            .clickable { if (child.credentialKind == "none" || child.credentialHash == null) pick(child) else { chosen = child; secret = ""; error = null } }
                                            .background(MaterialTheme.colorScheme.surfaceVariant)
                                            .padding(14.dp),
                                        horizontalAlignment = Alignment.CenterHorizontally,
                                        verticalArrangement = Arrangement.spacedBy(10.dp),
                                    ) {
                                        ChildAvatar(child, 110.dp)
                                        Text(child.name, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center, maxLines = 2)
                                    }
                                }
                            }
                        } else {
                            val isPin = c.credentialKind == "pin"
                            ChildAvatar(c, 96.dp)
                            Text("Hi ${c.name}", style = MaterialTheme.typography.headlineMedium)
                            OutlinedTextField(
                                secret, { secret = if (isPin) it.filter(Char::isDigit).take(12) else it.take(128) },
                                label = { Text(if (isPin) "Your PIN" else "Your password") },
                                visualTransformation = PasswordVisualTransformation(),
                                keyboardOptions = KeyboardOptions(keyboardType = if (isPin) KeyboardType.NumberPassword else KeyboardType.Password),
                                singleLine = true,
                            )
                            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                            Button(onClick = {
                                val g = guards.getOrPut(c.id) { PinGuard(PinHash.decode(c.credentialHash!!)) }
                                when (val r = g.check(secret, SystemClock.elapsedRealtime())) {
                                    PinGuard.Result.Ok -> pick(c)
                                    is PinGuard.Result.Wrong -> { error = "That's not right. Try again."; secret = "" }
                                    is PinGuard.Result.LockedOut -> error = "Too many tries. Wait ${(r.retryInMs + 999) / 1000} seconds."
                                }
                            }) { Text("OK") }
                            TextButton(onClick = { chosen = null }) { Text("That's not me") }
                        }
                    }
                }
            }
        }
    }

    @Composable
    private fun ChildAvatar(child: ChildRules, size: Dp) {
        val img = remember(child.id, child.avatar) { Avatars.bitmap(this, child) }
        Box(Modifier.size(size).clip(CircleShape).background(MaterialTheme.colorScheme.primaryContainer), contentAlignment = Alignment.Center) {
            if (img != null) Image(img, contentDescription = child.name, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
            else Text(child.name.take(1).uppercase(), fontSize = (size.value * 0.45f).sp, color = MaterialTheme.colorScheme.onPrimaryContainer)
        }
    }

    private fun pick(child: ChildRules) {
        AgentApp.from(this).store.sessionChildId = child.id
        AgentService.poke(this)
        finish()
    }

    companion object {
        private const val NOTIFY_ID = 20

        /**
         * Opens the picker. Device Owner apps may start activities from the background; on other
         * tiers Android may block that, so a full-screen notification is posted as well.
         */
        fun show(ctx: Context) {
            val intent = Intent(ctx, ChildPickerActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            runCatching { ctx.startActivity(intent) }
            val pi = PendingIntent.getActivity(ctx, 3, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            val n = NotificationCompat.Builder(ctx, AgentApp.CH_ALERTS)
                .setSmallIcon(R.drawable.ic_shield)
                .setContentTitle("Who's using this tablet?")
                .setContentText("Tap to choose your name")
                .setContentIntent(pi)
                .setFullScreenIntent(pi, true)
                .setCategory(NotificationCompat.CATEGORY_REMINDER)
                .setOngoing(true)
                .build()
            ctx.getSystemService(NotificationManager::class.java).notify(NOTIFY_ID, n)
        }
    }
}
