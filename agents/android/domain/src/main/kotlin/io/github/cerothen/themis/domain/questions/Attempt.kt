package io.github.cerothen.themis.domain.questions

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** One earning question answered or skipped, as uploaded to the server's learning report. */
@Serializable
data class Attempt(
    @SerialName("child_id") val childId: String,
    @SerialName("device_seq") val deviceSeq: Long,
    val type: String,
    val grade: String,
    val seed: Long,
    val prompt: String,
    val expected: String,
    val given: String = "",
    /** `correct`, `wrong` or `skipped`. */
    val outcome: String,
    @SerialName("credited_seconds") val creditedSeconds: Long = 0,
    @SerialName("answer_ms") val answerMs: Long = 0,
    @SerialName("answered_at") val answeredAt: String,
)
