package io.github.cerothen.themis.domain.questions

import kotlin.random.Random

/** One living thing in a food chain. */
data class Organism(val icon: String, val name: String)

/**
 * Food Chain (Ontario Science Gr 4 Habitats and Communities; early years: living things need
 * food): put [chain] in order from the producer to the top eater, arrows showing which way the
 * energy goes. The tray holds the chain's organisms shuffled with [decoys] from other habitats.
 */
data class FoodChainPuzzle(val habitat: String, val chain: List<Organism>, val decoys: List<Organism>, val tray: List<Organism>, val roles: Boolean) {
    fun check(order: List<Organism?>) = order == chain

    fun text(): String = "Build the $habitat food chain: who eats whom?"

    /** Grade 6 up names each place in the chain. */
    fun role(i: Int): String = when {
        i == 0 -> "producer"
        i == chain.lastIndex -> "top consumer"
        i == 1 -> "primary consumer"
        i == 2 -> "secondary consumer"
        else -> "tertiary consumer"
    }
}

object FoodChainTemplate {
    const val ID = "science.foodchain"

    private fun o(icon: String, name: String) = Organism(icon, name)

    /** Habitat to chains, each from producer to top eater. */
    internal val chains: List<Pair<String, List<List<Organism>>>> = listOf(
        "forest" to listOf(
            listOf(o("🌰", "Acorn"), o("🐿️", "Squirrel"), o("🦊", "Fox")),
            listOf(o("🌿", "Leaves"), o("🐛", "Caterpillar"), o("🐦", "Songbird"), o("🦅", "Hawk")),
            listOf(o("🌱", "Seedlings"), o("🐌", "Slug"), o("🐸", "Toad"), o("🐍", "Snake"), o("🦉", "Owl")),
        ),
        "pond" to listOf(
            listOf(o("🌱", "Algae"), o("🐟", "Minnow"), o("🦆", "Duck")),
            listOf(o("🪷", "Water plants"), o("🦟", "Mosquito larva"), o("🐸", "Frog"), o("🐢", "Snapping turtle")),
            listOf(o("🌱", "Algae"), o("🦐", "Water flea"), o("🐟", "Minnow"), o("🐠", "Bass"), o("🦅", "Osprey")),
        ),
        "ocean" to listOf(
            listOf(o("🦠", "Plankton"), o("🦐", "Krill"), o("🐋", "Blue whale")),
            listOf(o("🦠", "Plankton"), o("🐟", "Herring"), o("🦭", "Seal"), o("🦈", "Shark")),
            listOf(o("🌿", "Kelp"), o("🐌", "Sea snail"), o("🦦", "Sea otter"), o("🐋", "Orca")),
        ),
        "Arctic" to listOf(
            listOf(o("🍃", "Lichen"), o("🦌", "Caribou"), o("🐺", "Wolf")),
            listOf(o("🦠", "Plankton"), o("🐟", "Arctic cod"), o("🦭", "Ringed seal"), o("🐻‍❄️", "Polar bear")),
            listOf(o("🌾", "Grass"), o("🐹", "Lemming"), o("🦊", "Arctic fox"), o("🐻‍❄️", "Polar bear")),
        ),
        "meadow" to listOf(
            listOf(o("🥕", "Carrot"), o("🐇", "Rabbit"), o("🦊", "Fox")),
            listOf(o("🌻", "Sunflower"), o("🐝", "Bee"), o("🐦", "Swallow"), o("🦅", "Hawk")),
            listOf(o("🌾", "Grass"), o("🦗", "Grasshopper"), o("🐸", "Frog"), o("🐍", "Garter snake"), o("🦅", "Hawk")),
        ),
        "savanna" to listOf(
            listOf(o("🌾", "Grass"), o("🦓", "Zebra"), o("🦁", "Lion")),
            listOf(o("🌳", "Acacia"), o("🦒", "Giraffe"), o("🦁", "Lion")),
            listOf(o("🌾", "Grass"), o("🦗", "Locust"), o("🦎", "Lizard"), o("🐍", "Snake"), o("🦅", "Eagle")),
        ),
    )

    fun generate(grade: String, seed: Long): FoodChainPuzzle = generate(grade, Random(seed))

    internal fun generate(grade: String, r: Random): FoodChainPuzzle {
        val g = Grade.of(grade)
        val (length, decoyCount) = when (g) {
            Grade.JK -> 2 to 0
            Grade.SK -> 2 to 1
            Grade.G1, Grade.G2 -> 3 to 1
            Grade.G3 -> 3 to 2
            Grade.G4, Grade.G5 -> 4 to 2
            else -> 5 to 2
        }
        val fits = chains.flatMap { (h, cs) -> cs.map { h to it } }.filter { it.second.size >= length }
        val (habitat, full) = fits[r.nextInt(fits.size)]
        // The first links of a chain are a chain too; JK and SK get the plant and its eater.
        val chain = full.take(length)
        val names = chains.first { it.first == habitat }.second.flatten().map { it.name }.toSet()
        val decoys = chains.filter { it.first != habitat }.flatMap { it.second }.flatten()
            .filter { it.name !in names }.distinctBy { it.name }.shuffled(r).take(decoyCount)
        return FoodChainPuzzle(habitat, chain, decoys, (chain + decoys).shuffled(r), roles = g >= Grade.G6)
    }
}
