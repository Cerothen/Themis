package io.github.cerothen.themis.agent

import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/**
 * The Screen Time Tank: fills as minutes are earned toward this block's cap. Earning never
 * drains a timer; time on this screen is not counted (the app is always allowed).
 */
@Composable
fun EarnTank(earnedSeconds: Long, capSeconds: Long, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    val fill by animateFloatAsState(
        if (capSeconds > 0) (earnedSeconds.toFloat() / capSeconds).coerceIn(0f, 1f) else 0f,
        spring(dampingRatio = Spring.DampingRatioMediumBouncy, stiffness = Spring.StiffnessLow),
        label = "tank",
    )
    Column(modifier.widthIn(max = 320.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        val colors = MaterialTheme.colorScheme
        Canvas(Modifier.fillMaxWidth().height(28.dp)) {
            val r = CornerRadius(size.height / 2)
            drawRoundRect(colors.surfaceVariant, cornerRadius = r)
            if (fill > 0f) {
                drawRoundRect(Color(0xFF8BD17C), size = Size(size.width * fill, size.height), cornerRadius = r)
                // A wave on the surface so the tank reads as liquid.
                val x = size.width * fill
                drawCircle(Color(0xFFB7F0A8).copy(alpha = 0.6f), size.height * 0.22f, Offset(x - size.height * 0.4f, size.height * 0.35f))
            }
            drawRoundRect(colors.primary, cornerRadius = r, style = Stroke(2.dp.toPx()))
        }
        Text(stringResource(R.string.earned_of, context.duration(earnedSeconds), context.duration(capSeconds)), fontSize = 14.sp, color = colors.onSurfaceVariant, textAlign = TextAlign.Center)
    }
}
