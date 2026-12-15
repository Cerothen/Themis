package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** A piece of a sentence: fixed text, or a track switch with options and the right one. */
sealed class Track {
    data class Words(val text: String) : Track()
    data class Switch(val options: List<String>, val answer: Int) : Track()
}

/**
 * Sentence Track Switcher (Set → Run → Observe; Ontario Language B and C: punctuation, tense,
 * homophones, conjunctions, word choice): flip each switch, press Go, and the train rides the
 * sentence. It derails at the first wrong switch. [focus] names the skill for the parent report.
 */
data class SentencePuzzle(val parts: List<Track>, val focus: String) {
    val switches get() = parts.filterIsInstance<Track.Switch>()

    fun check(choices: List<Int>) = choices.size == switches.size && switches.zip(choices).all { (s, c) -> s.answer == c }

    /** Index (among switches) of the first wrong choice, or null. */
    fun firstWrong(choices: List<Int>) = switches.indices.firstOrNull { choices.getOrNull(it) != switches[it].answer }

    /** The sentence with [choices] (or the right answers when null). */
    fun text(choices: List<Int>? = null): String {
        var k = 0
        return parts.joinToString("") { p ->
            when (p) {
                is Track.Words -> p.text
                is Track.Switch -> p.options[choices?.getOrNull(k) ?: p.answer].also { k++ }
            }
        }
    }

    /** What the speaker reads: the sentence with a pause at each switch. */
    val spoken: String get() = parts.joinToString("") { if (it is Track.Words) it.text else " … " }

    companion object {
        /** Parses "I [see|sea] a dog[.|?]": the first option in brackets is right. */
        fun parse(template: String, focus: String, r: Random): SentencePuzzle {
            val parts = mutableListOf<Track>()
            val re = Regex("\\[([^\\]]+)]")
            var last = 0
            for (m in re.findAll(template)) {
                if (m.range.first > last) parts += Track.Words(template.substring(last, m.range.first))
                val opts = m.groupValues[1].split('|')
                val shuffled = opts.shuffled(r)
                parts += Track.Switch(shuffled, shuffled.indexOf(opts[0]))
                last = m.range.last + 1
            }
            if (last < template.length) parts += Track.Words(template.substring(last))
            return SentencePuzzle(parts, focus)
        }
    }
}

object SentenceTemplate {
    const val ID = "language.tracks"

    /** Per grade: (skill, sentences). The first option in each [a|b] is the right one. */
    private val BANK: Map<Grade, Pair<String, List<String>>> = mapOf(
        Grade.JK to ("sounds and words" to listOf("The [cat|bat] says meow.", "A [dog|log] can bark.", "The [sun|bun] is hot.", "I see a [fish|dish] swim.", "The [bee|tree] can buzz.", "A [cow|bow] says moo.")),
        Grade.SK to ("sight words" to listOf("I [can|cat] run.", "We [see|sea] the moon.", "The ball [is|it] red.", "I [like|lick] my bike.", "[He|Me] has a hat.", "Look [at|an] the bird.")),
        Grade.G1 to ("end punctuation and naming words" to listOf("Can you help me[?|.]", "The dog ran fast[.|?]", "Watch out[!|?]", "My [mom|run] reads a book.", "The [frog|jump] sat on a log.", "Where is my hat[?|!]", "We [play|ball] at recess.")),
        Grade.G2 to ("past tense and compound words" to listOf("Yesterday we [walked|walk] to the park.", "Last night I [saw|see] a star.", "She [went|goed] to the store.", "We played [football|foot ball] at lunch.", "He [jumped|jumps] over the puddle yesterday.", "They [ate|eated] pizza last week.")),
        Grade.G3 to ("homophones and quotation marks" to listOf("[Their|There|They're] dog is friendly.", "I want to go [too|to|two].", "[It's|Its] raining outside.", "The bird flapped [its|it's] wings.", "We ate [two|too|to] apples.", "Mom said[, \"|. ]Time for bed.\"", "[They're|Their|There] going to the beach.")),
        Grade.G4 to ("prepositions and synonyms" to listOf("The cat hid [under|over] the bed so no one could see it.", "A synonym for happy is [glad|sad].", "We walked [across|into] the bridge.", "An antonym for ancient is [modern|old].", "The book is [on|in] the table, not in the bag.", "Put the milk [in|on] the fridge.", "The kitten crept [beneath|between|beside] the porch [because|but|or] it was scared of the thunder.", "A synonym for enormous is [huge|tiny|quick], and an antonym is [small|giant|loud].", "We hiked [through|under|across] the forest [until|unless|because] the sun went down.")),
        Grade.G5 to ("conjunctions and complex sentences" to listOf("I stayed inside [because|although] it was raining.", "[Although|Because] she was tired, she finished the race.", "You can have juice [or|but] milk.", "We waited [until|unless] the bus arrived.", "He studied hard[, so|, but] he passed the test.", "[When|Unless] the bell rings, line up.", "[Although|Because|Since] the trail was muddy, we kept hiking [until|unless|so] we reached the lake.", "You may bring a sandwich [or|nor|so] a salad[, but|; and|, because] not both.", "[When|Unless|Although] the alarm rings, everyone walks [calmly|calm|calmer] to the door.")),
        Grade.G6 to ("active and passive voice, commas" to listOf("The ball [was kicked|kicked] by Sam.", "The cake [was eaten|ate] by the guests.", "Sam [kicked|was kicked] the ball.", "After lunch[,|;] we went outside.", "The letter [was written|wrote] by my aunt.", "My sister, who loves soccer[,|;] scored twice.", "The mural [was painted|painted|was painting] by the grade six class[,|;|:] and it [was unveiled|unveiled|unveiling] on Friday.", "After the game[,|;|:] the players, who were exhausted[,|;|.] [went|gone|goes] home.", "The trophy [was won|won|winning] by our team, [which|who|whom] trained all winter.")),
        Grade.G7 to ("clauses and semicolons" to listOf("I wanted to go[;|,] however, it was late.", "The storm was strong[;|,] trees fell everywhere.", "She studied hard[, and|; and] she passed.", "We have three stops[:|;] Ottawa, Montreal and Quebec City.", "He was tired[;|,] nevertheless, he kept going.", "Bring a jacket[; it's|, its] cold outside.", "The forecast called for snow[;|,|:] [however,|but,|and] the roads stayed clear.", "We packed three things[:|;|,] a map, a compass[,|;|:] and a flashlight.", "Heat travels by conduction[;|,|:] [therefore,|but,|or] the spoon in the soup got hot.")),
        Grade.G8 to ("commonly confused words and tone" to listOf("The rain did not [affect|effect] the game.", "There were [fewer|less] people than last year.", "Whose turn is it? It's [your|you're] turn.", "Her calm voice had a soothing [effect|affect].", "\"Great, another flat tire,\" he said [sarcastically|happily].", "The team [complemented|complimented] each other's skills perfectly.", "Please [lie|lay] down and rest.", "Fewer students [than|then|that] expected attended, which did not [affect|effect|infect] the vote.", "\"What a lovely day,\" she muttered [sarcastically|cheerfully|quietly] as the rain [poured|pored|pawed] down.", "The [principal|principle|principled] reminded us that [it's|its|its'] important to [accept|except|expect] feedback.")),
    )

    fun generate(grade: String, seed: Long): SentencePuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): SentencePuzzle {
        val g = Grade.of(grade)
        val (focus, list) = BANK.getValue(g)
        // From grade 4, most puzzles are longer sentences with several switches and three choices each.
        val long = list.filter { it.count { c -> c == '[' } >= 2 }
        val pick = if (g >= Grade.G4 && long.isNotEmpty() && r.nextInt(4) != 0) long.random(r) else list.random(r)
        return SentencePuzzle.parse(pick, focus, r)
    }

    /** Every sentence, for tests. */
    internal val all: List<Pair<Grade, String>> get() = BANK.flatMap { (g, v) -> v.second.map { g to it } }
}
