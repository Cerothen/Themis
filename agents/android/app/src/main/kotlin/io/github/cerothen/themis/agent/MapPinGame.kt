package io.github.cerothen.themis.agent

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.Cell
import io.github.cerothen.themis.domain.questions.MapStyle
import io.github.cerothen.themis.domain.questions.Question
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

private val Land = listOf(Color(0xFF2E4B3A), Color(0xFF35573F), Color(0xFF2B4A5E), Color(0xFF3B5A40))
private val Pin = Color(0xFFFF6B6B)

/**
 * Map Pin (Ontario Math E, location and coordinates): tap the map to drop the pin, then press
 * Pin it. Letter-number grids (Gr 1 to 3) use squares; coordinate grids (Gr 4 up) use points
 * where the lines cross, with the axes drawn through 0. Two tries.
 */
@Composable
fun MapPinGame(q: Question, onResult: (String) -> Unit) {
    val m = q.map ?: return
    val scope = rememberCoroutineScope()
    val text = rememberTextMeasurer()
    val squares = m.style == MapStyle.LETTER_NUMBER
    var pin by remember(q) { mutableStateOf<Cell?>(null) }
    var tries by remember(q) { mutableStateOf(0) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Tap the map to drop the pin") }
    val drop = remember(q) { Animatable(1f) }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }

    // Board geometry, shared by drawing and tapping: a margin for the labels, then the grid.
    fun geometry(side: Float): Triple<Float, Float, Float> {
        val margin = side * 0.1f
        val inner = side - margin * 1.4f
        val pitch = if (squares) inner / m.size else inner / (m.size - 1)
        return Triple(margin, inner, pitch)
    }
    fun centre(c: Cell, side: Float): Offset {
        val (margin, _, pitch) = geometry(side)
        val k = if (squares) 0.5f else 0f
        return Offset(margin + (c.x + k) * pitch, margin + (c.y + k) * pitch)
    }

    fun pinIt() {
        val p = pin ?: return
        if (m.check(p)) {
            done = true
            hint = "Right on ${m.label(p)}!"
            scope.launch { burst.animateTo(1f, tween(900)); onResult(m.label(p)) }
            return
        }
        tries++
        hint = "That's ${m.label(p)}." + if (tries >= 2) "" else " Try again."
        scope.launch {
            shake.animateTo(0f, keyframes { durationMillis = 420; -8f at 60; 8f at 140; -5f at 220; 5f at 300 })
            if (tries >= 2) { done = true; onResult(m.label(p)) }
        }
    }

    BoardAndControls(board = { side ->
        Canvas(
            Modifier.size(side * 0.95f)
                .offset { IntOffset(shake.value.roundToInt(), 0) }
                .pointerInput(q) {
                    detectTapGestures { t ->
                        if (done) return@detectTapGestures
                        val (margin, _, pitch) = geometry(size.width.toFloat())
                        val k = if (squares) 0f else 0.5f
                        val x = ((t.x - margin) / pitch + k).toInt().coerceIn(0, m.size - 1)
                        val y = ((t.y - margin) / pitch + k).toInt().coerceIn(0, m.size - 1)
                        pin = Cell(x, y)
                        scope.launch { drop.snapTo(0f); drop.animateTo(1f, spring(Spring.DampingRatioMediumBouncy, Spring.StiffnessMedium)) }
                    }
                },
        ) {
            val (margin, inner, pitch) = geometry(size.width)
            val labelStyle = TextStyle(color = Color(0xFFB0BEC5), fontSize = (pitch / density * 0.32f).coerceIn(10f, 20f).sp)
            if (squares) {
                for (y in 0 until m.size) for (x in 0 until m.size) {
                    drawRoundRect(Land[(x * 7 + y * 3) % Land.size], Offset(margin + x * pitch + 2f, margin + y * pitch + 2f), Size(pitch - 4f, pitch - 4f), CornerRadius(6.dp.toPx()))
                }
            } else {
                drawRoundRect(Color(0xFF1B2333), Offset(margin, margin), Size(inner, inner))
                for (i in 0 until m.size) {
                    val v = margin + i * pitch
                    drawLine(Color(0xFF3A4A66), Offset(v, margin), Offset(v, margin + inner), 1.dp.toPx())
                    drawLine(Color(0xFF3A4A66), Offset(margin, v), Offset(margin + inner, v), 1.dp.toPx())
                }
                // Axes through 0: the left and bottom edges in the first quadrant, the middle otherwise.
                val zx = if (m.style == MapStyle.FOUR_QUADRANTS) margin + (m.size / 2) * pitch else margin
                val zy = if (m.style == MapStyle.FOUR_QUADRANTS) margin + (m.size / 2) * pitch else margin + inner
                drawLine(Color(0xFF8FB8FF), Offset(zx, margin), Offset(zx, margin + inner), 3.dp.toPx())
                drawLine(Color(0xFF8FB8FF), Offset(margin, zy), Offset(margin + inner, zy), 3.dp.toPx())
            }
            val k = if (squares) 0.5f else 0f
            m.columns.forEachIndexed { i, s ->
                val t = text.measure(s, labelStyle)
                drawText(t, topLeft = Offset(margin + (i + k) * pitch - t.size.width / 2, margin - t.size.height - 4.dp.toPx()))
            }
            m.rows.forEachIndexed { i, s ->
                val t = text.measure(s, labelStyle)
                drawText(t, topLeft = Offset(margin - t.size.width - 6.dp.toPx(), margin + (i + k) * pitch - t.size.height / 2))
            }
            pin?.let { p ->
                val c = centre(p, size.width)
                val h = pitch.coerceAtMost(64.dp.toPx()) * 0.7f
                val tip = Offset(c.x, c.y - (1f - drop.value) * h * 2)
                drawPath(Path().apply {
                    moveTo(tip.x, tip.y)
                    lineTo(tip.x - h * 0.28f, tip.y - h * 0.6f)
                    lineTo(tip.x + h * 0.28f, tip.y - h * 0.6f)
                    close()
                }, if (done && burst.value > 0f) Color(0xFF8BD17C) else Pin)
                drawCircle(if (done && burst.value > 0f) Color(0xFF8BD17C) else Pin, h * 0.32f, Offset(tip.x, tip.y - h * 0.7f))
                drawCircle(Color.White, h * 0.12f, Offset(tip.x, tip.y - h * 0.7f))
            }
            confetti(pin?.let { centre(it, size.width) } ?: Offset(size.width / 2, size.height / 2), burst.value)
        }
    }) {
        Text(m.label(m.target), fontSize = 40.sp, color = Color.White)
        Text(hint, fontSize = 18.sp, textAlign = TextAlign.Center, color = if (done && burst.value > 0f) Color(0xFF8BD17C) else Color(0xFFB0BEC5))
        Button(onClick = { pinIt() }, enabled = !done && pin != null) { Text("📍 Pin it", fontSize = 18.sp) }
    }
}
