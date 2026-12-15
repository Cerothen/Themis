package io.github.cerothen.themis.agent

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.VectorConverter
import androidx.compose.animation.core.spring
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.background
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.unit.Dp
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.layout.boundsInRoot
import kotlinx.coroutines.launch
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin

/** Shared look and feel for the earning games: confetti, drop zones and draggable chips. */
val GameConfetti = listOf(Color(0xFFFFC857), Color(0xFF8BD17C), Color(0xFF8FB8FF), Color(0xFFFF8FB1), Color(0xFFC3A6FF))

/** Draws a confetti burst from [center] at progress [p] (0 to 1). */
fun DrawScope.confetti(center: Offset, p: Float) {
    if (p <= 0f || p >= 1f) return
    for (i in 0 until 36) {
        val dir = i * (2 * PI / 36) + (i % 3) * 0.2
        val dist = p * (90 + (i % 5) * 28).dp.toPx()
        val pos = Offset(center.x + (cos(dir) * dist).toFloat(), center.y + (sin(dir) * dist).toFloat() + p * p * 60.dp.toPx())
        rotate(p * 540f + i * 20, pos) {
            drawRect(GameConfetti[i % GameConfetti.size].copy(alpha = 1f - p), pos - Offset(5.dp.toPx(), 3.dp.toPx()), Size(10.dp.toPx(), 6.dp.toPx()))
        }
    }
}

/** Tracks a drop zone's bounds in root coordinates. */
class DropZone {
    var bounds by mutableStateOf(Rect.Zero)
    val modifier: Modifier get() = Modifier.onGloballyPositioned { bounds = it.boundsInRoot() }
}

/**
 * A chip the child drags onto [zone]. Let go over it and [onDrop] decides: the chip always
 * springs back to the tray (supplies are endless), bouncing more when the drop was refused.
 */
@Composable
fun DragChip(zone: DropZone, enabled: Boolean, onDrop: () -> Boolean, content: @Composable () -> Unit) =
    DragChip(listOf(zone), enabled, { onDrop() }, content)

/** A chip that can be dropped on any of [zones]; [onDrop] gets the index of the zone it landed on. */
@Composable
fun DragChip(zones: List<DropZone>, enabled: Boolean, onDrop: (Int) -> Boolean, content: @Composable () -> Unit) {
    val scope = rememberCoroutineScope()
    val offset = remember { Animatable(Offset.Zero, Offset.VectorConverter) }
    var center by remember { mutableStateOf(Offset.Zero) }
    val bouncy = spring<Offset>(dampingRatio = Spring.DampingRatioMediumBouncy, stiffness = Spring.StiffnessMediumLow)
    Box(
        Modifier
            .onGloballyPositioned { center = it.positionInRoot() + Offset(it.size.width / 2f, it.size.height / 2f) }
            .offset { IntOffset(offset.value.x.roundToInt(), offset.value.y.roundToInt()) }
            .alpha(if (enabled) 1f else 0.45f)
            .pointerInput(enabled, zones) {
                if (!enabled) return@pointerInput
                detectDragGestures(
                    onDragEnd = {
                        scope.launch {
                            val at = center + offset.value
                            val hit = zones.indexOfFirst { it.bounds.contains(at) }
                            if (hit >= 0) onDrop(hit)
                            offset.animateTo(Offset.Zero, bouncy)
                        }
                    },
                    onDragCancel = { scope.launch { offset.animateTo(Offset.Zero, bouncy) } },
                ) { change, drag ->
                    change.consume()
                    scope.launch { offset.snapTo(offset.value + drag) }
                }
            },
        contentAlignment = Alignment.Center,
    ) { content() }
}

/**
 * Lays out a square game board and its controls so both fit the space given, with no scrolling:
 * side by side when the space is wider than tall (landscape tablets), stacked otherwise. The
 * controls are measured first; the board gets the largest square left and is passed its side.
 */
@Composable
fun BoardAndControls(board: @Composable (side: Dp) -> Unit, controls: @Composable ColumnScope.() -> Unit) {
    BoxWithConstraints(Modifier.fillMaxSize()) {
        if (maxWidth > maxHeight * 1.15f) {
            Row(Modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(20.dp), verticalAlignment = Alignment.CenterVertically) {
                BoxWithConstraints(Modifier.weight(0.55f).fillMaxHeight(), contentAlignment = Alignment.Center) { board(minOf(maxWidth, maxHeight)) }
                Column(
                    Modifier.weight(0.45f),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                    content = controls,
                )
            }
        } else {
            Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
                BoxWithConstraints(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) { board(minOf(maxWidth, maxHeight)) }
                controls()
            }
        }
    }
}

/**
 * ViewportPolicy.SCROLL_WITH_SCRIM, for grade 4 to 8 reading passages only: the text scrolls,
 * with a fade at the bottom and a "Scroll for more ↓" badge until the end is reached.
 */
@Composable
fun ScrollWithScrim(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    val state = androidx.compose.foundation.rememberScrollState()
    // derivedStateOf: recompose only when the badge should appear or go, not on every scrolled pixel.
    val more by androidx.compose.runtime.remember { androidx.compose.runtime.derivedStateOf { state.value < state.maxValue } }
    Box(modifier) {
        Column(Modifier.fillMaxSize().verticalScroll(state), content = content)
        if (more) {
            Box(
                Modifier.align(Alignment.BottomCenter).fillMaxWidth().height(56.dp)
                    .background(androidx.compose.ui.graphics.Brush.verticalGradient(listOf(Color.Transparent, Color(0xFF121212)))),
            )
            androidx.compose.material3.Text(
                "Scroll for more ↓",
                Modifier.align(Alignment.BottomCenter).background(Color(0xFF263042), androidx.compose.foundation.shape.RoundedCornerShape(12.dp))
                    .padding(horizontal = 12.dp, vertical = 6.dp),
                color = Color(0xFFB0BEC5),
            )
        }
    }
}
