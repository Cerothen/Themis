package io.github.cerothen.themis.agent

import android.content.Context
import android.os.Environment
import android.provider.Settings
import android.util.Base64
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File
import java.io.InputStream
import java.io.OutputStream
import java.util.concurrent.atomic.AtomicInteger

/**
 * A shell for a parent: over this device's own wireless debugging, which may do what `adb shell`
 * can, or where that is not trusted a plain one with this app's rights.
 */
class Terminal(private val ctx: Context, private val scope: CoroutineScope, private val notices: Notices) {
    private interface Shell : AutoCloseable {
        val output: InputStream
        val input: OutputStream
        /** It takes whole lines and doesn't echo them. */
        val line: Boolean
        fun resize(cols: Int, rows: Int)
    }

    private val client = AgentApp.from(ctx).client

    /** Opens the shell for the session [id] and goes on with it in the background. [prompt] says who and where, before the folder. */
    suspend fun start(id: String, prompt: String) {
        val first = client.terminalInput(id, 0, 0, 0)
        check(!first.ended) { "the terminal was closed before it opened" }
        val shell = try {
            withContext(Dispatchers.IO) { overAdb(first.cols, first.rows, prompt) ?: plain(prompt) }
        } catch (e: Exception) {
            runCatching { client.terminalOutput(id, ByteArray(0), line = false, ended = true, why = e.message) }
            throw e
        }
        client.terminalOutput(id, ByteArray(0), shell.line)
        notices.terminal(open.incrementAndGet())
        DebugLog.i(TAG, "opened, ${if (shell.line) "with this app's rights" else "over wireless debugging"}")
        scope.launch(Dispatchers.IO) {
            val prompted = CompletableDeferred<Unit>()
            val typing = launch {
                // What comes before the first prompt is lost: the shell empties its terminal as it starts.
                if (!shell.line) withTimeoutOrNull(5_000) { prompted.await() }
                type(id, shell, first)
            }
            try {
                show(id, shell) { prompted.complete(Unit) }
            } finally {
                runCatching { shell.close() }
                notices.terminal(open.decrementAndGet())
                DebugLog.i(TAG, "closed")
                typing.cancelAndJoin()
            }
        }
    }

    /** Passes on what the parent types; closes the shell when they leave. */
    private suspend fun type(id: String, shell: Shell, first: ServerClient.TerminalInput) {
        var now = first
        var data = Base64.decode(first.data, Base64.DEFAULT)
        var failed = 0
        try {
            while (true) {
                if (data.isNotEmpty()) { shell.input.write(data); shell.input.flush() }
                val next = try {
                    client.terminalInput(id, now.next, now.cols, now.rows)
                } catch (e: java.io.IOException) {
                    if ((e as? HttpException)?.code == 404 || ++failed > 5) return
                    data = ByteArray(0)
                    delay(failed * 1000L)
                    continue
                }
                failed = 0
                if (next.ended) return
                if (next.cols != now.cols || next.rows != now.rows) runCatching { shell.resize(next.cols, next.rows) }
                data = Base64.decode(next.data, Base64.DEFAULT)
                now = next
            }
        } catch (e: java.io.IOException) {
            DebugLog.d(TAG) { "the shell takes nothing more: ${e.message}" }
        } finally {
            runCatching { shell.close() } // which ends show()
        }
    }

    /** Sends what the shell prints, until it ends. */
    private suspend fun show(id: String, shell: Shell, shown: () -> Unit) {
        val buf = ByteArray(64 * 1024)
        while (true) {
            val n = try { shell.output.read(buf) } catch (e: java.io.IOException) { -1 }
            if (n > 0) shown()
            var keep = false
            for (attempt in 1..5) {
                try {
                    keep = client.terminalOutput(id, buf.copyOf(maxOf(n, 0)), shell.line, ended = n < 0)
                    break
                } catch (e: java.io.IOException) {
                    if ((e as? HttpException)?.code == 404) break
                    delay(attempt * 1000L)
                }
            }
            if (n < 0 || !keep) return
        }
    }

    private fun overAdb(cols: Int, rows: Int, prompt: String): Shell? {
        if (!Offboarding.canRemoveSilently(ctx)) return null
        val settings = ctx.contentResolver
        val before = Settings.Global.getInt(settings, WIFI_DEBUGGING, 0)
        fun restore() { if (before == 0 && open.get() == 0) runCatching { Settings.Global.putInt(settings, WIFI_DEBUGGING, 0) } }
        var adb: LocalAdb? = null
        try {
            Settings.Global.putInt(settings, WIFI_DEBUGGING, 1)
            val connection = LocalAdb(ctx).also { adb = it }
            check(connection.connectHere(ctx, 15_000)) { "no connection" }
            // The first line names the terminal, so that a second shell can tell it its size.
            val setup = ShellPrompt.setup(ShellPrompt.ADB, prompt).replace("'", "'\\''")
            val stream = connection.openStream(
                "shell,pty,TERM=xterm-256color:tty; stty cols $cols rows $rows; cd -P /sdcard 2>/dev/null || cd /sdcard; " +
                    "f=/data/local/tmp/.prompt\$\$; printf %s '$setup' >\$f && export ENV=\$f; exec sh -i",
            )
            val out = stream.openInputStream()
            val tty = StringBuilder()
            while (true) { val c = out.read(); if (c < 0) error("the shell ended at once"); if (c == '\n'.code) break; tty.append(c.toChar()) }
            val name = tty.trim().toString().takeIf { it.matches(Regex("/dev/pts/\\d+")) }
            return object : Shell {
                override val output = out
                override val input = stream.openOutputStream()
                override val line = false
                override fun resize(cols: Int, rows: Int) { if (name != null) connection.shell("stty -F $name cols $cols rows $rows") }
                override fun close() { runCatching { stream.close() }; runCatching { connection.close() }; restore() }
            }
        } catch (e: Exception) {
            DebugLog.w(TAG, "no shell over wireless debugging; opening a plain one", e)
            runCatching { adb?.close() }
            restore()
            return null
        }
    }

    private fun plain(prompt: String): Shell {
        val home = Environment.getExternalStorageDirectory().takeIf { it.canRead() } ?: ctx.filesDir
        val setup = File.createTempFile("prompt", null, ctx.cacheDir)
        // Without a terminal the shell first complains about that, which the setup wipes away.
        setup.writeText("printf '\\033[H\\033[2J'\n" + ShellPrompt.setup(ShellPrompt.APP, prompt))
        val p = ProcessBuilder("/system/bin/sh", "+m", "-i").directory(home).redirectErrorStream(true)
            .apply { environment().putAll(mapOf("HOME" to home.path, "ENV" to setup.path)) }.start()
        return object : Shell {
            override val output: InputStream = p.inputStream
            override val input: OutputStream = p.outputStream
            override val line = true
            override fun resize(cols: Int, rows: Int) = Unit
            override fun close() = p.destroy()
        }
    }

    private companion object {
        const val TAG = "Terminal"
        const val WIFI_DEBUGGING = "adb_wifi_enabled"
        val open = AtomicInteger()
    }
}
