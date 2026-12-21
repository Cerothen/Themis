package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** Something that happened on the device, uploaded with POST /api/device/v1/events. */
@Serializable
data class DeviceEvent(
    val type: String,
    val childId: String? = null,
    /** RFC 3339. */
    val at: String? = null,
    val day: String? = null,
    /** The device's own number, so repeated uploads are ignored. */
    val seq: Long? = null,
    @SerialName("package") val packageName: String? = null,
    val label: String? = null,
    val seconds: Long? = null,
    val domain: String? = null,
    val app: String? = null,
    val queries: Long? = null,
    val blocked: Long? = null,
    val url: String? = null,
    val browser: String? = null,
    val number: String? = null,
    val direction: String? = null,
    val durationS: Long? = null,
    val emergency: Boolean? = null,
    val question: String? = null,
    val grade: String? = null,
    val seed: Long? = null,
    val prompt: String? = null,
    val expected: String? = null,
    val given: String? = null,
    val outcome: String? = null,
    val arcade: Boolean? = null,
    val creditedSeconds: Long? = null,
    val answerMs: Long? = null,
    val minutes: Int? = null,
    val reason: String? = null,
    val choreId: String? = null,
    val lat: Double? = null,
    val lon: Double? = null,
    val accuracyM: Double? = null,
    val history: Boolean? = null,
    val placeId: String? = null,
    val transition: String? = null,
) {
    companion object {
        const val USAGE = "usage"
        const val DNS = "dns"
        const val WEB = "web"
        const val CALL = "call"
        const val ATTEMPT = "attempt"
        const val TIME_REQUEST = "time_request"
        const val CHORE_DONE = "chore_done"
        const val APP_REQUEST = "app_request"
        const val OVERUSE = "overuse"
        const val LOCATION = "location"
        const val PLACE = "place"
        const val SERVER_UNTRUSTED = "server_untrusted"
    }
}

/** Whether the device is inside each place, to tell arriving from leaving. */
object Geofence {
    private const val EARTH_M = 6_371_000.0

    fun distanceM(lat1: Double, lon1: Double, lat2: Double, lon2: Double): Double {
        val dLat = Math.toRadians(lat2 - lat1)
        val dLon = Math.toRadians(lon2 - lon1)
        val a = Math.sin(dLat / 2).let { it * it } + Math.cos(Math.toRadians(lat1)) * Math.cos(Math.toRadians(lat2)) * Math.sin(dLon / 2).let { it * it }
        return 2 * EARTH_M * Math.asin(Math.min(1.0, Math.sqrt(a)))
    }

    /**
     * New inside/outside state after a fix. Near the edge (within the fix's accuracy) the old
     * state stays, so a wandering fix doesn't cause a string of alerts. A place seen for the
     * first time only records where the device is.
     */
    fun step(places: List<PlaceRule>, inside: Map<String, Boolean>, lat: Double, lon: Double, accuracyM: Double): Pair<Map<String, Boolean>, List<Pair<PlaceRule, String>>> {
        val next = linkedMapOf<String, Boolean>()
        val events = mutableListOf<Pair<PlaceRule, String>>()
        for (r in places) {
            val d = distanceM(lat, lon, r.place.lat, r.place.lon)
            val before = inside[r.place.id]
            val margin = accuracyM.coerceIn(0.0, r.place.radiusM / 2.0)
            val now = when {
                d <= r.place.radiusM - margin -> true
                d >= r.place.radiusM + margin -> false
                else -> before ?: (d <= r.place.radiusM)
            }
            next[r.place.id] = now
            val t = if (now) "arrive" else "leave"
            if (before != null && before != now && (r.action == t || r.action == "both")) events += r to t
        }
        return next to events
    }
}
