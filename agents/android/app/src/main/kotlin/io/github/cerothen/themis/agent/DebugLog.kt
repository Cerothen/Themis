package io.github.cerothen.themis.agent

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.util.Log
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.io.File
import java.time.Instant

/**
 * A log the person testing a debug build can read on the device and send: custom game downloads
 * and loading, game page errors, sync failures and crashes. Debug builds only (nothing is written
 * in release builds). Kept in filesDir/debug.log, cut to the newest half at 512 KB.
 */
object DebugLog {
    private const val MAX = 512 * 1024
    private var file: File? = null
    val enabled get() = BuildConfig.DEBUG

    fun init(ctx: Context) {
        if (!enabled) return
        file = File(ctx.filesDir, "debug.log")
        i("App", "started ${ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName} on Android ${Build.VERSION.RELEASE} (SDK ${Build.VERSION.SDK_INT}), ${Build.MANUFACTURER} ${Build.MODEL}")
        val prev = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { t, e ->
            e("Crash", "uncaught on ${t.name}", e)
            prev?.uncaughtException(t, e)
        }
    }

    fun i(tag: String, msg: String) { Log.i(tag, msg); write("I", tag, msg, null) }
    fun w(tag: String, msg: String, t: Throwable? = null) { Log.w(tag, msg, t); write("W", tag, msg, t) }
    fun e(tag: String, msg: String, t: Throwable? = null) { Log.e(tag, msg, t); write("E", tag, msg, t) }

    @Synchronized
    private fun write(level: String, tag: String, msg: String, t: Throwable?) {
        val f = file ?: return
        runCatching {
            val line = buildString {
                append(Instant.now()).append(' ').append(level).append(' ').append(tag).append(": ").append(msg).append('\n')
                if (t != null) append(Log.getStackTraceString(t).lines().take(25).joinToString("\n")).append('\n')
            }
            f.appendText(line)
            if (f.length() > MAX) {
                val text = f.readText()
                f.writeText(text.substring(text.length / 2).substringAfter('\n'))
            }
        }
    }

    @Synchronized
    fun read(): String = file?.takeIf { it.isFile }?.readText() ?: ""

    @Synchronized
    fun clear() { file?.writeText("") }
}

/** Shows the debug log with Copy, Share and Clear (debug builds). */
class DebugLogActivity : ComponentActivity() {
    private var text by mutableStateOf("")

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (!DebugLog.enabled) { finish(); return }
        text = DebugLog.read()
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) {
                Surface(Modifier.fillMaxSize()) {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Button(onClick = { share() }) { Text("Share") }
                            OutlinedButton(onClick = { copy() }) { Text("Copy") }
                            OutlinedButton(onClick = { text = DebugLog.read() }) { Text("Refresh") }
                            OutlinedButton(onClick = { DebugLog.clear(); text = "" }) { Text("Clear") }
                            OutlinedButton(onClick = { finish() }) { Text("Close") }
                        }
                        val shown = text.takeLast(200_000)
                        SelectionContainer {
                            Text(
                                shown.ifEmpty { "Nothing logged yet." }, fontFamily = FontFamily.Monospace, fontSize = 11.sp,
                                modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState(Int.MAX_VALUE)).horizontalScroll(rememberScrollState()),
                            )
                        }
                    }
                }
            }
        }
    }

    private fun report() = "${SyncStatus.report()}\n\n--- log ---\n${DebugLog.read()}"

    private fun copy() {
        getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("Debug log", report().takeLast(500_000)))
    }

    private fun share() {
        val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_SUBJECT, "Debug log").putExtra(Intent.EXTRA_TEXT, report().takeLast(400_000))
        startActivity(Intent.createChooser(send, "Send the debug log"))
    }

    companion object {
        fun intent(ctx: Context) = Intent(ctx, DebugLogActivity::class.java)
    }
}
