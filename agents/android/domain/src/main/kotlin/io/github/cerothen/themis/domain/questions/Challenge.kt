package io.github.cerothen.themis.domain.questions

import kotlinx.serialization.Serializable

/**
 * The four cognitive bands the earning games group JK to grade 8 into. A band picks which
 * templates and mechanics are offered; number ranges still come per grade from grades.json.
 */
enum class CurriculumBand(val grades: List<String>) {
    EARLY_JK_1(listOf("JK", "SK", "1")),
    PRIMARY_2_3(listOf("2", "3")),
    JUNIOR_4_6(listOf("4", "5", "6")),
    INTERMEDIATE_7_8(listOf("7", "8"));

    companion object {
        fun of(grade: String): CurriculumBand = entries.firstOrNull { grade in it.grades } ?: EARLY_JK_1
    }
}

/**
 * Everything needed to rebuild a puzzle exactly: the template, the child's grade and the seed.
 * Stored with every attempt; the parent console replays a disputed one from these three values.
 * Templates draw only from `kotlin.random.Random(seed)`, whose sequence Kotlin keeps stable
 * across platforms, so a Kotlin Multiplatform build gives the same puzzle on iOS or desktop.
 */
@Serializable
data class SeededChallenge(val templateId: String, val grade: String, val seed: Long) {
    val band: CurriculumBand get() = CurriculumBand.of(grade)
}

/**
 * The ten school grades, one level each. [wire] is the value stored on the server and in the
 * rules bundle ("JK", "SK", "1" to "8"). Templates scale per grade; [band] groups them only for
 * the curriculum matrix in docs/spec/earning.md.
 */
enum class Grade(val wire: String) {
    JK("JK"), SK("SK"), G1("1"), G2("2"), G3("3"), G4("4"), G5("5"), G6("6"), G7("7"), G8("8");

    val band: CurriculumBand get() = CurriculumBand.of(wire)

    companion object {
        fun of(wire: String): Grade = entries.firstOrNull { it.wire == wire } ?: G1
    }
}

/**
 * What the speaker button reads. [enabled] is false for reading-comprehension passages, where
 * reading is the skill being practised; the child's read-aloud setting decides the rest.
 */
data class TtsPrompt(val text: String, val enabled: Boolean = true)

/** How a game may use the screen. */
enum class ViewportPolicy {
    /** Everything fits on one screen; nothing scrolls. Every drag, trace and slider game. */
    SINGLE_SCREEN,
    /** Grade 4 to 8 reading passages only: the text may scroll, with a bottom scrim and a "Scroll for more" badge. */
    SCROLL_WITH_SCRIM,
}

/** A parent asking to see a disputed question again: rebuilt exactly from these three values. */
@Serializable
data class ReplayRequest(val templateId: String, val grade: String, val seed: Long) {
    fun challenge() = SeededChallenge(templateId, grade, seed)
}

/**
 * Speech to text, for answering out loud later. Not used yet: the app plugs in [NoSpeechInput].
 * An implementation must work offline (on-device recognition only) and is off by default.
 */
interface SpeechInputProvider {
    val available: Boolean

    /** Listens once and returns what was heard, or null when nothing was understood. */
    suspend fun listen(prompt: String): String?
}

object NoSpeechInput : SpeechInputProvider {
    override val available = false
    override suspend fun listen(prompt: String): String? = null
}
