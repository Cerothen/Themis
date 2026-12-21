package io.github.cerothen.themis.agent

import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.app.NotificationCompat

/**
 * Full-screen alerts from a guardian: the find-my-tablet ring (with a stop button) and messages
 * sent as a full-screen popup. Shown over the lock screen. Starting an activity from the
 * background can be refused on some tiers, so a full-screen notification is posted as well.
 */
class AlertActivity : ComponentActivity() {
    enum class Kind { RING, MESSAGE }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (Build.VERSION.SDK_INT >= 27) { setShowWhenLocked(true); setTurnScreenOn(true) }
        else @Suppress("DEPRECATION") window.addFlags(WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED or WindowManager.LayoutParams.FLAG_TURN_SCREEN_ON)
        render(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        render(intent)
    }

    private fun render(i: Intent) {
        val kind = runCatching { Kind.valueOf(i.getStringExtra(EXTRA_KIND) ?: "") }.getOrDefault(Kind.MESSAGE)
        if (kind == Kind.RING && !Ringer.ringing) { finish(); return }
        val title = i.getStringExtra(EXTRA_TITLE).orEmpty()
        val body = i.getStringExtra(EXTRA_BODY).orEmpty()
        setContent {
            if (kind == Kind.RING) {
                val ringing by Ringer.state.collectAsState()
                LaunchedEffect(ringing) { if (!ringing) finish() }
            }
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize(), color = if (kind == Kind.RING) MaterialTheme.colorScheme.errorContainer else MaterialTheme.colorScheme.surface) {
                    Column(
                        Modifier.fillMaxSize().padding(24.dp).verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(20.dp, Alignment.CenterVertically),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text(if (kind == Kind.RING) "🔔" else "💬", fontSize = 64.sp)
                        Text(title, style = MaterialTheme.typography.headlineLarge, textAlign = TextAlign.Center)
                        if (body.isNotEmpty()) Text(body, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center)
                        Button(
                            onClick = { if (kind == Kind.RING) Ringer.stop(this@AlertActivity); dismiss(this@AlertActivity, kind); finish() },
                            modifier = Modifier.widthIn(max = 420.dp).fillMaxWidth().height(72.dp),
                        ) { Text(if (kind == Kind.RING) getString(R.string.ring_stop) else getString(R.string.ok), fontSize = 22.sp) }
                    }
                }
            }
        }
    }

    companion object {
        private const val EXTRA_KIND = "kind"
        private const val EXTRA_TITLE = "title"
        private const val EXTRA_BODY = "body"
        private const val RING_ID = 40
        private const val MESSAGE_ID = 41

        fun show(ctx: Context, kind: Kind, title: String, body: String) {
            val intent = Intent(ctx, AlertActivity::class.java)
                .putExtra(EXTRA_KIND, kind.name).putExtra(EXTRA_TITLE, title).putExtra(EXTRA_BODY, body)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
            runCatching { ctx.startActivity(intent) }
            val pi = PendingIntent.getActivity(ctx, if (kind == Kind.RING) 40 else 41, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            val n = NotificationCompat.Builder(ctx, AgentApp.CH_ALERTS)
                .setSmallIcon(R.drawable.ic_shield)
                .setContentTitle(title)
                .setContentText(body.ifEmpty { if (kind == Kind.RING) ctx.getString(R.string.ring_stop) else null })
                .setStyle(NotificationCompat.BigTextStyle().bigText(body))
                .setContentIntent(pi)
                .setFullScreenIntent(pi, true)
                .setCategory(if (kind == Kind.RING) NotificationCompat.CATEGORY_ALARM else NotificationCompat.CATEGORY_MESSAGE)
                .setPriority(NotificationCompat.PRIORITY_MAX)
                .setOngoing(kind == Kind.RING)
                .setAutoCancel(kind != Kind.RING)
                .build()
            ctx.getSystemService(NotificationManager::class.java).notify(if (kind == Kind.RING) RING_ID else MESSAGE_ID, n)
        }

        /** A message as an ordinary notification, not a popup. */
        fun notify(ctx: Context, title: String, body: String) {
            val n = NotificationCompat.Builder(ctx, AgentApp.CH_ALERTS)
                .setSmallIcon(R.drawable.ic_shield)
                .setContentTitle(title)
                .setContentText(body)
                .setStyle(NotificationCompat.BigTextStyle().bigText(body))
                .setAutoCancel(true)
                .build()
            ctx.getSystemService(NotificationManager::class.java).notify("msg", (System.currentTimeMillis() % 100000).toInt(), n)
        }

        fun dismissRing(ctx: Context) = dismiss(ctx, Kind.RING)

        private fun dismiss(ctx: Context, kind: Kind) =
            ctx.getSystemService(NotificationManager::class.java).cancel(if (kind == Kind.RING) RING_ID else MESSAGE_ID)
    }
}
