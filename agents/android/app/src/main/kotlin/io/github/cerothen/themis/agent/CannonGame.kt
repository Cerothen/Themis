package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Button
import androidx.compose.material3.Slider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.CannonPuzzle
import io.github.cerothen.themis.domain.questions.Pt
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.RunGate
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.ceil
import kotlin.math.floor
import kotlin.math.roundToInt

private val Sky = Color(0xFF16202E)
private val Ground = Color(0xFF3B5A40)
private val Ball = Color(0xFFFFC857)
private val HoopColor = Color(0xFFFF8A65)

/**
 * Cannon & Hoop, the first "Set → Run → Observe" game: set the angle and the power, press
 * Launch, and watch the ball fly along the real path. The last miss stays as a dotted ghost so
 * the child can see what to change. Up to grade 2 a number line under the field shows where
 * each power lands; grades 3 to 6 get a metre ruler; 7 and 8 get coordinate axes.
 */
@Composable
fun CannonGame(q: Question, onResult: (String) -> Unit) {
    val c = q.cannon ?: return
    val scope = rememberCoroutineScope()
    val text = rememberTextMeasurer()
    val gate = remember(q) { RunGate(maxFails = if (c.unit > 0) 5 else 4) }
    var angleIdx by remember(q) { mutableFloatStateOf(((c.angles.size - 1) / 2).toFloat()) }
    var powerIdx by remember(q) { mutableFloatStateOf(0f) }
    val angle = c.angles[angleIdx.roundToInt().coerceIn(c.angles.indices)]
    val power = c.powers[powerIdx.roundToInt().coerceIn(c.powers.indices)]
    var shot by remember(q) { mutableStateOf<CannonPuzzle.Shot?>(null) }
    var ghost by remember(q) { mutableStateOf<List<Pt>?>(null) }
    var flying by remember(q) { mutableStateOf(false) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf(if (c.angles.size > 1) "Set the angle and the power, then Launch" else "Pick the power, then Launch") }
    val progress = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }

    // The world window: the cannon, the hoop and some room, in metres.
    val minX = floor(minOf(c.launch.x, 0.0) - 1).toFloat()
    val maxX = ceil(maxOf(c.hoop.x + 3, c.launch.x + 6)).toFloat()
    val span = maxX - minX

    fun where(x: Double) = if (c.unit > 0) (x / c.unit).let { (it * 2).roundToInt() / 2.0 }.let { if (it == floor(it)) it.toInt().toString() else it.toString() } else "${(x * 10).roundToInt() / 10.0} m"

    fun launch() {
        if (flying || done) return
        val now = SystemClock.elapsedRealtime()
        if (!gate.mayRun(now)) { hint = "Get ready… then launch again."; return }
        val s = c.simulate(angle, power)
        ghost = shot?.trail
        shot = s
        flying = true
        scope.launch {
            progress.snapTo(0f)
            progress.animateTo(1f, tween((s.trail.size * CannonPuzzle.DT * 700).toInt().coerceIn(500, 2600), easing = LinearEasing))
            val scored = s.outcome == CannonPuzzle.Outcome.SCORED
            val lost = gate.record(SystemClock.elapsedRealtime(), scored)
            hint = when (s.outcome) {
                CannonPuzzle.Outcome.SCORED -> "Swish! Right in."
                CannonPuzzle.Outcome.RIM -> "Off the rim! So close."
                CannonPuzzle.Outcome.HIT_WALL -> "Bonk! It hit the wall. Try a higher angle or more power."
                CannonPuzzle.Outcome.SHORT -> if (c.unit > 0 && c.hoop.y == 0.0) "It landed at ${where(s.landX)}. The basket is at ${where(c.hoop.x)}." else "Too short: it came down ${where(abs(c.hoop.x - s.landX))} before the hoop."
                CannonPuzzle.Outcome.LONG -> if (c.unit > 0 && c.hoop.y == 0.0) "It landed at ${where(s.landX)}. The basket is at ${where(c.hoop.x)}." else "Too far: it went past the hoop."
            }
            if (scored) {
                done = true
                burst.animateTo(1f, tween(900))
                onResult("solved")
            } else if (lost) {
                done = true
                onResult("$angle,$power")
            } else {
                hint += " ${gate.let { (if (c.unit > 0) 5 else 4) - it.fails }} tries left."
            }
            flying = false
        }
    }

    BoardAndControls(board = { side ->
        Canvas(Modifier.size(side)) {
            val w = size.width
            val px = w / span
            val groundY = size.height * 0.86f
            fun at(p: Pt) = Offset((p.x.toFloat() - minX) * px, groundY - p.y.toFloat() * px)
            drawRect(Sky)
            drawRect(Ground, Offset(0f, groundY), Size(w, size.height - groundY))
            val small = TextStyle(color = Color(0xFFB0BEC5), fontSize = 12.sp)
            // Scale under the field: a number line, a ruler, or the x-axis.
            when {
                c.unit > 0 -> {
                    var n = 0
                    while (n * c.unit <= maxX) {
                        val x = at(Pt(n * c.unit, 0.0)).x
                        drawLine(Color.White, Offset(x, groundY), Offset(x, groundY + 10.dp.toPx()), 2.dp.toPx())
                        val t = text.measure("$n", small.copy(color = Color.White, fontSize = 15.sp))
                        drawText(t, topLeft = Offset(x - t.size.width / 2, groundY + 12.dp.toPx()))
                        n++
                    }
                }
                c.coordinates -> {
                    for (i in minX.toInt()..maxX.toInt()) {
                        val x = at(Pt(i.toDouble(), 0.0)).x
                        drawLine(Color(0x33FFFFFF), Offset(x, 0f), Offset(x, groundY), 1f)
                        if (i % 2 == 0) drawText(text.measure("$i", small), topLeft = Offset(x - 4.dp.toPx(), groundY + 4.dp.toPx()))
                    }
                    var y = 0
                    while (groundY - y * px > 0) {
                        val yy = groundY - y * px
                        drawLine(Color(0x33FFFFFF), Offset(0f, yy), Offset(w, yy), 1f)
                        if (y % 2 == 0 && y > 0) drawText(text.measure("$y", small), topLeft = Offset(at(Pt(0.0, 0.0)).x + 4.dp.toPx(), yy - 8.dp.toPx()))
                        y++
                    }
                    val o = at(Pt(0.0, 0.0))
                    drawLine(Color(0xFF8FB8FF), Offset(o.x, 0f), Offset(o.x, groundY), 2.dp.toPx())
                }
                else -> for (i in 0..maxX.toInt()) {
                    val x = at(Pt(i.toDouble(), 0.0)).x
                    drawLine(Color(0x99FFFFFF), Offset(x, groundY), Offset(x, groundY + (if (i % 5 == 0) 10 else 5).dp.toPx()), 1.dp.toPx())
                    if (i % 5 == 0) drawText(text.measure("$i m", small), topLeft = Offset(x - 8.dp.toPx(), groundY + 12.dp.toPx()))
                }
            }
            // Platform under a raised cannon.
            if (c.launch.y > 0) {
                val top = at(c.launch)
                drawRect(Color(0xFF3A4A66), Offset(top.x - 0.6f * px, top.y), Size(1.2f * px, groundY - top.y))
            }
            // Wall.
            c.wall?.let { wl ->
                val top = at(Pt(wl.x, wl.y))
                drawRoundRect(Color(0xFF8D6E63), Offset(top.x - 0.25f * px, top.y), Size(0.5f * px, groundY - top.y), CornerRadius(3.dp.toPx()))
            }
            // Hoop: a pole, a backboard and the ring, or a basket on the ground.
            val h = at(c.hoop)
            val half = c.hoopHalf.toFloat() * px
            if (c.hoop.y > 0) {
                drawLine(Color(0xFF90A4AE), Offset(h.x + half + 0.3f * px, groundY), Offset(h.x + half + 0.3f * px, h.y - 0.8f * px), 3.dp.toPx())
                drawRect(Color(0xFFECEFF1), Offset(h.x + half + 0.2f * px, h.y - 1.2f * px), Size(4.dp.toPx(), 1.2f * px))
            } else {
                drawRect(HoopColor.copy(alpha = 0.35f), Offset(h.x - half, h.y - 0.5f * px), Size(half * 2, 0.5f * px))
            }
            drawLine(if (done && burst.value > 0f) Color(0xFF8BD17C) else HoopColor, Offset(h.x - half, h.y), Offset(h.x + half, h.y), 5.dp.toPx(), StrokeCap.Round)
            // Wind arrow.
            if (c.wind != 0.0) {
                val y = 22.dp.toPx()
                val len = (abs(c.wind) * 30).toFloat().dp.toPx()
                val x0 = w / 2 - (if (c.wind > 0) len / 2 else -len / 2)
                val x1 = x0 + if (c.wind > 0) len else -len
                drawLine(Color(0xFF80DEEA), Offset(x0, y), Offset(x1, y), 3.dp.toPx(), StrokeCap.Round)
                drawLine(Color(0xFF80DEEA), Offset(x1, y), Offset(x1 - (if (c.wind > 0) 8 else -8).dp.toPx(), y - 6.dp.toPx()), 3.dp.toPx(), StrokeCap.Round)
                drawLine(Color(0xFF80DEEA), Offset(x1, y), Offset(x1 - (if (c.wind > 0) 8 else -8).dp.toPx(), y + 6.dp.toPx()), 3.dp.toPx(), StrokeCap.Round)
                drawText(text.measure("wind", small), topLeft = Offset(w / 2 - 12.dp.toPx(), y + 6.dp.toPx()))
            }
            // Ghost of the last miss.
            ghost?.let { g ->
                for (i in g.indices step 6) drawCircle(Color(0x55FFFFFF), 2.dp.toPx(), at(g[i]))
            }
            // Cannon: wheel and a barrel that turns with the angle dial.
            val base = at(c.launch)
            rotate(-angle.toFloat(), base) {
                drawRoundRect(Color(0xFF90A4AE), Offset(base.x - 0.2f * px, base.y - 0.28f * px), Size(1.3f * px, 0.56f * px), CornerRadius(6.dp.toPx()))
            }
            drawCircle(Color(0xFF546E7A), 0.45f * px, base)
            // The ball in flight, with its trail.
            shot?.let { s ->
                val upto = (s.trail.size * progress.value).toInt().coerceIn(1, s.trail.size)
                for (i in 0 until upto step 4) drawCircle(Ball.copy(alpha = 0.35f), 1.5.dp.toPx(), at(s.trail[i]))
                drawCircle(Ball, (0.28f * px).coerceAtLeast(5.dp.toPx()), at(s.trail[upto - 1]))
            }
            confetti(h, burst.value)
            drawRect(Color(0xFF8FB8FF), style = Stroke(2.dp.toPx()))
        }
    }) {
        Text(hint, fontSize = 18.sp, textAlign = TextAlign.Center, color = if (done && burst.value > 0f) Color(0xFF8BD17C) else Color(0xFFB0BEC5))
        if (c.angles.size > 1) {
            Text("Angle $angle°", fontSize = 18.sp)
            Slider(angleIdx, { angleIdx = it }, Modifier.widthIn(max = 420.dp).fillMaxWidth(), enabled = !flying && !done,
                valueRange = 0f..(c.angles.size - 1).toFloat(), steps = (c.angles.size - 2).coerceAtLeast(0))
        }
        Text("Power $power", fontSize = 18.sp)
        Slider(powerIdx, { powerIdx = it }, Modifier.widthIn(max = 420.dp).fillMaxWidth(), enabled = !flying && !done,
            valueRange = 0f..(c.powers.size - 1).toFloat(), steps = (c.powers.size - 2).coerceAtLeast(0))
        Button(onClick = { launch() }, enabled = !flying && !done) { Text("🚀 Launch", fontSize = 20.sp) }
    }
}
