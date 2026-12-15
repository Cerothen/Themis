package io.github.cerothen.themis.agent

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.VectorConverter
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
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
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.min
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.Question
import kotlinx.coroutines.launch

/**
 * Matching by dragging: pull a line from an item on the left to its partner on the right. A right
 * link stays as a glowing cable; a wrong one flashes and the cable springs back. More wrong links
 * than there are pairs ends the round, so dragging to everything never pays. [onResult] gets the
 * question's answer when every pair is linked, or "wrong".
 */
@Composable
fun MatchingGame(q: Question, onResult: (String) -> Unit) {
    val rights = remember(q) { q.pairs.map { it.second }.shuffled(java.util.Random(q.seed)) }
    val leftBounds = remember(q) { mutableStateMapOf<String, Rect>() }
    val rightBounds = remember(q) { mutableStateMapOf<String, Rect>() }
    var matched by remember(q) { mutableStateOf(setOf<String>()) }
    var dragFrom by remember(q) { mutableStateOf<String?>(null) }
    val tip = remember(q) { Animatable(Offset.Zero, Offset.VectorConverter) }
    var flash by remember(q) { mutableStateOf<String?>(null) }
    var wrongLinks by remember(q) { mutableStateOf(0) }
    var origin by remember { mutableStateOf(Offset.Zero) }
    val pop = remember(q) { Animatable(1f) }
    val scope = rememberCoroutineScope()
    val done = matched.size == q.pairs.size

    BoxWithConstraints(Modifier.fillMaxSize().onGloballyPositioned { origin = it.positionInRoot() }, contentAlignment = Alignment.Center) {
        val n = q.pairs.size.coerceAtLeast(1)
        val cardH = min(72.dp, (maxHeight - 12.dp * (n - 1)) / n)
        val cardW = min(240.dp, maxWidth * 0.36f)
        Row(horizontalArrangement = Arrangement.spacedBy(maxWidth * 0.16f), verticalAlignment = Alignment.CenterVertically) {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                q.pairs.forEach { (l, _) ->
                    Card(
                        l, cardW, cardH,
                        color = if (l in matched) Color(0xFF8BD17C) else if (dragFrom == l) Color(0xFF8FB8FF) else Color(0xFF2B3548),
                        modifier = Modifier
                            .onGloballyPositioned { leftBounds[l] = it.boundsInRoot() }
                            .pointerInput(l, matched) {
                                if (l in matched) return@pointerInput
                                detectDragGestures(
                                    onDragStart = { at ->
                                        dragFrom = l
                                        flash = null
                                        scope.launch { tip.snapTo((leftBounds[l]?.topLeft ?: Offset.Zero) + at) }
                                    },
                                    onDragEnd = {
                                        val target = rightBounds.entries.firstOrNull { it.value.contains(tip.value) }?.key
                                        when {
                                            target == null -> dragFrom = null
                                            (l to target) in q.pairs -> {
                                                matched = matched + l
                                                dragFrom = null
                                                scope.launch {
                                                    pop.snapTo(1.8f)
                                                    pop.animateTo(1f, spring(Spring.DampingRatioMediumBouncy))
                                                    if (matched.size == q.pairs.size) onResult(q.answer)
                                                }
                                            }
                                            else -> {
                                                flash = target
                                                wrongLinks++
                                                scope.launch {
                                                    val home = leftBounds[l]?.centerRight ?: Offset.Zero
                                                    tip.animateTo(home, spring(Spring.DampingRatioMediumBouncy, Spring.StiffnessMedium))
                                                    dragFrom = null
                                                    if (wrongLinks > q.pairs.size) onResult("wrong")
                                                }
                                            }
                                        }
                                    },
                                    onDragCancel = { dragFrom = null },
                                ) { change, drag ->
                                    change.consume()
                                    scope.launch { tip.snapTo(tip.value + drag) }
                                }
                            },
                    )
                }
            }
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                rights.forEach { r ->
                    val linked = q.pairs.any { it.second == r && it.first in matched }
                    Card(
                        r, cardW, cardH,
                        color = when { linked -> Color(0xFF8BD17C); flash == r -> Color(0xFF8C2F2F); else -> Color(0xFF2B3548) },
                        modifier = Modifier.onGloballyPositioned { rightBounds[r] = it.boundsInRoot() },
                    )
                }
            }
        }
        // Cables: linked pairs, and the one being dragged.
        Canvas(Modifier.fillMaxSize()) {
            for (l in matched) {
                val r = q.pairs.first { it.first == l }.second
                val a = leftBounds[l]?.centerRight ?: continue
                val b = rightBounds[r]?.centerLeft ?: continue
                drawLine(Color(0xFF8BD17C).copy(alpha = 0.35f), a - origin, b - origin, 12.dp.toPx() * pop.value.coerceAtMost(1.4f), StrokeCap.Round)
                drawLine(Color(0xFF8BD17C), a - origin, b - origin, 4.dp.toPx(), StrokeCap.Round)
            }
            dragFrom?.let { l ->
                val a = leftBounds[l]?.centerRight ?: return@let
                drawLine(Color(0xFF8FB8FF), a - origin, tip.value - origin, 5.dp.toPx(), StrokeCap.Round)
                drawCircle(Color(0xFF8FB8FF), 10.dp.toPx(), tip.value - origin)
            }
            if (done) confetti(Offset(size.width / 2, size.height / 2), (pop.value - 1f).coerceIn(0f, 0.99f))
        }
    }
}

@Composable
private fun Card(text: String, w: androidx.compose.ui.unit.Dp, h: androidx.compose.ui.unit.Dp, color: Color, modifier: Modifier) {
    Box(
        modifier.size(w, h).background(color, RoundedCornerShape(14.dp)).border(2.dp, Color(0xFF8FB8FF).copy(alpha = 0.4f), RoundedCornerShape(14.dp)),
        contentAlignment = Alignment.Center,
    ) { Text(text, fontSize = if (text.length > 8) 18.sp else 24.sp, color = Color.White) }
}
