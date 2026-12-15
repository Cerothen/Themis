package io.github.cerothen.themis.agent

import java.util.concurrent.ConcurrentHashMap

/** What the agent last did with the server, per step, for the admin "Sync and status" screen. Memory only. */
object SyncStatus {
    data class Step(val ok: Boolean, val at: Long, val message: String? = null)

    /** Step name to its last result, in the order steps first ran. */
    val steps: MutableMap<String, Step> = java.util.Collections.synchronizedMap(LinkedHashMap())

    /** Custom game "id version" to "Downloading", "Ready" or "Failed: …". */
    val downloads: MutableMap<String, String> = ConcurrentHashMap()

    @Volatile var socketConnected = false
    @Volatile var lastCheckinAt = 0L
    @Volatile var lastRulesChangeAt = 0L
    @Volatile var running = false

    fun record(name: String, error: Throwable?) {
        steps[name] = Step(error == null, System.currentTimeMillis(), error?.let { it.message ?: it.javaClass.simpleName })
    }

    /** Runs [block] as step [name], recording success or the error, and never throws. */
    inline fun step(name: String, block: () -> Unit) {
        val e = try { block(); null } catch (t: Throwable) { if (t is kotlinx.coroutines.CancellationException) throw t; t }
        record(name, e)
        if (e != null) DebugLog.w("Sync", "$name failed", e)
    }

    /** A text dump for the debug log screen. */
    fun report(): String = buildString {
        fun t(ms: Long) = if (ms == 0L) "never" else java.time.Instant.ofEpochMilli(ms).toString()
        append("Socket connected: ").append(socketConnected).append('\n')
        append("Last check-in: ").append(t(lastCheckinAt)).append('\n')
        append("Last rules change: ").append(t(lastRulesChangeAt)).append('\n')
        append("--- steps ---\n")
        synchronized(steps) { steps.toMap() }.forEach { (k, s) -> append(t(s.at)).append(' ').append(if (s.ok) "OK " else "FAIL ").append(k).append(s.message?.let { ": $it" } ?: "").append('\n') }
        append("--- custom game downloads ---\n")
        if (downloads.isEmpty()) append("(none listed in the rules)\n")
        downloads.forEach { (k, v) -> append(k).append(": ").append(v).append('\n') }
    }
}
