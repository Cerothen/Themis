package io.github.cerothen.themis.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/**
 * A child's time from their other devices (GET /api/device/v1/shared-time). Limits and the bank
 * belong to the child, so every device adds these totals to its own records.
 */
@Serializable
data class SharedTime(
    /** Highest of this device's ledger entries the server holds; [SharedChild.bankSeconds] already counts them. */
    @SerialName("ledger_seq") val ledgerSeq: Long = 0,
    val children: List<SharedChild> = emptyList(),
) {
    fun child(id: String): SharedChild? = children.firstOrNull { it.childId == id }

    fun toJson(): String = json.encodeToString(serializer(), this)

    companion object {
        private val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }
        fun fromJson(text: String): SharedTime = json.decodeFromString(serializer(), text)

        /** Device id given to entries that came from other devices. */
        const val OTHER_DEVICES = "shared"
    }
}

@Serializable
data class SharedChild(
    @SerialName("child_id") val childId: String,
    @SerialName("bank_seconds") val bankSeconds: Long = 0,
    val ledger: List<SharedLedger> = emptyList(),
    val usage: List<SharedUsage> = emptyList(),
) {
    /** The other devices' window entries, as ledger entries to add to this device's own. */
    fun entries(): List<LedgerEntry> = ledger.mapNotNull { l ->
        val kind = runCatching { LedgerKind.valueOf(l.kind.uppercase()) }.getOrNull() ?: return@mapNotNull null
        LedgerEntry(kind, l.seconds.coerceAtLeast(0), l.ref, childId, SharedTime.OTHER_DEVICES, 0, l.occurredAt)
    }

    /** The other devices' foreground seconds per package on [day]. */
    fun usageOn(day: String): Map<String, Long> =
        usage.filter { it.day == day }.groupBy { it.packageName }.mapValues { (_, v) -> v.sumOf { it.seconds } }
}

@Serializable
data class SharedLedger(
    val kind: String,
    val ref: String,
    val seconds: Long,
    @SerialName("occurred_at") val occurredAt: String,
)

@Serializable
data class SharedUsage(
    val day: String,
    @SerialName("package") val packageName: String,
    val seconds: Long,
    /** Kept on the device only: already sent at this amount (the upload leaves it out, being false). */
    val sent: Boolean = false,
)

/** A limit the child went past because devices could not see each other's time (sent to the server as a warning). */
@Serializable
data class Overuse(
    @SerialName("child_id") val childId: String,
    val ref: String,
    val seconds: Long,
    /** Kept on the device only: already sent at this amount (the upload leaves it out, being false). */
    val sent: Boolean = false,
)
