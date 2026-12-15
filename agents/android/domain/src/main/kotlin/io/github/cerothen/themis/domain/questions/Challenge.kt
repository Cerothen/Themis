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
