package io.github.cerothen.themis.agent

import android.content.Context
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import java.io.IOException

/**
 * Sends the debug log to the server while a parent has the Logs tab open: first everything kept
 * on the device, then new lines about once a second, until the server says nobody reads them.
 * Debug builds only.
 */
class LogStream(private val ctx: Context, private val client: ServerClient, private val scope: CoroutineScope, private val everyMs: Long = 1000) {
    private var job: Job? = null
    val active get() = job?.isActive == true

    /** False in a release build, which has no log. */
    fun start(): Boolean {
        if (!DebugLog.enabled) return false
        if (active) return true
        job = scope.launch {
            val fresh = Channel<String>(Channel.UNLIMITED)
            try {
                DebugLog.state(ctx)
                val kept = DebugLog.follow { fresh.trySend(it) }.trimEnd().lines()
                var restart = true
                for (part in kept.chunked(CHUNK)) { post(restart, part); restart = false }
                while (true) {
                    // An empty message now and then asks whether anyone still reads.
                    val first = withTimeoutOrNull(10_000) { fresh.receive() }
                    val lines = mutableListOf<String>()
                    first?.lines()?.let(lines::addAll)
                    while (lines.size < CHUNK) lines += fresh.tryReceive().getOrNull()?.lines() ?: break
                    if (!post(false, lines)) break
                    delay(everyMs)
                }
            } finally {
                DebugLog.unfollow()
            }
        }
        return true
    }

    fun stop() { job?.cancel() }

    /** A dropped connection is tried again for a minute; what the server refuses is final. */
    private suspend fun post(restart: Boolean, lines: List<String>): Boolean {
        repeat(6) { n ->
            try { return client.sendLogs(restart, lines) } catch (e: HttpException) { return false } catch (e: IOException) { delay(2000L * (n + 1)) }
        }
        return false
    }

    private companion object { const val CHUNK = 1000 }
}
