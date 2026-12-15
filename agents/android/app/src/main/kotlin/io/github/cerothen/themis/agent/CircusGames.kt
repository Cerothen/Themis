package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.ui.draw.scale
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Slider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.BoltStyle
import io.github.cerothen.themis.domain.questions.Cell
import io.github.cerothen.themis.domain.questions.LabKind
import io.github.cerothen.themis.domain.questions.PotionPuzzle
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.RunGate
import io.github.cerothen.themis.domain.questions.TimingStyle
import io.github.cerothen.themis.domain.questions.Track
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlin.math.sign

private val Good = Color(0xFF8BD17C)
private val Bad = Color(0xFFFF8A80)
private val Muted = Color(0xFFB0BEC5)
private val Panel = Color(0xFF1E2636)
private val Edge = Color(0xFF8FB8FF)
private val Red = Color(0xFFE57373)
private val Blue = Color(0xFF64B5F6)

/** Hint line shared by the circus games. */
@Composable
private fun Hint(text: String, good: Boolean) = Text(text, fontSize = 18.sp, textAlign = TextAlign.Center, color = if (good) Good else Muted)

/** Shake keyframes for a miss. */
private suspend fun Animatable<Float, *>.shakeIt() = animateTo(0f, keyframes { durationMillis = 420; -8f at 60; 8f at 140; -5f at 220; 5f at 300 })

// --- Potion & Beaker Lab ------------------------------------------------------------------

/**
 * Tap beakers to line up pours (tap a pour to take it back), press Pour, and watch the flask
 * fill pour by pour. Two liquids mix from red and blue toward purple.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PotionGame(q: Question, onResult: (String) -> Unit) {
    val p = q.potion ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    val pours = remember(q) { mutableStateListOf<Int>() }
    val level = remember(q) { Animatable(0f) }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    var pouring by remember(q) { mutableStateOf(false) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Tap or drag beakers into the big beaker to plan your pours, then Pour") }
    val cup = remember(q) { DropZone() }
    val planZone = remember(q) { DropZone() }
    var mixRed by remember(q) { mutableFloatStateOf(0f) }
    val text = rememberTextMeasurer()
    val twoLiquids = p.ratio != null
    fun liquidName(l: Int) = when {
        p.style == io.github.cerothen.themis.domain.questions.PotionStyle.PERCENT -> if (l == 0) "juice" else "water"
        twoLiquids -> if (l == 0) "red" else "blue"
        else -> ""
    }

    fun pour() {
        if (pouring || done || pours.isEmpty()) return
        val now = SystemClock.elapsedRealtime()
        if (!gate.mayRun(now)) { hint = "Steady… try again in a moment."; return }
        pouring = true
        scope.launch {
            level.snapTo(0f)
            var red = 0
            var sum = 0
            for (i in pours) {
                val b = p.beakers[i]
                sum += b.parts
                if (b.liquid == 0) red += b.parts
                mixRed = if (sum > 0) red.toFloat() / sum else 0f
                level.animateTo(sum.toFloat(), tween(320))
            }
            val outcome = p.check(pours.toList())
            val ok = outcome == PotionPuzzle.Outcome.EXACT
            val lost = gate.record(SystemClock.elapsedRealtime(), ok)
            hint = when (outcome) {
                PotionPuzzle.Outcome.EXACT -> "Perfect potion!"
                PotionPuzzle.Outcome.UNDER -> "Not enough: ${p.label(p.total(pours))} of ${p.label(p.target)}."
                PotionPuzzle.Outcome.OVER -> "Past the line: ${p.label(p.total(pours))}."
                PotionPuzzle.Outcome.OVERFLOW -> "Whoosh! It overflowed."
                PotionPuzzle.Outcome.WRONG_MIX -> "Right amount, wrong mix of ${liquidName(0)} and ${liquidName(1)}."
                PotionPuzzle.Outcome.TOO_MANY_POURS -> "Right amount, but use at most ${p.maxPours} pours."
            }
            if (ok) { done = true; burst.animateTo(1f, tween(900)); onResult("solved") }
            else {
                shake.shakeIt()
                if (lost) { done = true; onResult(pours.joinToString(",") { p.label(p.beakers[it].parts) }) }
                else { delay(500); level.animateTo(0f, tween(400)); hint += " ${3 - gate.fails} tries left." }
            }
            pouring = false
        }
    }

    BoardAndControls(board = { side ->
        Canvas(cup.modifier.size(side * 0.9f).offset { IntOffset(shake.value.roundToInt(), 0) }) {
            val w = size.width * 0.5f
            val left = (size.width - w) / 2
            val top = size.height * 0.08f
            val h = size.height * 0.84f
            val perPart = h / (p.capacity * 1.0f)
            // Liquid, then the glass and the marks over it.
            val fill = level.value.coerceAtMost(p.capacity.toFloat())
            val colour = if (twoLiquids) lerp(Blue, Red, mixRed) else Color(0xFF9575CD)
            drawRect(colour, Offset(left, top + h - fill * perPart), Size(w, fill * perPart))
            if (level.value > p.capacity) for (i in 0 until 6) drawCircle(colour, 5.dp.toPx(), Offset(left - 8.dp.toPx() - i * 3, top + i * 20.dp.toPx() * (level.value / p.capacity - 1f).coerceAtMost(1f) * 3))
            drawRoundRect(Color.White.copy(alpha = 0.85f), Offset(left, top), Size(w, h), CornerRadius(12.dp.toPx()), style = Stroke(3.dp.toPx()))
            val step = generateSequence(1) { it * 2 }.first { p.capacity / it <= 12 }
            val small = TextStyle(color = Muted, fontSize = 11.sp)
            for (k in 0..p.capacity step step) {
                val y = top + h - k * perPart
                drawLine(Color.White.copy(alpha = 0.6f), Offset(left, y), Offset(left + 12.dp.toPx(), y), 1.5.dp.toPx())
                if (p.style != io.github.cerothen.themis.domain.questions.PotionStyle.HALVES) {
                    val t = text.measure(p.label(k, p.units.getOrNull(0)?.let { "mL" }), small)
                    drawText(t, topLeft = Offset(left - t.size.width - 6.dp.toPx(), y - t.size.height / 2))
                }
            }
            val ty = top + h - p.target * perPart
            drawLine(Color(0xFFFFC857), Offset(left - 6.dp.toPx(), ty), Offset(left + w + 6.dp.toPx(), ty), 3.dp.toPx(), StrokeCap.Round, pathEffect = androidx.compose.ui.graphics.PathEffect.dashPathEffect(floatArrayOf(14f, 8f)))
            confetti(Offset(size.width / 2, ty), burst.value)
        }
    }) {
        Hint(hint, done && burst.value > 0f)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            p.beakers.forEachIndexed { i, b ->
                val tint = if (twoLiquids) (if (b.liquid == 0) Red else Blue) else Color(0xFF9575CD)
                DragChip(listOf(cup, planZone), enabled = !pouring && !done && pours.size < 30, onDrop = { if (pours.size < 30) { pours += i; true } else false }) {
                    Box(
                        Modifier.clickable(enabled = !pouring && !done && pours.size < 30) { pours += i }
                            .background(tint.copy(alpha = 0.25f), RoundedCornerShape(12.dp)).border(2.dp, tint, RoundedCornerShape(12.dp))
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                    ) { Text("🧪 " + p.label(b.parts, p.units.getOrNull(i)) + (liquidName(b.liquid).takeIf { it.isNotEmpty() }?.let { " $it" } ?: ""), fontSize = 16.sp) }
                }
            }
        }
        FlowRow(planZone.modifier, horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            if (pours.isEmpty()) Text("No pours yet", color = Color(0xFF6B7A90))
            pours.forEachIndexed { k, i ->
                Text(p.label(p.beakers[i].parts, p.units.getOrNull(i)), Modifier.clickable(enabled = !pouring && !done) { pours.removeAt(k) }
                    .background(Panel, RoundedCornerShape(8.dp)).padding(horizontal = 8.dp, vertical = 4.dp), fontSize = 14.sp)
            }
        }
        if (p.maxPours > 0) Text("${pours.size} of at most ${p.maxPours} pours", fontSize = 14.sp, color = Color(0xFF6B7A90))
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Button(onClick = { pour() }, enabled = !pouring && !done && pours.isNotEmpty()) { Text("⚗️ Pour", fontSize = 18.sp) }
            OutlinedButton(onClick = { pours.clear() }, enabled = !pouring && !done) { Text("Clear") }
        }
    }
}

// --- Traffic Timing -------------------------------------------------------------------------

/** Pick when the car leaves, press Go, and watch the lights cycle as it drives. */
@Composable
fun TimingGame(q: Question, onResult: (String) -> Unit) {
    val t = q.timing ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    var start by remember(q) { mutableFloatStateOf(1f) }
    val leave = start.roundToInt().coerceIn(1, t.maxStart)
    // Time runs smoothly: the car glides and the lights turn amber just before red.
    val clockT = remember(q) { Animatable(0f) }
    val tf = clockT.value
    val tick = tf.toInt()
    var running by remember(q) { mutableStateOf(false) }
    var done by remember(q) { mutableStateOf(false) }
    var stoppedAt by remember(q) { mutableStateOf<Int?>(null) }
    var hint by remember(q) { mutableStateOf("Pick when to leave, then Go") }
    val burst = remember(q) { Animatable(0f) }
    val text = rememberTextMeasurer()
    val end = t.signals.maxOf { it.at } + 1
    fun time(k: Int) = if (t.style == TimingStyle.CLOCK) t.clock(k) else "$k"
    // Where the car is at time tf: waiting, driving at one unit per tick, or stopped at a red light.
    fun carAt(at: Float): Float = (at - leave).coerceIn(0f, (stoppedAt ?: end).toFloat())

    fun go() {
        if (running || done) return
        if (!gate.mayRun(SystemClock.elapsedRealtime())) { hint = "Wait a moment, then try again."; return }
        running = true
        val red = t.firstRed(leave)
        stoppedAt = red?.at
        scope.launch {
            val last = leave + (red?.at ?: end)
            val perTick = (4000L / last.coerceAtLeast(1)).coerceIn(120, 450)
            clockT.snapTo(0f)
            clockT.animateTo(last.toFloat(), tween((last * perTick).toInt(), easing = LinearEasing))
            val ok = red == null
            val lost = gate.record(SystemClock.elapsedRealtime(), ok)
            hint = if (ok) "All green! Smooth drive." else "Red light at ${if (t.style == TimingStyle.RATE) "${(red!!.distance).let { if (it == it.toLong().toDouble()) it.toLong().toString() else it.toString() }} m" else "the light"} (the car got there at ${time(leave + red!!.at)})."
            if (ok) { done = true; burst.animateTo(1f, tween(900)); onResult("solved") }
            else if (lost) { done = true; onResult("$leave") }
            else hint += " ${3 - gate.fails} tries left."
            running = false
        }
    }

    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        // The question itself, on screen as well as read aloud, with the car's speed.
        Text(io.github.cerothen.themis.domain.questions.Questions.timingText(t), fontSize = 17.sp, textAlign = TextAlign.Center, color = Color.White)
        val speed = when (t.style) {
            TimingStyle.RATE -> "${t.speed.let { if (it == it.toLong().toDouble()) it.toLong().toString() else it.toString() }} m per tick"
            TimingStyle.CLOCK -> "1 block every 5 minutes"
            TimingStyle.BEATS -> "1 block per beat"
            else -> "1 block per tick"
        }
        Text("🚗 Speed: $speed", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = Color(0xFFFFC857),
            modifier = Modifier.background(Panel, RoundedCornerShape(8.dp)).padding(horizontal = 10.dp, vertical = 4.dp))
        Canvas(Modifier.fillMaxWidth().weight(1f)) {
            val y = size.height * 0.55f
            val x0 = 40.dp.toPx()
            val x1 = size.width - 30.dp.toPx()
            val px = (x1 - x0) / end
            drawRect(Color(0xFF37474F), Offset(0f, y - 22.dp.toPx()), Size(size.width, 44.dp.toPx()))
            for (k in 0..end) drawLine(Color(0x55FFFFFF), Offset(x0 + k * px, y), Offset(x0 + k * px + px * 0.5f, y), 2.dp.toPx())
            val small = TextStyle(color = Muted, fontSize = 12.sp)
            t.signals.forEach { s ->
                val x = x0 + s.at * px
                val green = s.green(tick)
                // Amber for the last part of a green that turns red next tick.
                val amber = green && !s.green(tick + 1) && tf - tick > 0.55f
                val off = Color(0xFF424242)
                drawLine(Color(0xFF90A4AE), Offset(x, y - 22.dp.toPx()), Offset(x, y - 70.dp.toPx()), 4.dp.toPx())
                drawRoundRect(Color(0xFF263238), Offset(x - 12.dp.toPx(), y - 140.dp.toPx()), Size(24.dp.toPx(), 72.dp.toPx()), CornerRadius(6.dp.toPx()))
                drawCircle(if (!green) Color(0xFFFF5252) else off, 8.dp.toPx(), Offset(x, y - 126.dp.toPx()))
                drawCircle(if (amber) Color(0xFFFFC107) else off, 8.dp.toPx(), Offset(x, y - 104.dp.toPx()))
                drawCircle(if (green && !amber) Color(0xFF69F0AE) else off, 8.dp.toPx(), Offset(x, y - 82.dp.toPx()))
                val label = when (t.style) {
                    TimingStyle.BEATS -> "green on ${s.offset}"
                    TimingStyle.CLOCK -> "green ${t.clock(s.offset)}, every ${s.period * 5} min"
                    TimingStyle.RATE -> "${s.distance.let { if (it == it.toLong().toDouble()) it.toLong().toString() else it.toString() }} m · every ${s.period}" + if (s.offset > 0) " from ${s.offset}" else ""
                    else -> "${s.at} away · every ${s.period}"
                }
                val m = text.measure(label, small)
                drawText(m, topLeft = Offset((x - m.size.width / 2).coerceIn(0f, size.width - m.size.width), y + 28.dp.toPx()))
            }
            // The car.
            val dist = carAt(tf)
            val cx = x0 + dist * px
            drawRoundRect(Color(0xFFFFC857), Offset(cx - 18.dp.toPx(), y - 12.dp.toPx()), Size(36.dp.toPx(), 22.dp.toPx()), CornerRadius(6.dp.toPx()))
            drawRoundRect(Color(0xFF90CAF9), Offset(cx + 2.dp.toPx(), y - 9.dp.toPx()), Size(12.dp.toPx(), 8.dp.toPx()), CornerRadius(2.dp.toPx()))
            // Wheels with a spoke so they visibly roll.
            val spin = dist * px / 5.dp.toPx()
            for (wx in listOf(cx - 10.dp.toPx(), cx + 10.dp.toPx())) {
                val c = Offset(wx, y + 10.dp.toPx())
                drawCircle(Color(0xFF263238), 5.dp.toPx(), c)
                drawLine(Color(0xFFB0BEC5), c, c + Offset(kotlin.math.cos(spin) * 4.dp.toPx(), kotlin.math.sin(spin) * 4.dp.toPx()), 1.5.dp.toPx())
            }
            val clock = text.measure((if (t.style == TimingStyle.CLOCK) "" else "tick ") + time(tick), TextStyle(color = Color.White, fontSize = 18.sp, fontWeight = FontWeight.Bold))
            drawText(clock, topLeft = Offset(size.width - clock.size.width - 8.dp.toPx(), 4.dp.toPx()))
            confetti(Offset(x1, y), burst.value)
        }
        Hint(hint, done && burst.value > 0f)
        Text(if (t.style == TimingStyle.CLOCK) "Leave at ${t.clock(leave)}" else "Leave on ${if (t.style == TimingStyle.BEATS) "beat" else "tick"} $leave", fontSize = 18.sp)
        Slider(start, { start = it; scope.launch { clockT.snapTo(0f) }; stoppedAt = null }, Modifier.widthIn(max = 480.dp).fillMaxWidth(), enabled = !running && !done,
            valueRange = 1f..t.maxStart.toFloat(), steps = (t.maxStart - 2).coerceAtLeast(0))
        Button(onClick = { go() }, enabled = !running && !done) { Text("🚦 Go", fontSize = 18.sp) }
    }
}

// --- Seal & Lion Podiums ----------------------------------------------------------------------

private val Animal = mapOf("seal" to "🦭", "lion" to "🦁", "elephant" to "🐘", "bear" to "🐻", "monkey" to "🐒")
private val HatColor = mapOf("red" to Color(0xFFE53935), "blue" to Color(0xFF1E88E5), "yellow" to Color(0xFFFDD835), "green" to Color(0xFF43A047), "purple" to Color(0xFF8E24AA))

/**
 * Drag a performer onto a podium (or tap it, then tap a podium). The podiums look like a real one:
 * 1st on the tallest in the middle, 2nd on the left, 3rd on the right (4th and 5th further out).
 * Show time checks every clue and lights it green or red.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun LogicGame(q: Question, onResult: (String) -> Unit) {
    val l = q.logic ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    val lineup = remember(q) { mutableStateListOf<Int?>(*arrayOfNulls(l.n)) }
    var picked by remember(q) { mutableStateOf<Int?>(null) }
    var checked by remember(q) { mutableStateOf<List<Int>?>(null) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Drag each performer onto a podium") }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    val sizeScale = Grade(q.grade) == io.github.cerothen.themis.domain.questions.Grade.JK
    val places = io.github.cerothen.themis.domain.questions.LogicPuzzle.places(l.n)
    val podiumZones = remember(q) { List(l.n) { DropZone() } }
    val trayZone = remember(q) { DropZone() }
    val zones = remember(q) { podiumZones + trayZone }

    /** Puts performer [i] on [podium], or back in the tray when [podium] is -1. */
    fun put(i: Int, podium: Int): Boolean {
        if (done) return false
        val old = lineup.indexOf(i)
        if (old >= 0) lineup[old] = null
        if (podium >= 0) lineup[podium] = i // whoever stood there goes back to the tray
        picked = null
        checked = null
        return true
    }

    @Composable
    fun Token(i: Int, selected: Boolean) {
        val pf = l.performers[i]
        val s = if (sizeScale) (36 + pf.size * 14).dp else 52.dp
        Box(Modifier.size(s).background(if (selected) Edge.copy(alpha = 0.35f) else Panel, RoundedCornerShape(50)).border(3.dp, HatColor[pf.color] ?: Edge, RoundedCornerShape(50)),
            contentAlignment = Alignment.Center) { Text(Animal[pf.kind] ?: "?", fontSize = (s.value * 0.5f).sp) }
    }

    // Dragging is done here rather than with DragChip, so the performer floats above everything
    // and the podium it would land on lights up.
    var dragI by remember(q) { mutableStateOf<Int?>(null) }
    var dragPos by remember(q) { mutableStateOf(Offset.Zero) }
    var hover by remember(q) { mutableIntStateOf(-1) }
    var rootAt by remember(q) { mutableStateOf(Offset.Zero) }
    val centers = remember(q) { mutableMapOf<Int, Offset>() }
    fun zoneAt(p: Offset) = zones.indexOfFirst { it.bounds.contains(p) }

    @Composable
    fun Draggable(i: Int) {
        Box(
            Modifier
                .onGloballyPositioned { centers[i] = it.positionInRoot() + Offset(it.size.width / 2f, it.size.height / 2f) }
                .alpha(if (dragI == i) 0.25f else 1f)
                .pointerInput(i, done) {
                    if (done) return@pointerInput
                    detectDragGestures(
                        onDragStart = { dragI = i; dragPos = centers[i] ?: Offset.Zero; hover = zoneAt(dragPos); picked = null },
                        onDragEnd = { val z = hover; if (z >= 0) put(i, if (z < l.n) z else -1); dragI = null; hover = -1 },
                        onDragCancel = { dragI = null; hover = -1 },
                    ) { change, d -> change.consume(); dragPos += d; hover = zoneAt(dragPos) }
                }
                .clickable(enabled = !done) { picked = if (picked == i) null else i },
        ) { Token(i, picked == i) }
    }

    fun show() {
        if (done || lineup.any { it == null }) return
        if (!gate.mayRun(SystemClock.elapsedRealtime())) { hint = "Think it over, then try again."; return }
        val broken = l.broken(lineup.toList())
        checked = broken
        val ok = broken.isEmpty()
        val lost = gate.record(SystemClock.elapsedRealtime(), ok)
        hint = if (ok) "Ta-da! Every clue is right." else "${broken.size} clue${if (broken.size == 1) " isn't" else "s aren't"} right yet." + if (lost) "" else " ${3 - gate.fails} tries left."
        scope.launch {
            if (ok) { done = true; burst.animateTo(1f, tween(900)); onResult("solved") }
            else { shake.shakeIt(); if (lost) { done = true; onResult(lineup.joinToString(",") { l.performers[it!!].kind }) } }
        }
    }

    Box(Modifier.fillMaxSize().onGloballyPositioned { rootAt = it.positionInRoot() }) {
    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterVertically)) {
        l.clues.indices.forEach { i ->
            val state = checked?.let { if (i in it) Bad else Good }
            Text((if (state == null) "• " else if (state == Good) "✓ " else "✗ ") + l.text(i), fontSize = 17.sp, color = state ?: Color.White, textAlign = TextAlign.Center)
        }
        Box(contentAlignment = Alignment.Center) {
            Row(Modifier.offset { IntOffset(shake.value.roundToInt(), 0) }, horizontalArrangement = Arrangement.spacedBy(4.dp), verticalAlignment = Alignment.Bottom) {
                for (podium in 0 until l.n) {
                    val place = places[podium]
                    val height = (96f * listOf(1f, 0.72f, 0.5f, 0.36f, 0.26f)[place - 1]).dp
                    val color = when (place) { 1 -> Color(0xFFFFC857); 2 -> Color(0xFFCFD8DC); 3 -> Color(0xFFD7965B); else -> Color(0xFF8FA3B8) }
                    Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = podiumZones[podium].modifier.clickable(enabled = !done) {
                        val pk = picked
                        if (pk != null) put(pk, podium) else if (lineup[podium] != null) { lineup[podium] = null; checked = null }
                    }) {
                        Box(Modifier.size(72.dp, 68.dp), contentAlignment = Alignment.BottomCenter) { lineup[podium]?.let { Draggable(it) } }
                        val lit = hover == podium
                        Box(Modifier.size(72.dp, height).background(if (lit) lerp(color, Color.White, 0.45f) else color, RoundedCornerShape(topStart = 6.dp, topEnd = 6.dp))
                            .border(if (lit) 3.dp else 0.dp, if (lit) Edge else Color.Transparent, RoundedCornerShape(topStart = 6.dp, topEnd = 6.dp)), contentAlignment = Alignment.TopCenter) {
                            Text(io.github.cerothen.themis.domain.questions.LogicPuzzle.ordinal(place), color = Color(0xFF1B2333), fontWeight = FontWeight.Bold,
                                fontSize = if (place == 1) 22.sp else 18.sp, modifier = Modifier.padding(top = 4.dp))
                        }
                    }
                }
            }
            Canvas(Modifier.size(1.dp)) { confetti(Offset.Zero, burst.value) }
        }
        FlowRow(trayZone.modifier.widthIn(min = 200.dp).border(2.dp, if (hover == l.n) Edge else Color.Transparent, RoundedCornerShape(12.dp)).padding(6.dp), horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterHorizontally)) {
            l.performers.indices.filter { it !in lineup }.forEach { i -> Draggable(i) }
        }
        Hint(hint, done && burst.value > 0f)
        Button(onClick = { show() }, enabled = !done && lineup.none { it == null }) { Text("🎪 Show time", fontSize = 18.sp) }
    }
    // The performer being dragged, drawn above everything.
    dragI?.let { i ->
        val half = with(androidx.compose.ui.platform.LocalDensity.current) { 34.dp.toPx() }
        Box(Modifier.offset { IntOffset((dragPos.x - rootAt.x - half).roundToInt(), (dragPos.y - rootAt.y - half).roundToInt()) }.size(68.dp).scale(1.15f),
            contentAlignment = Alignment.Center) { Token(i, true) }
    }
    }
}

private fun Grade(wire: String) = io.github.cerothen.themis.domain.questions.Grade.of(wire)

// --- Scaffold Bolts ---------------------------------------------------------------------------

/** Tap points to put bolts in (tap again to take one out); Tighten checks the scaffold. */
@Composable
fun BoltsGame(q: Question, onResult: (String) -> Unit) {
    val b = q.bolts ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    var placed by remember(q) { mutableStateOf(emptySet<Cell>()) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Tap where each bolt goes, then Tighten") }
    val wobble = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    val text = rememberTextMeasurer()
    val n = b.max - b.min
    val axes = b.style == BoltStyle.QUADRANT_ONE || b.style == BoltStyle.FOUR_QUADRANTS || b.style == BoltStyle.TRANSFORM

    fun tighten() {
        if (done || placed.isEmpty()) return
        if (!gate.mayRun(SystemClock.elapsedRealtime())) { hint = "Check the clues, then tighten again."; return }
        val ok = b.check(placed)
        val lost = gate.record(SystemClock.elapsedRealtime(), ok)
        val wrong = b.extra(placed).size
        val missing = b.missing(placed).size
        hint = if (ok) "Rock solid!" else listOfNotNull(wrong.takeIf { it > 0 }?.let { "$it bolt${if (it == 1) " is" else "s are"} in the wrong spot" }, missing.takeIf { it > 0 }?.let { "$it still missing" })
            .joinToString(", ") + if (lost) "." else ". ${3 - gate.fails} tries left."
        scope.launch {
            if (ok) { done = true; burst.animateTo(1f, tween(900)); onResult("solved") }
            else {
                wobble.animateTo(0f, keyframes { durationMillis = 700; 6f at 100; -6f at 250; 4f at 400; -2f at 550 })
                if (lost) { done = true; onResult(placed.joinToString(" ") { "(${it.x},${it.y})" }) }
            }
        }
    }

    BoardAndControls(board = { side ->
        Canvas(
            Modifier.size(side * 0.95f).pointerInput(q) {
                detectTapGestures { tp ->
                    if (done) return@detectTapGestures
                    val margin = size.width * 0.08f
                    val pitch = (size.width - margin * 2) / n
                    val c = Cell(((tp.x - margin) / pitch).roundToInt() + b.min, b.max - ((tp.y - margin) / pitch).roundToInt())
                    if (b.inside(c) && b.marks.none { it.second == c }) placed = if (c in placed) placed - c else placed + c
                }
            },
        ) {
            val margin = size.width * 0.08f
            val pitch = (size.width - margin * 2) / n
            fun at(c: Cell) = Offset(margin + (c.x - b.min) * pitch, margin + (b.max - c.y) * pitch)
            rotate(wobble.value, Offset(size.width / 2, size.height)) {
                for (i in 0..n) {
                    val v = margin + i * pitch
                    drawLine(Color(0xFF8D6E63), Offset(v, margin), Offset(v, size.height - margin), 4.dp.toPx())
                    drawLine(Color(0xFF8D6E63), Offset(margin, v), Offset(size.width - margin, v), 4.dp.toPx())
                }
                if (axes) {
                    val o = at(Cell(maxOf(0, b.min), maxOf(0, b.min)))
                    drawLine(Edge, Offset(o.x, margin), Offset(o.x, size.height - margin), 3.dp.toPx())
                    drawLine(Edge, Offset(margin, o.y), Offset(size.width - margin, o.y), 3.dp.toPx())
                    val small = TextStyle(color = Muted, fontSize = 11.sp)
                    for (k in b.min..b.max step (if (n > 8) 2 else 1)) {
                        drawText(text.measure("$k", small), topLeft = at(Cell(k, maxOf(0, b.min))) + Offset(-4.dp.toPx(), 6.dp.toPx()))
                        if (k != 0) drawText(text.measure("$k", small), topLeft = at(Cell(maxOf(0, b.min), k)) + Offset(-18.dp.toPx(), -7.dp.toPx()))
                    }
                }
                for ((label, c) in b.marks) {
                    val m = text.measure(label, TextStyle(color = Color(0xFFFFC857), fontSize = 22.sp, fontWeight = FontWeight.Bold))
                    drawCircle(Color(0xFF263238), 14.dp.toPx(), at(c))
                    drawText(m, topLeft = at(c) - Offset(m.size.width / 2f, m.size.height / 2f))
                }
                for (c in placed) {
                    drawCircle(if (done && burst.value > 0f) Good else Color(0xFFB0BEC5), 10.dp.toPx(), at(c))
                    drawCircle(Color(0xFF37474F), 4.dp.toPx(), at(c))
                }
            }
            confetti(Offset(size.width / 2, size.height / 2), burst.value)
        }
    }) {
        b.clues.forEach { Text(if (b.style == BoltStyle.QUADRANT_ONE || b.style == BoltStyle.FOUR_QUADRANTS) "Bolt at ${it.text}" else it.text, fontSize = 18.sp, textAlign = TextAlign.Center) }
        Hint(hint, done && burst.value > 0f)
        Text("${placed.size} of ${b.clues.size} bolts", fontSize = 14.sp, color = Color(0xFF6B7A90))
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Button(onClick = { tighten() }, enabled = !done && placed.isNotEmpty()) { Text("🔩 Tighten", fontSize = 18.sp) }
            OutlinedButton(onClick = { placed = emptySet() }, enabled = !done) { Text("Clear") }
        }
    }
}

// --- Sentence Track Switcher ----------------------------------------------------------------

/** Tap a switch to flip it; Go sends the train along the sentence. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SentenceGame(q: Question, onResult: (String) -> Unit) {
    val s = q.sentence ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    val choices = remember(q) { mutableStateListOf(*Array(s.switches.size) { 0 }) }
    var train by remember(q) { mutableIntStateOf(-1) }
    var derailed by remember(q) { mutableStateOf<Int?>(null) }
    var running by remember(q) { mutableStateOf(false) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Tap the switches, then Go") }
    val burst = remember(q) { Animatable(0f) }

    fun go() {
        if (running || done) return
        if (!gate.mayRun(SystemClock.elapsedRealtime())) { hint = "Read it again, then Go."; return }
        running = true
        derailed = null
        scope.launch {
            val wrong = s.firstWrong(choices.toList())
            var sw = 0
            for (i in s.parts.indices) {
                train = i
                delay(300)
                if (s.parts[i] is Track.Switch) { if (sw == wrong) { derailed = sw; break }; sw++ }
            }
            val ok = wrong == null
            val lost = gate.record(SystemClock.elapsedRealtime(), ok)
            hint = if (ok) "All aboard! The sentence is right." else "Derailed! Look at the switch in red." + if (lost) "" else " ${3 - gate.fails} tries left."
            if (ok) { done = true; train = s.parts.size; burst.animateTo(1f, tween(900)); onResult(s.text()) }
            else if (lost) { done = true; onResult(s.text(choices.toList())) }
            running = false
        }
    }

    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(16.dp, Alignment.CenterVertically)) {
        Text("Skill: ${s.focus}", fontSize = 14.sp, color = Color(0xFF6B7A90))
        Box(contentAlignment = Alignment.Center) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(14.dp)) {
                var k = 0
                // Long sentences (several switches in the older grades) use a smaller font and wrap word by word.
                val fs = if (s.text().length > 70) 19.sp else if (s.text().length > 45) 21.sp else 24.sp
                s.parts.forEachIndexed { i, p ->
                    if (p is Track.Words) {
                        p.text.split(' ').filter { it.isNotEmpty() }.forEachIndexed { wi, w ->
                            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                Text(if (train == i && wi == 0) "🚂" else " ", fontSize = 22.sp)
                                Text(w, fontSize = fs, modifier = Modifier.padding(vertical = 6.dp))
                            }
                        }
                        return@forEachIndexed
                    }
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Text(if (train == i) "🚂" else " ", fontSize = 22.sp)
                        when (p) {
                            is Track.Words -> {}
                            is Track.Switch -> {
                                val idx = k++
                                val c = choices[idx]
                                Text(p.options[c].ifBlank { "␣" } + " ⇅", Modifier.clickable(enabled = !running && !done) { choices[idx] = (c + 1) % p.options.size; derailed = null }
                                    .background(if (derailed == idx) Bad.copy(alpha = 0.3f) else Panel, RoundedCornerShape(10.dp))
                                    .border(2.dp, if (derailed == idx) Bad else if (done) Good else Edge, RoundedCornerShape(10.dp)).padding(horizontal = 10.dp, vertical = 6.dp),
                                    fontSize = fs, fontWeight = FontWeight.Bold)
                            }
                        }
                    }
                }
            }
            Canvas(Modifier.size(1.dp)) { confetti(Offset.Zero, burst.value) }
        }
        Hint(hint, done && burst.value > 0f)
        Button(onClick = { go() }, enabled = !running && !done) { Text("🚂 Go", fontSize = 18.sp) }
    }
}

// --- Habitat & Force Lab ----------------------------------------------------------------------

/** One lab screen per experiment: set it up, press Run, watch what happens. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun LabGame(q: Question, onResult: (String) -> Unit) {
    val l = q.lab ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    var running by remember(q) { mutableStateOf(false) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Set it up, then Run") }
    val t = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    // Controls for each kind.
    var floats by remember(q) { mutableStateOf(emptySet<Int>()) }
    var surface by remember(q) { mutableIntStateOf(l.fixedSurface ?: 1) }
    var push by remember(q) { mutableFloatStateOf(5f) }
    var closed by remember(q) { mutableStateOf(emptySet<Int>()) }
    var weight by remember(q) { mutableIntStateOf(0) }
    var at by remember(q) { mutableFloatStateOf(1f) }
    var fulcrum by remember(q) { mutableFloatStateOf(5f) }
    val text = rememberTextMeasurer()

    fun ok(): Boolean = when (l.kind) {
        LabKind.FLOAT -> l.floatOk(floats)
        LabKind.FRICTION -> l.frictionOk(surface, push.roundToInt())
        LabKind.CIRCUIT -> l.circuitOk(closed)
        LabKind.LEVER -> if (l.fulcrumMode) l.fulcrumOk(fulcrum.roundToInt()) else l.leverOk(weight, at.roundToInt())
    }

    fun run() {
        if (running || done) return
        if (!gate.mayRun(SystemClock.elapsedRealtime())) { hint = "Wait a moment, then run it again."; return }
        running = true
        scope.launch {
            t.snapTo(0f)
            t.animateTo(1f, tween(1400, easing = LinearEasing))
            val good = ok()
            val lost = gate.record(SystemClock.elapsedRealtime(), good)
            hint = if (good) "Experiment worked!" else when (l.kind) {
                LabKind.FLOAT -> "Some guesses were wrong. Watch which ones floated."
                LabKind.FRICTION -> if (l.slide(surface, push.roundToInt()) < l.zone.first) "It stopped too soon." else "It slid too far."
                LabKind.CIRCUIT -> "The wrong bulbs are lit."
                LabKind.LEVER -> "The beam tipped. It isn't balanced."
            } + if (lost) "" else " ${3 - gate.fails} tries left."
            if (good) { done = true; burst.animateTo(1f, tween(900)); onResult("solved") }
            else if (lost) { done = true; onResult("wrong") }
            else { delay(600); t.snapTo(0f) }
            running = false
        }
    }

    BoardAndControls(board = { side ->
        Canvas(Modifier.size(side * 0.95f)) {
            val w = size.width
            val h = size.height
            val label = TextStyle(color = Color.White, fontSize = 14.sp)
            when (l.kind) {
                LabKind.FLOAT -> {
                    val water = h * 0.4f
                    drawRect(Color(0xFF1565C0).copy(alpha = 0.6f), Offset(0f, water), Size(w, h - water))
                    l.things.forEachIndexed { i, th ->
                        val x = w * (i + 0.5f) / l.things.size
                        val endY = if (th.floats) water - 6.dp.toPx() else h - 24.dp.toPx()
                        val y = 30.dp.toPx() + (endY - 30.dp.toPx()) * t.value
                        drawCircle(if (i in floats) Color(0xFFFFC857) else Color(0xFFB0BEC5), 18.dp.toPx(), Offset(x, y))
                        val m = text.measure(th.name, label)
                        drawText(m, topLeft = Offset(x - m.size.width / 2, y + 20.dp.toPx()))
                    }
                }
                LabKind.FRICTION -> {
                    val len = 42f
                    val px = (w - 20.dp.toPx()) / len
                    val floorY = h * 0.6f
                    drawRect(listOf(Color(0xFFB3E5FC), Color(0xFF8D6E63), Color(0xFF7E57C2))[surface], Offset(0f, floorY), Size(w, 20.dp.toPx()))
                    drawRect(Good.copy(alpha = 0.5f), Offset(10.dp.toPx() + l.zone.first.toFloat() * px, floorY - 40.dp.toPx()), Size(((l.zone.second - l.zone.first) * px).toFloat(), 40.dp.toPx()))
                    val d = l.slide(surface, push.roundToInt()).toFloat().coerceAtMost(len)
                    val eased = 1 - (1 - t.value) * (1 - t.value)
                    drawRect(Color(0xFFFFC857), Offset(10.dp.toPx() + d * eased * px - 14.dp.toPx(), floorY - 28.dp.toPx()), Size(28.dp.toPx(), 28.dp.toPx()))
                    for (m in 0..40 step 10) drawText(text.measure("$m m", TextStyle(color = Muted, fontSize = 11.sp)), topLeft = Offset(10.dp.toPx() + m * px, floorY + 24.dp.toPx()))
                }
                LabKind.CIRCUIT -> {
                    val x0 = 40.dp.toPx(); val x1 = w - 40.dp.toPx()
                    drawRect(Color(0xFF455A64), Offset(4.dp.toPx(), h * 0.3f), Size(24.dp.toPx(), h * 0.4f))
                    drawText(text.measure("+ −", label), topLeft = Offset(6.dp.toPx(), h * 0.28f - 18.dp.toPx()))
                    l.branches.forEachIndexed { bi, br ->
                        val y = h * (bi + 1) / (l.branches.size + 1)
                        val on = t.value > 0f && br.switches.all { it in closed }
                        drawLine(if (on) Color(0xFFFFEB3B) else Color(0xFF90A4AE), Offset(x0, y), Offset(x1, y), 3.dp.toPx())
                        br.switches.forEachIndexed { si, s ->
                            val sx = x0 + (x1 - x0) * (si + 1) / (br.switches.size + 2)
                            drawText(text.measure("S${s + 1}${if (s in closed) " ●" else " ○"}", label), topLeft = Offset(sx - 12.dp.toPx(), y - 22.dp.toPx()))
                        }
                        val bulb = HatColor[br.bulb] ?: Color.White
                        drawCircle(if (on) bulb else bulb.copy(alpha = 0.2f), (if (on) 16 + 6 * t.value else 14f).dp.toPx(), Offset(x1 - 10.dp.toPx(), y))
                    }
                    drawLine(Color(0xFF90A4AE), Offset(x0, h / (l.branches.size + 1)), Offset(x0, h * l.branches.size / (l.branches.size + 1)), 3.dp.toPx())
                }
                LabKind.LEVER -> {
                    val cx = w / 2; val cy = h * 0.55f
                    val unit = w * 0.42f / 6
                    val torque = if (l.fulcrumMode) (l.load * fulcrum.roundToInt() - l.effort * (l.barLength - fulcrum.roundToInt())).toFloat()
                        else (l.load * -l.loadAt - l.weights[weight] * at.roundToInt()).toFloat()
                    val angle = -sign(torque) * minOf(18f, abs(torque) * 3f) * t.value
                    drawPath(androidx.compose.ui.graphics.Path().apply { moveTo(cx, cy); lineTo(cx - 20.dp.toPx(), cy + 40.dp.toPx()); lineTo(cx + 20.dp.toPx(), cy + 40.dp.toPx()); close() }, Color(0xFF8D6E63))
                    rotate(angle, Offset(cx, cy)) {
                        drawRoundRect(Color(0xFFB0BEC5), Offset(cx - unit * 6.5f, cy - 5.dp.toPx()), Size(unit * 13, 10.dp.toPx()), CornerRadius(5.dp.toPx()))
                        if (l.fulcrumMode) {
                            val f = fulcrum.roundToInt()
                            val scale = unit * 12 / l.barLength
                            val leftEnd = cx - f * scale; val rightEnd = cx + (l.barLength - f) * scale
                            drawRect(Color(0xFF795548), Offset(leftEnd - 20.dp.toPx(), cy - 45.dp.toPx()), Size(40.dp.toPx(), 40.dp.toPx()))
                            drawText(text.measure("${l.load} N", label), topLeft = Offset(leftEnd - 18.dp.toPx(), cy - 70.dp.toPx()))
                            drawLine(Color(0xFF80DEEA), Offset(rightEnd, cy - 60.dp.toPx()), Offset(rightEnd, cy - 8.dp.toPx()), 4.dp.toPx())
                            drawText(text.measure("${l.effort} N", label), topLeft = Offset(rightEnd - 18.dp.toPx(), cy - 84.dp.toPx()))
                        } else {
                            for (k in -6..6) drawText(text.measure("${abs(k)}", TextStyle(color = Muted, fontSize = 10.sp)), topLeft = Offset(cx + k * unit - 3.dp.toPx(), cy + 8.dp.toPx()))
                            val lx = cx + l.loadAt * unit
                            drawRect(Color(0xFF795548), Offset(lx - 16.dp.toPx(), cy - 37.dp.toPx()), Size(32.dp.toPx(), 32.dp.toPx()))
                            drawText(text.measure("${l.load} kg", label), topLeft = Offset(lx - 16.dp.toPx(), cy - 60.dp.toPx()))
                            val rx = cx + at.roundToInt() * unit
                            drawRect(Color(0xFFFFC857), Offset(rx - 14.dp.toPx(), cy - 33.dp.toPx()), Size(28.dp.toPx(), 28.dp.toPx()))
                            drawText(text.measure("${l.weights[weight]} kg", label), topLeft = Offset(rx - 14.dp.toPx(), cy - 56.dp.toPx()))
                        }
                    }
                }
            }
            confetti(Offset(w / 2, h / 2), burst.value)
        }
    }) {
        Hint(hint, done && burst.value > 0f)
        val idle = !running && !done
        when (l.kind) {
            LabKind.FLOAT -> {
                Text("Tap the things you think will float", fontSize = 16.sp)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally)) {
                    l.things.forEachIndexed { i, th -> FilterChip(i in floats, { if (idle) floats = if (i in floats) floats - i else floats + i }, { Text((if (i in floats) "🛟 " else "") + th.name) }) }
                }
            }
            LabKind.FRICTION -> {
                if (l.fixedSurface == null) FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally)) {
                    l.surfaces.forEachIndexed { i, s -> FilterChip(surface == i, { if (idle) surface = i }, { Text(s.name) }) }
                }
                Text("Push ${push.roundToInt()}", fontSize = 18.sp)
                Slider(push, { push = it }, Modifier.widthIn(max = 420.dp).fillMaxWidth(), enabled = idle, valueRange = 1f..10f, steps = 8)
            }
            LabKind.CIRCUIT -> FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally)) {
                for (s in 0 until l.switchCount) FilterChip(s in closed, { if (idle) closed = if (s in closed) closed - s else closed + s }, { Text("S${s + 1} ${if (s in closed) "closed" else "open"}") })
            }
            LabKind.LEVER -> if (l.fulcrumMode) {
                Text("Fulcrum ${fulcrum.roundToInt()} m from the load", fontSize = 18.sp)
                Slider(fulcrum, { fulcrum = it }, Modifier.widthIn(max = 420.dp).fillMaxWidth(), enabled = idle, valueRange = 1f..(l.barLength - 1).toFloat(), steps = l.barLength - 3)
            } else {
                if (l.weights.size > 1) FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally)) {
                    l.weights.forEachIndexed { i, kg -> FilterChip(weight == i, { if (idle) weight = i }, { Text("$kg kg") }) }
                }
                Text("Weight at ${at.roundToInt()} on the right", fontSize = 18.sp)
                Slider(at, { at = it }, Modifier.widthIn(max = 420.dp).fillMaxWidth(), enabled = idle, valueRange = 1f..l.arm.toFloat(), steps = l.arm - 2)
            }
        }
        Button(onClick = { run() }, enabled = !running && !done) { Text("▶ Run", fontSize = 18.sp) }
    }
}
