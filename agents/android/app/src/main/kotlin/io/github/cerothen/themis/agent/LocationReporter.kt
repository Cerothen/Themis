package io.github.cerothen.themis.agent

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.pm.PackageManager
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.os.Build
import android.os.Looper
import androidx.core.content.ContextCompat
import androidx.core.location.LocationManagerCompat
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.Geofence
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import java.time.Instant
import java.util.concurrent.Executors
import kotlin.coroutines.resume

/**
 * Finds the device for parents. Usually it only listens to the passive provider, which costs no
 * battery because it hears fixes other apps asked for. With place alerts or a location history
 * it asks for a fix every device.location_interval_minutes. The locate command asks for one fix.
 * Places are compared here, so a place alert needs no map service.
 */
class LocationReporter(private val ctx: Context, private val app: AgentApp, private val upload: () -> Unit) {
    private val lm = ctx.getSystemService(LocationManager::class.java)
    private var lastSent: Location? = null
    /** What is listened for now: null, or the minutes between fixes (0 = passive). */
    private var listening: Int? = null

    fun allowed(): Boolean =
        ContextCompat.checkSelfPermission(ctx, Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED ||
            ContextCompat.checkSelfPermission(ctx, Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED

    private val listener = LocationListener { offer(it, force = false) }

    /** Starts, changes or stops listening to match [rules]; null stops. */
    @SuppressLint("MissingPermission")
    fun follow(rules: ChildRules?) {
        val want = when {
            rules == null || !allowed() || !rules.flag("device.location", true) -> null
            rules.places.isEmpty() && !rules.flag("device.location_history") -> 0
            else -> rules.int("device.location_interval_minutes", 15).coerceIn(1, 120)
        }
        if (want == listening) return
        DebugLog.i(TAG, "location: ${when (want) { null -> "off (allowed on the device: ${allowed()})"; 0 -> "passive"; else -> "every $want min from ${provider()}" }}")
        lm.removeUpdates(listener)
        listening = null
        if (want == null) return
        try {
            lm.requestLocationUpdates(LocationManager.PASSIVE_PROVIDER, 60_000L, 25f, listener, Looper.getMainLooper())
            if (want > 0) lm.requestLocationUpdates(provider(), want * 60_000L, 0f, listener, Looper.getMainLooper())
            listening = want
            lm.getLastKnownLocation(LocationManager.PASSIVE_PROVIDER)?.let { offer(it, force = false) }
        } catch (e: Exception) {
            DebugLog.w(TAG, "location unavailable", e)
        }
    }

    private fun provider() = when {
        Build.VERSION.SDK_INT >= 31 && lm.isProviderEnabled(LocationManager.FUSED_PROVIDER) -> LocationManager.FUSED_PROVIDER
        lm.isProviderEnabled(LocationManager.NETWORK_PROVIDER) -> LocationManager.NETWORK_PROVIDER
        else -> LocationManager.GPS_PROVIDER
    }

    /** One fresh fix for the locate command; [done] gets a short note for the parent. */
    @SuppressLint("MissingPermission")
    fun locateNow(done: (String) -> Unit) {
        if (!allowed()) { done("Location permission not granted on the device"); return }
        if (!LocationManagerCompat.isLocationEnabled(lm)) { done("Location is turned off on the device"); return }
        LocationManagerCompat.getCurrentLocation(lm, provider(), null as androidx.core.os.CancellationSignal?, worker) { loc: Location? ->
            if (loc == null) done("No location fix right now") else { offer(loc, force = true); done("Location sent") }
        }
    }

    /** A fresh fix before a check-in with the screen off, unless parents turned location off. */
    suspend fun freshFix(): String {
        if (app.enforcer.rulesNow()?.flag("device.location", true) != true) return "off"
        return withTimeoutOrNull(FIX_WAIT_MS) { suspendCancellableCoroutine { k -> locateNow { if (k.isActive) k.resume(it) } } } ?: "no fix in time"
    }

    @Synchronized
    private fun offer(loc: Location, force: Boolean) {
        val rules = app.enforcer.rulesNow() ?: return
        val last = lastSent
        val at = Instant.ofEpochMilli(loc.time).toString()
        val child = app.enforcer.childId()
        val accuracy = if (loc.hasAccuracy()) loc.accuracy.toDouble() else 0.0
        if (last == null || loc.time > last.time) {
            val (inside, crossed) = Geofence.step(rules.places, app.store.insidePlaces, loc.latitude, loc.longitude, accuracy)
            if (inside != app.store.insidePlaces) app.store.insidePlaces = inside
            for ((rule, transition) in crossed) app.store.addEvent(DeviceEvent(DeviceEvent.PLACE, child, at, placeId = rule.place.id, transition = transition))
            if (crossed.isNotEmpty()) upload()
        }
        if (!force && last != null && (loc.time <= last.time || (loc.distanceTo(last) < MIN_METRES && loc.time - last.time < MIN_GAP_MS))) return
        lastSent = loc
        app.store.addEvent(
            DeviceEvent(
                DeviceEvent.LOCATION, child, at, lat = loc.latitude, lon = loc.longitude, accuracyM = accuracy,
                history = rules.flag("device.location_history"),
            ),
        )
        if (force) upload()
    }

    companion object {
        private const val TAG = "LocationReporter"
        private val worker by lazy { Executors.newSingleThreadExecutor() }
        private const val FIX_WAIT_MS = 30_000L
        private const val MIN_METRES = 50f
        private const val MIN_GAP_MS = 15 * 60_000L

        /** Device Owner grants itself location so a missing device can be found; it can't on other tiers. */
        fun selfGrant(enforcer: Enforcer) {
            if (!enforcer.isDeviceOwner) return
            val perms = listOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION) +
                if (Build.VERSION.SDK_INT >= 29) listOf(Manifest.permission.ACCESS_BACKGROUND_LOCATION)
                else listOf(Manifest.permission.READ_EXTERNAL_STORAGE, Manifest.permission.WRITE_EXTERNAL_STORAGE)
            for (p in perms) runCatching { enforcer.grantSelf(p) }.onFailure { DebugLog.w(TAG, "could not grant $p", it) }
        }
    }
}
