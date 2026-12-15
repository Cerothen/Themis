package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.MarketPuzzle
import io.github.cerothen.themis.domain.questions.Question
import io.github.cerothen.themis.domain.questions.RunGate
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

/**
 * Market & Vault (Ontario Math F, financial literacy): drag Canadian coins and bills into the
 * vault, tap one inside to take it back out, then lock the vault. Two wrong locks end the round;
 * locking again within 1.5 s is refused. [onResult] gets the amount in the vault.
 */
@Composable
fun MarketGame(q: Question, onResult: (String) -> Unit) {
    val m = q.market ?: return
    val scope = rememberCoroutineScope()
    val gate = remember(q) { RunGate(maxFails = 2) }
    val vault = remember(q) { DropZone() }
    val inside = remember(q) { mutableStateListOf<Int>() }
    var hint by remember(q) { mutableStateOf("Drag money into the vault") }
    var done by remember(q) { mutableStateOf(false) }
    val shake = remember(q) { Animatable(0f) }
    val burst = remember(q) { Animatable(0f) }

    fun lock() {
        val now = SystemClock.elapsedRealtime()
        if (!gate.mayRun(now)) { hint = "Count it again first."; return }
        val ok = m.check(inside)
        val lost = gate.record(now, ok)
        val total = inside.sum()
        if (ok) {
            done = true
            hint = "Vault locked!"
            scope.launch { burst.animateTo(1f, tween(900)); onResult(MarketPuzzle.cents(total)) }
            return
        }
        hint = when {
            total > m.target -> "Too much: that's ${MarketPuzzle.cents(total)}."
            total < m.target -> "Not enough: that's ${MarketPuzzle.cents(total)}."
            else -> "Right amount, but use at most ${m.maxPieces} pieces."
        }
        scope.launch {
            shake.animateTo(0f, keyframes { durationMillis = 420; -8f at 60; 8f at 140; -5f at 220; 5f at 300 })
            if (lost) { done = true; onResult(MarketPuzzle.cents(total) + if (total == m.target) " in ${inside.size} pieces" else "") }
        }
    }

    // The vault takes whatever height the price line, coins and button leave, so nothing scrolls.
    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        if (m.price > 0) Text("Price ${MarketPuzzle.cents(m.price)} · paid ${MarketPuzzle.cents(m.paid)}", fontSize = 18.sp, color = Color(0xFFB0BEC5))
        Box(
            vault.modifier
                .offset { IntOffset(shake.value.roundToInt(), 0) }
                .fillMaxWidth()
                .weight(1f)
                .heightIn(min = 90.dp)
                .background(Color(0xFF263042), RoundedCornerShape(18.dp))
                .border(3.dp, if (done) Color(0xFF8BD17C) else Color(0xFF8FB8FF), RoundedCornerShape(18.dp))
                .padding(12.dp),
        ) {
            if (inside.isEmpty()) Text("Vault", color = Color(0xFF6B7A90), modifier = Modifier.align(Alignment.Center), fontSize = 22.sp)
            @OptIn(ExperimentalLayoutApi::class)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                inside.forEachIndexed { i, c -> Money(c, Modifier.clickable(enabled = !done) { inside.removeAt(i) }) }
            }
            Canvas(Modifier.matchParentSize()) { confetti(Offset(size.width / 2, size.height / 2), burst.value) }
        }
        Text(hint, fontSize = 18.sp, color = if (done) Color(0xFF8BD17C) else Color(0xFFB0BEC5))
        @OptIn(ExperimentalLayoutApi::class)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            m.money.forEach { c ->
                DragChip(vault, enabled = !done, onDrop = { if (inside.size < 40) { inside += c; true } else false }) { Money(c, Modifier) }
            }
        }
        Button(onClick = { lock() }, enabled = !done && inside.isNotEmpty()) { Text("🔒 Lock the vault") }
    }
}

/** A coin (circle) or bill (rectangle) drawn with Canvas, coloured like Canadian money. */
@Composable
private fun Money(cents: Int, modifier: Modifier) {
    val bill = cents >= 500
    val (fill, rim) = when (cents) {
        5, 10, 25 -> Color(0xFFCFD8DC) to Color(0xFF90A4AE)
        100 -> Color(0xFFE6B84C) to Color(0xFFB8860B)
        200 -> Color(0xFFE6B84C) to Color(0xFFCFD8DC)
        500 -> Color(0xFF6FA8DC) to Color(0xFF3D6FA3)
        1000 -> Color(0xFFB085D6) to Color(0xFF7A4FA3)
        else -> Color(0xFF8BD17C) to Color(0xFF4E8F41)
    }
    val coinSize = when (cents) { 10 -> 40.dp; 5 -> 46.dp; 25 -> 52.dp; 100 -> 56.dp; else -> 60.dp }
    Box(modifier.size(if (bill) 96.dp else coinSize, if (bill) 52.dp else coinSize), contentAlignment = Alignment.Center) {
        Canvas(Modifier.size(if (bill) 96.dp else coinSize, if (bill) 52.dp else coinSize)) {
            if (bill) {
                drawRoundRect(fill, cornerRadius = CornerRadius(6.dp.toPx()))
                drawRoundRect(rim, cornerRadius = CornerRadius(6.dp.toPx()), style = Stroke(3.dp.toPx()))
            } else {
                drawCircle(rim)
                drawCircle(fill, size.minDimension / 2 - 4.dp.toPx())
                if (cents == 200) drawCircle(rim, size.minDimension / 4)
            }
        }
        Text(MarketPuzzle.cents(cents).replace(".00", ""), fontSize = if (bill) 18.sp else 13.sp, fontWeight = FontWeight.Bold, color = Color(0xFF1B2333))
    }
}
