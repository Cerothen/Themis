package io.github.cerothen.themis.agent

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.res.stringResource
import io.github.cerothen.themis.domain.DeviceEvent
import java.time.Instant

/** "Ask a parent for this app": the child shares an app's store page with this app. */
class ShareActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = AgentApp.from(this)
        val pkg = packageIn(intent.getStringExtra(Intent.EXTRA_TEXT).orEmpty())
        val label = intent.getStringExtra(Intent.EXTRA_SUBJECT) ?: intent.getStringExtra(Intent.EXTRA_TITLE) ?: pkg.orEmpty()
        val child = app.enforcer.childId()
        val on = app.enforcer.rulesNow()?.flag("software.install_requests") == true
        setContent {
            Themed {
                var sent by remember { mutableStateOf(false) }
                Text(stringResource(R.string.ask_app), style = MaterialTheme.typography.headlineSmall)
                when {
                    pkg == null -> Text(stringResource(R.string.ask_app_no_link))
                    child == null -> Text(stringResource(R.string.nobody_signed_in))
                    !on -> Text(stringResource(R.string.ask_app_off))
                    sent -> Text(stringResource(R.string.asked))
                    else -> {
                        Text(label.take(200))
                        Button(onClick = {
                            app.store.addEvent(DeviceEvent(DeviceEvent.APP_REQUEST, child, Instant.now().toString(), packageName = pkg, label = label.take(200)))
                            AgentService.uploadNow(this@ShareActivity)
                            sent = true
                        }) { Text(stringResource(R.string.ask_parent)) }
                    }
                }
                OutlinedButton(onClick = { finish() }) { Text(stringResource(R.string.close)) }
            }
        }
    }

    companion object {
        private val id = Regex("[?&]id=([A-Za-z][A-Za-z0-9_]*(?:\\.[A-Za-z0-9_]+)+)")

        /** The package a store link names, or null. */
        fun packageIn(text: String): String? = id.find(text)?.groupValues?.get(1)

        /** The store page of [pkg]. */
        fun storePage(ctx: Context, pkg: String): Intent {
            val market = Intent(Intent.ACTION_VIEW, Uri.parse("market://details?id=$pkg")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            return if (market.resolveActivity(ctx.packageManager) != null) market.setPackage(Enforcer.PLAY_STORE.takeIf { runCatching { ctx.packageManager.getPackageInfo(it, 0) }.isSuccess })
            else Intent(Intent.ACTION_VIEW, Uri.parse("https://play.google.com/store/apps/details?id=$pkg")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
    }
}
