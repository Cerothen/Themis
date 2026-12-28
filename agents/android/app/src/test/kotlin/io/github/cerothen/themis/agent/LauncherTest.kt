package io.github.cerothen.themis.agent

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ApplicationInfo
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.os.Looper
import android.telephony.TelephonyManager
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeLeft
import io.github.cerothen.themis.domain.BundleDevice
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.Chore
import io.github.cerothen.themis.domain.EarningProfile
import io.github.cerothen.themis.domain.HomeOwner
import io.github.cerothen.themis.domain.LedgerEntry
import io.github.cerothen.themis.domain.LedgerKind
import io.github.cerothen.themis.domain.Mode
import io.github.cerothen.themis.domain.Rule
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.Segment
import io.github.cerothen.themis.domain.SharedChild
import io.github.cerothen.themis.domain.SharedState
import io.github.cerothen.themis.domain.SilentClock
import io.github.cerothen.themis.domain.Source
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule as JUnitRule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.android.controller.ActivityController
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode
import org.robolectric.annotation.GraphicsMode
import java.io.File
import java.time.Instant
import java.time.temporal.ChronoUnit

/** This app as the home screen: what it shows on screens of every size, and which home screen the device gets. */
@ConscryptMode(ConscryptMode.Mode.OFF)
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [34], application = AgentApp::class)
class LauncherTest {
    @get:JUnitRule val compose = createEmptyComposeRule()
    private val app get() = RuntimeEnvironment.getApplication() as AgentApp
    private val pm get() = shadowOf(app.packageManager)
    private val dpm get() = app.getSystemService(DevicePolicyManager::class.java)
    private val own get() = ComponentName(app, LauncherActivity::class.java)
    private val names = listOf("Reader", "Music", "Calculator", "Weather", "Languages for everybody", "Drawing", "Chess", "Videos", "Blocks", "Space race", "Puzzles", "Racing", "Browser", "Camera", "Photos",
        "Maps", "Notes", "Radio", "Science", "Stories", "Tides", "Unicorns", "Violin", "Words", "Zoo")

    private fun install(pkg: String, label: String = pkg, home: Boolean = false, system: Boolean = false, icon: Boolean = !home || !system) {
        pm.installPackage(PackageInfo().apply {
            packageName = pkg
            applicationInfo = ApplicationInfo().apply { packageName = pkg; name = pkg; nonLocalizedLabel = label; if (system) flags = ApplicationInfo.FLAG_SYSTEM }
        })
        val main = ComponentName(pkg, "$pkg.Main")
        pm.addActivityIfNotPresent(main)
        if (icon) pm.addIntentFilterForActivity(main, IntentFilter(Intent.ACTION_MAIN).apply { addCategory(Intent.CATEGORY_LAUNCHER) })
        if (home) pm.addIntentFilterForActivity(main, IntentFilter(Intent.ACTION_MAIN).apply { addCategory(Intent.CATEGORY_HOME); addCategory(Intent.CATEGORY_DEFAULT) })
    }

    private fun rules(mode: Mode = Mode.TIME_LIMITED, vararg settings: Pair<String, Any>, login: String = "default_child"): RulesBundle {
        val now = Instant.now().truncatedTo(ChronoUnit.HOURS)
        val child = ChildRules("c", "Sam", settings = settings.associate { (k, v) -> k to if (v is Boolean) JsonPrimitive(v) else JsonPrimitive("$v") },
            software = listOf(Rule(Rule.ALLOW, entries = listOf("app.reader", "app.music")), Rule(Rule.DENY, entries = listOf("app.camera"))),
            segments = listOf(Segment(now.minusSeconds(3600).toString(), now.plusSeconds(7200).toString(), mode, 90, earningAllowed = true, earningId = "e", allowBank = true, windowRef = "s/w/1", windowStart = now.minusSeconds(3600).toString(), windowEnd = now.plusSeconds(7200).toString(), source = Source("p", "Week", "s", "Day"))),
            earnings = mapOf("e" to EarningProfile("e")), chores = listOf(Chore("d", "Feed the cat", 600)))
        return RulesBundle(revision = 1, generatedAt = Instant.now().toString(), device = BundleDevice("dev", loginMode = login, defaultChildId = "c"), children = listOf(child, child.copy(id = "c2", name = "Alex")))
    }

    @Before
    fun setUp() {
        FakeKeystore.install()
        app.store.clear()
        app.getSharedPreferences("home", 0).edit().clear().commit()
        app.store.serverUrl = "https://example.org"
        app.store.deviceId = "dev"
        app.store.clock = SilentClock().contact(System.currentTimeMillis(), System.currentTimeMillis(), android.os.SystemClock.elapsedRealtime())
        app.store.shared = SharedState(children = listOf(SharedChild("c", bankSeconds = 1500)))
        HomeApps.clear()
        names.forEach { install("app." + it.lowercase().substringBefore(' '), it) }
        install(STOCK, home = true, system = true)
        install(OTHER, "Other home", home = true)
        pm.setSystemFeature(PackageManager.FEATURE_TELEPHONY, true)
        shadowOf(app.getSystemService(TelephonyManager::class.java)).setVoiceCapable(true)
        val dial = ComponentName("com.android.phone", "Dial")
        install("com.android.phone")
        pm.addActivityIfNotPresent(dial)
        pm.addIntentFilterForActivity(dial, IntentFilter(Intent.ACTION_DIAL).apply { addCategory(Intent.CATEGORY_DEFAULT) })
        app.store.received = rules()
    }

    private fun settle(c: ActivityController<LauncherActivity>) {
        // The page's contents are read on another thread.
        compose.waitUntil(10_000) { shadowOf(Looper.getMainLooper()).idle(); compose.onAllNodesWithTag("time").fetchSemanticsNodes().isNotEmpty() }
        shadowOf(Looper.getMainLooper()).idle()
        compose.waitForIdle()
        assertTrue(c.get().window.decorView.width > 0)
    }

    private fun picture(c: ActivityController<LauncherActivity>, name: String) {
        val v = c.get().window.decorView
        compose.waitForIdle()
        val bmp = Bitmap.createBitmap(v.width, v.height, Bitmap.Config.ARGB_8888)
        v.draw(Canvas(bmp))
        File("build/screens").apply { mkdirs() }.resolve("$name.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }

    private fun bounds(tag: String): Rect = compose.onNodeWithTag(tag, useUnmergedTree = true).fetchSemanticsNode().boundsInRoot
    private val tiles = SemanticsMatcher("an app") { n -> n.config.getOrNull(androidx.compose.ui.semantics.SemanticsProperties.TestTag)?.startsWith("app.") == true }

    /** Every app and button is inside the screen and clear of the others. */
    private fun fits(at: String, width: Int, height: Int) {
        val apps = compose.onAllNodes(tiles, useUnmergedTree = true).fetchSemanticsNodes().map { it.boundsInRoot }.filter { it.width > 0 && it.height > 0 }
        assertTrue("$at: apps in view", apps.size >= 2)
        val parts = apps.distinct() + bounds("child") + bounds("time") + bounds("dock")
        parts.forEach { assertTrue("$at: $it outside", it.left >= -1 && it.top >= -1 && it.right <= width + 1 && it.bottom <= height + 1) }
        for (i in parts.indices) for (j in 0 until i) {
            val o = parts[i].intersect(parts[j])
            assertTrue("$at: ${parts[i]} covers ${parts[j]}", o.width <= 1.5f || o.height <= 1.5f)
        }
        compose.onNodeWithTag("dock-CALL", useUnmergedTree = true).assertExists()
    }

    @Test
    fun `fits every size, upright and on its side, with large text, and turns without starting anew`() {
        val c = Robolectric.buildActivity(LauncherActivity::class.java).setup()
        settle(c)
        val first = c.get()
        for ((w, h) in listOf(320 to 480, 360 to 640, 411 to 891, 480 to 854, 600 to 960, 673 to 841, 800 to 1280, 1200 to 1920, 400 to 400, 1920 to 500)) for (text in listOf(1f, 1.3f, 2f)) for (turn in listOf(false, true)) {
            val (x, y) = if (turn) h to w else w to h
            RuntimeEnvironment.setFontScale(text)
            RuntimeEnvironment.setQualifiers("w${x}dp-h${y}dp-${if (x > y) "land" else "port"}-mdpi")
            c.configurationChange()
            settle(c)
            fits("$x x $y, text $text", x, y)
            if (text == 1f || w == 320) picture(c, "home-${x}x$y${if (text > 1) "-text$text" else ""}")
        }
        assertTrue("never started anew", first === c.get() && !first.isFinishing)
        c.pause().stop().destroy()
    }

    @Test
    fun `the page of apps and an open menu survive a turn`() {
        RuntimeEnvironment.setQualifiers("w320dp-h480dp-port-mdpi")
        val c = Robolectric.buildActivity(LauncherActivity::class.java).setup()
        settle(c)
        compose.onNodeWithTag("apps").performTouchInput { swipeLeft() }
        compose.waitForIdle()
        fun visible() = compose.onAllNodes(tiles, useUnmergedTree = true).fetchSemanticsNodes().filter { it.boundsInRoot.width > 40 }.map { it.config[androidx.compose.ui.semantics.SemanticsProperties.TestTag] }
        val before = visible().first()
        compose.onNodeWithTag("child").performClick()
        RuntimeEnvironment.setQualifiers("w640dp-h320dp-land-mdpi")
        c.configurationChange()
        compose.waitForIdle()
        assertTrue("$before in ${visible()}", before in visible())
        compose.onNodeWithTag("menu").assertExists()
        RuntimeEnvironment.setQualifiers("w320dp-h480dp-port-mdpi")
        c.configurationChange()
        compose.waitForIdle()
        assertEquals(before, visible().first())
        // Pressing Home goes back to the first apps.
        c.newIntent(Intent(Intent.ACTION_MAIN))
        compose.waitForIdle()
        assertEquals("app.blocks", visible().first())
        compose.onNodeWithTag("menu").assertDoesNotExist()
        c.pause().stop().destroy()
    }

    @Test
    fun `without time apps are closed or gone, the call stays`() {
        val used = listOf(LedgerEntry(LedgerKind.USED, 5400, "s/w/1", "c", 1, Instant.now().toString()))
        for ((name, set) in mapOf("closed" to "show", "hidden" to "hide")) {
            app.store.received = rules(Mode.TIME_LIMITED, "home.closed_apps" to set)
            app.store.ledger = used
            RuntimeEnvironment.setQualifiers("w1280dp-h800dp-land-mdpi")
            val c = Robolectric.buildActivity(LauncherActivity::class.java).setup()
            settle(c)
            fun there(app: String) = compose.onAllNodes(hasTestTag(app), useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty()
            assertEquals(listOf(true, set == "show", false), listOf("app.reader", "app.chess", "app.camera").map(::there))
            compose.onNodeWithTag("dock-CALL", useUnmergedTree = true).assertExists()
            picture(c, "home-$name")
            if (set == "show") {
                compose.onNodeWithTag("app.chess").performClick()
                assertEquals(BlockedActivity::class.java.name, shadowOf(c.get()).nextStartedActivity.component?.className)
            }
            c.pause().stop().destroy()
        }
    }

    @Test
    fun `other states of the page`() {
        RuntimeEnvironment.setQualifiers("w411dp-h891dp-port-xhdpi")
        fun shot(name: String) { val c = Robolectric.buildActivity(LauncherActivity::class.java).setup(); settle(c); picture(c, "home-$name"); c.pause().stop().destroy() }
        app.store.ledger = listOf(LedgerEntry(LedgerKind.USED, 4900, "s/w/1", "c", 1, Instant.now().toString()))
        shot("low")
        app.store.ledger = emptyList()
        for (l in listOf("en", "de", "fr", "it")) { RuntimeEnvironment.setQualifiers("+$l"); shot("phone-$l") }
        RuntimeEnvironment.setQualifiers("+en")
        app.enforcer.changeBank("c", "s/w/1", 1200); shot("banked")
        app.store.received = rules(Mode.UNLIMITED); shot("unlimited")
        app.store.received = rules(login = "ask"); shot("nobody")
        app.store.received = null; shot("no-rules")
    }

    @Test
    fun `the apps stay where they are, whatever the time says`() {
        for (size in listOf("w411dp-h891dp-port", "w800dp-h1280dp-port", "w1280dp-h800dp-land", "w800dp-h360dp-land")) for (text in listOf(1f, 1.3f, 2f)) {
            RuntimeEnvironment.setFontScale(text)
            RuntimeEnvironment.setQualifiers("$size-mdpi")
            app.store.ledger = emptyList()
            val used = listOf(LedgerEntry(LedgerKind.USED, 5400, "s/w/1", "c", 1, Instant.now().toString()))
            val states = mapOf("limited" to (Mode.TIME_LIMITED to emptyList()), "used up" to (Mode.TIME_LIMITED to used), "no limit" to (Mode.UNLIMITED to emptyList()), "locked" to (Mode.NO_ACCESS to emptyList<LedgerEntry>()))
            val at = states.mapValues { (_, s) ->
                app.store.received = rules(s.first)
                app.store.ledger = s.second
                val c = Robolectric.buildActivity(LauncherActivity::class.java).setup()
                settle(c)
                listOf("time", "app.blocks", "app.browser").map(::bounds).also { c.pause().stop().destroy() }
            }
            assertEquals("$size, text $text: $at", 1, at.values.toSet().size)
        }
    }

    // --- Which home screen -------------------------------------------------------------------------------

    private fun enabled(c: ComponentName) = app.packageManager.getComponentEnabledSetting(c) == PackageManager.COMPONENT_ENABLED_STATE_ENABLED
    private fun apply(foreground: String? = "app.chess") = app.enforcer.apply(app.enforcer.policy(), foreground, screenOn = true)
    private fun suspended(pkg: String) = dpm.isPackageSuspended(app.enforcer.admin, pkg)

    @Test
    fun `with full control the policy decides, and a pause hands over`() {
        shadowOf(dpm).setDeviceOwner(app.enforcer.admin)
        apply()
        assertFalse("nothing changes until a policy says so", enabled(own))
        assertNull(app.store.homePinned)

        app.store.received = rules(Mode.TIME_LIMITED, "home.launcher" to "managed", "home.handover_app" to OTHER)
        apply()
        assertTrue(enabled(own))
        assertEquals(own.flattenToShortString(), app.store.homePinned)
        assertTrue("another home screen can't be opened", suspended(OTHER))
        assertFalse("the built-in one may draw the recent apps", suspended(STOCK))

        app.store.pausedUntil = System.currentTimeMillis() + 60_000
        apply()
        assertEquals("$OTHER/.Main", app.store.homePinned)
        assertFalse(suspended(OTHER))

        app.store.pausedUntil = 0
        apply(OTHER)
        assertEquals(own.flattenToShortString(), app.store.homePinned)
        assertEquals("whoever looks at the other home screen gets this one", own, generateSequence { shadowOf(app).nextStartedActivity }.last().component)

        // Without another one picked, or when it is gone, a pause gives the device its own back.
        app.store.received = rules(Mode.PAUSE, "home.launcher" to "managed", "home.handover_app" to "not.installed")
        apply()
        assertNull(app.store.homePinned)
        assertFalse(enabled(own))

        app.store.received = rules(Mode.TIME_LIMITED, "home.launcher" to "managed")
        apply()
        app.store.received = rules()
        apply()
        assertNull("a free choice again", app.store.homePinned)
        assertFalse(enabled(own))
        assertFalse(suspended(OTHER))
    }

    @Test
    fun `letting go of the device gives its own home screen back`() {
        shadowOf(dpm).setDeviceOwner(app.enforcer.admin)
        install("other.bare", home = true, icon = false)
        app.store.received = rules(Mode.TIME_LIMITED, "home.launcher" to "managed")
        apply()
        assertTrue(suspended("other.bare"))
        app.enforcer.releaseDeviceOwner()
        assertNull(app.store.homePinned)
        assertFalse(enabled(own))
        shadowOf(dpm).setDeviceOwner(app.enforcer.admin) // or nobody may ask
        assertFalse("no home screen stays blocked, not even one without an icon", suspended("other.bare"))
    }

    @Test
    fun `a home screen that keeps failing steps aside`() {
        shadowOf(dpm).setDeviceOwner(app.enforcer.admin)
        app.store.received = rules(Mode.NO_ACCESS, "home.launcher" to "managed")
        apply()
        repeat(3) { assertFalse(app.home.failed); app.home.shown(true); app.home.started() }
        assertTrue(app.home.failed)
        assertFalse(enabled(own))
        assertEquals("home_failed", app.store.events.single().type)
        apply()
        assertFalse(enabled(own))
        assertTrue("blocking goes on", suspended("app.chess"))
        app.home.started()
        assertEquals("told once", 1, app.store.events.size)
        // Turned off and on again by a parent, it gets another try.
        app.store.received = rules()
        apply()
        app.store.received = rules(Mode.NO_ACCESS, "home.launcher" to "managed")
        apply()
        assertTrue(enabled(own))
    }

    @Test
    fun `leaving the home screen is no crash`() {
        repeat(5) { app.home.shown(true); app.home.shown(false); app.home.started() }
        assertFalse(app.home.failed)
    }

    @Test
    fun `locked down lets only open apps start`() {
        shadowOf(dpm).setDeviceOwner(app.enforcer.admin)
        fun listed() = dpm.getLockTaskPackages(app.enforcer.admin).toSet()
        app.store.received = rules(Mode.NO_ACCESS, "home.launcher" to "locked")
        assertEquals(HomeOwner.Own(true), app.home.owner(app.enforcer.policy()))
        apply(); SignInHold.step(app, "app.chess", true)
        assertTrue(listed().containsAll(listOf(app.packageName, "app.reader", "com.android.phone")))
        assertTrue(listed().none { it in setOf("app.chess", OTHER, STOCK) })
        app.store.pausedUntil = System.currentTimeMillis() + 60_000
        apply(); SignInHold.step(app, "app.chess", true); shadowOf(Looper.getMainLooper()).idle()
        assertEquals(emptySet<String>(), listed())
    }

    @Test
    fun `without full control it is offered, and stays off when nobody wants it`() {
        app.store.received = rules(Mode.TIME_LIMITED, "home.launcher" to "managed")
        apply(STOCK)
        assertTrue(enabled(own))
        assertNull(app.store.homePinned)
        assertTrue(app.home.needsChoice(app.enforcer.policy()))
        app.store.received = rules()
        apply(STOCK)
        assertFalse(enabled(own))
        assertTrue(app.home.offers)
    }

    private companion object {
        const val STOCK = "com.stock.home"
        const val OTHER = "com.other.home"
    }
}
