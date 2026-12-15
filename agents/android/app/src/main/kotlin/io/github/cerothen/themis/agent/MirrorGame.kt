package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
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
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.Cell
import io.github.cerothen.themis.domain.questions.MirrorLine
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.RunGate
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

private val Laser = Color(0xFFFF5C8A)
private val Source = Color(0xFF5CE1E6)
private val Lit = Color(0xFFFFC857)

/**
 * Laser Mirror (Ontario Math E): the glowing pattern sits on one side of a laser mirror line;
 * tap squares on the other side to light its reflection, then press Check. Each lit square pops
 * in on a spring. Two wrong checks end the round; checks less than 1.5 s apart are refused, and
 * at most the answer's size plus 3 squares can be lit, so lighting everything never works.
 */
@Composable
fun MirrorGame(q: Question, onResult: (String) -> Unit) {
    val m = q.mirror ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 2) }
    // Lit squares and their pop-in scale.
    val lit = remember(q) { mutableStateMapOf<Cell, Animatable<Float, *>>() }
    var wrong by remember(q) { mutableStateOf(emptySet<Cell>()) }
    var hint by remember(q) { mutableStateOf("Tap squares to light the mirror image") }
    var done by remember(q) { mutableStateOf(false) }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    val glow by rememberInfiniteTransition(label = "laser").animateFloat(0.5f, 1f, infiniteRepeatable(tween(900), RepeatMode.Reverse), label = "glow")

    fun tap(c: Cell) {
        if (done || !m.editable(c)) return
        wrong = emptySet()
        if (lit.remove(c) != null) return
        if (lit.size >= m.maxLit) { hint = "That's a lot of lights. Look again at the pattern."; return }
        val a = Animatable(0.2f)
        lit[c] = a
        scope.launch { a.animateTo(1f, spring(dampingRatio = Spring.DampingRatioMediumBouncy, stiffness = Spring.StiffnessMedium)) }
    }

    fun check() {
        val now = SystemClock.elapsedRealtime()
        if (!gate.mayRun(now)) { hint = "Look closely first, then check."; return }
        val set = lit.keys.toSet()
        val ok = m.check(set)
        val lost = gate.record(now, ok)
        if (ok) {
            done = true
            hint = "Perfect reflection!"
            scope.launch { burst.animateTo(1f, tween(900)); onResult("solved") }
            return
        }
        wrong = set - m.target
        val missing = (m.target - set).size
        hint = listOfNotNull(
            wrong.size.takeIf { it > 0 }?.let { "$it square${if (it == 1) "" else "s"} shouldn't be lit" },
            missing.takeIf { it > 0 }?.let { "$it missing" },
        ).joinToString(", ") + if (lost) "." else ". One more try."
        scope.launch {
            shake.animateTo(0f, keyframes { durationMillis = 420; -8f at 60; 8f at 140; -5f at 220; 5f at 300 })
            if (lost) { done = true; onResult("wrong") }
        }
    }

    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(14.dp)) {
        Canvas(
            Modifier
                .size(340.dp)
                .offset { IntOffset(shake.value.roundToInt(), 0) }
                .pointerInput(q) {
                    detectTapGestures { p ->
                        val cell = size.width.toFloat() / m.size
                        tap(Cell((p.x / cell).toInt(), (p.y / cell).toInt()))
                    }
                },
        ) {
            val cell = size.width / m.size
            for (y in 0 until m.size) for (x in 0 until m.size) {
                val c = Cell(x, y)
                val tl = Offset(x * cell, y * cell)
                val base = when {
                    c in m.pattern -> Source
                    m.editable(c) -> Color(0xFF1E2636)
                    else -> Color(0xFF151B26)
                }
                drawRoundRect(base, tl + Offset(3f, 3f), Size(cell - 6f, cell - 6f), CornerRadius(8.dp.toPx()))
                if (c in m.pattern) glowSquare(tl, cell, Source, glow)
                lit[c]?.let { a ->
                    val s = (cell - 6f) * a.value
                    val color = if (c in wrong) Color(0xFFFF8A80) else Lit
                    drawRoundRect(color, tl + Offset((cell - s) / 2, (cell - s) / 2), Size(s, s), CornerRadius(8.dp.toPx()))
                    glowSquare(tl, cell, color, glow * a.value)
                }
            }
            // The mirror: a glowing laser line.
            val w = size.width
            val lines = when (m.line) {
                MirrorLine.VERTICAL -> listOf(Offset(w / 2, 0f) to Offset(w / 2, w))
                MirrorLine.HORIZONTAL -> listOf(Offset(0f, w / 2) to Offset(w, w / 2))
                MirrorLine.DIAGONAL -> listOf(Offset(0f, 0f) to Offset(w, w))
                MirrorLine.BOTH -> listOf(Offset(w / 2, 0f) to Offset(w / 2, w), Offset(0f, w / 2) to Offset(w, w / 2))
            }
            for ((a, b) in lines) {
                drawLine(Laser.copy(alpha = 0.25f * glow), a, b, 14.dp.toPx())
                drawLine(Laser.copy(alpha = 0.6f), a, b, 6.dp.toPx())
                drawLine(Color.White, a, b, 2.dp.toPx())
            }
            confetti(Offset(w / 2, w / 2), burst.value)
        }
        Text(hint, fontSize = 18.sp, color = if (done && burst.value > 0f) Color(0xFF8BD17C) else Color(0xFFB0BEC5))
        Text("${lit.size} lit · the pattern has ${m.target.size} square${if (m.target.size == 1) "" else "s"} to mirror", fontSize = 14.sp, color = Color(0xFF6B7A90))
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Button(onClick = { check() }, enabled = !done && lit.isNotEmpty()) { Text("✨ Check") }
            OutlinedButton(onClick = { lit.clear(); wrong = emptySet() }, enabled = !done) { Text("Clear") }
        }
    }
}

private fun DrawScope.glowSquare(tl: Offset, cell: Float, color: Color, strength: Float) {
    drawRoundRect(color.copy(alpha = 0.25f * strength), tl - Offset(2f, 2f), Size(cell + 4f, cell + 4f), CornerRadius(10.dp.toPx()))
}
