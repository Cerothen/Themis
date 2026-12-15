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
        if (e != null) android.util.Log.w("SyncStatus", name, e)
    }
}
