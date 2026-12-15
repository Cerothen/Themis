package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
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
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.RunGate
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

private val Steel = Color(0xFF3A4A66)
private val Hot = Color(0xFFFFB86B)

/**
 * Word Forge (Ontario Language B, spelling): the word is read aloud; the child drags or taps
 * magnetic letter tiles into the slots. A full row is checked at once: right letters glow and
 * stay, wrong ones flash and drop back to the tray. Three wrong words end the round.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun WordForgeGame(q: Question, onResult: (String) -> Unit) {
    val f = q.forge ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 3) }
    // slots[i] is the index into f.tiles placed there, or -1.
    val slots = remember(q) { mutableStateListOf(*Array(f.word.length) { -1 }) }
    val locked = remember(q) { mutableStateListOf(*Array(f.word.length) { false }) }
    var wrong by remember(q) { mutableStateOf(emptySet<Int>()) }
    var hint by remember(q) { mutableStateOf("Listen, then drag the letters into the slots") }
    var done by remember(q) { mutableStateOf(false) }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }
    val row = remember(q) { DropZone() }

    fun check() {
        val built = slots.joinToString("") { f.tiles[it].toString() }
        val lost = gate.record(SystemClock.elapsedRealtime(), f.check(built))
        if (f.check(built)) {
            done = true
            hint = "Forged it!"
            scope.launch { burst.animateTo(1f, tween(900)); onResult(f.word) }
            return
        }
        val bad = slots.indices.filter { f.tiles[slots[it]].lowercaseChar() != f.word[it].lowercaseChar() }.toSet()
        wrong = bad
        hint = if (lost) "The word was \"${f.word}\"." else "${bad.size} letter${if (bad.size == 1) " is" else "s are"} in the wrong place. ${3 - gate.fails} tries left."
        scope.launch {
            shake.animateTo(0f, keyframes { durationMillis = 420; -8f at 60; 8f at 140; -5f at 220; 5f at 300 })
            delay(500)
            if (lost) { done = true; onResult(built); return@launch }
            slots.indices.forEach { if (it in bad) slots[it] = -1 else locked[it] = true }
            wrong = emptySet()
        }
    }

    fun place(tile: Int): Boolean {
        val i = slots.indexOf(-1)
        if (done || i < 0) return false
        slots[i] = tile
        if (slots.none { it == -1 }) check()
        return true
    }

    BoxWithConstraints(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        val n = f.word.length
        val slot = minOf(68.dp, (maxWidth - 6.dp * (n - 1)) / n)
        val tile = minOf(68.dp, maxOf(44.dp, slot))
        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(20.dp)) {
            Box(contentAlignment = Alignment.Center) {
                Row(
                    row.modifier.offset { IntOffset(shake.value.roundToInt(), 0) },
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    for (i in 0 until n) {
                        val t = slots[i]
                        val glow by animateFloatAsState(if (locked[i] || done) 1f else 0f, spring(Spring.DampingRatioMediumBouncy), label = "glow")
                        Box(
                            Modifier.size(slot, slot * 1.15f)
                                .background(if (t >= 0) Hot.copy(alpha = 0.25f + 0.5f * glow) else Color(0xFF1E2636), RoundedCornerShape(10.dp))
                                .border(3.dp, if (i in wrong) Color(0xFFFF8A80) else if (glow > 0.5f) Color(0xFF8BD17C) else Steel, RoundedCornerShape(10.dp))
                                .clickable(enabled = t >= 0 && !locked[i] && !done) { slots[i] = -1 },
                            contentAlignment = Alignment.Center,
                        ) {
                            if (t >= 0) Text(f.tiles[t].uppercase(), fontSize = (slot.value * 0.5f).sp, fontWeight = FontWeight.Bold, color = Color.White)
                        }
                    }
                }
                Canvas(Modifier.matchParentSize()) { confetti(Offset(size.width / 2, size.height / 2), burst.value) }
            }
            Text(hint, fontSize = 18.sp, textAlign = TextAlign.Center, color = if (done && burst.value > 0f) Color(0xFF8BD17C) else Color(0xFFB0BEC5))
            FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                f.tiles.forEachIndexed { idx, ch ->
                    val used = idx in slots
                    val pop by animateFloatAsState(if (used) 0.6f else 1f, spring(Spring.DampingRatioMediumBouncy), label = "pop")
                    Box(Modifier.scale(pop)) {
                        DragChip(row, enabled = !used && !done, onDrop = { place(idx) }) {
                            Box(
                                Modifier.size(tile).background(if (used) Color(0xFF263042) else Steel, RoundedCornerShape(12.dp))
                                    .border(2.dp, Color(0xFF8FB8FF), RoundedCornerShape(12.dp))
                                    .clickable(enabled = !used && !done) { place(idx) },
                                contentAlignment = Alignment.Center,
                            ) { Text(ch.uppercase(), fontSize = (tile.value * 0.5f).sp, fontWeight = FontWeight.Bold, color = if (used) Color(0xFF6B7A90) else Color.White) }
                        }
                    }
                }
            }
            OutlinedButton(onClick = { slots.indices.forEach { if (!locked[it]) slots[it] = -1 } }, enabled = !done) { Text("Clear") }
        }
    }
}
