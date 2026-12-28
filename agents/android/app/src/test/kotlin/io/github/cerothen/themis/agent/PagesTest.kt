package io.github.cerothen.themis.agent

import android.app.Activity
import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Canvas
import android.os.Looper
import io.github.cerothen.themis.domain.ArcadeGame
import io.github.cerothen.themis.domain.BlockReason
import io.github.cerothen.themis.domain.Branding
import io.github.cerothen.themis.domain.BundleDevice
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.Chore
import io.github.cerothen.themis.domain.Credential
import io.github.cerothen.themis.domain.Answer
import io.github.cerothen.themis.domain.DeviceEvent
import io.github.cerothen.themis.domain.TimeAccount
import io.github.cerothen.themis.domain.EarningProfile
import io.github.cerothen.themis.domain.LedgerEntry
import io.github.cerothen.themis.domain.LedgerKind
import io.github.cerothen.themis.domain.LockoutConfig
import io.github.cerothen.themis.domain.Mode
import io.github.cerothen.themis.domain.PinHash
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.Segment
import io.github.cerothen.themis.domain.SharedChild
import io.github.cerothen.themis.domain.SharedState
import io.github.cerothen.themis.domain.SilentClock
import io.github.cerothen.themis.domain.Source
import io.github.cerothen.themis.domain.Verdict
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.MethodSorters
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode
import org.robolectric.annotation.GraphicsMode
import org.robolectric.shadows.ShadowEnvironment
import java.io.File
import java.time.Instant
import java.time.LocalDate
import java.time.temporal.ChronoUnit

/** Opens every screen with real-looking rules, in each language. Pictures go to build/screens. */
@ConscryptMode(ConscryptMode.Mode.OFF)
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [34], application = AgentApp::class, qualifiers = "w411dp-h891dp-xhdpi")
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class PagesTest {
    private val app get() = RuntimeEnvironment.getApplication() as AgentApp

    private fun segment(mode: Mode, name: String) = Instant.now().truncatedTo(ChronoUnit.HOURS).let { now ->
        Segment(now.minusSeconds(3600).toString(), now.plusSeconds(7200).toString(), mode, 90, earningAllowed = true, earningId = "e", allowBank = true,
            windowRef = "s/w/${LocalDate.now()}", windowStart = now.minusSeconds(3600).toString(), windowEnd = now.plusSeconds(7200).toString(), source = Source("p", "School week", "s", name))
    }

    private fun rules(mode: Mode = Mode.TIME_LIMITED, login: String = "default_child", lockout: LockoutConfig = LockoutConfig()): RulesBundle {
        val child = ChildRules(
            id = "c1", name = "Sam", grade = "3", credential = Credential(Credential.SYMBOL, PIN),
            settings = mapOf("games.arcade" to JsonPrimitive(true), "time.request_max_minutes" to JsonPrimitive(60), "time.request_step_minutes" to JsonPrimitive(5)),
            segments = listOf(segment(mode, "After school")), earnings = mapOf("e" to EarningProfile("e")),
            arcade = listOf(ArcadeGame("cannon", "Cannon & Hoop"), ArcadeGame("timing", "Traffic Timing")),
            chores = listOf(Chore("d", "Feed the cat", 600), Chore("f", "Make the bed", 300)),
        )
        return RulesBundle(revision = 1, generatedAt = Instant.now().toString(), device = BundleDevice("dev", loginMode = login, defaultChildId = "c1", overridePinHash = PIN, lockout = lockout,
            retention = mapOf("usage" to 30, "web_history" to 30, "screenshots" to 0)), children = listOf(child, child.copy(id = "c2", name = "Alex", credential = null)))
    }

    @Before
    fun setUp() {
        FakeKeystore.install()
        ShadowEnvironment.addExternalDir("shared")
        app.store.clear()
        app.store.serverUrl = "https://example.org"
        app.store.deviceId = "dev"
        app.store.received = rules()
        app.store.symbols = mapOf(PIN to "cat")
        app.store.shared = SharedState(children = listOf(SharedChild("c1", bankSeconds = 1500)))
        app.store.clock = SilentClock().contact(System.currentTimeMillis(), System.currentTimeMillis(), android.os.SystemClock.elapsedRealtime())
    }

    private inline fun <reified A : Activity> open(name: String, intent: Intent = Intent(), act: (A) -> Unit = {}) {
        val c = Robolectric.buildActivity(A::class.java, intent).setup()
        act(c.get())
        shadowOf(Looper.getMainLooper()).idleFor(java.time.Duration.ofMillis(500))
        val v = c.get().window.decorView
        assertTrue("$name has no size", v.width > 0 && v.height > 0)
        val bmp = Bitmap.createBitmap(v.width, v.height, Bitmap.Config.ARGB_8888)
        v.draw(Canvas(bmp))
        File("build/screens").apply { mkdirs() }.resolve("$name.png").outputStream().use { bmp.compress(Bitmap.CompressFormat.PNG, 100, it) }
        c.pause().stop().destroy()
    }

    private fun pages(prefix: String) {
        for (p in Page.entries) {
            if (p == Page.SETUP) continue
            open<MainActivity>("$prefix-${p.name.lowercase()}", MainActivity.intent(app, p)) { a ->
                if (p.admin) { a.unlock(); a.go(p) }
            }
        }
    }

    @Test
    fun gameLabOnlyWhilePaused() {
        assertFalse(GameLabActivity.open(app))
        val lab = Robolectric.buildActivity(GameLabActivity::class.java).setup()
        assertTrue(lab.get().isFinishing)
        app.store.pausedUntil = System.currentTimeMillis() + 60_000
        open<GameLabActivity>("game-lab") { assertFalse(it.isFinishing) }
        val c = Robolectric.buildActivity(GameLabActivity::class.java).setup()
        app.store.pausedUntil = 0
        shadowOf(Looper.getMainLooper()).idleFor(java.time.Duration.ofSeconds(3))
        assertTrue(c.get().isFinishing)
    }

    @Test
    fun clickingThroughEndsEarning() {
        val p = app.enforcer.policy()!!
        val slot = p.slot!!
        app.enforcer.earn("c1", slot, p.earning!!, 60)
        for (i in 1..10) {
            val answer = Answer("r$i", "c1", slot.ref, passed = i == 1, ms = 2000, earned = if (i == 1) 60 else 0)
            assertEquals("answer $i", i == 10, app.enforcer.clickedThrough(slot, p.earning!!, answer))
        }
        assertEquals(1500, app.enforcer.bankBalance("c1"))
        assertEquals((1..10).map { "r$it" }, app.store.revokedSessions)
        assertEquals(0, TimeAccount.earnable(slot, p.earning, app.enforcer.entriesFor("c1")))
        assertEquals(DeviceEvent.EARNING_REVOKED, app.store.events.single().type)
        open<EarningActivity>("earning-revoked")
    }

    @Test
    fun bankedTimeCanBePutBackUntilItIsUsed() {
        val e = app.enforcer
        val ref = e.policy()!!.slot!!.ref
        fun sums() = e.policy()!!.run { listOf(remainingSeconds, freeBank, bankAdded, plannedBank) }
        assertEquals(listOf<Long?>(5400, 1500, 0, 0), sums())
        e.changeBank("c1", ref, 1200)
        assertEquals(listOf<Long?>(6600, 300, 1200, 1200), sums())
        e.changeBank("c1", ref, -600)
        assertEquals(listOf<Long?>(6000, 900, 600, 600), sums())
        e.changeBank("c1", ref, 5000) // never more than the bank has
        assertEquals(listOf<Long?>(6900, 0, 1500, 1500), sums())
        app.store.ledger += LedgerEntry(LedgerKind.USED, 5400, ref, "c1", 9, Instant.now().toString())
        assertEquals(listOf<Long?>(1500, 0, 1500, 1500), sums())
        e.changeBank("c1", ref, -5000)
        assertEquals(listOf<Long?>(0, 1500, 0, 0), sums())
        e.changeBank("c1", "another window", 600)
        assertEquals(0L, e.policy()!!.plannedBank)
    }

    @Test
    fun playedGamesAreKeptForTheirWindow() {
        val s = app.store
        s.addPlayed("c1", "w1", "a"); s.addPlayed("c1", "w1", "b"); s.addPlayed("c2", "w1", "c")
        assertEquals(listOf("a", "b"), s.playedIn("c1", "w1"))
        s.addPlayed("c1", "w2", "d")
        assertEquals(listOf(emptyList(), listOf("d"), listOf("c")), listOf(s.playedIn("c1", "w1"), s.playedIn("c1", "w2"), s.playedIn("c2", "w1")))
    }

    /** One test for all languages: Compose only redraws after a change in the first test of a run. */
    @Test
    fun everyPageInEveryLanguage() {
        shadowOf(app.getSystemService(DevicePolicyManager::class.java)).setDeviceOwner(ComponentName(app, AdminReceiver::class.java))
        val ref = app.enforcer.policy()!!.slot!!.ref
        app.store.ledger = listOf(LedgerEntry(LedgerKind.USED, 2700, ref, "c1", 1, Instant.now().toString()), LedgerEntry(LedgerKind.EARNED, 720, ref, "c1", 2, Instant.now().toString()))
        app.enforcer.changeBank("c1", ref, 1200)
        for (lang in listOf("en", "fr", "de", "it")) {
            RuntimeEnvironment.setQualifiers("+$lang")
            pages(lang)
        }
    }

    @Test
    fun otherScreens() {
        open<BlockedActivity>("blocked", Intent(app, BlockedActivity::class.java).putExtra("reason", BlockReason.TIME_UP.name).putExtra("label", "Video app").putExtra("source", "After school"))
        open<EarningActivity>("earning")
        open<EarningActivity>("free-game", EarningActivity.playIntent(app, "timing", "3"))
        open<ShareActivity>("share", Intent(Intent.ACTION_SEND).putExtra(Intent.EXTRA_TEXT, "https://play.google.com/store/apps/details?id=com.example.app"))
        app.store.received = rules(login = "ask")
        open<ChildPickerActivity>("picker")
        app.store.sessionChildId = "c1"
        open<MainActivity>("home-shared")
        app.store.received = rules(Mode.NO_ACCESS)
        assertEquals(Verdict.Block(BlockReason.NO_ACCESS, Source("p", "School week", "s", "After school")), app.enforcer.policy()!!.verdict("com.example.app"))
        open<MainActivity>("home-locked")
        app.store.clear()
        open<MainActivity>("setup")
    }

    /** The server's own colour, name and background, then its own pictures. */
    @Test
    fun ownLook() {
        val r = rules(login = "ask")
        app.store.received = r.copy(device = r.device.copy(branding = Branding(name = "Kids Table", color = "#e8590c", background = "blocks")))
        open<ChildPickerActivity>("own-picker")
        val red = Bitmap.createBitmap(300, 100, Bitmap.Config.ARGB_8888).apply { eraseColor(android.graphics.Color.RED) }
        val dir = File(app.filesDir, "avatars").apply { mkdirs() }
        for (kind in listOf("logo", "wordmark", "background")) dir.resolve("$kind-aa.png").outputStream().use { red.compress(Bitmap.CompressFormat.PNG, 100, it) }
        app.store.received = r.copy(device = r.device.copy(branding = Branding(logo = "aa", wordmark = "aa", background = "picture", picture = "aa")))
        open<ChildPickerActivity>("own-pictures") { a ->
            assertEquals(300, Avatars.background(a, app.store.rules!!.device.branding!!)!!.width)
        }
        app.store.sessionChildId = "c1"
        open<MainActivity>("own-home")
    }

    @Test
    fun lockout() {
        val long = SilentClock(contactAt = 1, silentMs = 91 * SilentClock.DAY_MS, lastWall = System.currentTimeMillis(), lastElapsed = 1)
        app.store.clock = long
        assertEquals(Lockout.State.RELEASED, Lockout.state(app.store))
        open<MainActivity>("lockout-released")
        app.store.received = rules(lockout = LockoutConfig(wipeOnExpiry = true))
        assertEquals(Lockout.State.LOCKED, Lockout.state(app.store))
        open<MainActivity>("lockout-locked")
        // A parent with the PIN can still pause the rules.
        app.store.pausedUntil = System.currentTimeMillis() + 60_000
        assertEquals(Lockout.State.NORMAL, Lockout.state(app.store))
        app.store.pausedUntil = 0
        app.store.clock = long.contact(System.currentTimeMillis(), System.currentTimeMillis(), 1)
        assertEquals(Lockout.State.NORMAL, Lockout.state(app.store))
    }

    private companion object { val PIN = PinHash.create("cat").encode() }
}
