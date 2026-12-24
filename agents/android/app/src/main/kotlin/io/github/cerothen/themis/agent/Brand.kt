package io.github.cerothen.themis.agent

import android.content.Context
import android.provider.Settings
import androidx.compose.animation.core.InfiniteTransition
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Text
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.cerothen.themis.domain.Branding
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.float
import kotlinx.serialization.json.jsonPrimitive

/** The product's own look, the same file as in the web app and the other device apps (docs/spec/branding.md). */
@Serializable
class Look(val name: String, val colors: Map<String, String>, val mix: Map<String, Map<String, JsonArray>>, val mark: Mark, val wordmark: Wordmark, val scenes: Map<String, Scene>) {
    @Serializable class Mark(val roof: String, val left: String, val right: String, val base: String, val child: String, val waves: List<String>)
    @Serializable class Wordmark(val w: Float, val h: Float, val main: String, val dot: String)
    @Serializable class Scene(val w: Float, val h: Float, val items: List<Part>)
    /** A shape filled with the colour of the role [f], or a line of width [w] in that of [s]. [own] ones belong to the product's logo. */
    @Serializable class Part(val d: String, val f: String? = null, val s: String? = null, val w: Float = 0f, val own: Boolean = false)

    fun color(name: String): Color = Color(android.graphics.Color.parseColor(colors.getValue(name)))

    /** The colour of [role], made from the [main] colour in use. */
    fun mixed(kind: String, role: String, main: Color): Color {
        if (role == "accent") return color("accent")
        val (to, share) = mix.getValue(kind).getValue(role)
        // By channel like in the web app; Compose's lerp would go through another colour space.
        val a = main; val b = color(to.jsonPrimitive.content); val s = share.jsonPrimitive.float
        return Color(a.red + (b.red - a.red) * s, a.green + (b.green - a.green) * s, a.blue + (b.blue - a.blue) * s)
    }

    companion object {
        private val json = Json { ignoreUnknownKeys = true }
        @Volatile private var read: Look? = null
        fun of(ctx: Context): Look = read ?: json.decodeFromString<Look>(ctx.assets.open("look.json").bufferedReader().use { it.readText() }).also { read = it }

        private val paths = HashMap<String, Path>()
        /** Shapes are read once; the screen's thread is the only one that draws. */
        fun path(d: String, evenOdd: Boolean = false): Path =
            paths.getOrPut(if (evenOdd) "e$d" else d) { PathParser().parsePathString(d).toPath().apply { fillType = if (evenOdd) PathFillType.EvenOdd else PathFillType.NonZero } }
    }
}

private val Heading = FontFamily(Font(R.font.heading, FontWeight.SemiBold))
private fun TextStyle.heading() = copy(fontFamily = Heading, fontWeight = FontWeight.SemiBold)
private val Letters = Typography().run {
    copy(
        displaySmall = displaySmall.heading(), headlineLarge = headlineLarge.heading(), headlineMedium = headlineMedium.heading(), headlineSmall = headlineSmall.heading(),
        titleLarge = titleLarge.heading(), titleMedium = titleMedium.heading(), labelLarge = labelLarge.copy(fontWeight = FontWeight.SemiBold),
    )
}
private val Control = RoundedCornerShape(10.dp)
private val Corners = Shapes(extraSmall = Control, small = Control, medium = RoundedCornerShape(16.dp), large = RoundedCornerShape(16.dp), extraLarge = RoundedCornerShape(16.dp))

private fun branding(ctx: Context): Branding = AgentApp.from(ctx).store.rules?.device?.branding ?: Branding()
private fun mainColor(look: Look, b: Branding): Color = runCatching { Color(android.graphics.Color.parseColor(b.color)) }.getOrNull() ?: look.color("main")

private fun scheme(look: Look, main: Color): ColorScheme {
    fun c(role: String) = look.mixed("page", role, main)
    val fill = c("fill")
    val onFill = if (fill.luminance() > 0.4f) Color.Black else Color.White
    return darkColorScheme(
        primary = c("bright"), onPrimary = c("back"), primaryContainer = fill, onPrimaryContainer = onFill,
        secondary = c("soft"), onSecondary = c("back"), secondaryContainer = c("raised"), onSecondaryContainer = c("text"),
        tertiary = look.color("accent"), onTertiary = Color.Black,
        background = c("back"), onBackground = c("text"), surface = c("back"), onSurface = c("text"), surfaceVariant = c("raised"), onSurfaceVariant = c("soft"),
        surfaceContainerLowest = c("field"), surfaceContainerLow = c("card"), surfaceContainer = c("card"), surfaceContainerHigh = c("card"), surfaceContainerHighest = c("card"),
        outline = c("line"), outlineVariant = c("line"),
    )
}

/** Colours, letters and corners of every page. The server's own colour takes the place of the product's. */
@Composable
fun BrandTheme(content: @Composable () -> Unit) {
    val ctx = LocalContext.current
    val b = branding(ctx)
    val colors = remember(b.color) { Look.of(ctx).let { scheme(it, mainColor(it, b)) } }
    MaterialTheme(colorScheme = colors, typography = Letters, shapes = Corners, content = content)
}

// --- Buttons -----------------------------------------------------------------------------------------
// Material's are pills and paint the filled one in the colour of links. These look like the web app's.

@Composable
fun Button(onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, content: @Composable RowScope.() -> Unit) =
    androidx.compose.material3.Button(
        onClick, modifier, enabled, Control,
        ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.primaryContainer, contentColor = MaterialTheme.colorScheme.onPrimaryContainer), content = content,
    )

@Composable
fun FilledTonalButton(onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, content: @Composable RowScope.() -> Unit) =
    androidx.compose.material3.FilledTonalButton(onClick, modifier, enabled, Control, content = content)

@Composable
fun OutlinedButton(onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, content: @Composable RowScope.() -> Unit) =
    androidx.compose.material3.OutlinedButton(
        onClick, modifier, enabled, Control, ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.onSurface),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline), content = content,
    )

@Composable
fun TextButton(onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, content: @Composable RowScope.() -> Unit) =
    androidx.compose.material3.TextButton(onClick, modifier, enabled, Control, content = content)

// --- Logo, name and background -----------------------------------------------------------------------

/** Someone who turned animations off in Android sees still pictures. */
@Composable
private fun rememberMoves(): Boolean {
    val ctx = LocalContext.current
    return remember { Settings.Global.getFloat(ctx.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) > 0f }
}

/** Goes from 0 to 1 and back, [delay] ms after the others. */
@Composable
private fun InfiniteTransition.beat(delay: Int, length: Int, up: Int, hold: Int) = animateFloat(
    0f, 0f,
    infiniteRepeatable(keyframes { durationMillis = length; 0f at delay; 1f at delay + up; 1f at delay + up + hold; 0f at (delay + up * 2 + hold).coerceAtMost(length) }),
    label = "beat",
)

/** The server's logo or the product's. [waiting] lights up the waves in the roof one after another. */
@Composable
fun BrandLogo(height: Dp, waiting: Boolean = false) {
    val ctx = LocalContext.current
    val b = branding(ctx)
    val moves = rememberMoves() && waiting
    if (b.logo.isNotEmpty()) {
        val picture = remember(b.logo, rememberTick()) { Avatars.logo(ctx, b) }
        val dim = if (moves) rememberInfiniteTransition(label = "logo").beat(0, 1600, 600, 200).value else 0f
        if (picture != null) Image(picture, contentDescription = null, alpha = 1f - dim * 0.55f, modifier = Modifier.size(height)) else Spacer(Modifier.size(height))
        return
    }
    val look = remember { Look.of(ctx) }
    val waves = if (moves) rememberInfiniteTransition(label = "waves").let { t -> List(3) { t.beat(it * 200, 1600, 200, 500) } } else null
    val main = look.mixed("dark", "temple", mainColor(look, b))
    val accent = look.color("accent")
    Spacer(
        Modifier.height(height).aspectRatio(416f / 432f).drawWithCache {
            val m = look.mark
            val stone = Look.path(m.roof + m.left + m.right + m.base, evenOdd = true)
            onDrawBehind {
                withTransform({ val s = size.height / 432f; scale(s, s, androidx.compose.ui.geometry.Offset.Zero); translate(-48f, -40f) }) {
                    drawPath(stone, main)
                    drawPath(Look.path(m.child), accent)
                    if (waiting) m.waves.forEachIndexed { i, d -> drawPath(Look.path(d), accent, alpha = waves?.get(i)?.value ?: 1f) }
                }
            }
        },
    )
}

/** The name as it is written: the server's wordmark, the product's, or plain letters. */
@Composable
fun BrandName(height: Dp) {
    val ctx = LocalContext.current
    val b = branding(ctx)
    val look = remember { Look.of(ctx) }
    val name = brandName(ctx)
    val own = if (b.wordmark.isEmpty()) null else remember(b.wordmark, rememberTick()) { Avatars.wordmark(ctx, b) }
    when {
        own != null -> Image(own, contentDescription = name, contentScale = ContentScale.Fit, modifier = Modifier.height(height).aspectRatio(own.width.toFloat() / own.height))
        name != look.name -> Text(name, style = MaterialTheme.typography.titleLarge)
        else -> Spacer(
            Modifier.height(height).aspectRatio(look.wordmark.w / look.wordmark.h).semantics { contentDescription = name }.drawWithCache {
                onDrawBehind {
                    withTransform({ val s = size.height / look.wordmark.h; scale(s, s, androidx.compose.ui.geometry.Offset.Zero) }) {
                        drawPath(Look.path(look.wordmark.main), look.color("paper"))
                        drawPath(Look.path(look.wordmark.dot), look.color("accent"))
                    }
                }
            },
        )
    }
}

/** Logo and name in one line, small at the top of a page. */
@Composable
fun BrandLine() = Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
    BrandLogo(30.dp)
    BrandName(20.dp)
}

/** The background that Settings > Branding chose, for pages that hold little else. [tall] picks one of its two shapes; otherwise the page does. [quiet] is for a page with much on it: darker, and without the logo where that would stand in the middle. */
@Composable
fun BrandScene(modifier: Modifier = Modifier, tall: Boolean? = null, quiet: Boolean = false) {
    val ctx = LocalContext.current
    val b = branding(ctx)
    if (b.background == "plain") return
    if (b.background == "picture") {
        val picture = remember(b.picture, rememberTick()) { Avatars.background(ctx, b) }
        if (picture != null) Image(picture, contentDescription = null, contentScale = ContentScale.Crop, modifier = modifier.fillMaxSize(), colorFilter = if (quiet) ColorFilter.tint(Color.Black.copy(alpha = 0.35f), BlendMode.SrcAtop) else null)
        return
    }
    val look = remember { Look.of(ctx) }
    val main = mainColor(look, b)
    Spacer(
        modifier.fillMaxSize().drawWithCache {
            val upright = tall ?: (size.height > size.width)
            val scene = look.scenes.getValue(if (b.background == "blocks") "blocks" else if (upright) "hillTall" else "hillWide")
            val shade = look.mixed("page", "back", main).copy(alpha = 0.45f)
            val parts = scene.items.filter { !it.own || b.logo.isEmpty() && !(quiet && (!upright || b.background == "blocks")) }.map { Triple(it, Look.path(it.d, evenOdd = it.own), look.mixed("dark", it.f ?: it.s!!, main)) }
            val s = maxOf(size.width / scene.w, size.height / scene.h)
            onDrawBehind {
                // Fills the page; what doesn't fit is cut off at the sides and the top.
                translate((size.width - scene.w * s) / 2, size.height - scene.h * s) {
                    withTransform({ scale(s, s, androidx.compose.ui.geometry.Offset.Zero) }) {
                        parts.forEach { (p, path, color) -> if (p.f != null) drawPath(path, color) else drawPath(path, color, style = Stroke(p.w)) }
                    }
                }
                if (quiet) drawRect(shade)
            }
        },
    )
}

// --- Waiting -------------------------------------------------------------------------------------------

/** While a connection is made or the first rules are on their way. */
@Composable
fun Waiting(text: String) = Column(Modifier.fillMaxWidth().padding(vertical = 16.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(14.dp)) {
    BrandLogo(84.dp, waiting = true)
    Text(text, Modifier.widthIn(max = 420.dp), textAlign = TextAlign.Center)
}

/** The small sign of waiting: the family hops. With a logo of the server's own it is Android's wheel. */
@Composable
fun BrandWheel(modifier: Modifier = Modifier) {
    val ctx = LocalContext.current
    if (branding(ctx).logo.isNotEmpty()) { CircularProgressIndicator(modifier); return }
    val mark = remember { Look.of(ctx).mark }
    val hops = if (rememberMoves()) rememberInfiniteTransition(label = "family").let { t -> List(3) { t.beat(it * 150, 1200, 240, 0) } } else null
    val color = LocalContentColor.current
    Spacer(
        modifier.height(40.dp).aspectRatio(368f / 296f).drawWithCache {
            val people = listOf(mark.left, mark.child, mark.right).map { Look.path(it) }
            onDrawBehind {
                val s = size.height / 296f
                people.forEachIndexed { i, p -> withTransform({ scale(s, s, androidx.compose.ui.geometry.Offset.Zero); translate(-72f, -160f - 44f * (hops?.get(i)?.value ?: 0f)) }) { drawPath(p, color) } }
            }
        },
    )
}
