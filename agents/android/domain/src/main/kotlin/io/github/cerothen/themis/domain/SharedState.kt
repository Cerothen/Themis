package io.github.cerothen.themis.domain

import kotlinx.serialization.Serializable

/**
 * What the server knows about this device's children from all their devices
 * (GET /api/device/v1/shared). Limits and the bank belong to the child, so every device adds
 * these totals to its own records.
 */
@Serializable
data class SharedState(
    /** Highest of this device's ledger entries the server holds; [SharedChild.bankSeconds] counts them. */
    val ledgerSeq: Long = 0,
    /** Names of the other devices, by id. */
    val devices: Map<String, String> = emptyMap(),
    val children: List<SharedChild> = emptyList(),
) {
    fun child(id: String): SharedChild? = children.firstOrNull { it.childId == id }

    fun toJson(): String = RulesBundle.json.encodeToString(serializer(), this)

    companion object {
        fun fromJson(text: String): SharedState = RulesBundle.json.decodeFromString(serializer(), text)
    }
}

@Serializable
data class SharedChild(
    val childId: String,
    val bankSeconds: Long = 0,
    val ledger: List<SharedLedger> = emptyList(),
    val usage: List<SharedUsage> = emptyList(),
    val chores: List<ChoreStatus> = emptyList(),
    val request: RequestStatus? = null,
    val windows: List<SharedWindow> = emptyList(),
) {
    /** The other devices' and parents' changes, as ledger entries to add to this device's own. */
    val entries: List<LedgerEntry> by lazy { ledger.mapNotNull { l ->
        val kind = runCatching { LedgerKind.valueOf(l.kind.uppercase()) }.getOrNull() ?: return@mapNotNull null
        LedgerEntry(kind, l.seconds.coerceAtLeast(0), l.ref, childId, 0, l.at)
    } }

    /** Windows that the rules here may not list: of earlier days, and of the child's other devices. */
    val known: List<TimeWindow> by lazy { windows.map { TimeWindow(it.ref, Segment.parseInstant(it.start), Segment.parseInstant(it.end), it.mode, it.limitMinutes * 60L, stopped = it.stopped) } }

    /** The other devices' foreground seconds per package on [day]. */
    fun usageOn(day: String): Map<String, Long> =
        usage.filter { it.day == day }.groupBy { it.packageName }.mapValues { (_, v) -> v.sumOf { it.seconds } }

    /** Seconds on [day] per other device, in the apps that are [shown]. */
    fun devicesOn(day: String, shown: (String) -> Boolean): Map<String, Long> =
        usage.filter { it.day == day && shown(it.packageName) }.groupBy { it.deviceId }.mapValues { (_, v) -> v.sumOf { it.seconds } }
}

@Serializable
data class SharedLedger(val kind: String, val ref: String, val seconds: Long, val at: String)

/** [stopped] is a temporary window that ended early. */
@Serializable
data class SharedWindow(val ref: String, val start: String, val end: String, val mode: Mode, val limitMinutes: Int = 0, val stopped: Boolean = false)

@Serializable
data class SharedUsage(
    val day: String,
    @kotlinx.serialization.SerialName("package") val packageName: String,
    val seconds: Long,
    val deviceId: String = "",
    /** The app is part of the system there, such as its home screen. */
    val system: Boolean = false,
)

/** [status] is pending, approved or denied. */
@Serializable
data class ChoreStatus(val choreId: String, val day: String, val status: String)

@Serializable
data class RequestStatus(val id: String, val minutes: Int, val status: String, val grantedMinutes: Int = 0, val createdAt: String = "")
