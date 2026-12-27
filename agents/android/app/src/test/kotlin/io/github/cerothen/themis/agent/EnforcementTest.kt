package io.github.cerothen.themis.agent

import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageInfo
import android.os.UserManager
import io.github.cerothen.themis.domain.BundleDevice
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.Mode
import io.github.cerothen.themis.domain.OnlyApps
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.Segment
import io.github.cerothen.themis.domain.Source
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.serialization.json.JsonPrimitive
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode
import java.io.File
import java.time.Instant
import javax.xml.parsers.DocumentBuilderFactory

/** What the app does to Android itself: apps blocked as Device Owner, calls, start after boot, its log. */
@ConscryptMode(ConscryptMode.Mode.OFF)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], application = AgentApp::class)
class EnforcementTest {
    private val app get() = RuntimeEnvironment.getApplication() as AgentApp
    private val dpm get() = app.getSystemService(DevicePolicyManager::class.java)

    private fun rules(vararg settings: Pair<String, Any>, mode: Mode = Mode.UNLIMITED) = RulesBundle(
        revision = 1, generatedAt = Instant.now().toString(), device = BundleDevice("dev", loginMode = "default_child", defaultChildId = "c"),
        children = listOf(ChildRules("c", "Sam", settings = settings.associate { (k, v) -> k to if (v is Boolean) JsonPrimitive(v) else JsonPrimitive(v.toString()) },
            segments = listOf(Segment(Instant.now().minusSeconds(3600).toString(), Instant.now().plusSeconds(3600).toString(), mode, windowRef = "s/w/1", source = Source("p", "Week", "s", "Day"))))),
    )

    private fun install(pkg: String) {
        val pm = shadowOf(app.packageManager)
        pm.installPackage(PackageInfo().apply { packageName = pkg; applicationInfo = android.content.pm.ApplicationInfo().apply { packageName = pkg; name = pkg } })
        val main = ComponentName(pkg, "$pkg.Main")
        pm.addActivityIfNotPresent(main)
        pm.addIntentFilterForActivity(main, IntentFilter(Intent.ACTION_MAIN).apply { addCategory(Intent.CATEGORY_LAUNCHER) })
    }

    @Before
    fun setUp() {
        FakeKeystore.install()
        app.store.clear()
        install(GAME)
        install("com.android.phone")
        shadowOf(dpm).setDeviceOwner(app.enforcer.admin)
    }

    @After
    fun tearDown() = DebugLog.unfollow()

    private fun apply() = app.enforcer.apply(app.enforcer.policy(), GAME, screenOn = true)

    private fun suspended(pkg: String) = dpm.isPackageSuspended(app.enforcer.admin, pkg)

    @Test
    fun `without time every app is blocked except the ones a child must always have`() {
        app.store.received = rules(mode = Mode.NO_ACCESS)
        assertTrue(apply())
        assertTrue(suspended(GAME))
        assertFalse("the phone app stays for emergency calls", suspended("com.android.phone"))
        assertFalse(suspended(app.packageName))

        app.store.received = rules()
        assertFalse(apply())
        assertFalse(suspended(GAME))
    }

    @Test
    fun `the device PIN opens Android's settings for a parent although the rules block them`() {
        install(SETTINGS)
        for (rules in listOf(rules(mode = Mode.NO_ACCESS), rules().let { it.copy(device = it.device.copy(onlyApps = OnlyApps("g", "List", listOf(GAME)))) })) {
            app.store.received = rules
            app.enforcer.closeForAdmin()
            apply()
            assertTrue(suspended(SETTINGS))
            assertFalse(app.enforcer.settingsOpen)
            app.enforcer.openForAdmin(60_000)
            apply()
            assertFalse(suspended(SETTINGS))
            assertTrue(app.enforcer.settingsOpen)
            app.enforcer.closeForAdmin()
            apply()
            assertTrue("and no longer", suspended(SETTINGS))
        }
    }

    @Test
    fun `a pause lifts everything that is locked, a window without a limit doesn't`() {
        val locks = mapOf(
            "android.block_usb_debugging" to UserManager.DISALLOW_DEBUGGING_FEATURES, "android.block_unknown_sources" to UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES,
            "android.block_accounts" to UserManager.DISALLOW_MODIFY_ACCOUNTS, "android.block_safe_boot" to UserManager.DISALLOW_SAFE_BOOT,
            "android.block_factory_reset" to UserManager.DISALLOW_FACTORY_RESET, "android.block_add_user" to UserManager.DISALLOW_ADD_USER, "android.auto_time" to "no_config_date_time",
        )
        fun held() = app.getSystemService(UserManager::class.java).userRestrictions.let { b -> locks.values.filter { b.getBoolean(it) } }
        val all = locks.values.toList()
        val on = locks.keys.map { it to true } + ("web.network_mode" to "dns_filter")
        install(PUSH)
        app.store.wakeRegistered = "unifiedpush:$PUSH"
        app.store.manualSuspended = setOf(GAME)
        app.store.received = rules(*on.toTypedArray())
        assertTrue(apply())
        assertEquals("no limit on time, but every lock", all, held())
        assertTrue(suspended(GAME))
        assertEquals(NetworkControl.Mode.DNS, NetworkControl.modeNow(app))

        app.store.pausedUntil = System.currentTimeMillis() + 60_000
        assertFalse(apply())
        assertEquals(emptyList<String>(), held())
        assertFalse("also what a parent blocked by hand", suspended(GAME))
        assertFalse(dpm.isUninstallBlocked(app.enforcer.admin, PUSH))
        assertEquals(NetworkControl.Mode.NONE, NetworkControl.modeNow(app))

        app.store.pausedUntil = 0
        assertTrue(apply())
        assertEquals("back after the pause", all, held())
        assertTrue(suspended(GAME))
        assertTrue(dpm.isUninstallBlocked(app.enforcer.admin, PUSH))

        app.store.received = rules(*on.toTypedArray(), mode = Mode.PAUSE)
        apply()
        assertEquals("a pause started on the device is a window", emptyList<String>(), held())
        // Its hour is over, but the clock doesn't say so: the clock is made right again.
        org.robolectric.shadows.ShadowSystemClock.advanceBy(java.time.Duration.ofHours(2))
        apply()
        assertEquals(listOf("no_config_date_time"), held())
    }

    @Test
    fun `the list of apps says which ones can't be used, and why`() {
        shadowOf(app.packageManager).getInternalMutablePackageInfo(GAME).applicationInfo!!.category = android.content.pm.ApplicationInfo.CATEGORY_GAME
        assertEquals(listOf("game"), app.enforcer.installedApps().filter { it.`package` == GAME }.map { it.category })
        fun state(pkg: String) = app.enforcer.installedApps().first { it.`package` == pkg }.state
        app.store.received = rules()
        assertEquals(null, state(GAME))
        app.store.received = rules(mode = Mode.NO_ACCESS)
        assertEquals("blocked", state(GAME))
        assertEquals(null, state("com.android.phone"))
        app.store.manualSuspended = setOf(GAME)
        assertEquals("suspended", state(GAME))
        apply()
        app.enforcer.appsChanged = false
        app.store.manualSuspended = emptySet()
        app.store.received = rules()
        apply()
        assertTrue("the server hears about it soon", app.enforcer.appsChanged)
    }

    @Test
    fun `an app blocked by a parent stays blocked, and lifting frees everything`() {
        app.store.received = rules()
        app.store.manualSuspended = setOf(GAME, "com.android.phone", app.packageName)
        assertTrue(apply())
        assertTrue(suspended(GAME))
        assertFalse("not even by name", suspended("com.android.phone"))
        app.enforcer.liftAll()
        assertFalse(suspended(GAME))
    }

    @Test
    fun `the push app that wakes the device is never suspended, by any rule`() {
        install(PUSH)
        app.store.wakeRegistered = "unifiedpush:$PUSH"
        fun kept(why: String) { apply(); assertTrue(why, suspended(GAME)); assertFalse(why, suspended(PUSH)) }
        app.store.received = rules(mode = Mode.NO_ACCESS)
        kept("no access")
        assertTrue(dpm.isUninstallBlocked(app.enforcer.admin, PUSH))
        app.store.received = rules("software.unmatched" to "deny")
        kept("in no group")
        app.store.received = rules()
        app.store.manualSuspended = setOf(GAME, PUSH)
        kept("blocked by a parent")
        fun wakes() = app.enforcer.installedApps().filter { it.wakes == true }.map { it.`package` }
        assertEquals(listOf(PUSH), wakes())

        // The rules still hold on the screen.
        while (shadowOf(app).nextStartedActivity != null) Unit
        assertTrue(app.enforcer.apply(app.enforcer.policy(), PUSH, screenOn = true))
        val opened = generateSequence { shadowOf(app).nextStartedActivity }.toList()
        assertTrue("sent home", opened.any { it.hasCategory(Intent.CATEGORY_HOME) })
        assertTrue("and told why", opened.any { it.component?.className == BlockedActivity::class.java.name })

        // A parent can remove it, and it isn't protected again meanwhile.
        app.enforcer.device.letGo(PUSH)
        apply()
        assertFalse(dpm.isUninstallBlocked(app.enforcer.admin, PUSH))

        app.store.wakeRegistered = "fcm:project:app"
        apply()
        assertTrue("an ordinary app once Firebase wakes the device", suspended(PUSH))
        assertTrue(wakes().isEmpty())
        assertNull(app.store.wakeGuarded)
    }

    @Test
    fun `lifting stops protecting the push app`() {
        install(PUSH)
        app.store.wakeRegistered = "unifiedpush:$PUSH"
        app.store.received = rules()
        apply()
        assertTrue(dpm.isUninstallBlocked(app.enforcer.admin, PUSH))
        app.enforcer.liftAll()
        assertFalse(dpm.isUninstallBlocked(app.enforcer.admin, PUSH))
        assertNull(app.store.wakeGuarded)
    }

    @Test
    fun `a pause lifts blocking for its time only`() {
        app.store.received = rules(mode = Mode.NO_ACCESS)
        app.store.pausedUntil = System.currentTimeMillis() + 60_000
        assertFalse(apply())
        app.store.pausedUntil = System.currentTimeMillis() - 1
        assertTrue(apply())
    }

    @Test
    fun `nothing is blocked before rules arrive`() {
        assertNull(app.enforcer.policy())
        assertFalse(apply())
        assertFalse(suspended(GAME))
    }

    @Test
    fun `call rules never stop an emergency call`() {
        app.store.received = rules("calling.restrict_incoming" to true, "calling.restrict_outgoing" to true, "calling.all_calls" to "both", "calling.unknown_calls" to "both")
        for (incoming in listOf(true, false)) {
            assertFalse(CallControl.allows(app, "6505550199", incoming))
            assertFalse("hidden number", CallControl.allows(app, null, incoming))
            for (n in listOf("911", "112", "999", "+911")) assertTrue("$n incoming $incoming", CallControl.allows(app, n, incoming))
        }
        // After one, everybody can be called and can call back for two hours.
        app.store.lastEmergencyCallAt = System.currentTimeMillis() - 60_000
        assertTrue(CallControl.allows(app, "6505550199", incoming = true))
        app.store.lastEmergencyCallAt = System.currentTimeMillis() - 3 * 3_600_000L
        assertFalse(CallControl.allows(app, "6505550199", incoming = true))
    }

    @Test
    fun `calls are free without call rules and during a pause`() {
        app.store.received = rules("calling.all_calls" to "both")
        assertTrue("nothing restricted", CallControl.allows(app, "6505550199", incoming = true))
        app.store.received = rules("calling.restrict_incoming" to true, "calling.all_calls" to "both")
        app.store.pausedUntil = System.currentTimeMillis() + 60_000
        assertTrue(CallControl.allows(app, "6505550199", incoming = true))
    }

    @Test
    fun `the service starts after boot and after an update, once enrolled`() {
        fun boot(action: String): Intent? { BootReceiver().onReceive(app, Intent(action)); return shadowOf(app).nextStartedService }
        while (shadowOf(app).nextStartedService != null) Unit
        assertNull("not set up yet", boot(Intent.ACTION_BOOT_COMPLETED))
        app.store.serverUrl = "https://example.org"
        app.store.deviceId = "dev"
        assertTrue(app.store.enrolled)
        for (a in listOf(Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_LOCKED_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED)) assertNotNull(a, boot(a))
        assertNull(boot(Intent.ACTION_TIME_CHANGED))
    }

    @Test
    fun `the log keeps everything, repeats nothing and stays small`() {
        DebugLog.clear()
        val seen = mutableListOf<String>()
        DebugLog.i("A", "before")
        val kept = DebugLog.follow { seen += it }
        assertTrue(kept.trimEnd().endsWith(" I A: before"))
        repeat(3) { DebugLog.change("B") { "same" } }
        DebugLog.w("C", "failed", IllegalStateException("why"))
        DebugLog.w("C", "no server", java.net.ConnectException("refused").apply { initCause(IllegalStateException("why")) })
        assertEquals(3, seen.size)
        assertTrue(seen[1].contains("IllegalStateException: why\n\tat "))
        assertTrue("a lost connection takes one line", seen[2].endsWith(" W C: no server: ConnectException refused, by IllegalStateException why"))
        DebugLog.unfollow()
        repeat(12_000) { DebugLog.d("D") { "$it ".repeat(20) } }
        val text = DebugLog.read()
        assertTrue("${text.length}", text.length in 300_000..1024 * 1024 + 1000)
        assertTrue("cut at a line", Regex("""^\d{4}-\d\d-\d\dT""").containsMatchIn(text))
        assertTrue("the newest stay", text.contains("11999 11999"))
        assertEquals(3, seen.size)
    }

    @Test
    fun `the state snapshot answers every question without failing`() {
        app.store.received = rules()
        DebugLog.clear()
        DebugLog.state(app)
        val text = DebugLog.read()
        for (line in listOf("device", "control", "battery", "background", "notices", "permissions refused", "network", "VPN wanted", "rules", "phone", "not available")) assertTrue(line, " D State: $line:" in text)
        assertFalse(text, "State: rules: ?" in text)
    }

    @Test
    fun `every text exists in every language with the same blanks`() {
        fun texts(dir: String): Map<String, String> {
            val out = sortedMapOf<String, String>()
            for (f in File("src/main/res/$dir").listFiles { f -> f.name.startsWith("strings") }!!) {
                val root = DocumentBuilderFactory.newInstance().newDocumentBuilder().parse(f).documentElement
                for (tag in listOf("string", "plurals")) root.getElementsByTagName(tag).let { l ->
                    for (i in 0 until l.length) l.item(i).let { n -> if (n.attributes.getNamedItem("translatable")?.nodeValue != "false") out[n.attributes.getNamedItem("name").nodeValue] = n.textContent }
                }
            }
            return out
        }
        fun blanks(s: String) = Regex("""%(\d+\$)?[sd]""").findAll(s).map { it.value }.toSortedSet().toList()
        val en = texts("values")
        assertTrue(en.size > 100)
        for (l in listOf("de", "fr", "it")) {
            val other = texts("values-$l")
            assertEquals(l, en.keys, other.keys)
            for ((k, v) in en) assertEquals("$l $k", blanks(v), blanks(other.getValue(k)))
        }
    }

    private companion object {
        const val SETTINGS = "com.android.settings"
        const val GAME = "com.example.game"
        const val PUSH = "io.heckel.ntfy"
    }
}
