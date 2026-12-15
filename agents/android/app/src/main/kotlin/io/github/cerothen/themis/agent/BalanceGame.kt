package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.VectorConverter
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.BalanceRound
import io.github.cerothen.themis.domain.questions.Question
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin

private val Gold = Color(0xFFFFC857)
private val Beam = Color(0xFF8FB8FF)
private val Pan = Color(0xFF5B7DB1)
private val Confetti = listOf(Color(0xFFFFC857), Color(0xFF8BD17C), Color(0xFF8FB8FF), Color(0xFFFF8FB1), Color(0xFFC3A6FF))

/**
 * Scale Balancer: drag a number weight into the box on the left pan. The beam tilts with spring
 * physics; a right weight levels it and bursts confetti, a wrong one tips it, shakes, and springs
 * back to the tray. Calls [onResult] with the weight that ended the round (right, or the second
 * wrong one), which the earning screen checks and credits like any answer.
 */
@Composable
fun BalanceGame(q: Question, onResult: (String) -> Unit) {
    val puzzle = q.balance ?: return
    val round = remember(q) { BalanceRound(puzzle) }
    val scope = rememberCoroutineScope()
    var placed by remember(q) { mutableStateOf<Int?>(null) }
    var trying by remember(q) { mutableStateOf<Int?>(null) }
    var hint by remember(q) { mutableStateOf("Drag a weight into the box") }
    var done by remember(q) { mutableStateOf(false) }
    val angle by animateFloatAsState(
        puzzle.tilt(trying ?: placed) * 14f,
        spring(dampingRatio = Spring.DampingRatioMediumBouncy, stiffness = Spring.StiffnessLow),
        label = "beam",
    )
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    val text = rememberTextMeasurer()
    // Where the box on the left pan is, in root coordinates, updated as the beam moves.
    val slot = remember(q) { floatArrayOf(0f, 0f) }
    var canvasOrigin by remember { mutableStateOf(Offset.Zero) }

    // The scale takes the height the hint and weights leave and shrinks its drawing to fit.
    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Canvas(
            Modifier.fillMaxWidth().weight(1f).heightIn(max = 320.dp).onGloballyPositioned { canvasOrigin = it.positionInRoot() },
        ) {
            // 1 at the designed size (280 dp tall, 640 dp wide), smaller on small screens.
            val k = minOf(1f, size.height / 280.dp.toPx(), size.width / 640.dp.toPx())
            fun Float.s() = this * k
            val pivot = Offset(size.width / 2, size.height * 0.42f)
            val half = minOf(size.width * 0.38f, 340.dp.toPx())
            // Stand.
            drawPath(
                Path().apply {
                    moveTo(pivot.x, pivot.y)
                    lineTo(pivot.x - 46.dp.toPx().s(), size.height - 8.dp.toPx())
                    lineTo(pivot.x + 46.dp.toPx().s(), size.height - 8.dp.toPx())
                    close()
                },
                Color(0xFF3A4A66),
            )
            val a = ((angle + shake.value) * PI / 180).toFloat()
            fun end(dir: Float) = Offset(pivot.x + dir * half * cos(a), pivot.y + dir * half * sin(a))
            rotate(angle + shake.value, pivot) {
                drawRoundRect(Beam, Offset(pivot.x - half, pivot.y - 7.dp.toPx().s()), Size(half * 2, 14.dp.toPx().s()), CornerRadius(7.dp.toPx().s()))
            }
            drawCircle(Gold, 9.dp.toPx().s(), pivot)
            // Pans hang straight down from the beam ends, whatever the tilt.
            val panW = 190.dp.toPx().s()
            val drop = 58.dp.toPx().s()
            for (dir in listOf(-1f, 1f)) {
                val e = end(dir)
                val base = Offset(e.x, e.y + drop)
                drawLine(Color(0xFFB0BEC5), e, Offset(base.x - panW / 2, base.y), 2.dp.toPx())
                drawLine(Color(0xFFB0BEC5), e, Offset(base.x + panW / 2, base.y), 2.dp.toPx())
                drawRoundRect(Pan, Offset(base.x - panW / 2, base.y), Size(panW, 10.dp.toPx()), CornerRadius(5.dp.toPx()))
            }
            val style = TextStyle(color = Color.White, fontSize = (30 * k).sp, fontWeight = FontWeight.Bold)
            // Right pan: the total.
            val r = end(1f).let { Offset(it.x, it.y + drop) }
            val total = text.measure(puzzle.total.toString(), style)
            drawText(total, topLeft = Offset(r.x - total.size.width / 2, r.y - total.size.height - 4.dp.toPx().s()))
            // Left pan: "3 × [box] + 2".
            val l = end(-1f).let { Offset(it.x, it.y + drop) }
            val before = if (puzzle.coefficient != 1) text.measure("${puzzle.coefficient}×", style) else null
            val after = when {
                puzzle.constant > 0 -> text.measure("+${puzzle.constant}", style)
                puzzle.constant < 0 -> text.measure("−${-puzzle.constant}", style)
                else -> null
            }
            val box = 54.dp.toPx().s()
            val gap = 4.dp.toPx().s()
            val width = (before?.size?.width ?: 0) + box + (after?.size?.width ?: 0) + gap * 2
            var x = l.x - width / 2
            val top = l.y - box - 6.dp.toPx()
            before?.let { drawText(it, topLeft = Offset(x, top + (box - it.size.height) / 2)); x += it.size.width + gap }
            drawRoundRect(if (placed != null) Gold else Color.White, Offset(x, top), Size(box, box), CornerRadius(10.dp.toPx()), style = Stroke(3.dp.toPx()))
            slot[0] = canvasOrigin.x + x + box / 2
            slot[1] = canvasOrigin.y + top + box / 2
            placed?.let { v ->
                val t = text.measure(v.toString(), style.copy(color = Gold))
                drawText(t, topLeft = Offset(x + (box - t.size.width) / 2, top + (box - t.size.height) / 2))
            }
            x += box + gap
            after?.let { drawText(it, topLeft = Offset(x, top + (box - it.size.height) / 2)) }
            // Confetti burst from the box on a solve.
            val p = burst.value
            if (p > 0f) {
                val c = Offset(slot[0] - canvasOrigin.x, slot[1] - canvasOrigin.y)
                for (i in 0 until 36) {
                    val dir = i * (2 * PI / 36) + (i % 3) * 0.2
                    val dist = p * (90 + (i % 5) * 28).dp.toPx()
                    val pos = Offset(c.x + (cos(dir) * dist).toFloat(), c.y + (sin(dir) * dist).toFloat() + p * p * 60.dp.toPx())
                    rotate(p * 540f + i * 20, pos) {
                        drawRect(Confetti[i % Confetti.size].copy(alpha = 1f - p), pos - Offset(5.dp.toPx(), 3.dp.toPx()), Size(10.dp.toPx(), 6.dp.toPx()))
                    }
                }
            }
        }
        Text(hint, fontSize = 20.sp, textAlign = TextAlign.Center, color = if (done) Color(0xFF8BD17C) else Color(0xFFB0BEC5))
        Row(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            puzzle.tray.forEach { v ->
                if (v != placed) {
                    WeightTile(v, enabled = !done, slot = { Offset(slot[0], slot[1]) }) {
                        val now = SystemClock.elapsedRealtime()
                        when (round.drop(v, now)) {
                            BalanceRound.Outcome.SOLVED -> {
                                placed = v; done = true; hint = "Balanced!"
                                scope.launch {
                                    burst.snapTo(0f)
                                    burst.animateTo(1f, tween(900))
                                    onResult(v.toString())
                                }
                                true
                            }
                            BalanceRound.Outcome.LOCKED -> { hint = "Slow down and think it through…"; false }
                            BalanceRound.Outcome.TRY_AGAIN, BalanceRound.Outcome.FAILED -> {
                                val failed = round.wrong >= 2
                                trying = v
                                hint = if (puzzle.left(v) > puzzle.total) "Too heavy!" else "Too light!"
                                if (round.locked(now)) hint += " Slow down a little."
                                scope.launch {
                                    shake.animateTo(0f, keyframes { durationMillis = 420; -5f at 60; 5f at 140; -3f at 220; 3f at 300 })
                                    delay(500)
                                    trying = null
                                    if (failed) { done = true; onResult(v.toString()) }
                                }
                                false
                            }
                        }
                    }
                } else {
                    Box(Modifier.size(76.dp))
                }
            }
        }
    }
}

/** A draggable weight. [onDrop] runs when it is let go over the slot; false springs it back. */
@Composable
private fun WeightTile(value: Int, enabled: Boolean, slot: () -> Offset, onDrop: () -> Boolean) {
    val scope = rememberCoroutineScope()
    val offset = remember { Animatable(Offset.Zero, Offset.VectorConverter) }
    var center by remember { mutableStateOf(Offset.Zero) }
    val bouncy = spring<Offset>(dampingRatio = Spring.DampingRatioMediumBouncy, stiffness = Spring.StiffnessMediumLow)
    Box(
        Modifier
            .onGloballyPositioned { center = it.positionInRoot() + Offset(it.size.width / 2f, it.size.height / 2f) }
            .offset { IntOffset(offset.value.x.roundToInt(), offset.value.y.roundToInt()) }
            .size(76.dp)
            .shadow(if (offset.value != Offset.Zero) 12.dp else 4.dp, RoundedCornerShape(14.dp))
            .background(Gold, RoundedCornerShape(14.dp))
            .alpha(if (enabled) 1f else 0.5f)
            .pointerInput(enabled) {
                if (!enabled) return@pointerInput
                detectDragGestures(
                    onDragEnd = {
                        scope.launch {
                            val target = slot()
                            val near = (center + offset.value - target).getDistance() < 70.dp.toPx()
                            if (near && onDrop()) offset.animateTo(target - center, bouncy) else offset.animateTo(Offset.Zero, bouncy)
                        }
                    },
                    onDragCancel = { scope.launch { offset.animateTo(Offset.Zero, bouncy) } },
                ) { change, drag ->
                    change.consume()
                    scope.launch { offset.snapTo(offset.value + drag) }
                }
            },
        contentAlignment = Alignment.Center,
    ) {
        Text(value.toString(), fontSize = 30.sp, fontWeight = FontWeight.Bold, color = Color(0xFF1B2333))
    }
}

/**
 * The Screen Time Tank: fills as minutes are earned toward this block's cap. Earning never
 * drains a timer; time on this screen is not counted (the app is always allowed).
 */
@Composable
fun EarnTank(earnedSeconds: Long, capSeconds: Long, skipsLeft: Int, modifier: Modifier = Modifier) {
    val fill by animateFloatAsState(
        if (capSeconds > 0) (earnedSeconds.toFloat() / capSeconds).coerceIn(0f, 1f) else 0f,
        spring(dampingRatio = Spring.DampingRatioMediumBouncy, stiffness = Spring.StiffnessLow),
        label = "tank",
    )
    Column(modifier.widthIn(max = 320.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Canvas(Modifier.fillMaxWidth().height(28.dp)) {
            val r = CornerRadius(size.height / 2)
            drawRoundRect(Color(0xFF263042), cornerRadius = r)
            if (fill > 0f) {
                drawRoundRect(Color(0xFF8BD17C), size = Size(size.width * fill, size.height), cornerRadius = r)
                // A wave on the surface so the tank reads as liquid.
                val x = size.width * fill
                drawCircle(Color(0xFFB7F0A8).copy(alpha = 0.6f), size.height * 0.22f, Offset(x - size.height * 0.4f, size.height * 0.35f))
            }
            drawRoundRect(Color(0xFF8FB8FF), cornerRadius = r, style = Stroke(2.dp.toPx()))
        }
        Text(
            "${EarningMinutes.format(earnedSeconds)} of ${EarningMinutes.format(capSeconds)} earned · $skipsLeft skip${if (skipsLeft == 1) "" else "s"} left",
            fontSize = 14.sp,
            color = Color(0xFFB0BEC5),
            textAlign = TextAlign.Center,
        )
    }
}

object EarningMinutes {
    fun format(s: Long): String = if (s % 60 == 0L) "${s / 60} min" else "${s / 60} min ${s % 60} s"
}
