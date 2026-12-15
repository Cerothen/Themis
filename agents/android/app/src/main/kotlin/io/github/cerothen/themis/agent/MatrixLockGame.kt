package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.material3.FilledTonalButton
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
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.Cell
import io.github.cerothen.themis.domain.questions.MatrixOp
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.RunGate
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

private val Gem = Color(0xFF8FB8FF)
private val Goal = Color(0xFFFFC857)

private fun MatrixOp.label() = when (this) {
    MatrixOp.ROTATE -> "↻ Turn"
    MatrixOp.FLIP_H -> "↔ Flip"
    MatrixOp.FLIP_V -> "↕ Flip"
}

private fun DrawScope.pattern(n: Int, cells: Set<Cell>, on: Color) {
    val cell = size.width / n
    for (y in 0 until n) for (x in 0 until n) {
        val lit = Cell(x, y) in cells
        drawRoundRect(if (lit) on else Color(0xFF1E2636), Offset(x * cell + 3f, y * cell + 3f), Size(cell - 6f, cell - 6f), CornerRadius(8.dp.toPx()))
    }
}

/**
 * Matrix Lock (Ontario Math E, rotations and reflections): turn and flip the blue pattern until
 * it matches the gold lock. Each move animates (a quarter turn, or a flip about its axis). The
 * lock opens on a match; running out of moves resets, and the second time ends the round.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MatrixLockGame(q: Question, onResult: (String) -> Unit) {
    val m = q.matrix ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 2, minGapMs = 0) }
    var cells by remember(q) { mutableStateOf(m.start) }
    val moves = remember(q) { mutableStateListOf<MatrixOp>() }
    var busy by remember(q) { mutableStateOf(false) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Make the blue pattern match the gold lock") }
    val turn = remember(q) { Animatable(0f) }
    val flipX = remember(q) { Animatable(1f) }
    val flipY = remember(q) { Animatable(1f) }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }

    fun move(op: MatrixOp) {
        if (busy || done) return
        busy = true
        scope.launch {
            when (op) {
                MatrixOp.ROTATE -> { turn.animateTo(90f, tween(260)); cells = m.apply(op, cells); turn.snapTo(0f) }
                MatrixOp.FLIP_H -> { flipX.animateTo(-1f, tween(300)); cells = m.apply(op, cells); flipX.snapTo(1f) }
                MatrixOp.FLIP_V -> { flipY.animateTo(-1f, tween(300)); cells = m.apply(op, cells); flipY.snapTo(1f) }
            }
            moves += op
            when {
                m.check(cells) -> {
                    done = true
                    hint = if (moves.size == m.minMoves) "Unlocked in the fewest moves!" else "Unlocked!"
                    burst.animateTo(1f, tween(900))
                    onResult("solved")
                }
                moves.size >= m.maxMoves -> {
                    val lost = gate.record(SystemClock.elapsedRealtime(), false)
                    hint = if (lost) "Out of moves." else "Out of moves. Look at the lock again: one more try."
                    shake.animateTo(0f, keyframes { durationMillis = 420; -8f at 60; 8f at 140; -5f at 220; 5f at 300 })
                    delay(400)
                    if (lost) { done = true; onResult(moves.joinToString(" ") { it.name.lowercase() }) }
                    else { cells = m.start; moves.clear() }
                }
            }
            busy = false
        }
    }

    BoardAndControls(board = { side ->
        Canvas(
            Modifier.size(side * 0.92f)
                .offset { IntOffset(shake.value.roundToInt(), 0) }
                .graphicsLayer { rotationZ = turn.value; scaleX = flipX.value; scaleY = flipY.value },
        ) {
            pattern(m.size, cells, if (done) Color(0xFF8BD17C) else Gem)
            drawRoundRect(Gem, cornerRadius = CornerRadius(10.dp.toPx()), style = Stroke(3.dp.toPx()))
            confetti(Offset(size.width / 2, size.height / 2), burst.value)
        }
    }) {
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
            Text("Lock", fontSize = 18.sp, color = Goal)
            Canvas(Modifier.size(96.dp)) {
                pattern(m.size, m.target, Goal)
                drawRoundRect(Goal, cornerRadius = CornerRadius(8.dp.toPx()), style = Stroke(2.dp.toPx()))
            }
        }
        Text(hint, fontSize = 18.sp, textAlign = TextAlign.Center, color = if (done) Color(0xFF8BD17C) else Color(0xFFB0BEC5))
        Text("${moves.size} of ${m.maxMoves} moves", fontSize = 14.sp, color = Color(0xFF6B7A90))
        FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            m.ops.forEach { op -> FilledTonalButton(onClick = { move(op) }, enabled = !busy && !done) { Text(op.label(), fontSize = 18.sp) } }
        }
        OutlinedButton(onClick = { cells = m.start; moves.clear() }, enabled = !busy && !done && moves.isNotEmpty()) { Text("Start over") }
    }
}
