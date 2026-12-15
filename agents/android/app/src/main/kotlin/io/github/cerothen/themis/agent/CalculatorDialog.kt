package io.github.cerothen.themis.agent

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import io.github.cerothen.themis.domain.questions.Calculator

/** A grade-appropriate calculator (keys from [Calculator.keys]); it only helps, it never answers for the child. */
@Composable
fun CalculatorDialog(grade: String, onClose: () -> Unit) {
    var expr by remember { mutableStateOf("") }
    var shown by remember { mutableStateOf("0") }
    val extra = Calculator.keys(grade)
    fun press(k: String) {
        when (k) {
            "C" -> { expr = ""; shown = "0" }
            "⌫" -> { expr = expr.dropLast(1); shown = expr.ifEmpty { "0" } }
            "=" -> {
                val v = Calculator.eval(expr)
                if (v == null) shown = "Oops" else { expr = Calculator.format(v); shown = expr }
            }
            "x²" -> { expr += "²"; shown = expr }
            "±" -> { expr = if (expr.startsWith("−(") && expr.endsWith(")")) expr.drop(2).dropLast(1) else if (expr.isEmpty()) "−" else "−($expr)"; shown = expr }
            else -> { expr += k; shown = expr }
        }
    }
    Dialog(onDismissRequest = onClose) {
        Surface(shape = RoundedCornerShape(20.dp), tonalElevation = 6.dp, modifier = Modifier.widthIn(max = 360.dp)) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("🧮 Calculator", style = MaterialTheme.typography.titleMedium)
                Surface(shape = RoundedCornerShape(10.dp), color = MaterialTheme.colorScheme.surfaceVariant, modifier = Modifier.fillMaxWidth()) {
                    Text(shown, fontSize = if (shown.length > 14) 20.sp else 30.sp, textAlign = TextAlign.End, maxLines = 2, modifier = Modifier.padding(12.dp))
                }
                val rows = mutableListOf(listOf("7", "8", "9"), listOf("4", "5", "6"), listOf("1", "2", "3"), listOf("0", "C", "⌫"))
                if ("." in extra) rows[3] = listOf("0", ".", "⌫")
                val ops = extra.filter { it != "." }
                rows.forEachIndexed { i, r ->
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        r.forEach { k -> Key(k, Modifier.weight(1f)) { press(it) } }
                        ops.getOrNull(i)?.let { k -> Key(k, Modifier.weight(1f), op = true) { press(it) } }
                    }
                }
                ops.drop(4).chunked(4).forEach { r ->
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) { r.forEach { k -> Key(k, Modifier.weight(1f), op = true) { press(it) } } }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if ("." in extra) Key("C", Modifier.weight(1f)) { press(it) }
                    Key("=", Modifier.weight(2f), op = true) { press(it) }
                }
                TextButton(onClick = onClose, modifier = Modifier.fillMaxWidth()) { Text("Close") }
            }
        }
    }
}

@Composable
private fun Key(k: String, modifier: Modifier, op: Boolean = false, onPress: (String) -> Unit) {
    FilledTonalButton(onClick = { onPress(k) }, modifier = modifier.height(48.dp), shape = RoundedCornerShape(10.dp),
        colors = if (op) androidx.compose.material3.ButtonDefaults.filledTonalButtonColors(containerColor = MaterialTheme.colorScheme.primaryContainer) else androidx.compose.material3.ButtonDefaults.filledTonalButtonColors(),
    ) { Text(k, fontSize = 20.sp) }
}
