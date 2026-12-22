package io.github.cerothen.themis.agent

import android.os.SystemClock
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.Credential
import io.github.cerothen.themis.domain.DotPattern
import io.github.cerothen.themis.domain.PinGuard
import io.github.cerothen.themis.domain.PinHash
import io.github.cerothen.themis.domain.Symbols
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/** Checks secrets against their hashes. Wrong tries are counted for as long as the app runs, so closing a screen doesn't reset them. */
object SignIn {
    private val lock = Mutex()
    private val guards = mutableMapOf<String, Pair<String, PinGuard>>()

    /** Checks [secret] against [child]'s sign-in; null means there is nothing to check. */
    suspend fun check(child: ChildRules, secret: String): PinGuard.Result? = check(child.id, child.credential?.takeIf { it.kind != Credential.NONE }?.hash, secret, 0) {}

    /** Checks the device PIN. Its failures are kept across restarts. */
    suspend fun checkDevicePin(store: Store, pin: String): PinGuard.Result? {
        // Debug builds only: BuildConfig.DEV_ADMIN_PIN is empty in release.
        if (BuildConfig.DEV_ADMIN_PIN.isNotEmpty() && pin == BuildConfig.DEV_ADMIN_PIN) return PinGuard.Result.Ok
        return check("device", store.rules?.device?.overridePinHash?.ifEmpty { null }, pin, store.pinFailures) { store.pinFailures = it }
    }

    private suspend fun check(id: String, hash: String?, secret: String, failures: Int, keep: (Int) -> Unit): PinGuard.Result? = withContext(Dispatchers.Default) {
        lock.withLock {
            val decoded = hash?.let(PinHash::decodeOrNull) ?: return@withContext null
            val guard = guards[id]?.takeIf { it.first == hash }?.second ?: PinGuard(decoded, failures).also { guards[id] = hash to it }
            guard.check(secret, SystemClock.elapsedRealtime()).also { keep(guard.failures); DebugLog.i("SignIn", "${if (id == "device") "device PIN" else "child sign-in"}: ${it.javaClass.simpleName}, ${guard.failures} wrong in a row") }
        }
    }

    /** The picture [child] picks at sign-in. Usually found ahead of time, because it is slow. */
    suspend fun symbolOf(store: Store, child: ChildRules): String? {
        val hash = child.credential?.hash ?: return null
        store.symbols[hash]?.let { return it }
        return withContext(Dispatchers.Default) { PinHash.decodeOrNull(hash)?.let(Symbols::find) }?.also { store.symbols += hash to it }
    }
}

/**
 * Takes one secret of [kind] and hands it to [onDone]. [symbols] are the pictures to choose
 * from. Bump [round] to clear it for another try.
 */
@Composable
fun SecretInput(kind: String, symbols: List<String>, round: Int, enabled: Boolean = true, onDone: (String) -> Unit) {
    when (kind) {
        Credential.SYMBOL -> FlowRow(
            horizontalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(12.dp),
            maxItemsInEachRow = if (symbols.size <= 4) 2 else Int.MAX_VALUE,
        ) {
            val big = symbols.size <= 4
            symbols.forEach { s ->
                FilledTonalButton(onClick = { onDone(s) }, enabled = enabled, modifier = Modifier.size(if (big) 128.dp else 72.dp).semantics { contentDescription = s }) {
                    Text(Symbols.ALL[s] ?: s, fontSize = if (big) 56.sp else 24.sp, maxLines = 1)
                }
            }
        }
        Credential.PATTERN -> PatternPad(round, enabled, onDone)
        else -> {
            val pin = kind == Credential.PIN
            var text by remember(round, kind) { mutableStateOf("") }
            Column(verticalArrangement = Arrangement.spacedBy(12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                OutlinedTextField(
                    text, { text = if (pin) it.filter { c -> c in '0'..'9' }.take(12) else it.take(64) },
                    label = { Text(stringResource(if (pin) R.string.pin else R.string.password)) },
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = if (pin) KeyboardType.NumberPassword else KeyboardType.Password),
                    singleLine = true,
                )
                Button(onClick = { onDone(text) }, enabled = enabled && text.isNotEmpty()) { Text(stringResource(R.string.ok)) }
            }
        }
    }
}

/** Nine dots; drag through them and lift to finish. */
@Composable
private fun PatternPad(round: Int, enabled: Boolean, onDone: (String) -> Unit) {
    var dots by remember(round) { mutableStateOf(emptyList<Int>()) }
    var finger by remember(round) { mutableStateOf<Offset?>(null) }
    val done by rememberUpdatedState(onDone)
    val color = MaterialTheme.colorScheme.primary
    val idle = MaterialTheme.colorScheme.onSurfaceVariant
    val label = stringResource(R.string.pattern_hint)
    Text(label)
    Canvas(
        Modifier.size(280.dp).semantics { contentDescription = label }.pointerInput(round, enabled) {
            if (!enabled) return@pointerInput
            val cell = size.width / 3f
            fun hit(p: Offset): Int? {
                val c = (p.x / cell).toInt().coerceIn(0, 2)
                val r = (p.y / cell).toInt().coerceIn(0, 2)
                val center = Offset((c + 0.5f) * cell, (r + 0.5f) * cell)
                return if ((p - center).getDistance() < cell * 0.36f) r * 3 + c + 1 else null
            }
            awaitEachGesture {
                val down = awaitFirstDown()
                down.consume()
                dots = hit(down.position)?.let(::listOf) ?: emptyList()
                while (true) {
                    val e = awaitPointerEvent()
                    val c = e.changes.firstOrNull { it.id == down.id } ?: break
                    if (!c.pressed) break
                    c.consume()
                    finger = c.position
                    hit(c.position)?.let { dots = DotPattern.extend(dots, it) }
                }
                finger = null
                if (dots.isNotEmpty()) done(DotPattern.encode(dots))
            }
        },
    ) {
        val cell = size.width / 3f
        fun at(d: Int) = Offset(((d - 1) % 3 + 0.5f) * cell, ((d - 1) / 3 + 0.5f) * cell)
        val path = dots.map(::at) + listOfNotNull(finger.takeIf { dots.isNotEmpty() })
        path.zipWithNext().forEach { (a, b) -> drawLine(color, a, b, strokeWidth = 14f, cap = StrokeCap.Round) }
        for (d in 1..9) drawCircle(if (d in dots) color else idle, radius = if (d in dots) cell * 0.16f else cell * 0.09f, center = at(d))
    }
}
