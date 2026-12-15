package io.github.cerothen.themis.domain.questions

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlin.math.abs
import kotlin.random.Random

/** Number ranges for one grade, from grades.json. */
@Serializable
data class GradeBand(
    val addMax: Int,
    val subMax: Int,
    val mulMax: Int,
    val divMax: Int,
    val fracDen: Int,
    val negatives: Boolean,
    /** 0: missing addend only; 1: one-step equations; 2: two-step equations. */
    val algebra: Int,
    val patternStep: Int,
    val choices: Boolean,
)

@Serializable
private data class GradeFile(val grades: Map<String, GradeBand>)

/**
 * A generated question. [answer] is the canonical answer; when [choices] is not empty the child
 * taps one of them, otherwise types a number.
 */
data class Question(
    val type: String,
    val grade: String,
    val seed: Long,
    val prompt: String,
    val answer: String,
    val choices: List<String>,
    /** Text the device reads aloud (spelling), or null. */
    val speak: String? = null,
    /** Matching: the pairs to connect (left to right); the screen shows each side shuffled. */
    val pairs: List<Pair<String, String>> = emptyList(),
    /** Word search: rows of letters, and the words hidden in them. */
    val grid: List<String> = emptyList(),
    val hidden: List<String> = emptyList(),
    /** Scale Balancer: the equation and the weights to drag. */
    val balance: BalancePuzzle? = null,
    /** Bot Router: the grid and the blocks to program with. */
    val bot: BotPuzzle? = null,
    /** Market & Vault: the amount and the money to drag. */
    val market: MarketPuzzle? = null,
    /** Laser Mirror: the pattern and the mirror line. */
    val mirror: MirrorPuzzle? = null,
    /** Word Forge: the word (also in [speak]) and the letter tiles. */
    val forge: ForgePuzzle? = null,
    /** Matrix Lock: the pattern, the target and the moves allowed. */
    val matrix: MatrixPuzzle? = null,
    /** Map Pin: the grid and where the pin goes. */
    val map: MapPuzzle? = null,
    /** Cannon & Hoop: the field, the hoop and the controls. */
    val cannon: CannonPuzzle? = null,
    val potion: PotionPuzzle? = null,
    val timing: TimingPuzzle? = null,
    val logic: LogicPuzzle? = null,
    val bolts: BoltPuzzle? = null,
    val sentence: SentencePuzzle? = null,
    val lab: LabPuzzle? = null,
    val trace: TracePuzzle? = null,
    /** What the speaker button reads; null means the title or prompt. */
    val tts: TtsPrompt? = null,
) {
    /** Whether [input] is right. Numbers compare by value, so "07" matches "7". */
    fun check(input: String): Boolean {
        val a = input.trim().replace('−', '-')
        if (a.equals(answer, ignoreCase = true)) return true
        val n = a.toLongOrNull() ?: return false
        return n == answer.toLongOrNull()
    }
}

/**
 * Deterministic question generators: the same (type, grade, seed) always gives the same
 * question, so a disputed one can be replayed. See docs/spec/earning.md.
 */
object Questions {
    const val ARITHMETIC = "arithmetic"
    const val MISSING_NUMBER = "missing_number"
    const val PATTERNS = "patterns"
    const val FRACTIONS = "fractions"
    const val WORD_PROBLEMS = "word_problems"
    const val SPELLING = "spelling"
    const val MEASUREMENT = "measurement"
    const val SHAPES = "shapes"
    const val MATCHING = "matching"
    const val WORD_SEARCH = "word_search"
    const val BALANCE = "balance"
    const val CODING = "coding"
    const val MONEY = "money"
    const val SYMMETRY = "symmetry"
    const val WORD_FORGE = "word_forge"
    const val ROTATION = "rotation"
    const val MAP_GRID = "map_grid"
    const val CANNON = "cannon"
    const val POTION = "potion"
    const val TIMING = "timing"
    const val LOGIC = "logic"
    const val BOLTS = "bolts"
    const val SENTENCES = "sentences"
    const val LAB = "lab"
    const val TRACING = "tracing"
    val TYPES = listOf(
        ARITHMETIC, MISSING_NUMBER, PATTERNS, FRACTIONS, WORD_PROBLEMS, SPELLING, MEASUREMENT, SHAPES, MATCHING, WORD_SEARCH, BALANCE, CODING, MONEY, SYMMETRY,
        WORD_FORGE, ROTATION, MAP_GRID, CANNON, POTION, TIMING, LOGIC, BOLTS, SENTENCES, LAB, TRACING,
    )

    val grades: Map<String, GradeBand> by lazy {
        val text = Questions::class.java.getResourceAsStream("/io/github/cerothen/themis/domain/questions/grades.json")!!.bufferedReader().use { it.readText() }
        Json { ignoreUnknownKeys = true }.decodeFromString(GradeFile.serializer(), text).grades
    }

    @Serializable
    private data class WordFile(val grades: Map<String, List<String>>)

    val words: Map<String, List<String>> by lazy {
        val text = Questions::class.java.getResourceAsStream("/io/github/cerothen/themis/domain/questions/words.json")!!.bufferedReader().use { it.readText() }
        Json { ignoreUnknownKeys = true }.decodeFromString(WordFile.serializer(), text).grades
    }

    fun band(grade: String): GradeBand = grades[grade] ?: grades.getValue("1")

    /** Picks a type by [weights] (type to weight; empty means all equal) and generates a question. */
    fun next(grade: String, weights: Map<String, Int>, seed: Long, levelOf: (String) -> String = { grade }): Question {
        val pool = TYPES.map { it to (if (weights.isEmpty()) 1 else weights[it] ?: 0) }.filter { it.second > 0 }
            .ifEmpty { listOf(ARITHMETIC to 1) }
        val r = Random(seed)
        var roll = r.nextInt(pool.sumOf { it.second })
        val type = pool.first { (_, w) -> (roll < w).also { roll -= w } }.first
        // The question records the level it was played at, so a replay rebuilds it exactly.
        return generate(type, levelOf(type), r.nextLong())
    }

    fun generate(type: String, grade: String, seed: Long): Question {
        val g = band(grade)
        val r = Random(seed)
        if (type == SPELLING) return spelling(grade, seed, r)
        if (type == MATCHING) return matching(grade, g, seed, r)
        if (type == WORD_SEARCH) return wordSearch(grade, seed, r)
        if (type == BALANCE) {
            val b = BalanceTemplate.generate(grade, r)
            return Question(type, grade, seed, b.text, b.answer.toString(), emptyList(), balance = b)
        }
        if (type == CODING) {
            val b = BotRouterTemplate.generate(grade, r)
            return Question(type, grade, seed, "Program the robot to the battery (at most ${b.maxBlocks} blocks)", "solved", emptyList(), bot = b)
        }
        if (type == SYMMETRY) {
            val m = MirrorTemplate.generate(grade, r)
            return Question(type, grade, seed, "Mirror ${m.pattern.size} squares across a ${m.line.name.lowercase()} line on a ${m.size}×${m.size} grid", "solved", emptyList(), mirror = m)
        }
        if (type == WORD_FORGE) {
            val f = WordForgeTemplate.generate(grade, r)
            return Question(type, grade, seed, "Build the word you hear", f.word, emptyList(), speak = f.word, forge = f)
        }
        if (type == ROTATION) {
            val m = MatrixLockTemplate.generate(grade, r)
            return Question(type, grade, seed, "Turn and flip the pattern to match the lock (${m.minMoves} move${if (m.minMoves == 1) "" else "s"})", "solved", emptyList(), matrix = m)
        }
        if (type == MAP_GRID) {
            val m = MapPinTemplate.generate(grade, r)
            return Question(type, grade, seed, "Drop the pin on ${m.label(m.target)}", m.label(m.target), emptyList(), map = m)
        }
        if (type == CANNON) {
            val c = CannonTemplate.generate(grade, r)
            return Question(type, grade, seed, cannonText(c), "solved", emptyList(), cannon = c, tts = TtsPrompt(cannonText(c)))
        }
        if (type == POTION) {
            val p = PotionTemplate.generate(grade, r)
            return Question(type, grade, seed, potionText(p), "solved", emptyList(), potion = p, tts = TtsPrompt(potionText(p)))
        }
        if (type == TIMING) {
            val t = TimingTemplate.generate(grade, r)
            return Question(type, grade, seed, timingText(t), "solved", emptyList(), timing = t, tts = TtsPrompt(timingText(t)))
        }
        if (type == LOGIC) {
            val l = LogicTemplate.generate(grade, r)
            val rules = l.clues.indices.joinToString(" ") { l.text(it) }
            return Question(type, grade, seed, "Put the performers on the podiums. $rules", "solved", emptyList(), logic = l, tts = TtsPrompt(rules))
        }
        if (type == BOLTS) {
            val b = BoltTemplate.generate(grade, r)
            val t = b.clues.joinToString(". ") { it.text }
            return Question(type, grade, seed, "Put bolts at: $t", "solved", emptyList(), bolts = b, tts = TtsPrompt(t))
        }
        if (type == SENTENCES) {
            val s = SentenceTemplate.generate(grade, r)
            // Up to grade 1 the switch is about sounds, so the speaker reads the whole sentence.
            val early = Grade.of(grade) <= Grade.G1
            return Question(type, grade, seed, "Switch the tracks so the sentence is right (${s.focus})", s.text(), emptyList(), sentence = s,
                tts = TtsPrompt(if (early) s.text() else s.spoken))
        }
        if (type == LAB) {
            val l = LabTemplate.generate(grade, r)
            return Question(type, grade, seed, labText(l), "solved", emptyList(), lab = l, tts = TtsPrompt(labText(l)))
        }
        if (type == TRACING) {
            val t = TracerTemplate.generate(grade, r)
            val what = if (Grade.of(grade) == Grade.JK) "Trace the ${t.text} line" else "Trace ${if (t.cursive) "in cursive" else ""} ${t.text}".replace("  ", " ")
            return Question(type, grade, seed, what, "solved", emptyList(), trace = t, tts = TtsPrompt(what))
        }
        if (type == MONEY) {
            val m = MarketTemplate.generate(grade, r)
            return Question(type, grade, seed, m.text, MarketPuzzle.cents(m.target), emptyList(), market = m)
        }
        val (prompt, answer, kind) = when (type) {
            MEASUREMENT -> measurement(grade, g, r)
            SHAPES -> shape(grade, r)
            MISSING_NUMBER -> missing(g, r)
            PATTERNS -> pattern(g, r)
            FRACTIONS -> fraction(g, r)
            WORD_PROBLEMS -> word(g, r)
            else -> arithmetic(g, r)
        }
        val choices = when {
            kind == Kind.COMPARE -> listOf("<", "=", ">")
            g.choices -> numberChoices(answer.toLong(), g.negatives, r)
            else -> emptyList()
        }
        return Question(type, grade, seed, prompt, answer, choices)
    }

    private enum class Kind { NUMBER, COMPARE }
    private data class Made(val prompt: String, val answer: String, val kind: Kind = Kind.NUMBER)

    private fun Random.upTo(max: Int, min: Int = 0) = nextInt(min, maxOf(min, max) + 1)

    private fun ops(g: GradeBand) = buildList {
        add('+')
        if (g.subMax > 0) add('−')
        if (g.mulMax > 0) add('×')
        if (g.divMax > 0) add('÷')
    }

    /** Two operands and the result of [op], within the grade's ranges. */
    private fun operands(op: Char, g: GradeBand, r: Random): Triple<Long, Long, Long> = when (op) {
        '−' -> {
            val a = r.upTo(g.subMax, 1).toLong()
            val b = if (g.negatives) r.upTo(g.subMax).toLong() else r.upTo(a.toInt()).toLong()
            Triple(a, b, a - b)
        }
        '×' -> {
            // No zero factors: "x × 0 = 0" has no single answer.
            val a = r.upTo(g.mulMax, 1).toLong()
            val b = r.upTo(g.mulMax, 1).toLong()
            Triple(a, b, a * b)
        }
        '÷' -> {
            val b = r.upTo(g.divMax, 1).toLong()
            val q = r.upTo(g.divMax).toLong()
            Triple(b * q, b, q)
        }
        else -> {
            val a = r.upTo(g.addMax).toLong()
            val b = r.upTo(g.addMax - a.toInt()).toLong()
            Triple(a, b, a + b)
        }
    }

    private fun arithmetic(g: GradeBand, r: Random): Made {
        val op = ops(g).random(r)
        val (a, b, c) = operands(op, g, r)
        return Made("$a $op $b = ?", c.toString())
    }

    private fun missing(g: GradeBand, r: Random): Made = when (g.algebra) {
        0 -> {
            val (a, b, c) = operands('+', g, r)
            if (r.nextBoolean()) Made("? + $b = $c", a.toString()) else Made("$a + ? = $c", b.toString())
        }
        1 -> {
            val op = ops(g).random(r)
            val (a, b, c) = operands(op, g, r)
            Made("x $op $b = $c\nx = ?", a.toString())
        }
        else -> {
            val m = r.upTo(9, 2).toLong()
            val x = (if (g.negatives) r.upTo(20, -10) else r.upTo(20)).toLong()
            val k = r.upTo(30, 1).toLong()
            if (r.nextBoolean()) Made("${m}x + $k = ${m * x + k}\nx = ?", x.toString())
            else Made("${m}x − $k = ${m * x - k}\nx = ?", x.toString())
        }
    }

    private fun pattern(g: GradeBand, r: Random): Made {
        val step = r.upTo(g.patternStep, 1).toLong().let { if (g.negatives && r.nextBoolean()) -it else it }
        val start = r.upTo(maxOf(10, g.patternStep * 2)).toLong() + if (step < 0) abs(step) * 5 else 0
        val seq = (0 until 5).map { start + it * step }
        val hide = r.upTo(4, 2) // never the first two, so the step can be seen
        val shown = seq.mapIndexed { i, v -> if (i == hide) "?" else v.toString() }
        return Made(shown.joinToString(", "), seq[hide].toString())
    }

    private fun fraction(g: GradeBand, r: Random): Made {
        if (g.fracDen < 2) {
            // Before fractions: compare two whole numbers.
            val a = r.upTo(maxOf(g.addMax, 5)).toLong()
            val b = r.upTo(maxOf(g.addMax, 5)).toLong()
            return Made("$a  ?  $b", sign(a.compareTo(b)), Kind.COMPARE)
        }
        val d1 = r.upTo(g.fracDen, 2)
        val d2 = if (g.fracDen <= 4 || r.nextBoolean()) d1 else r.upTo(g.fracDen, 2)
        val n1 = r.upTo(d1 - 1, 1)
        val n2 = r.upTo(d2 - 1, 1)
        return Made("$n1/$d1  ?  $n2/$d2", sign((n1 * d2).compareTo(n2 * d1)), Kind.COMPARE)
    }

    private fun sign(c: Int) = when { c < 0 -> "<"; c > 0 -> ">"; else -> "=" }

    private val names = listOf("Maya", "Leo", "Aiden", "Priya", "Noah", "Zara", "Sam", "Mei", "Omar", "Chloe", "Jonah", "Ava")
    private val things = listOf("apples", "stickers", "marbles", "books", "cookies", "shells", "pencils", "cards", "blocks", "stamps")

    private fun word(g: GradeBand, r: Random): Made {
        val name = names.random(r)
        val friend = names.filter { it != name }.random(r)
        val thing = things.random(r)
        return when (ops(g).random(r)) {
            '−' -> {
                val (a, b, c) = operands('−', g.copy(negatives = false), r)
                Made("$name has $a $thing and gives $b to $friend. How many $thing does $name have left?", c.toString())
            }
            '×' -> {
                val (a, b, c) = operands('×', g, r)
                Made("$name has $a bags with $b $thing in each bag. How many $thing is that altogether?", c.toString())
            }
            '÷' -> {
                val (a, b, c) = operands('÷', g, r)
                Made("$name shares $a $thing equally among $b friends. How many $thing does each friend get?", c.toString())
            }
            else -> {
                val (a, b, c) = operands('+', g, r)
                Made("$name has $a $thing. $friend gives $name $b more. How many $thing does $name have now?", c.toString())
            }
        }
    }

    // --- Spelling --------------------------------------------------------------------------

    /** "Which spelling is right?" with three plausible misspellings; the word is read aloud. */
    /** The goal in words, read aloud by the speaker button. */
    fun cannonText(c: CannonPuzzle): String = when {
        c.coordinates -> "Launch from (${c.launch.x.toInt()}, ${c.launch.y.toInt()}) into the hoop at (${c.hoop.x.toInt()}, ${c.hoop.y.toInt()})" +
            (if (c.wind != 0.0) ", wind ${if (c.wind > 0) "pushing forward" else "blowing back"}" else "")
        c.unit > 0 -> "The basket is at ${fmt(c.hoop.x / c.unit)} on the number line. Pick the power that lands there."
        else -> "The hoop is ${c.hoop.x.toInt()} metres away and ${c.hoop.y.toInt()} metres up" +
            (if (c.wall != null) ", over the wall" else "") + (if (c.wind != 0.0) ", with wind ${if (c.wind > 0) "pushing forward" else "blowing back"}" else "")
    }

    fun potionText(p: PotionPuzzle): String {
        val t = p.label(p.target)
        return when (p.style) {
            PotionStyle.HALVES -> "Fill the flask to the line: $t"
            PotionStyle.RATIO -> "Make ${p.label(p.target)} of purple: ${p.ratio!!.first} red for every ${p.ratio.second} blue"
            PotionStyle.PERCENT -> "Make ${p.target * p.partSize} mL of drink that is ${p.ratio!!.first * 100 / p.target}% juice"
            PotionStyle.FRACTIONS -> "Fill the flask to $t" + if (p.partSize == 24) " of the way up" else if (p.target >= 4) " flasks" else " of a flask"
            else -> "Pour exactly $t" + if (p.maxPours > 0) " in at most ${p.maxPours} pours" else ""
        }
    }

    fun timingText(t: TimingPuzzle): String = when (t.style) {
        TimingStyle.BEATS -> "The light turns green on beat ${t.signals[0].offset}. When should the car go?"
        TimingStyle.SKIP -> "The light is green every ${t.signals[0].period} ticks. The car takes ${t.signals[0].at} ticks to get there. When can it leave?"
        TimingStyle.CLOCK -> "It is ${t.clock(0)}. The light at the bridge is green at ${t.clock(t.signals[0].offset)} and every ${t.signals[0].period * 5} minutes after. The drive takes ${t.signals[0].at * 5} minutes. When should you leave?"
        TimingStyle.CYCLES -> "Each light shows green every few ticks. Pick a start so the car meets every light on green."
        TimingStyle.RATE -> "The car drives ${fmt(t.speed)} metres per tick. Pick a start so it meets every light on green."
    }

    fun labText(l: LabPuzzle): String = when (l.kind) {
        LabKind.FLOAT -> "Which things will float? Tap them, then drop them in the water."
        LabKind.FRICTION -> "Push the block so it stops in the green zone" + if (l.fixedSurface != null) " on ${l.surfaces[l.fixedSurface].name}." else ". Pick the floor and how hard to push."
        LabKind.CIRCUIT -> "Close switches so only the ${l.lit.joinToString(" and ")} bulb${if (l.lit.size > 1) "s" else ""} light up."
        LabKind.LEVER -> if (l.fulcrumMode) "Lift the ${l.load} newton load with ${l.effort} newtons. Where should the fulcrum go?"
            else "Balance the ${l.load} kilogram load. Place a weight on the right side."
    }

    private fun fmt(d: Double) = if (d == d.toLong().toDouble()) d.toLong().toString() else d.toString()

    private fun spelling(grade: String, seed: Long, r: Random): Question {
        val list = words[grade] ?: words.getValue("1")
        val word = list.random(r)
        val wrong = linkedSetOf<String>()
        var tries = 0
        while (wrong.size < 3 && tries++ < 200) {
            val w = misspell(word, r)
            if (!w.equals(word, ignoreCase = true) && w.isNotEmpty()) wrong += w
        }
        var pad = 1
        while (wrong.size < 3) wrong += word + word.last().toString().repeat(pad++)
        val choices = (wrong.toList() + word).shuffled(r)
        return Question(SPELLING, grade, seed, "Which spelling is right?", word, choices, speak = word)
    }

    private const val VOWELS = "aeiou"

    private fun misspell(word: String, r: Random): String {
        val w = word
        return when (r.nextInt(6)) {
            0 -> if (w.length >= 3) { // swap two neighbours
                val i = r.nextInt(w.length - 1)
                w.substring(0, i) + w[i + 1] + w[i] + w.substring(i + 2)
            } else w + w.last()
            1 -> { // double or undouble a letter
                val dbl = (0 until w.length - 1).firstOrNull { w[it] == w[it + 1] }
                if (dbl != null) w.removeRange(dbl, dbl + 1) else { val i = r.nextInt(w.length); w.substring(0, i + 1) + w[i] + w.substring(i + 1) }
            }
            2 -> { // change a vowel
                val idx = w.indices.filter { w[it].lowercaseChar() in VOWELS }
                if (idx.isEmpty()) w + "e" else { val i = idx.random(r); w.substring(0, i) + VOWELS.filter { it != w[i].lowercaseChar() }.random(r) + w.substring(i + 1) }
            }
            3 -> if (w.length > 3) { val i = r.nextInt(1, w.length); w.removeRange(i, i + 1) } else w + "e"
            4 -> when { // common confusions
                "ie" in w -> w.replaceFirst("ie", "ei")
                "ei" in w -> w.replaceFirst("ei", "ie")
                "our" in w -> w.replaceFirst("our", "or")
                "ph" in w -> w.replaceFirst("ph", "f")
                "c" in w -> w.replaceFirst("c", "k")
                else -> w + "e"
            }
            else -> if (w.endsWith("e")) w.dropLast(1) else w + "e"
        }
    }

    // --- Measurement -------------------------------------------------------------------------

    private val facts = listOf(
        "How many days are in a week?" to 7, "How many hours are in a day?" to 24, "How many minutes are in an hour?" to 60,
        "How many months are in a year?" to 12, "How many seconds are in a minute?" to 60,
    )
    private val coins = listOf("nickel" to 5, "dime" to 10, "quarter" to 25)
    private val bigCoins = listOf("loonie" to 100, "toonie" to 200)
    private val units = listOf( // big unit, small unit, factor
        Triple("m", "cm", 100), Triple("km", "m", 1000), Triple("kg", "g", 1000), Triple("L", "mL", 1000),
        Triple("hours", "minutes", 60), Triple("minutes", "seconds", 60), Triple("cm", "mm", 10),
    )

    private fun gradeNum(grade: String) = grade.toIntOrNull() ?: 0

    private fun measurement(grade: String, g: GradeBand, r: Random): Made {
        val n = gradeNum(grade)
        val kinds = buildList {
            add("fact")
            if (n >= 1) add("money")
            if (n >= 2) add("elapsed")
            if (n >= 3) { add("convert"); add("change") }
        }
        return when (kinds.random(r)) {
            "money" -> {
                val pool = if (n >= 2) coins + bigCoins else coins
                val picked = (1..r.upTo(if (n >= 2) 5 else 3, 2)).map { pool.random(r) }
                val text = picked.groupBy { it.first }.entries.joinToString(", ") { (c, l) -> "${l.size} ${c}${if (l.size > 1) "s" else ""}" }
                Made("You have $text. How many cents is that?", picked.sumOf { it.second }.toString())
            }
            "elapsed" -> {
                val h = r.upTo(11, 1)
                val m = listOf(0, 5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55).random(r)
                val add = if (n >= 4) r.upTo(150, 5) / 5 * 5 else listOf(15, 30, 45, 60).random(r)
                val endTotal = h * 60 + m + add
                val eh = ((endTotal / 60 - 1) % 12) + 1
                val em = endTotal % 60
                Made("It is $h:${"%02d".format(m)}. How many minutes until $eh:${"%02d".format(em)}?", add.toString())
            }
            "convert" -> {
                val (big, small, f) = units.random(r)
                val k = r.upTo(if (n >= 5) 12 else 9, 1)
                if (n >= 6 && r.nextBoolean()) Made("${k * f} $small = ? $big", k.toString())
                else Made("$k $big = ? $small", (k * f).toString())
            }
            "change" -> {
                val price = r.upTo(if (n >= 5) 1995 else 495, 25) / 5 * 5
                val paid = ((price / 500) + 1) * 500
                Made("Something costs \$${price / 100}.${"%02d".format(price % 100)}. You pay with \$${paid / 100}. How many cents of change do you get?", (paid - price).toString())
            }
            else -> facts.random(r).let { (q, a) -> Made(q, a.toString()) }
        }
    }

    // --- Shapes ------------------------------------------------------------------------------

    private val polygons = listOf("triangle" to 3, "square" to 4, "rectangle" to 4, "pentagon" to 5, "hexagon" to 6, "octagon" to 8)

    private fun shape(grade: String, r: Random): Made {
        val n = gradeNum(grade)
        val kinds = buildList {
            add("sides")
            if (n >= 2) add("vertices")
            if (n >= 3) add("perimeter")
            if (n >= 4) add("area")
            if (n >= 6) add("triangle")
            if (n >= 8) add("volume")
        }
        return when (kinds.random(r)) {
            "vertices" -> polygons.random(r).let { (s, k) -> Made("How many corners (vertices) does a $s have?", k.toString()) }
            "perimeter" -> { val a = r.upTo(12, 2); val b = r.upTo(12, 2); Made("A rectangle is $a cm long and $b cm wide. What is its perimeter in cm?", (2 * (a + b)).toString()) }
            "area" -> { val a = r.upTo(12, 2); val b = r.upTo(12, 2); Made("A rectangle is $a m long and $b m wide. What is its area in square metres?", (a * b).toString()) }
            "triangle" -> { val b = r.upTo(10, 1) * 2; val h = r.upTo(12, 2); Made("A triangle has a base of $b cm and a height of $h cm. What is its area in square cm?", (b * h / 2).toString()) }
            "volume" -> { val a = r.upTo(8, 2); val b = r.upTo(8, 2); val c = r.upTo(8, 2); Made("A box is $a cm by $b cm by $c cm. What is its volume in cubic cm?", (a * b * c).toString()) }
            else -> polygons.random(r).let { (s, k) -> Made("How many sides does a $s have?", k.toString()) }
        }
    }

    // --- Matching ----------------------------------------------------------------------------

    private val numberWords = listOf("zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten")
    private val fractionDecimals = listOf("1/2" to "0.5", "1/4" to "0.25", "3/4" to "0.75", "1/5" to "0.2", "2/5" to "0.4", "1/10" to "0.1", "3/10" to "0.3", "4/5" to "0.8")

    /** Four pairs: number words for the youngest, then sums and products, then fractions and decimals. */
    private fun matching(grade: String, g: GradeBand, seed: Long, r: Random): Question {
        val n = gradeNum(grade)
        val pairs = linkedMapOf<String, String>()
        val usedAnswers = mutableSetOf<String>()
        fun add(left: String, right: String) {
            if (left !in pairs && right !in usedAnswers) { pairs[left] = right; usedAnswers += right }
        }
        var tries = 0
        while (pairs.size < 4 && tries++ < 500) {
            when {
                n == 0 -> r.upTo(10).let { add(numberWords[it], it.toString()) }
                n >= 5 && r.nextBoolean() -> fractionDecimals.random(r).let { (f, d) -> add(f, d) }
                g.mulMax > 0 && r.nextBoolean() -> { val a = r.upTo(g.mulMax, 2); val b = r.upTo(g.mulMax, 2); add("$a × $b", (a * b).toString()) }
                else -> { val a = r.upTo(g.addMax / 2, 1); val b = r.upTo(g.addMax / 2, 1); add("$a + $b", (a + b).toString()) }
            }
        }
        val list = pairs.entries.map { it.key to it.value }
        return Question(MATCHING, grade, seed, "Match each pair", list.joinToString("; ") { "${it.first} = ${it.second}" }, emptyList(), pairs = list)
    }

    // --- Word search -------------------------------------------------------------------------

    /** Hides grade words in a letter grid: right and down for the youngest, diagonals and backwards later. */
    private fun wordSearch(grade: String, seed: Long, r: Random): Question {
        val n = gradeNum(grade)
        val size = when { grade == "JK" || grade == "SK" -> 6; n <= 2 -> 7; n <= 5 -> 9; else -> 10 }
        val dirs = buildList {
            add(0 to 1); add(1 to 0)
            if (n >= 3) add(1 to 1)
            if (n >= 6) { add(0 to -1); add(-1 to 0); add(-1 to -1); add(1 to -1); add(-1 to 1) }
        }
        val count = if (n <= 2) 3 else 4
        // This grade's words first, then earlier grades' (spelling lists hold long words).
        val order = listOf("JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8")
        val upTo = order.indexOf(grade).coerceAtLeast(0)
        fun fits(w: String) = w.length in 3..(size - 2) && w.all(Char::isLetter)
        val pool = (upTo downTo 0).flatMap { i -> (words[order[i]] ?: emptyList()).filter(::fits).map { it.uppercase() }.shuffled(r) }.distinct()
        val cells = Array(size) { CharArray(size) { ' ' } }
        val hidden = mutableListOf<String>()
        for (w in pool) {
            if (hidden.size == count) break
            for (attempt in 0 until 100) {
                val (dr, dc) = dirs.random(r)
                val r0 = r.upTo(size - 1); val c0 = r.upTo(size - 1)
                val r1 = r0 + dr * (w.length - 1); val c1 = c0 + dc * (w.length - 1)
                if (r1 !in 0 until size || c1 !in 0 until size) continue
                if (w.indices.any { i -> cells[r0 + dr * i][c0 + dc * i].let { it != ' ' && it != w[i] } }) continue
                w.indices.forEach { i -> cells[r0 + dr * i][c0 + dc * i] = w[i] }
                hidden += w
                break
            }
        }
        val alphabet = "ABCDEFGHIJKLMNOPRSTUVWY"
        val rows = cells.map { row -> String(CharArray(size) { c -> row[c].takeIf { it != ' ' } ?: alphabet[r.nextInt(alphabet.length)] }) }
        return Question(WORD_SEARCH, grade, seed, "Find the hidden words", hidden.joinToString(", "), emptyList(), grid = rows, hidden = hidden)
    }

    /** The letters on a straight line (across, down or diagonal, either way) from one cell to another, or null. */
    fun lineWord(grid: List<String>, r0: Int, c0: Int, r1: Int, c1: Int): String? {
        val dr = r1 - r0; val dc = c1 - c0
        if (!(dr == 0 || dc == 0 || abs(dr) == abs(dc))) return null
        val len = maxOf(abs(dr), abs(dc)) + 1
        val sr = Integer.signum(dr); val sc = Integer.signum(dc)
        return buildString { for (i in 0 until len) append(grid.getOrNull(r0 + sr * i)?.getOrNull(c0 + sc * i) ?: return null) }
    }

    private fun numberChoices(answer: Long, negatives: Boolean, r: Random): List<String> {
        val out = linkedSetOf(answer)
        var spread = 1
        while (out.size < 4) {
            val c = answer + r.upTo(spread, -spread)
            if (negatives || c >= 0) out += c
            spread++
        }
        return out.map { it.toString() }.shuffled(r)
    }
}
