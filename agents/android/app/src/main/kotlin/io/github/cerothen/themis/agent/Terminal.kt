package io.github.cerothen.themis.agent

import android.content.Context
import android.os.Environment
import android.os.UserManager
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
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

/**
 * A shell for a parent: over this device's own wireless debugging, which may do what `adb shell`
 * can, or where that is not trusted or the rules block it a plain one with this app's rights. A
 * parent who elevates gets the first in spite of that block, or the reason why not. Where a parent
 * gave this app root, the shell has that.
 */
class Terminal(private val ctx: Context, private val scope: CoroutineScope, private val notices: Notices) {
    private interface Shell : AutoCloseable {
        val output: InputStream
        val input: OutputStream
        /** It takes whole lines and doesn't echo them. */
        val line: Boolean
        /** What it may do: "app", "adb" or "root". */
        val rights: String
        fun resize(cols: Int, rows: Int)
        /** Ctrl+C where there is no terminal that would turn the key into a signal. */
        fun interrupt() = Unit
    }

    private val client = AgentApp.from(ctx).client

    /** Opens the shell for the session [id] and goes on with it in the background. [prompt] says who and where, before the folder. */
    suspend fun start(id: String, prompt: String, elevate: Boolean) {
        val first = client.terminalInput(id, 0, 0, 0)
        check(!first.ended) { "the terminal was closed before it opened" }
        val shell = try {
            withContext(Dispatchers.IO) { if (elevate) overAdb(first.cols, first.rows, prompt) else if (Root.works(ctx)) plain(prompt, root = true) else unasked(first.cols, first.rows, prompt) ?: plain(prompt) }
        } catch (e: Exception) {
            runCatching { client.terminalOutput(id, ByteArray(0), line = false, ended = true, why = (e as? AdbUnavailable)?.reason?.code ?: e.message) }
            throw e
        }
        client.terminalOutput(id, ByteArray(0), shell.line, rights = shell.rights)
        notices.terminal(open.incrementAndGet())
        DebugLog.i(TAG, "opened, with the rights of ${shell.rights}")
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
                if (data.isNotEmpty()) feed(shell, data)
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

    /** A shell without a terminal gets Ctrl+C as a signal instead; the web app sends it as a line of its own. */
    private fun feed(shell: Shell, data: ByteArray) {
        val text = if (shell.line) data.toString(Charsets.ISO_8859_1) else ""
        if (INTERRUPT !in text) shell.input.write(data)
        else text.split("$INTERRUPT\n", INTERRUPT).forEachIndexed { i, part ->
            if (i > 0) {
                shell.interrupt()
                Thread.sleep(300) // the shell throws away what it has read by then
            }
            shell.input.write(part.toByteArray(Charsets.ISO_8859_1))
            shell.input.flush()
        }
        shell.input.flush()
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

    /** Without a parent asking for it, only where the rules leave debugging alone. */
    private fun unasked(cols: Int, rows: Int, prompt: String): Shell? {
        if (ctx.getSystemService(UserManager::class.java).hasUserRestriction(UserManager.DISALLOW_DEBUGGING_FEATURES)) return null
        return try { overAdb(cols, rows, prompt) } catch (e: Exception) {
            DebugLog.w(TAG, "no shell over wireless debugging (${e.message}); opening a plain one")
            null
        }
    }

    private fun overAdb(cols: Int, rows: Int, prompt: String): Shell {
        val connection = LocalAdb.open(ctx)
        try {
            // The first line names the terminal, so that a second shell can tell it its size.
            val setup = ShellPrompt.setup(ShellPrompt.ADB, prompt).replace("'", "'\\''")
            val stream = connection.openStream(
                "shell,pty,TERM=xterm-256color:tty; stty cols $cols rows $rows; cd -P /sdcard 2>/dev/null || cd /sdcard; " +
                    ShellGuard.commands(needed()) +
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
                override val rights = "adb"
                override fun resize(cols: Int, rows: Int) { if (name != null) connection.shell("stty -F $name cols $cols rows $rows") }
                override fun close() { runCatching { stream.close() }; runCatching { connection.close() } }
            }
        } catch (e: Exception) {
            runCatching { connection.close() }
            throw e
        }
    }

    /** The apps without which the server loses this device: this one, whatever its name, and the push app that wakes it. */
    private fun needed() = listOfNotNull(ctx.packageName, WakePush.keep(ctx))

    /** A shell without a terminal, with the rights of this app or, with [root], of root. */
    private fun plain(prompt: String, root: Boolean = false): Shell {
        val home = Environment.getExternalStorageDirectory().takeIf { it.canRead() } ?: ctx.filesDir
        val setup = File.createTempFile("prompt", null, ctx.cacheDir)
        // Made here, so that it stays this app's file when root writes to it.
        val pid = File(setup.path + ".pid").apply { writeText("") }
        val guard = if (root) ShellGuard.commands(needed(), root = true) + "\n" else ShellGuard.functions(File(ctx.filesDir, "terminal-guard"), needed())
        // Without a terminal the shell first complains about that, which the setup wipes away.
        setup.writeText("echo \$\$ >'${pid.path}'\nprintf '\\033[H\\033[2J'\n" + ShellPrompt.setup(if (root) ShellPrompt.ROOT else ShellPrompt.APP, prompt) + guard)
        val p = if (root) Root.process(ctx, "cd '${home.path}'; HOME='${home.path}' ENV='${setup.path}' exec /system/bin/sh +m -i")
        else ProcessBuilder("/system/bin/sh", "+m", "-i").directory(home).redirectErrorStream(true)
            .apply { environment().putAll(mapOf("HOME" to home.path, "ENV" to setup.path)) }.start()
        fun signal(name: String) {
            val command = ShellGuard.signal(runCatching { pid.readText().trim().toInt() }.getOrNull() ?: return, name)
            runCatching { (if (root) Root.process(ctx, command) else ProcessBuilder("/system/bin/sh", "-c", command).start()).waitFor(5, TimeUnit.SECONDS) }
        }
        return object : Shell {
            override val output: InputStream = p.inputStream
            override val input: OutputStream = p.outputStream
            override val line = true
            override val rights = if (root) "root" else "app"
            override fun resize(cols: Int, rows: Int) = Unit
            override fun interrupt() = signal("INT")
            override fun close() {
                if (pid.exists()) signal("KILL")
                pid.delete()
                p.destroy()
            }
        }
    }

    private companion object {
        const val INTERRUPT = "\u0003"
        const val TAG = "Terminal"
        val open = AtomicInteger()
    }
}
