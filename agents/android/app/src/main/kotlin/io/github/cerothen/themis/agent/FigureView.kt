package io.github.cerothen.themis.agent

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.questions.Figure
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.min
import kotlin.math.sin

private val Fill = Color(0xFF3A5A8C)
private val Line = Color(0xFF8FB8FF)
private val Label = Color(0xFFFFC857)

/** Draws a question's figure: a shape to name or count, a labelled rectangle, triangle or box, or a ruler. */
@Composable
fun FigureView(f: Figure, modifier: Modifier = Modifier) {
    val text = rememberTextMeasurer()
    Canvas(modifier.fillMaxWidth().widthIn(max = 420.dp).height(170.dp)) {
        val w = 4.dp.toPx()
        val c = Offset(size.width / 2, size.height / 2)
        val r = min(size.width, size.height) * 0.42f
        fun label(s: String, at: Offset) = text.measure(s, TextStyle(color = Label, fontSize = 16.sp)).let { drawText(it, topLeft = at - Offset(it.size.width / 2f, it.size.height / 2f)) }
        fun poly(points: List<Offset>) {
            val p = Path().apply { moveTo(points[0].x, points[0].y); points.drop(1).forEach { lineTo(it.x, it.y) }; close() }
            drawPath(p, Fill)
            drawPath(p, Line, style = Stroke(w))
        }
        fun regular(n: Int) = poly((0 until n).map { i -> val a = -PI / 2 + i * 2 * PI / n + (if (n == 4) PI / 4 else 0.0); c + Offset((cos(a) * r).toFloat(), (sin(a) * r).toFloat()) })
        when (f.shape) {
            "circle" -> { drawCircle(Fill, r, c); drawCircle(Line, r, c, style = Stroke(w)) }
            "triangle" -> regular(3)
            "square" -> regular(4)
            "pentagon" -> regular(5)
            "hexagon" -> regular(6)
            "octagon" -> regular(8)
            "rectangle" -> poly(listOf(c + Offset(-r * 1.5f, -r * 0.7f), c + Offset(r * 1.5f, -r * 0.7f), c + Offset(r * 1.5f, r * 0.7f), c + Offset(-r * 1.5f, r * 0.7f)))
            "rect" -> {
                val k = min(size.width * 0.8f / f.a, size.height * 0.7f / f.b)
                val tl = c - Offset(f.a * k / 2, f.b * k / 2)
                poly(listOf(tl, tl + Offset(f.a * k, 0f), tl + Offset(f.a * k, f.b * k), tl + Offset(0f, f.b * k)))
                if (f.labels) { label("${f.a}", Offset(c.x, tl.y - 12.dp.toPx())); label("${f.b}", Offset(tl.x - 14.dp.toPx(), c.y)) }
            }
            "tri" -> {
                val k = min(size.width * 0.8f / f.a, size.height * 0.75f / f.b)
                val bl = c + Offset(-f.a * k / 2, f.b * k / 2)
                val apex = Offset(bl.x + f.a * k * 0.35f, bl.y - f.b * k)
                poly(listOf(bl, bl + Offset(f.a * k, 0f), apex))
                drawLine(Label, apex, Offset(apex.x, bl.y), 2.dp.toPx())
                if (f.labels) { label("base ${f.a}", Offset(c.x, bl.y + 12.dp.toPx())); label("h ${f.b}", Offset(apex.x + 24.dp.toPx(), c.y)) }
            }
            "box" -> drawBox(f, c, text)
            "ruler" -> drawRuler(f.a, text)
        }
    }
}

private fun DrawScope.drawBox(f: Figure, c: Offset, text: TextMeasurer) {
    val k = min(size.width * 0.55f / f.a, size.height * 0.55f / f.b)
    val dx = f.c * k * 0.45f
    val front = c - Offset(f.a * k / 2 + dx / 2, f.b * k / 2 - dx / 2)
    val fw = f.a * k
    val fh = f.b * k
    val stroke = Stroke(3.dp.toPx())
    fun quad(a: Offset, b: Offset, cc: Offset, d: Offset, color: Color) {
        val p = Path().apply { moveTo(a.x, a.y); lineTo(b.x, b.y); lineTo(cc.x, cc.y); lineTo(d.x, d.y); close() }
        drawPath(p, color); drawPath(p, Line, style = stroke)
    }
    val o = Offset(dx, -dx)
    quad(front, front + Offset(fw, 0f), front + Offset(fw, 0f) + o, front + o, Color(0xFF4A6FA5))
    quad(front + Offset(fw, 0f), front + Offset(fw, fh), front + Offset(fw, fh) + o, front + Offset(fw, 0f) + o, Color(0xFF2E4A75))
    quad(front, front + Offset(fw, 0f), front + Offset(fw, fh), front + Offset(0f, fh), Fill)
    if (f.labels) {
        fun label(s: String, at: Offset) = text.measure(s, TextStyle(color = Label, fontSize = 15.sp)).let { drawText(it, topLeft = at - Offset(it.size.width / 2f, it.size.height / 2f)) }
        label("${f.a}", front + Offset(fw / 2, fh + 12.dp.toPx()))
        label("${f.b}", front + Offset(-14.dp.toPx(), fh / 2))
        label("${f.c}", front + Offset(fw + dx / 2 + 14.dp.toPx(), fh - dx / 2))
    }
}

/** A ruler from 0 with a coloured bar from 0 to [len] cm to read off. */
private fun DrawScope.drawRuler(len: Int, text: TextMeasurer) {
    val total = maxOf(len + 2, 10)
    val x0 = 16.dp.toPx()
    val step = (size.width - 2 * x0) / total
    val top = size.height * 0.45f
    drawRect(Color(0xFFFFC857), Offset(x0, top - 30.dp.toPx()), Size(len * step, 12.dp.toPx()))
    drawRect(Color(0xFFE8D9A8), Offset(x0 - 6.dp.toPx(), top), Size(total * step + 12.dp.toPx(), 46.dp.toPx()))
    for (i in 0..total) {
        val x = x0 + i * step
        drawLine(Color(0xFF3A2F1A), Offset(x, top), Offset(x, top + 18.dp.toPx()), 2.dp.toPx())
        val m = text.measure("$i", TextStyle(color = Color(0xFF3A2F1A), fontSize = 12.sp))
        drawText(m, topLeft = Offset(x - m.size.width / 2f, top + 20.dp.toPx()))
    }
}
