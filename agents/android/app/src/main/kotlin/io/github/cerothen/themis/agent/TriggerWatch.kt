package io.github.cerothen.themis.agent

import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.os.SystemClock
import io.github.cerothen.themis.domain.Trigger
import io.github.cerothen.themis.domain.TriggerClock
import io.github.cerothen.themis.domain.triggered
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Finds out which policies with triggers apply now and gives them to [Store.active], which changes
 * the rules. It only does anything while whoever uses the device has such a policy, and only with
 * the screen on: see "Triggers" in docs/spec/rules-and-time.md.
 */
class TriggerWatch(private val app: AgentApp, private val around: Surroundings, private val screenOn: () -> Boolean, private val changed: () -> Unit) {
    private val ask = Channel<Unit>(Channel.CONFLATED)
    private var clock = TriggerClock()
    private var checkedFor: Any? = null
    private var listening = false

    /** Something may be met or over: look now. */
    fun look() { ask.trySend(Unit) }

    /** The same for a locked app somebody tapped. Tapping many times looks only once. */
    fun tapped() { if (SystemClock.elapsedRealtime() - lastCheckAt > TAPPED_MS) look() }

    suspend fun run() {
        try {
            while (true) {
                val settling = around.settlesIn() != null
                var asked = withTimeoutOrNull(pause()) { ask.receive() } != null || settling && around.settlesIn() == null
                val wanted = wanted()
                hear(wanted.isNotEmpty())
                if (wanted.isEmpty()) {
                    clock = TriggerClock()
                    checkedFor = null
                    by = emptyMap()
                    use(emptySet())
                    continue
                }
                if (!screenOn()) continue
                // Other rules or another child: what was found for the ones before doesn't count.
                if (wanted != checkedFor) asked = true
                if (asked || SystemClock.elapsedRealtime() >= clock.nextAt) runCatching { check(wanted) }.onFailure {
                    if (it is kotlinx.coroutines.CancellationException) throw it
                    DebugLog.w(TAG, "check failed", it)
                }
            }
        } finally { hear(false) }
    }

    /** Until the next check. Without one to come it sleeps until something asks. */
    private fun pause(): Long = when {
        checkedFor == null || !screenOn() -> Long.MAX_VALUE
        else -> minOf(clock.nextAt - SystemClock.elapsedRealtime(), around.settlesIn() ?: Long.MAX_VALUE).coerceAtLeast(500)
    }

    /** The policies with triggers that matter for whoever uses the device. */
    private fun wanted(): Map<String, Trigger> {
        val b = app.store.received ?: return emptyMap()
        val rules = app.enforcer.childId()?.let(b::child) ?: b.noChild
        val ids = rules.triggered
        return b.triggers.filter { it.policyId in ids }.associate { it.policyId to it.`when` }
    }

    private suspend fun check(wanted: Map<String, Trigger>) {
        checkedFor = wanted
        lastCheckAt = SystemClock.elapsedRealtime()
        val kinds = wanted.values.flatMapTo(mutableSetOf()) { w -> w.leaves().map { it.kind } }
        around.allow(app.enforcer, kinds)
        var facts = around.facts()
        fun unsure(kind: String, kinds: Set<String>) = wanted.values.filter { it.needsSearch(facts, kinds) }.flatMap { it.leaves() }.filter { it.kind == kind }.distinct()
        // Wi-Fi first, which costs less: often the other search isn't needed after it.
        if (unsure(Trigger.WIFI_SEEN, setOf(Trigger.WIFI_SEEN, Trigger.SEEN)).isNotEmpty()) facts = facts.copy(networks = around.networks())
        unsure(Trigger.SEEN, setOf(Trigger.SEEN)).let { if (it.isNotEmpty()) facts = facts.copy(seen = around.search(it)) }
        val met = wanted.filterValues { it.met(facts) }.keys
        clock = clock.checked(SystemClock.elapsedRealtime(), wanted.keys, met)
        // One that is missed for now still applies because of what was met before.
        val before = by
        by = clock.active.associateWith { id -> wanted[id]?.takeIf { id in met }?.metLeaves(facts) ?: before[id].orEmpty() }
        last = Look(System.currentTimeMillis(), met)
        DebugLog.d(TAG) { "met ${met.size} of ${wanted.size}, in force ${clock.active.size}; on Wi-Fi \"${facts.wifi?.name ?: "?"}\", networks ${facts.networks.size}, Bluetooth ${facts.connected.size}, power ${facts.charging}, offline ${facts.offline}" }
        use(clock.active)
    }

    private fun use(active: Set<String>) {
        if (active == app.store.active) return
        DebugLog.i(TAG, "policies by trigger: ${app.store.received?.triggers.orEmpty().filter { it.policyId in active }.joinToString { it.name }.ifEmpty { "none" }}")
        app.store.active = active
        changed()
    }

    private val net = object : ConnectivityManager.NetworkCallback() {
        private var last: Pair<Network?, Boolean>? = null
        private fun now(n: Network?, valid: Boolean) { if (last != n to valid) { last = n to valid; look() } }
        // Comes with every change of the signal too.
        override fun onCapabilitiesChanged(network: Network, c: NetworkCapabilities) = now(network, c.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED))
        override fun onLost(network: Network) = now(null, false)
    }

    private fun hear(on: Boolean) {
        if (on == listening) return
        listening = on
        val cm = app.getSystemService(ConnectivityManager::class.java)
        if (on) { around.listen(::look); runCatching { cm.registerDefaultNetworkCallback(net) } }
        else { around.ignore(); runCatching { cm.unregisterNetworkCallback(net) } }
    }

    @Volatile private var lastCheckAt = -TAPPED_MS

    /** Which triggers made each policy apply. */
    @Volatile var by: Map<String, List<Trigger>> = emptyMap()
        private set

    /** For the status page. */
    class Look(val at: Long, val met: Set<String>)
    @Volatile var last: Look? = null
        private set

    private companion object {
        const val TAG = "TriggerWatch"
        const val TAPPED_MS = 10_000L
    }
}
