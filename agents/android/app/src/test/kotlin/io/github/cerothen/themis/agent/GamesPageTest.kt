package io.github.cerothen.themis.agent

import android.graphics.Bitmap
import android.graphics.Canvas
import android.os.Looper
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToIndex
import io.github.cerothen.themis.domain.ArcadeGame
import io.github.cerothen.themis.domain.BundleDevice
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.Mode
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.Segment
import io.github.cerothen.themis.domain.SilentClock
import io.github.cerothen.themis.domain.Source
import io.github.cerothen.themis.domain.games.CustomPackage
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode
import org.robolectric.annotation.GraphicsMode
import org.robolectric.shadows.ShadowDialog
import java.io.File
import java.time.Instant
import org.junit.Rule as JUnitRule

/** The grid of free-time games and the pop-up for the grade. Pictures go to build/screens. */
@ConscryptMode(ConscryptMode.Mode.OFF)
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [34], application = AgentApp::class, qualifiers = "w411dp-h891dp-xhdpi")
class GamesPageTest {
    @get:JUnitRule val compose = createEmptyComposeRule()
    private val app get() = RuntimeEnvironment.getApplication() as AgentApp
    private val games = listOf("cannon" to "Cannon & Hoop", "tangram" to "Tangram", "coding" to "Bot Router", "timing" to "Traffic Timing", "circuit" to "Circuit Builder", "potion" to "Potion Lab", "patterns" to "Patterns",
        "symmetry" to "Laser Mirror", "lab" to "Lab", "logic" to "Logic Podium", "word_search" to "Word Search", "shapes" to "Shapes", "balance" to "Scale Balancer", "map_grid" to "Map Pin", "custom:mine" to "A game without a picture")

    @Before
    fun setUp() {
        FakeKeystore.install()
        app.store.clear()
        app.store.serverUrl = "https://example.org"
        app.store.deviceId = "dev"
        app.store.clock = SilentClock().contact(System.currentTimeMillis(), System.currentTimeMillis(), android.os.SystemClock.elapsedRealtime())
        // Files as the server sends them, where the app keeps them.
        val packages = games.mapIndexed { i, (key, name) ->
            val art = File("../../../games/src/games/$key/preview.webp").takeIf { it.exists() }
            CustomPackage(key, key.replace(Regex("[_:]"), "-"), "1", "hash", name, supportedGrades = listOf("SK") + (1..8).map { "G$it" }, preview = if (art == null) "" else "%064x".format(i + 1).reversed()).also { p ->
                art?.copyTo(File(app.filesDir, "avatars/game-${p.preview.take(32)}.jpg"), overwrite = true)
                CustomGameFiles.dir(app, p).apply { mkdirs() }.resolve(".package_hash").writeText("hash")
            }
        }
        val now = Instant.now()
        val child = ChildRules("c", "Sam", grade = "3", settings = mapOf("games.arcade" to JsonPrimitive(true)), arcade = games.map { ArcadeGame(it.first, it.second) },
            segments = listOf(Segment(now.minusSeconds(3600).toString(), now.plusSeconds(7200).toString(), Mode.UNLIMITED, windowRef = "s/w/1", source = Source("p", "Week", "s", "Day"))))
        app.store.received = RulesBundle(revision = 1, generatedAt = now.toString(), device = BundleDevice("dev", defaultChildId = "c"), children = listOf(child), customGames = packages)
    }

    private fun picture(v: android.view.View, name: String) {
        val bmp = Bitmap.createBitmap(v.width, v.height, Bitmap.Config.ARGB_8888)
        v.draw(Canvas(bmp))
        File("build/screens").apply { mkdirs() }.resolve("$name.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }

    private fun show(name: String, columns: Int) {
        val c = Robolectric.buildActivity(MainActivity::class.java, MainActivity.intent(app, Page.GAMES)).setup()
        compose.waitForIdle()
        val tiles = compose.onAllNodesWithTag("game").fetchSemanticsNodes().map { it.boundsInRoot }
        assertEquals("columns", columns, tiles.count { it.top == tiles.first().top })
        picture(c.get().window.decorView, "games-$name")
        // One list, down to the last game.
        compose.onNodeWithTag("games").performScrollToIndex(games.size)
        compose.onNodeWithText("A game without a picture").assertExists()
        picture(c.get().window.decorView, "games-$name-end")
        compose.onNodeWithTag("games").performScrollToIndex(0)

        compose.onNodeWithText("Cannon & Hoop").performClick()
        compose.waitForIdle()
        shadowOf(Looper.getMainLooper()).idle()
        picture(ShadowDialog.getLatestDialog().window!!.decorView, "games-$name-grade")
        compose.onNode(hasContentDescription("3, your grade")).performClick()
        compose.waitForIdle()
        assertEquals(EarningActivity::class.java.name, shadowOf(c.get()).nextStartedActivity.component?.className)
        assertTrue(compose.onAllNodesWithTag("grades").fetchSemanticsNodes().isEmpty())
        c.pause().stop().destroy()
    }

    @Test
    fun phone() = show("phone", 2)

    @Test
    @Config(qualifiers = "w1280dp-h800dp-land-hdpi")
    fun tablet() = show("tablet", 4)

    @Test
    fun gradesOfAGame() {
        val pkg = CustomPackage("custom:x", "x", "1", "0", supportedGrades = listOf("SK", "G2", "G5"))
        assertEquals(listOf("SK", "2"), gradesOf(ArcadeGame("custom:x", "X", -1, 3), pkg))
        assertEquals(listOf("1", "2", "3"), gradesOf(ArcadeGame("cannon", "C", 1, 3), null))
        assertEquals("3", ownGrade(listOf("1", "2", "3"), "7"))
        assertEquals("2", ownGrade(listOf("SK", "2"), "2"))
        assertEquals("1", ownGrade(listOf("1", "2"), ""))
    }

    /** An older app dropped the pictures from the rules it stored, and the revision stays the same. */
    @Test
    fun anUpdatedAppFetchesTheRulesAgain() {
        val now = Instant.now()
        app.store.received = RulesBundle(revision = 7, generatedAt = now.toString())
        assertTrue(app.store.rulesOutdated(7, "d2", now)) // stored before the app kept its version
        app.store.rulesBy = "d1"
        assertTrue(app.store.rulesOutdated(7, "d2", now))
        app.store.rulesBy = "d2"
        assertTrue(!app.store.rulesOutdated(7, "d2", now))
        assertTrue(app.store.rulesOutdated(8, "d2", now))
        assertTrue(app.store.rulesOutdated(7, "d2", now.plusSeconds(13 * 3600)))
    }
}
