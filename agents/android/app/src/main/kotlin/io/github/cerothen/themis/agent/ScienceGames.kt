package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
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
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.BarGoal
import io.github.cerothen.themis.domain.questions.Placement
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.RunGate
import io.github.cerothen.themis.domain.questions.Tangram
import io.github.cerothen.themis.domain.questions.Wires
import kotlinx.coroutines.launch
import kotlin.math.ceil
import kotlin.math.roundToInt

private val Good = Color(0xFF8BD17C)
private val Bad = Color(0xFFFF8A80)
private val Muted = Color(0xFFB0BEC5)
private val Panel = Color(0xFF1E2636)
private val Edge = Color(0xFF8FB8FF)
private val BarColors = listOf(Color(0xFF64B5F6), Color(0xFFFFB74D), Color(0xFF81C784), Color(0xFFBA68C8), Color(0xFFF06292))

@Composable
private fun Hint(text: String, good: Boolean) = Text(text, fontSize = 18.sp, textAlign = TextAlign.Center, color = if (good) Good else Muted)

private suspend fun Animatable<Float, *>.shakeIt() = animateTo(0f, keyframes { durationMillis = 420; -8f at 60; 8f at 140; -5f at 220; 5f at 300 })

// --- Data Bars --------------------------------------------------------------------------------

/** Drag (or tap) each free bar to its height; Check compares with the table or the mean/median goal. */
@Composable
fun DataBarsGame(q: Question, onResult: (String) -> Unit) {
    val b = q.bars ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    val text = rememberTextMeasurer()
    val h = remember(q) { mutableStateListOf<Int>().apply { addAll(b.start) } }
    var wrong by remember(q) { mutableStateOf(emptySet<Int>()) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf(if (b.goal == BarGoal.MATCH) "Drag each bar up to its number" else "Drag the last bar, then Check") }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    val n = b.labels.size
    val lines = b.max / b.step
    val every = ceil(lines / 10.0).toInt().coerceAtLeast(1)
    val showValues = b.goal != BarGoal.MATCH

    class Geo(w: Float, hgt: Float) {
        val left = w * 0.13f
        val top = hgt * 0.05f
        val bottom = hgt * 0.84f
        val col = (w - left - w * 0.02f) / n
        fun y(v: Int) = bottom - (bottom - top) * v / b.max
        fun value(py: Float): Int = (((bottom - py) / (bottom - top) * b.max / b.step).roundToInt() * b.step).coerceIn(0, b.max)
        fun bar(px: Float): Int? = ((px - left) / col).toInt().takeIf { px >= left && it in 0 until n }
    }

    fun set(px: Float, py: Float, w: Float, hgt: Float) {
        if (done) return
        val g = Geo(w, hgt)
        val i = g.bar(px) ?: return
        if (b.fixed[i]) return
        h[i] = g.value(py)
        wrong = wrong - i
    }

    fun check() {
        if (done) return
        if (!gate.mayRun(SystemClock.elapsedRealtime())) { hint = "Look again, then Check."; return }
        val ok = b.check(h.toList())
        val lost = gate.record(SystemClock.elapsedRealtime(), ok)
        if (!ok) wrong = if (b.goal == BarGoal.MATCH) h.indices.filter { h[it] != b.target[it] }.toSet() else setOf(n - 1)
        val left = if (lost) "." else ". ${3 - gate.fails} tries left."
        hint = when {
            ok -> "Great graph!"
            b.goal == BarGoal.MATCH -> "${wrong.size} bar${if (wrong.size == 1) " is" else "s are"} not right yet$left"
            b.goal == BarGoal.MEAN -> "The mean is now ${Calc.mean(h)}$left"
            else -> "The median is now ${h.sorted()[n / 2]}$left"
        }
        scope.launch {
            if (ok) { done = true; burst.animateTo(1f, tween(900)); onResult(q.answer) }
            else { shake.shakeIt(); if (lost) { done = true; onResult(b.labels.indices.joinToString(", ") { "${b.labels[it]} ${h[it]}" }) } }
        }
    }

    BoardAndControls(board = { side ->
        Canvas(
            Modifier.size(side * 0.95f).offset { IntOffset(shake.value.roundToInt(), 0) }
                .pointerInput(q) { detectTapGestures { set(it.x, it.y, size.width.toFloat(), size.height.toFloat()) } }
                .pointerInput(q) {
                    detectDragGestures(onDragStart = { set(it.x, it.y, size.width.toFloat(), size.height.toFloat()) }) { c, _ ->
                        set(c.position.x, c.position.y, size.width.toFloat(), size.height.toFloat())
                    }
                },
        ) {
            val g = Geo(size.width, size.height)
            val small = TextStyle(color = Muted, fontSize = 12.sp)
            drawRoundRect(Panel, Offset(g.left, g.top), Size(size.width - g.left, g.bottom - g.top), CornerRadius(8.dp.toPx()))
            for (k in 0..lines) {
                val v = k * b.step
                val y = g.y(v)
                drawLine(if (k % every == 0) Color(0xFF3A4A66) else Color(0xFF263048), Offset(g.left, y), Offset(size.width, y), 1.dp.toPx())
                if (k % every == 0) {
                    val t = text.measure("$v", small)
                    drawText(t, topLeft = Offset(g.left - t.size.width - 6.dp.toPx(), y - t.size.height / 2))
                }
            }
            for (i in 0 until n) {
                val cx = g.left + g.col * (i + 0.5f)
                val bw = g.col * 0.6f
                val color = when {
                    i in wrong -> Bad
                    b.fixed[i] -> BarColors[i % BarColors.size].copy(alpha = 0.55f)
                    else -> BarColors[i % BarColors.size]
                }
                val top = g.y(h[i])
                if (h[i] > 0) drawRoundRect(color, Offset(cx - bw / 2, top), Size(bw, g.bottom - top), CornerRadius(4.dp.toPx()))
                if (!b.fixed[i] && !done) drawLine(Color.White.copy(alpha = 0.8f), Offset(cx - bw / 2, top), Offset(cx + bw / 2, top), 3.dp.toPx(), StrokeCap.Round)
                if (showValues) {
                    val t = text.measure("${h[i]}", TextStyle(color = Color.White, fontSize = 14.sp))
                    drawText(t, topLeft = Offset(cx - t.size.width / 2, top - t.size.height - 2.dp.toPx()))
                }
                val icon = text.measure(b.icons[i], TextStyle(fontSize = 22.sp))
                drawText(icon, topLeft = Offset(cx - icon.size.width / 2, g.bottom + 4.dp.toPx()))
                val name = text.measure(b.labels[i], TextStyle(color = Muted, fontSize = 11.sp), maxLines = 1)
                drawText(name, topLeft = Offset(cx - name.size.width / 2, g.bottom + 4.dp.toPx() + icon.size.height))
            }
            confetti(Offset(size.width / 2, size.height / 2), burst.value)
        }
    }) {
        if (b.goal == BarGoal.MATCH) {
            Column(Modifier.background(Panel, RoundedCornerShape(10.dp)).padding(horizontal = 14.dp, vertical = 8.dp)) {
                Text(b.topic, color = Edge, fontSize = 16.sp)
                b.labels.indices.forEach { i ->
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text("${b.icons[i]} ${b.labels[i]}", fontSize = 17.sp, modifier = Modifier.width(140.dp))
                        Text(if (b.pictures) b.icons[i].repeat(b.target[i]) else "${b.target[i]}", fontSize = if (b.pictures) 16.sp else 20.sp)
                    }
                }
            }
        } else {
            Text(b.text(), fontSize = 22.sp, textAlign = TextAlign.Center)
        }
        Hint(hint, done && burst.value > 0f)
        Button(onClick = { check() }, enabled = !done) { Text("📊 Check", fontSize = 18.sp) }
    }
}

private object Calc {
    fun mean(h: List<Int>): String {
        val m = h.sum().toDouble() / h.size
        return if (m == Math.floor(m)) "${m.toInt()}" else String.format(java.util.Locale.ROOT, "%.1f", m)
    }
}

// --- Food Chain -------------------------------------------------------------------------------

/** Tap living things in the tray to fill the chain from the plant up; tap a link to empty it. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun FoodChainGame(q: Question, onResult: (String) -> Unit) {
    val f = q.foodChain ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    val slots = remember(q) { mutableStateListOf<Int?>().apply { repeat(f.chain.size) { add(null) } } }
    var wrong by remember(q) { mutableStateOf(emptySet<Int>()) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Start with the plant: tap or drag each one into the chain. Arrows show who gets eaten by whom.") }
    val zones = remember(q) { List(f.chain.size) { DropZone() } }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }

    fun check() {
        if (done || slots.any { it == null }) return
        if (!gate.mayRun(SystemClock.elapsedRealtime())) { hint = "Think about who eats whom, then Check."; return }
        val order = slots.map { f.tray[it!!] }
        val ok = f.check(order)
        val lost = gate.record(SystemClock.elapsedRealtime(), ok)
        wrong = if (ok) emptySet() else order.indices.filter { order[it] != f.chain[it] }.toSet()
        hint = if (ok) "The energy flows all the way up!" else "${wrong.size} link${if (wrong.size == 1) " is" else "s are"} in the wrong place" + if (lost) "." else ". ${3 - gate.fails} tries left."
        scope.launch {
            if (ok) { done = true; burst.animateTo(1f, tween(900)); onResult(q.answer) }
            else { shake.shakeIt(); if (lost) { done = true; onResult(order.joinToString(" → ") { it.name }) } }
        }
    }

    @Composable
    fun Card(i: Int?, slot: Int?, modifier: Modifier = Modifier, onTap: () -> Unit) {
        val o = i?.let { f.tray[it] }
        val border = when { slot != null && slot in wrong -> Bad; done && burst.value > 0f && slot != null -> Good; o == null -> Color(0xFF3A4A66); else -> Edge }
        Column(
            modifier.size(width = 84.dp, height = 88.dp).background(Panel, RoundedCornerShape(12.dp)).border(2.dp, border, RoundedCornerShape(12.dp))
                .clickable(enabled = !done, onClick = onTap).padding(4.dp),
            horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center,
        ) {
            Text(o?.icon ?: "?", fontSize = 32.sp, color = if (o == null) Color(0xFF3A4A66) else Color.White)
            Text(o?.name ?: "", fontSize = 11.sp, textAlign = TextAlign.Center, maxLines = 2, lineHeight = 12.sp)
        }
    }

    Box(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize().offset { IntOffset(shake.value.roundToInt(), 0) }, horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(14.dp, Alignment.CenterVertically)) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                slots.forEachIndexed { s, i ->
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        if (f.roles) Text(f.role(s), fontSize = 10.sp, color = Muted)
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Card(i, s, zones[s].modifier) { if (slots[s] != null) { slots[s] = null; wrong = wrong - s } }
                            if (s < slots.lastIndex) Text(" → ", fontSize = 24.sp, color = Edge)
                        }
                    }
                }
            }
            Text("Tap to add:", fontSize = 14.sp, color = Muted)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                f.tray.indices.filter { it !in slots }.forEach { i ->
                    DragChip(zones, enabled = !done, onDrop = { s -> slots[s] = i; wrong = wrong - s; true }) {
                        Card(i, null) { val s = slots.indexOf(null); if (s >= 0) slots[s] = i }
                    }
                }
            }
            Hint(hint, done && burst.value > 0f)
            Button(onClick = { check() }, enabled = !done && slots.none { it == null }) { Text("🌿 Check the chain", fontSize = 18.sp) }
        }
        Canvas(Modifier.fillMaxSize()) { confetti(Offset(size.width / 2, size.height / 3), burst.value) }
    }
}

// --- Circuit Builder --------------------------------------------------------------------------

/** Tap wire tiles to turn them; Switch on sends current round the loop and lights the bulbs. */
@Composable
fun CircuitGame(q: Question, onResult: (String) -> Unit) {
    val c = q.circuit ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    val tiles = remember(q) { mutableStateListOf<Int>().apply { addAll(c.start) } }
    var flow by remember(q) { mutableStateOf<List<Int>>(emptyList()) }
    var broken by remember(q) { mutableStateOf<Int?>(null) }
    var lit by remember(q) { mutableStateOf(false) }
    var done by remember(q) { mutableStateOf(false) }
    var running by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Tap a wire to turn it. Make one loop from the battery through ${if (c.bulbs.size > 1) "both bulbs" else "the bulb"}.") }
    val progress = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    val text = rememberTextMeasurer()
    val n = c.size

    fun switchOn() {
        if (done || running) return
        if (!gate.mayRun(SystemClock.elapsedRealtime())) return
        val t = c.trace(tiles.toList())
        val ok = c.lit(tiles.toList())
        val lost = gate.record(SystemClock.elapsedRealtime(), ok)
        flow = t.path
        broken = null
        running = true
        scope.launch {
            progress.snapTo(0f)
            progress.animateTo(t.path.size.toFloat(), tween(t.path.size * 160, easing = LinearEasing))
            running = false
            lit = ok
            if (ok) {
                done = true
                hint = "It lights up! The circuit is closed."
                burst.animateTo(1f, tween(900))
                onResult("solved")
            } else {
                broken = t.path.last()
                hint = (if (t.closed) "The loop misses a bulb" else "The current stops here: the circuit is open") + if (lost) "." else ". ${3 - gate.fails} tries left."
                if (lost) { done = true; onResult("open") }
            }
        }
    }

    BoardAndControls(board = { side ->
        Canvas(
            Modifier.size(side * 0.95f).pointerInput(q) {
                detectTapGestures { p ->
                    if (done || running) return@detectTapGestures
                    val cell = (p.y / (size.height / n)).toInt().coerceIn(0, n - 1) * n + (p.x / (size.width / n)).toInt().coerceIn(0, n - 1)
                    if (cell in c.fixed || tiles[cell] == 0) return@detectTapGestures
                    tiles[cell] = Wires.rotate(tiles[cell])
                    flow = emptyList(); broken = null; lit = false
                }
            },
        ) {
            val pitch = size.width / n
            val wire = pitch * 0.14f
            for (cell in 0 until n * n) {
                val o = Offset((cell % n) * pitch, (cell / n) * pitch)
                val mid = o + Offset(pitch / 2, pitch / 2)
                drawRoundRect(if (cell == broken) Color(0xFF5A2A2A) else Panel, o + Offset(3f, 3f), Size(pitch - 6f, pitch - 6f), CornerRadius(8.dp.toPx()))
                val idx = flow.indexOf(cell)
                val hot = idx >= 0 && progress.value >= idx
                val color = when { lit && idx >= 0 -> Color(0xFFFFD54F); hot -> Color(0xFFFFB74D); else -> Color(0xFFB87333) }
                for (s in Wires.sides(tiles[cell])) {
                    val end = when (s) { Wires.N -> Offset(mid.x, o.y); Wires.S -> Offset(mid.x, o.y + pitch); Wires.E -> Offset(o.x + pitch, mid.y); else -> Offset(o.x, mid.y) }
                    drawLine(color, mid, end, wire, StrokeCap.Round)
                }
                if (tiles[cell] != 0) drawCircle(color, wire * 0.7f, mid)
                if (cell == c.battery) {
                    drawRoundRect(Color(0xFF263238), mid - Offset(pitch * 0.3f, pitch * 0.22f), Size(pitch * 0.6f, pitch * 0.44f), CornerRadius(6.dp.toPx()))
                    val t = text.measure("🔋", TextStyle(fontSize = (pitch / density * 0.32f).sp))
                    drawText(t, topLeft = mid - Offset(t.size.width / 2f, t.size.height / 2f))
                }
                if (cell in c.bulbs) {
                    val on = lit
                    if (on) drawCircle(Color(0x66FFF59D), pitch * 0.45f, mid)
                    drawCircle(if (on) Color(0xFFFFF176) else Color(0xFF455A64), pitch * 0.24f, mid)
                    val t = text.measure("💡", TextStyle(fontSize = (pitch / density * 0.3f).sp))
                    drawText(t, topLeft = mid - Offset(t.size.width / 2f, t.size.height / 2f))
                }
            }
            // The current: a bright dot travelling along the wire.
            if (running && flow.isNotEmpty()) {
                val i = progress.value.toInt().coerceIn(0, flow.lastIndex)
                val cell = flow[i]
                drawCircle(Color.White, wire, Offset((cell % n + 0.5f) * pitch, (cell / n + 0.5f) * pitch))
            }
            confetti(Offset(size.width / 2, size.height / 2), burst.value)
        }
    }) {
        Hint(hint, lit)
        Button(onClick = { switchOn() }, enabled = !done && !running) { Text("⚡ Switch on", fontSize = 18.sp) }
    }
}

// --- Tangram ----------------------------------------------------------------------------------

private val PieceColors = listOf(Color(0xFFE57373), Color(0xFF64B5F6), Color(0xFFFFD54F), Color(0xFF81C784), Color(0xFFBA68C8), Color(0xFFFF8A65), Color(0xFF4DD0E1))

/** A piece's turn and, once on the board, its whole-unit place there (null in the tray). */
private data class PieceAt(val rot: Int, val x: Int? = null, val y: Int? = null)

/**
 * Drag pieces from the tray into the silhouette (they snap to whole units) and tap a piece to
 * turn it a quarter. Dropping outside the board sends it back to the tray. Solved the moment the
 * pieces cover the shape exactly.
 */
@Composable
fun TangramGame(q: Question, onResult: (String) -> Unit) {
    val t = q.tangram ?: return
    val scope = rememberCoroutineScope()
    val at = remember(q) { mutableStateListOf<PieceAt>().apply { t.pieces.forEach { _ -> add(PieceAt(0)) } } }
    var drag by remember(q) { mutableStateOf<Int?>(null) }
    var dragPos by remember(q) { mutableStateOf(Offset.Zero) } // top-left, in units
    var grab by remember(q) { mutableStateOf(Offset.Zero) }
    var done by remember(q) { mutableStateOf(false) }
    val burst = remember(q) { Animatable(0f) }
    val count = t.pieces.size

    fun placement(i: Int, x: Int = 0, y: Int = 0) = Placement(t.pieces[i], at[i].rot, x, y)
    fun bbox(i: Int): Pair<Int, Int> = Tangram.corners(placement(i)).let { c -> c.maxOf { it.first } to c.maxOf { it.second } }

    BoxWithConstraints(Modifier.fillMaxSize()) {
        val wide = maxWidth > maxHeight
        val cols = if (wide) minOf(2, count) else minOf(4, count)
        val rows = ceil(count / cols.toDouble()).toInt()
        val slot = 4.6f
        val boardW = t.width + 2f
        val boardH = t.height + 2f
        val trayW = cols * slot
        val trayH = rows * slot
        val unitsW = if (wide) boardW + trayW + 0.5f else maxOf(boardW, trayW)
        val unitsH = if (wide) maxOf(boardH, trayH) else boardH + trayH + 0.5f
        val boardAt = Offset(if (wide) 0f else (unitsW - boardW) / 2, 0f) + Offset(1f, 1f)
        val trayAt = if (wide) Offset(boardW + 0.5f, 0f) else Offset((unitsW - trayW) / 2, boardH + 0.5f)

        fun topLeft(i: Int): Offset {
            if (drag == i) return dragPos
            val p = at[i]
            if (p.x != null && p.y != null) return boardAt + Offset(p.x.toFloat(), p.y.toFloat())
            val (w, h) = bbox(i)
            return trayAt + Offset((i % cols) * slot + (slot - w) / 2, (i / cols) * slot + (slot - h) / 2)
        }
        fun corners(i: Int): List<Offset> = Tangram.corners(placement(i)).map { (x, y) -> topLeft(i) + Offset(x.toFloat(), y.toFloat()) }
        fun hit(p: Offset): Int? = (0 until count).sortedBy { if (drag == it) 2 else if (at[it].x != null) 0 else 1 }.lastOrNull { inside(corners(it), p) }
        fun solvedCheck() {
            if (at.any { it.x == null }) return
            if (t.check(at.indices.map { placement(it, at[it].x!!, at[it].y!!) })) {
                done = true
                scope.launch { burst.animateTo(1f, tween(900)); onResult("solved") }
            }
        }

        Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
            Hint(if (done) "Perfect fit!" else "Drag the pieces into the shape. Tap a piece to turn it.", done)
            Canvas(
                Modifier.fillMaxWidth().weight(1f).padding(top = 8.dp)
                    .pointerInput(q, wide) {
                        detectTapGestures { p ->
                            if (done) return@detectTapGestures
                            val u = minOf(size.width / unitsW, size.height / unitsH)
                            val i = hit(Offset(p.x / u, p.y / u)) ?: return@detectTapGestures
                            at[i] = at[i].copy(rot = (at[i].rot + 1) % 4)
                            solvedCheck()
                        }
                    }
                    .pointerInput(q, wide) {
                        detectDragGestures(
                            onDragStart = { p ->
                                if (done) return@detectDragGestures
                                val u = minOf(size.width / unitsW, size.height / unitsH)
                                val i = hit(Offset(p.x / u, p.y / u)) ?: return@detectDragGestures
                                val tl = topLeft(i)
                                grab = Offset(p.x / u, p.y / u) - tl
                                dragPos = tl
                                drag = i
                            },
                            onDragEnd = {
                                val i = drag ?: return@detectDragGestures
                                val rel = dragPos - boardAt
                                val (w, h) = bbox(i)
                                val x = rel.x.roundToInt()
                                val y = rel.y.roundToInt()
                                // On the board when the piece's middle is over it; otherwise back to the tray.
                                val onBoard = rel.x + w / 2f in -1f..(boardW - 1f) && rel.y + h / 2f in -1f..(boardH - 1f)
                                at[i] = if (onBoard) at[i].copy(x = x, y = y) else PieceAt(at[i].rot)
                                drag = null
                                solvedCheck()
                            },
                            onDragCancel = { drag = null },
                        ) { c, _ ->
                            val u = minOf(size.width / unitsW, size.height / unitsH)
                            if (drag != null) dragPos = Offset(c.position.x / u, c.position.y / u) - grab
                        }
                    },
            ) {
                val u = minOf(size.width / unitsW, size.height / unitsH)
                fun px(o: Offset) = Offset(o.x * u, o.y * u)
                drawRoundRect(Panel, px(boardAt - Offset(1f, 1f)), Size(boardW * u, boardH * u), CornerRadius(12.dp.toPx()))
                drawRoundRect(Color(0xFF161C28), px(trayAt), Size(trayW * u, trayH * u), CornerRadius(12.dp.toPx()))
                // The silhouette, one quarter triangle at a time (stroked too, so no seams show).
                val shade = Color(0xFF37474F)
                for (s in t.silhouette) {
                    val o = boardAt + Offset(s.x.toFloat(), s.y.toFloat())
                    val c = o + Offset(0.5f, 0.5f)
                    val (a, b) = when (s.q) {
                        0 -> o to o + Offset(1f, 0f)
                        1 -> o + Offset(1f, 0f) to o + Offset(1f, 1f)
                        2 -> o + Offset(1f, 1f) to o + Offset(0f, 1f)
                        else -> o + Offset(0f, 1f) to o
                    }
                    val path = Path().apply { moveTo(px(a).x, px(a).y); lineTo(px(b).x, px(b).y); lineTo(px(c).x, px(c).y); close() }
                    drawPath(path, shade)
                    drawPath(path, shade, style = Stroke(1.5f))
                }
                if (t.hints) for (p in t.solution) {
                    val pts = Tangram.corners(p).map { (x, y) -> px(boardAt + Offset(x.toFloat(), y.toFloat())) }
                    drawPath(Path().apply { moveTo(pts[0].x, pts[0].y); pts.drop(1).forEach { lineTo(it.x, it.y) }; close() }, Color(0xFF607D8B), style = Stroke(1.5.dp.toPx()))
                }
                val order = (0 until count).sortedBy { if (drag == it) 2 else if (at[it].x != null) 0 else 1 }
                for (i in order) {
                    val pts = corners(i).map { px(it) }
                    val path = Path().apply { moveTo(pts[0].x, pts[0].y); pts.drop(1).forEach { lineTo(it.x, it.y) }; close() }
                    drawPath(path, PieceColors[i % PieceColors.size].copy(alpha = if (drag == i) 0.85f else 1f))
                    drawPath(path, Color(0xFF0D1117), style = Stroke(2.dp.toPx()))
                }
                confetti(px(boardAt + Offset(t.width / 2f, t.height / 2f)), burst.value)
            }
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.padding(top = 6.dp)) {
                OutlinedButton(onClick = { for (i in at.indices) at[i] = PieceAt(at[i].rot) }, enabled = !done) { Text("↺ Start over") }
            }
        }
    }
}

/** Point in a convex polygon, either winding. */
private fun inside(c: List<Offset>, p: Offset): Boolean {
    var sign = 0
    for (i in c.indices) {
        val a = c[i]
        val b = c[(i + 1) % c.size]
        val cross = (b.x - a.x) * (p.y - a.y) - (b.y - a.y) * (p.x - a.x)
        val s = if (cross > 0) 1 else if (cross < 0) -1 else 0
        if (s == 0) continue
        if (sign == 0) sign = s else if (s != sign) return false
    }
    return true
}
