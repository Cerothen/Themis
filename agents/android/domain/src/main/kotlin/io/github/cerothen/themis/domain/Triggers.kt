package io.github.cerothen.themis.domain

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject

/*
 * Policies that apply only while something is met, such as being connected to the car. The server
 * sends the rules for every mix of them (Variant); the device finds out which mix holds. How it
 * works: docs/spec/rules-and-time.md, "Triggers". shared/fixtures/triggers.json tests all agents.
 */

/** A block ([op] all or any of [items]) or one thing to notice ([kind], and which by [name] and [address]). */
@Serializable
data class Trigger(val op: String = "", val items: List<Trigger> = emptyList(), val kind: String = "", val name: String = "", val address: String = "") {
    /** Whether this is met by what the device noticed. What isn't known isn't met. */
    fun met(f: Facts): Boolean = when {
        op == "all" -> items.isNotEmpty() && items.all { it.met(f) }
        op.isNotEmpty() -> items.any { it.met(f) }
        else -> when (kind) {
            CONNECTED -> f.connected.any(::fits)
            SEEN -> f.allSeen || f.seen.any(::fits) || f.connected.any(::fits)
            WIFI -> f.wifi != null && isNetwork(f.wifi)
            WIFI_SEEN -> f.allNetworks || f.networks.any(::isNetwork) || f.wifi != null && isNetwork(f.wifi)
            CHARGING -> f.charging
            NO_INTERNET -> f.offline
            else -> false
        }
    }

    /** Whether searches of these [kinds] could change the answer. */
    fun needsSearch(f: Facts, kinds: Set<String> = setOf(SEEN, WIFI_SEEN)): Boolean =
        !met(f) && met(f.copy(allSeen = SEEN in kinds, allNetworks = WIFI_SEEN in kinds))

    /** Every single trigger in it. */
    fun leaves(): List<Trigger> = if (op.isEmpty()) listOf(this) else items.flatMap { it.leaves() }

    /** Every single trigger in it that is met. */
    fun metLeaves(f: Facts): List<Trigger> = leaves().filter { it.met(f) }

    /** The address decides where both sides have one, because a name can be copied. */
    fun fits(d: Nearby): Boolean =
        if (address.isNotEmpty() && d.address.isNotEmpty()) address.equals(d.address, ignoreCase = true)
        else name.isNotBlank() && name.trim().equals(d.name.trim(), ignoreCase = true)

    /** For Wi-Fi the name has to fit, and the router too where both sides have one. */
    private fun isNetwork(n: Nearby): Boolean = n.name == name && (address.isEmpty() || n.address.isEmpty() || n.address.equals(address, ignoreCase = true))

    companion object {
        const val CONNECTED = "bluetooth_connected"
        const val SEEN = "bluetooth_seen"
        const val WIFI = "wifi"
        const val WIFI_SEEN = "wifi_seen"
        const val CHARGING = "charging"
        const val NO_INTERNET = "no_internet"
    }
}

/** A Bluetooth device or a Wi-Fi network with its router; empty is what the system doesn't tell. */
@Serializable
data class Nearby(val name: String = "", val address: String = "", val paired: Boolean = false, val connected: Boolean = false)

/** What the device notices at one moment. */
@Serializable
data class Facts(
    val connected: List<Nearby> = emptyList(),
    val seen: List<Nearby> = emptyList(),
    val wifi: Nearby? = null,
    /** The Wi-Fi networks in range, one entry for each router. */
    val networks: List<Nearby> = emptyList(),
    val charging: Boolean = false,
    val offline: Boolean = false,
    /** Stands for a search that would find everything; see [Trigger.needsSearch]. */
    val allSeen: Boolean = false,
    val allNetworks: Boolean = false,
)

@Serializable
data class BundleTrigger(val policyId: String, val name: String = "", val `when`: Trigger = Trigger())

/** The fields of [ChildRules] that are different while exactly the policies [active] apply. */
@Serializable
data class Variant(val active: List<String> = emptyList(), val set: JsonObject = JsonObject(emptyMap()))

/** The policies with triggers that matter for these rules. */
val ChildRules.triggered: Set<String> get() = variants.flatMapTo(mutableSetOf()) { it.active }

/** These rules while the policies [active] apply. */
fun ChildRules.during(active: Set<String>): ChildRules {
    val own = triggered
    val now = active.filter { it in own }.toSet()
    val v = variants.firstOrNull { it.active.toSet() == now } ?: return this
    val plain = RulesBundle.json.encodeToJsonElement(ChildRules.serializer(), copy(variants = emptyList())).jsonObject
    return RulesBundle.json.decodeFromJsonElement(ChildRules.serializer(), JsonObject(plain + v.set)).copy(variants = variants)
}

fun RulesBundle.during(active: Set<String>): RulesBundle =
    if (active.isEmpty() || triggers.isEmpty()) this else copy(noChild = noChild.during(active), children = children.map { it.during(active) })

/**
 * When to look, and which policies apply. One applies from the first hit on. It ends after
 * [MISSES] misses in a row, which come faster than the usual checks. Times are milliseconds on a
 * clock that never jumps.
 */
data class TriggerClock(val active: Set<String> = emptySet(), private val missed: Map<String, Miss> = emptyMap(), private val checkedAt: Long? = null) {
    data class Miss(val count: Int, val nextAt: Long)

    /** When the next check is due; 0 before the first. */
    val nextAt: Long get() = checkedAt?.let { minOf(it + EVERY_MS, missed.values.minOfOrNull { m -> m.nextAt } ?: Long.MAX_VALUE) } ?: 0

    /** After a check at [now] of the policies [known], of which [met] are met. Those no longer known are forgotten. */
    fun checked(now: Long, known: Set<String>, met: Set<String>): TriggerClock {
        val misses = mutableMapOf<String, Miss>()
        val on = known.filterTo(mutableSetOf()) { id ->
            if (id in met) return@filterTo true
            if (id !in active) return@filterTo false
            val m = missed[id]
            // A check in between, such as for a tapped app, doesn't bring the end closer.
            val next = if (m != null && now < m.nextAt - EARLY_MS) m else (m?.count ?: 0).plus(1).let { Miss(it, now + if (it <= SLOW_MISSES) SLOW_MS else FAST_MS) }
            if (next.count < MISSES) misses[id] = next
            next.count < MISSES
        }
        return TriggerClock(on, misses, now)
    }

    companion object {
        const val EVERY_MS = 3 * 60_000L
        const val MISSES = 7
        private const val SLOW_MISSES = 2
        private const val SLOW_MS = 30_000L
        private const val FAST_MS = 15_000L
        private const val EARLY_MS = 1_000L
        /** No internet counts only once it lasts: every device is without it for a moment when it wakes up. */
        const val OFFLINE_MS = 15_000L
    }
}
