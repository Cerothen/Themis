package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.VectorConverter
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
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
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.Block
import io.github.cerothen.themis.domain.questions.BotPuzzle
import io.github.cerothen.themis.domain.questions.BotRouterTemplate
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.RunGate
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private fun Block.label() = when (this) {
    Block.Forward -> "↑ Forward"
    Block.Left -> "↺ Left"
    Block.Right -> "↻ Right"
    is Block.Repeat -> "Repeat ×$times"
}

private fun Block.color() = when (this) {
    Block.Forward -> Color(0xFF8FB8FF)
    Block.Left, Block.Right -> Color(0xFFC3A6FF)
    is Block.Repeat -> Color(0xFFFFC857)
}

/**
 * Bot Router (Ontario Math C3, coding): drag blocks into the program track, press Run, and watch
 * the robot follow it to the battery. Tap a block in the track to remove it. [onResult] gets
 * "solved", or the last program's text when the round is lost (three failed runs).
 */
@Composable
fun BotRouterGame(q: Question, onResult: (String) -> Unit) {
    val puzzle = q.bot ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate() }
    val program = remember(q) { mutableStateListOf<Block>() }
    var running by remember(q) { mutableStateOf(false) }
    var done by remember(q) { mutableStateOf(false) }
    var hint by remember(q) { mutableStateOf("Drag blocks into the program, then press Run") }
    val pos = remember(q) { Animatable(Offset(puzzle.start.x.toFloat(), puzzle.start.y.toFloat()), Offset.VectorConverter) }
    val heading = remember(q) { Animatable(puzzle.facing.ordinal * 90f) }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    val track = remember(q) { DropZone() }

    suspend fun reset() {
        pos.animateTo(Offset(puzzle.start.x.toFloat(), puzzle.start.y.toFloat()), spring(Spring.DampingRatioMediumBouncy))
        heading.animateTo(puzzle.facing.ordinal * 90f, spring(Spring.DampingRatioMediumBouncy))
    }

    fun run() {
        val now = SystemClock.elapsedRealtime()
        if (!gate.mayRun(now)) { hint = "Wait a moment, then try again."; return }
        val result = puzzle.run(program.toList())
        running = true
        scope.launch {
            var turns = puzzle.facing.ordinal * 90f
            var prev = result.trail.first().second
            for ((cell, dir) in result.trail.drop(1)) {
                if (dir != prev) {
                    turns += if (dir == prev.right()) 90f else -90f
                    heading.animateTo(turns, tween(200))
                    prev = dir
                } else {
                    pos.animateTo(Offset(cell.x.toFloat(), cell.y.toFloat()), tween(240))
                }
            }
            val lost = gate.record(SystemClock.elapsedRealtime(), result.end == BotPuzzle.End.REACHED)
            when (result.end) {
                BotPuzzle.End.REACHED -> {
                    hint = "Charged up!"
                    done = true
                    burst.animateTo(1f, tween(900))
                    onResult("solved")
                    return@launch
                }
                BotPuzzle.End.CRASHED -> hint = "Bonk! The robot hit a wall."
                BotPuzzle.End.STOPPED_SHORT -> hint = "The program ended before the battery."
                BotPuzzle.End.TOO_LONG -> hint = "Too many blocks: use at most ${puzzle.maxBlocks}. Try Repeat."
            }
            shake.animateTo(0f, keyframes { durationMillis = 420; -6f at 60; 6f at 140; -4f at 220; 4f at 300 })
            delay(400)
            if (lost) {
                done = true
                onResult(BotRouterTemplate.text(program.toList()).ifEmpty { "empty" })
            } else {
                hint += " ${3 - gate.fails} tries left."
                reset()
            }
            running = false
        }
    }

    @OptIn(ExperimentalLayoutApi::class)
    BoardAndControls(board = { side -> Canvas(Modifier.size(side)) {
            val cell = size.width / puzzle.size
            for (x in 0 until puzzle.size) for (y in 0 until puzzle.size) {
                val tl = Offset(x * cell, y * cell)
                val wall = io.github.cerothen.themis.domain.questions.Cell(x, y) in puzzle.walls
                drawRoundRect(
                    if (wall) Color(0xFF3A4A66) else Color(0xFF1E2636),
                    tl + Offset(2f, 2f), Size(cell - 4f, cell - 4f), CornerRadius(8.dp.toPx()),
                )
            }
            // Battery.
            val b = Offset((puzzle.battery.x + 0.5f) * cell, (puzzle.battery.y + 0.5f) * cell)
            drawRoundRect(Color(0xFF8BD17C), b - Offset(cell * 0.18f, cell * 0.28f), Size(cell * 0.36f, cell * 0.56f), CornerRadius(4.dp.toPx()))
            drawRect(Color(0xFF8BD17C), b - Offset(cell * 0.07f, cell * 0.36f), Size(cell * 0.14f, cell * 0.08f))
            // Robot: body and a nose pointing where it faces.
            val c = Offset((pos.value.x + 0.5f) * cell + shake.value, (pos.value.y + 0.5f) * cell)
            rotate(heading.value, c) {
                drawCircle(Color(0xFFFFC857), cell * 0.3f, c)
                drawPath(Path().apply {
                    moveTo(c.x + cell * 0.42f, c.y)
                    lineTo(c.x + cell * 0.2f, c.y - cell * 0.14f)
                    lineTo(c.x + cell * 0.2f, c.y + cell * 0.14f)
                    close()
                }, Color(0xFF1B2333))
                drawCircle(Color(0xFF1B2333), cell * 0.05f, c + Offset(cell * 0.06f, -cell * 0.1f))
                drawCircle(Color(0xFF1B2333), cell * 0.05f, c + Offset(cell * 0.06f, cell * 0.1f))
            }
            confetti(b, burst.value)
        } }) {
        Text(hint, fontSize = 18.sp, textAlign = TextAlign.Center, color = if (done) Color(0xFF8BD17C) else Color(0xFFB0BEC5))
        // Program track: drop blocks here; tap one to take it out.
        // The track wraps onto more lines rather than scrolling: maxBlocks keeps it short.
        FlowRow(
            track.modifier
                .fillMaxWidth()
                .heightIn(min = 56.dp)
                .border(2.dp, Color(0xFF8FB8FF), RoundedCornerShape(14.dp))
                .padding(8.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            if (program.isEmpty()) Text("Program: drop blocks here", color = Color(0xFF6B7A90))
            program.forEachIndexed { i, blk ->
                BlockChip(blk, Modifier.clickable(enabled = !running && !done) { program.removeAt(i) })
            }
        }
        Text("${program.size} of ${puzzle.maxBlocks} blocks", fontSize = 14.sp, color = Color(0xFF6B7A90))
        FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            puzzle.palette.forEach { blk ->
                DragChip(track, enabled = !running && !done, onDrop = {
                    if (program.size < puzzle.maxBlocks) { program += blk; true } else { hint = "No room: at most ${puzzle.maxBlocks} blocks."; false }
                }) { BlockChip(blk, Modifier) }
            }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Button(onClick = { run() }, enabled = !running && !done && program.isNotEmpty()) { Text("▶ Run") }
            OutlinedButton(onClick = { program.clear() }, enabled = !running && !done) { Text("Clear") }
        }
    }
}

@Composable
private fun BlockChip(b: Block, modifier: Modifier) {
    Box(
        modifier.background(b.color(), RoundedCornerShape(10.dp)).padding(horizontal = 10.dp, vertical = 8.dp),
        contentAlignment = Alignment.Center,
    ) { Text(b.label(), fontSize = 16.sp, fontWeight = FontWeight.Bold, color = Color(0xFF1B2333)) }
}
