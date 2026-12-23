package io.github.cerothen.themis.agent

import android.os.SystemClock
import io.github.cerothen.themis.domain.Mode
import io.github.cerothen.themis.domain.Segment
import org.apache.commons.net.ntp.NTPUDPClient
import java.net.InetAddress
import java.time.Duration
import java.time.Instant

/**
 * Anti-lockout: what happens when the server has been out of reach for the days a parent chose.
 * RELEASED lifts every rule and offers to remove the app; LOCKED (wipe on expiry) lifts nothing
 * and offers only erasing or reconnecting. Any answer from the server ends either state.
 */
object Lockout {
    enum class State { NORMAL, RELEASED, LOCKED }

    private const val TAG = "Lockout"
    private const val NTP_EVERY_MS = 60 * 60_000L
    private var lastNtp = -NTP_EVERY_MS

    fun state(store: Store): State {
        val config = store.rules?.device?.lockout ?: return State.NORMAL
        return when {
            !store.enrolled || !store.clock.expired(config) -> State.NORMAL
            // A parent who knows the PIN paused the rules or gave time here: that holds until it ends.
            config.wipeOnExpiry && openedHere(store) -> State.NORMAL
            config.wipeOnExpiry -> State.LOCKED
            else -> State.RELEASED
        }
    }

    private fun openedHere(store: Store): Boolean {
        val now = Instant.now()
        return now.toEpochMilli() < store.pausedUntil || store.localTemp.any { it.mode != Mode.NO_ACCESS && now >= Segment.parseInstant(it.startsAt) && now < Segment.parseInstant(it.endsAt) }
    }

    fun daysLeft(store: Store): Int? = store.rules?.device?.lockout?.let(store.clock::daysLeft)

    /** Counts the silent time; after a day of silence an NTP server checks the count once an hour. */
    fun tick(store: Store) {
        val clock = store.clock
        val elapsed = SystemClock.elapsedRealtime()
        // Written to disk, so not on every tick.
        if (clock.lastElapsed in 1..elapsed && elapsed - clock.lastElapsed < 5 * 60_000L) return
        var network: Long? = null
        if (clock.silentMs > 24 * 60 * 60_000L && elapsed - lastNtp >= NTP_EVERY_MS) {
            lastNtp = elapsed
            network = store.rules?.device?.lockout?.ntpServer?.takeIf { it.isNotBlank() }?.let(::networkTime)
        }
        val before = state(store)
        store.clock = store.clock.tick(System.currentTimeMillis(), elapsed, network)
        if (state(store) != before) DebugLog.w(TAG, "anti-lockout: $before to ${state(store)}")
    }

    private fun networkTime(host: String): Long? = runCatching {
        NTPUDPClient().run {
            setDefaultTimeout(Duration.ofSeconds(5))
            try {
                val info = getTime(InetAddress.getByName(host))
                info.message.transmitTimeStamp.time
            } finally { close() }
        }
    }.onFailure { DebugLog.i(TAG, "no network time: ${it.message}") }.getOrNull()
}
