package io.github.cerothen.themis.agent

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Card
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import io.github.cerothen.themis.domain.ArcadeGame
import io.github.cerothen.themis.domain.EarningMix
import io.github.cerothen.themis.domain.games.CustomPackage
import kotlinx.coroutines.delay
import kotlin.math.abs
import kotlin.math.roundToInt

/** About how wide a game's tile is; a phone still gets two beside each other. */
private const val TILE = 240

/**
 * Free-time games: a grid of pictures that scrolls as one list, and a pop-up for how hard the game should be. They use
 * screen time and never earn it.
 */
@Composable
fun MainActivity.GamesPage() = Column(Modifier.fillMaxSize().padding(horizontal = 16.dp), horizontalAlignment = Alignment.CenterHorizontally) {
    val p = app.enforcer.policy()
    val child = p?.child
    val games = freeGames(this@GamesPage, app, child)
    val packages = app.store.rules?.customGames.orEmpty().associateBy { it.key }
    val name = { g: ArcadeGame -> g.name.ifBlank { GameNames.title(app, g.key) } }
    var picked by remember { mutableStateOf<ArcadeGame?>(null) }
    // The way back stays in reach however far the list is scrolled.
    Box(Modifier.widthIn(max = 1040.dp).padding(top = 12.dp)) { PageHeader(stringResource(R.string.free_games)) { back() } }
    BoxWithConstraints(Modifier.widthIn(max = 1040.dp).weight(1f)) {
        LazyVerticalGrid(
            GridCells.Fixed(maxOf(2, (maxWidth.value / TILE).roundToInt())), Modifier.fillMaxSize().testTag("games"),
            contentPadding = PaddingValues(top = 8.dp, bottom = 20.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item(span = { GridItemSpan(maxLineSpan) }) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(stringResource(R.string.free_games_text))
                    p?.blockReason?.let { Text(Notices.why(this@GamesPage, it, null), color = MaterialTheme.colorScheme.error) }
                    if (games.isEmpty()) Text(stringResource(R.string.no_games))
                }
            }
            items(games, key = { it.key }) { g -> GameTile(name(g), packages[g.key]) { picked = g } }
        }
    }
    picked?.let { g ->
        GradeDialog(name(g), packages[g.key], g, child?.grade.orEmpty(), enabled = p?.blockReason == null, onClose = { picked = null }) { grade ->
            picked = null
            startActivity(EarningActivity.playIntent(this@GamesPage, g.key, grade))
        }
    }
}

@Composable
private fun GameTile(name: String, pkg: CustomPackage?, onClick: () -> Unit) = Box(
    Modifier.fillMaxWidth().aspectRatio(4f / 3).clip(MaterialTheme.shapes.large).clickable(role = Role.Button, onClick = onClick).testTag("game"),
) {
    GamePicture(name, pkg)
    Text(
        name, Modifier.align(Alignment.BottomStart).fillMaxWidth()
            .background(Brush.verticalGradient(0f to Color.Transparent, 0.45f to Color.Black.copy(alpha = 0.7f), 1f to Color.Black.copy(alpha = 0.85f)))
            .padding(start = 12.dp, end = 12.dp, top = 22.dp, bottom = 8.dp),
        color = Color.White, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis,
    )
}

/** A game's picture, or the first letter of its name until there is one. */
@Composable
private fun GamePicture(name: String, pkg: CustomPackage?) {
    val ctx = LocalContext.current
    // The picture may arrive while the page is open.
    var picture by remember(pkg?.preview) { mutableStateOf(pkg?.let { Avatars.bitmap(ctx, it) }) }
    LaunchedEffect(pkg?.preview) { while (picture == null && !pkg?.preview.isNullOrEmpty()) { delay(2_000); picture = pkg?.let { Avatars.bitmap(ctx, it) } } }
    // Where not all of it fits the bottom goes, which holds nothing that matters.
    picture?.let { Image(it, null, Modifier.fillMaxSize(), alignment = Alignment.TopCenter, contentScale = ContentScale.Crop) } ?: Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.secondaryContainer), contentAlignment = Alignment.Center) {
        Text(name.take(1).uppercase(), Modifier.padding(bottom = 28.dp), color = MaterialTheme.colorScheme.onSecondaryContainer, style = MaterialTheme.typography.displayMedium)
    }
}

/** Tapping a grade starts the game. The child's own has a border. */
@Composable
private fun GradeDialog(name: String, pkg: CustomPackage?, g: ArcadeGame, own: String, enabled: Boolean, onClose: () -> Unit, onPlay: (String) -> Unit) = Dialog(onDismissRequest = onClose) {
    val grades = gradesOf(g, pkg)
    val mine = ownGrade(grades, own)
    val yours = stringResource(R.string.your_grade)
    Card(Modifier.widthIn(max = 420.dp).testTag("grades")) {
        Column(Modifier.verticalScroll(rememberScrollState())) {
            Box(Modifier.fillMaxWidth().aspectRatio(2f)) { GamePicture(name, pkg) }
            Column(Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(name, style = MaterialTheme.typography.headlineSmall)
                Text(stringResource(R.string.pick_grade))
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    grades.forEach { grade ->
                        FilledTonalButton(
                            onClick = { onPlay(grade) }, enabled = enabled, contentPadding = PaddingValues(4.dp),
                            border = if (grade == mine) BorderStroke(3.dp, MaterialTheme.colorScheme.tertiary) else null,
                            modifier = Modifier.defaultMinSize(minWidth = 60.dp, minHeight = 52.dp).semantics { if (grade == mine) contentDescription = "$grade, $yours" },
                        ) { Text(grade, style = MaterialTheme.typography.titleMedium) }
                    }
                }
                TextButton(onClick = onClose, modifier = Modifier.align(Alignment.End)) { Text(stringResource(R.string.close)) }
            }
        }
    }
}

/** The grades of [g] that a parent allows and the package has. */
fun gradesOf(g: ArcadeGame, pkg: CustomPackage?): List<String> {
    val all = (g.gradeMin..maxOf(g.gradeMin, g.gradeMax)).map(EarningMix::grade)
    return if (pkg == null || pkg.supportedGrades.isEmpty()) all else all.filter(pkg::supports).ifEmpty { all }
}

/** The child's grade, or the nearest one the game has. */
fun ownGrade(grades: List<String>, own: String): String? {
    val n = EarningMix.number(own.ifEmpty { "1" })
    return grades.minByOrNull { abs(EarningMix.number(it) - n) }
}
