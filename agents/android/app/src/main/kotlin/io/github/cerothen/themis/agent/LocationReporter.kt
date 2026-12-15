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
import android.util.Log
import androidx.core.content.ContextCompat
import androidx.core.location.LocationManagerCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import java.time.Instant
import java.util.concurrent.Executors

/**
 * Sends the tablet's location to the server whenever Android already has a new fix: it listens to
 * the passive provider, which costs no battery because it only hears fixes other apps asked for.
 * It never keeps GPS on. The locate command asks once for a fresh fix ([locateNow]).
 * A fix is sent when it moved [MIN_METRES] or [MIN_GAP_MS] passed since the last one sent.
 */
class LocationReporter(private val ctx: Context, private val scope: CoroutineScope, private val client: ServerClient) {
    private val lm = ctx.getSystemService(LocationManager::class.java)
    private var lastSent: Location? = null
    private var pending: Location? = null
    private var started = false

    fun allowed(): Boolean =
        ContextCompat.checkSelfPermission(ctx, Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED ||
            ContextCompat.checkSelfPermission(ctx, Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED

    private val listener = LocationListener { offer(it, force = false) }

    @SuppressLint("MissingPermission")
    fun start() {
        if (started || !allowed()) return
        try {
            lm.requestLocationUpdates(LocationManager.PASSIVE_PROVIDER, 60_000L, 25f, listener, Looper.getMainLooper())
            started = true
            lm.getLastKnownLocation(LocationManager.PASSIVE_PROVIDER)?.let { offer(it, force = false) }
        } catch (e: Exception) {
            Log.w(TAG, "passive location unavailable", e)
        }
    }

    /** One fresh fix for the locate command; [done] gets a short note for the guardian. */
    @SuppressLint("MissingPermission")
    fun locateNow(done: (String) -> Unit) {
        if (!allowed()) { done("Location permission not granted on the tablet"); return }
        if (!LocationManagerCompat.isLocationEnabled(lm)) { done("Location is turned off on the tablet"); return }
        val provider = when {
            Build.VERSION.SDK_INT >= 31 && lm.isProviderEnabled(LocationManager.FUSED_PROVIDER) -> LocationManager.FUSED_PROVIDER
            lm.isProviderEnabled(LocationManager.NETWORK_PROVIDER) -> LocationManager.NETWORK_PROVIDER
            else -> LocationManager.GPS_PROVIDER
        }
        LocationManagerCompat.getCurrentLocation(lm, provider, null as androidx.core.os.CancellationSignal?, Executors.newSingleThreadExecutor()) { loc: Location? ->
            if (loc == null) done("No location fix right now") else { offer(loc, force = true); done("Location sent") }
        }
    }

    /** Retries a fix that could not be sent; called at check-in. */
    fun flush() { pending?.let { offer(it, force = true) } }

    private fun offer(loc: Location, force: Boolean) {
        val last = lastSent
        if (!force && last != null && loc.time <= last.time) return
        if (!force && last != null && loc.distanceTo(last) < MIN_METRES && loc.time - last.time < MIN_GAP_MS) return
        pending = loc
        scope.launch {
            try {
                client.reportLocation(loc.latitude, loc.longitude, if (loc.hasAccuracy()) loc.accuracy else null, loc.provider ?: "", Instant.ofEpochMilli(loc.time).toString())
                lastSent = loc
                if (pending === loc) pending = null
            } catch (e: Exception) {
                Log.w(TAG, "location upload failed", e)
            }
        }
    }

    companion object {
        private const val TAG = "LocationReporter"
        private const val MIN_METRES = 50f
        private const val MIN_GAP_MS = 15 * 60_000L

        /** Device Owner grants itself location so a missing tablet can be found; it can't on other tiers. */
        fun selfGrant(ctx: Context, enforcer: Enforcer) {
            if (!enforcer.isDeviceOwner) return
            val perms = listOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION) +
                if (Build.VERSION.SDK_INT >= 29) listOf(Manifest.permission.ACCESS_BACKGROUND_LOCATION) else emptyList()
            for (p in perms) runCatching { enforcer.grantSelf(p) }.onFailure { Log.w(TAG, "could not grant $p", it) }
        }
    }
}
