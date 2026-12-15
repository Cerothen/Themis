package io.github.cerothen.themis.agent

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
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
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.P2
import io.github.cerothen.themis.domain.questions.Question
import kotlinx.coroutines.launch

/**
 * Glyph & Cursive Tracer: trace the grey path with a finger, starting at the pulsing dot. The
 * traced part turns green as checkpoints are reached in order; lifting the finger is fine. A
 * trace that wanders too far starts over; three wanders end the round.
 */
@Composable
fun TraceGame(q: Question, onResult: (String) -> Unit) {
    val t = q.trace ?: return
    val scope = rememberCoroutineScope()
    val trace = remember(q) { mutableStateListOf<P2>() }
    var fails by remember(q) { mutableStateOf(0) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Start at the green dot and follow the path") }
    val burst = remember(q) { Animatable(0f) }
    val pulse by rememberInfiniteTransition(label = "pulse").animateFloat(0.6f, 1f, infiniteRepeatable(tween(600), RepeatMode.Reverse), label = "p")
    val all = t.strokes.flatten()
    val minX = all.minOf { it.x }; val maxX = all.maxOf { it.x }
    val minY = all.minOf { it.y }; val maxY = all.maxOf { it.y }
    val progress = t.progress(trace)
    // Fit the path into the canvas; returns (scale, offset).
    var fit by remember { mutableStateOf(1f to Offset.Zero) }
    fun toScreen(p: P2) = Offset(fit.second.x + p.x.toFloat() * fit.first, fit.second.y + p.y.toFloat() * fit.first)
    fun toUnits(o: Offset) = P2(((o.x - fit.second.x) / fit.first).toDouble(), ((o.y - fit.second.y) / fit.first).toDouble())

    fun retry() {
        fails++
        trace.clear()
        if (fails >= 3) { done = true; hint = "Let's try another one."; onResult("wrong") }
        else hint = "Stay close to the path. ${3 - fails} tries left."
    }

    fun lifted() {
        if (done) return
        if (t.progress(trace) == t.checkpoints.size) {
            if (t.passes(trace)) {
                done = true
                hint = "Beautiful ${if (t.cursive) "cursive" else "writing"}!"
                scope.launch { burst.animateTo(1f, tween(900)); onResult("solved") }
            } else retry()
        } else if (trace.size > 20 && t.accuracy(trace) < 0.5) retry()
    }

    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(t.text, fontSize = 22.sp, color = Color(0xFFB0BEC5))
        Canvas(
            Modifier.fillMaxWidth().weight(1f).pointerInput(q) {
                detectDragGestures(onDragEnd = { lifted() }, onDragCancel = { lifted() }) { change, _ ->
                    if (!done) trace += toUnits(change.position)
                }
            },
        ) {
            val pad = 28.dp.toPx()
            val s = minOf((size.width - pad * 2) / (maxX - minX).toFloat().coerceAtLeast(0.5f), (size.height - pad * 2) / (maxY - minY).toFloat().coerceAtLeast(0.5f))
            val off = Offset(
                (size.width - (maxX - minX).toFloat() * s) / 2 - minX.toFloat() * s,
                (size.height - (maxY - minY).toFloat() * s) / 2 - minY.toFloat() * s,
            )
            if (fit.first != s || fit.second != off) fit = s to off
            val width = (t.tolerance * s).toFloat().coerceIn(18.dp.toPx(), 44.dp.toPx())
            // Writing lines for letters.
            if (q.grade != "JK") for (y in listOf(0.0, 0.45, 1.0)) {
                val yy = off.y + y.toFloat() * s
                drawLine(Color(0x33FFFFFF), Offset(0f, yy), Offset(size.width, yy), 1.dp.toPx(), pathEffect = if (y == 0.45) PathEffect.dashPathEffect(floatArrayOf(10f, 8f)) else null)
            }
            for (stroke in t.strokes) {
                val p = Path().apply { stroke.forEachIndexed { i, pt -> toScreen(pt).let { if (i == 0) moveTo(it.x, it.y) else lineTo(it.x, it.y) } } }
                drawPath(p, Color(0xFF37474F), style = Stroke(width, cap = StrokeCap.Round, join = StrokeJoin.Round))
                drawPath(p, Color(0xFF90A4AE), style = Stroke(2.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(12f, 10f))))
            }
            // Checkpoints reached glow green; the next one pulses.
            t.checkpoints.forEachIndexed { i, c ->
                when {
                    i < progress -> drawCircle(Color(0xFF8BD17C), 5.dp.toPx(), toScreen(c))
                    i == progress -> drawCircle(Color(0xFF69F0AE), 11.dp.toPx() * pulse, toScreen(c))
                }
            }
            if (trace.size > 1) {
                val p = Path().apply { trace.forEachIndexed { i, pt -> toScreen(pt).let { if (i == 0) moveTo(it.x, it.y) else lineTo(it.x, it.y) } } }
                drawPath(p, Color(0xFFFFC857), style = Stroke(6.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round))
            }
            confetti(Offset(size.width / 2, size.height / 2), burst.value)
        }
        Text(hint, fontSize = 18.sp, textAlign = TextAlign.Center, color = if (done && burst.value > 0f) Color(0xFF8BD17C) else Color(0xFFB0BEC5))
        OutlinedButton(onClick = { trace.clear() }, enabled = !done) { Text("Start over") }
    }
}
