package io.github.cerothen.themis.domain

import kotlin.random.Random

/** The pictures a child can pick from: ids are stored, the pictures are only shown. */
object Symbols {
    val ALL: Map<String, String> = linkedMapOf(
        "star" to "⭐", "sun" to "☀️", "moon" to "🌙", "rainbow" to "🌈", "cloud" to "☁️", "snowman" to "⛄", "fire" to "🔥", "flower" to "🌸",
        "tree" to "🌳", "cactus" to "🌵", "apple" to "🍎", "banana" to "🍌", "strawberry" to "🍓", "carrot" to "🥕", "pizza" to "🍕", "cookie" to "🍪",
        "cat" to "🐱", "dog" to "🐶", "rabbit" to "🐰", "bear" to "🐻", "lion" to "🦁", "frog" to "🐸", "monkey" to "🐵", "penguin" to "🐧",
        "owl" to "🦉", "fish" to "🐟", "octopus" to "🐙", "turtle" to "🐢", "butterfly" to "🦋", "bee" to "🐝", "dinosaur" to "🦕", "unicorn" to "🦄",
        "car" to "🚗", "train" to "🚂", "rocket" to "🚀", "boat" to "⛵", "ball" to "⚽", "guitar" to "🎸", "balloon" to "🎈", "robot" to "🤖",
    )

    /** Which symbol [hash] was made from, or null. Slow (one derivation per symbol): keep the answer. */
    fun find(hash: PinHash): String? = ALL.keys.firstOrNull(hash::matches)

    /** Four symbols in random order: [own] and three others. */
    fun choices(own: String, random: Random): List<String> = ((ALL.keys - own).shuffled(random).take(3) + own).shuffled(random)
}

/** A pattern over a 3 x 3 grid, dots numbered 1 to 9 row by row, stored like "1-5-9-6". */
object DotPattern {
    const val MIN_DOTS = 4

    fun encode(dots: List<Int>): String = dots.joinToString("-")

    fun valid(dots: List<Int>): Boolean = dots.size >= MIN_DOTS && dots.all { it in 1..9 } && dots.toSet().size == dots.size

    /** [dots] with [next] added, and the dot a straight line passes over when it wasn't used yet. */
    fun extend(dots: List<Int>, next: Int): List<Int> {
        if (next in dots) return dots
        val last = dots.lastOrNull() ?: return listOf(next)
        val (r1, c1) = (last - 1) / 3 to (last - 1) % 3
        val (r2, c2) = (next - 1) / 3 to (next - 1) % 3
        val mid = if ((r1 + r2) % 2 == 0 && (c1 + c2) % 2 == 0) (r1 + r2) / 2 * 3 + (c1 + c2) / 2 + 1 else null
        return if (mid != null && mid !in dots && mid != last) dots + mid + next else dots + next
    }
}

/** What a new secret must look like. */
object SecretRules {
    fun acceptable(kind: String, secret: String): Boolean = when (kind) {
        Credential.NONE -> secret.isEmpty()
        Credential.PIN -> secret.length in 4..12 && secret.all { it in '0'..'9' }
        Credential.PASSWORD -> secret.length in 4..64
        Credential.SYMBOL -> secret in Symbols.ALL
        Credential.PATTERN -> DotPattern.valid(secret.split('-').mapNotNull { it.toIntOrNull() }) 
        else -> false
    }
}
