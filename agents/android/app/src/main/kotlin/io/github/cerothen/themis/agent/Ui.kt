package io.github.cerothen.themis.agent

import android.content.Context
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.cerothen.themis.domain.ChildRules
import kotlinx.coroutines.delay

/**
 * The app's theme with its content clear of the system bars; [scroll] for pages that may be long. With [scene] the
 * content stands on a card in front of the background, for pages that hold little.
 */
@Composable
fun Themed(scroll: Boolean = true, scene: Boolean = false, content: @Composable ColumnScope.() -> Unit) {
    BrandTheme {
        Surface(Modifier.fillMaxSize()) {
            if (scene) BrandScene()
            Box(Modifier.safeDrawingPadding(), contentAlignment = if (scene) Alignment.Center else Alignment.TopCenter) {
                if (scene) Card(Modifier.widthIn(max = 560.dp).padding(16.dp).verticalScroll(rememberScrollState())) {
                    Column(Modifier.fillMaxWidth().padding(24.dp), verticalArrangement = Arrangement.spacedBy(12.dp), content = content)
                }
                else if (!scroll) Column(Modifier.fillMaxSize(), content = content)
                else Column(
                    Modifier.fillMaxSize().verticalScroll(rememberScrollState()).widthIn(max = 720.dp).padding(20.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                    content = content,
                )
            }
        }
    }
}

/** A page's title with a way back. */
@Composable
fun PageHeader(title: String, onBack: () -> Unit) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        TextButton(onClick = onBack) { Text("‹ " + stringResource(R.string.back)) }
        Text(title, style = MaterialTheme.typography.headlineSmall, modifier = Modifier.weight(1f))
    }
}

/** A titled card. */
@Composable
fun Section(title: String, content: @Composable ColumnScope.() -> Unit) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(title, style = MaterialTheme.typography.titleMedium)
            content()
        }
    }
}

/** A name and its value on one line. */
@Composable
fun Line(name: String, value: String, bad: Boolean = false) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(name, Modifier.weight(1f), color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(value, Modifier.weight(1f), color = if (bad) MaterialTheme.colorScheme.error else Color.Unspecified)
    }
}

@Composable
fun ChildAvatar(child: ChildRules, size: Dp) {
    val ctx = LocalContext.current
    val img = remember(child.id, child.avatar) { Avatars.bitmap(ctx, child) }
    Box(Modifier.size(size).clip(CircleShape).background(MaterialTheme.colorScheme.primaryContainer), contentAlignment = Alignment.Center) {
        if (img != null) Image(img, contentDescription = child.name, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
        else Text(child.name.take(1).uppercase(), fontSize = (size.value * 0.45f).sp, color = MaterialTheme.colorScheme.onPrimaryContainer)
    }
}

/** A number that goes up every [everyMs], for pages that show live state. */
@Composable
fun rememberTick(everyMs: Long = 2_000): Int {
    var n by remember { mutableIntStateOf(0) }
    LaunchedEffect(Unit) { while (true) { delay(everyMs); n++ } }
    return n
}

/** "1 h 5 min", "12 min" or "40 s". */
fun Context.duration(seconds: Long): String {
    val m = seconds / 60
    return when {
        seconds < 60 -> getString(R.string.dur_s, seconds)
        m < 60 -> getString(R.string.dur_min, m)
        m % 60 == 0L -> getString(R.string.dur_h, m / 60)
        else -> getString(R.string.dur_h_min, m / 60, m % 60)
    }
}

/** The app's name as the launcher shows it; the package when it isn't installed. */
fun Context.appLabel(pkg: String): String {
    if (pkg.startsWith(EarningActivity.ARCADE_PREFIX)) return GameNames.title(AgentApp.from(this), pkg.removePrefix(EarningActivity.ARCADE_PREFIX))
    return runCatching { packageManager.getApplicationLabel(packageManager.getApplicationInfo(pkg, 0)).toString() }.getOrDefault(pkg)
}

/** Opens the phone app for a call; some devices have none, or none for this user account. */
fun android.app.Activity.dial() {
    runCatching { startActivity(android.content.Intent(android.content.Intent.ACTION_DIAL)) }
        .onFailure { android.widget.Toast.makeText(this, getString(R.string.no_phone), android.widget.Toast.LENGTH_LONG).show() }
}
