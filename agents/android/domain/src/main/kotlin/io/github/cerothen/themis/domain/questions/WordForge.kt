package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/**
 * Word Forge (Ontario Language B, spelling): the tablet says [word]; the child drags letter
 * tiles into the slots to build it. [tiles] holds the word's letters plus a few decoys, shuffled.
 */
data class ForgePuzzle(val word: String, val tiles: List<Char>) {
    fun check(built: String) = built.equals(word, ignoreCase = true)
}

object WordForgeTemplate {
    const val ID = "language.forge"
    private const val DECOYS = "aeioulnrstdmcbhp"

    fun generate(grade: String, seed: Long): ForgePuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): ForgePuzzle {
        val word = (Questions.words[grade] ?: Questions.words.getValue("1")).random(r).lowercase()
        val decoys = when (CurriculumBand.of(grade)) {
            CurriculumBand.EARLY_JK_1 -> if (grade == "1") 1 else 0
            CurriculumBand.PRIMARY_2_3 -> 2
            CurriculumBand.JUNIOR_4_6 -> 2
            CurriculumBand.INTERMEDIATE_7_8 -> 3
        }
        // Decoys are letters that are easy to confuse in this word: vowels and common consonants.
        val extra = List(decoys) { DECOYS[r.nextInt(DECOYS.length)] }
        return ForgePuzzle(word, (word.toList() + extra).shuffled(r))
    }
}
