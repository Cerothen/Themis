package io.github.cerothen.themis.agent

import android.bluetooth.BluetoothManager
import android.content.Context
import android.content.Intent
import android.net.wifi.WifiManager
import android.os.BatteryManager
import io.github.cerothen.themis.domain.BundleDevice
import io.github.cerothen.themis.domain.BundleTrigger
import io.github.cerothen.themis.domain.ChildRules
import io.github.cerothen.themis.domain.Rule
import io.github.cerothen.themis.domain.RulesBundle
import io.github.cerothen.themis.domain.Trigger
import io.github.cerothen.themis.domain.TriggerClock
import io.github.cerothen.themis.domain.Variant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.JsonObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode
import java.time.Duration

/** Policies that apply only while something is met, from what Android says to the rules in force. */
@ConscryptMode(ConscryptMode.Mode.OFF)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [30], application = AgentApp::class)
class TriggerWatchTest {
    private val app get() = RuntimeEnvironment.getApplication() as AgentApp
    private val scope = CoroutineScope(Dispatchers.Main)
    private var screen = true
    private var changes = 0
    private val watch by lazy { TriggerWatch(app, Surroundings(app), { screen }) { changes++ } }

    private fun limit(minutes: Int) = listOf(Rule(action = "limit", limitMinutes = minutes, entries = listOf("com.video")))

    private fun use(t: Trigger) {
        val more = JsonObject(mapOf("software" to RulesBundle.json.encodeToJsonElement(ListSerializer(Rule.serializer()), limit(45))))
        app.store.received = RulesBundle(
            revision = 1, device = BundleDevice("dev", loginMode = "default_child", defaultChildId = "c"),
            children = listOf(ChildRules("c", "Sam", software = limit(30), variants = listOf(Variant(listOf("car"), more)))),
            triggers = listOf(BundleTrigger("car", "In the car", t)),
        )
        scope.launch { watch.run() }
        look()
    }

    private fun look() { watch.look(); pass(1) }
    private fun pass(seconds: Long) = shadowOf(app.mainLooper).idleFor(Duration.ofSeconds(seconds))
    private val minutes get() = app.store.rules!!.children[0].software[0].limitMinutes

    private fun power(plugged: Boolean) = app.sendStickyBroadcast(Intent(Intent.ACTION_BATTERY_CHANGED).putExtra(BatteryManager.EXTRA_PLUGGED, if (plugged) 1 else 0))

    @Before
    fun setUp() {
        FakeKeystore.install()
        app.store.clear()
        power(false)
    }

    @After
    fun tearDown() = scope.cancel()

    @Test
    fun `the policy applies from the first hit and ends after seven misses`() {
        use(Trigger(kind = Trigger.CHARGING))
        assertEquals(30, minutes)
        power(true)
        look()
        assertEquals(45, minutes)
        assertEquals("what the server sent stays as it is", 30, app.store.received!!.children[0].software[0].limitMinutes)
        assertEquals(1, changes)

        power(false)
        look() // 1 miss; then after 30, 60, 75, 90 and 105 seconds
        pass(110)
        assertEquals("six misses are not enough", 45, minutes)
        pass(15)
        assertEquals(30, minutes)
        assertEquals(2, changes)
    }

    @Test
    fun `nothing is checked with the screen off`() {
        use(Trigger(kind = Trigger.CHARGING))
        screen = false
        power(true)
        look()
        pass(2 * TriggerClock.EVERY_MS / 1000)
        assertEquals(30, minutes)
        screen = true
        look()
        assertEquals(45, minutes)
    }

    @Test
    fun `without such a policy nothing is looked for`() {
        use(Trigger(kind = Trigger.CHARGING))
        assertNotNull(watch.last)
        val before = watch.last
        power(true)
        look()
        assertEquals(45, minutes)
        app.store.received = app.store.received!!.copy(children = listOf(ChildRules("c", "Sam", software = limit(20))), triggers = emptyList())
        look()
        assertEquals(emptySet<String>(), app.store.active)
        assertEquals(20, minutes)
        val last = watch.last
        pass(3600)
        assertEquals("no check for an hour", last, watch.last)
        assert(before !== last)
    }

    @Test
    fun `the Wi-Fi is known by its name`() {
        app.grant(android.Manifest.permission.ACCESS_FINE_LOCATION)
        val wifi = app.getSystemService(WifiManager::class.java)
        @Suppress("DEPRECATION") val info = wifi.connectionInfo
        shadowOf(info).setSSID("Home")
        shadowOf(info).setBSSID("aa:bb:cc:dd:ee:ff")
        shadowOf(info).setSupplicantState(android.net.wifi.SupplicantState.COMPLETED)
        shadowOf(wifi).setConnectionInfo(info)
        assertEquals("Home", Surroundings(app).wifi()?.name)
        use(Trigger(kind = Trigger.WIFI, name = "Home", address = "AA:BB:CC:DD:EE:FF"))
        assertEquals(45, minutes)
    }

    @Test
    @Suppress("DEPRECATION")
    fun `a Wi-Fi in range is enough, and a refused search uses the last result`() {
        app.grant(android.Manifest.permission.ACCESS_FINE_LOCATION)
        shadowOf(app.getSystemService(android.location.LocationManager::class.java)).setLocationEnabled(true)
        val wifi = app.getSystemService(WifiManager::class.java)
        fun found(vararg names: String) {
            shadowOf(wifi).setScanResults(names.map { n -> android.net.wifi.ScanResult().apply { SSID = n; BSSID = "aa:bb:cc:dd:ee:ff" } })
            app.sendBroadcast(Intent(WifiManager.SCAN_RESULTS_AVAILABLE_ACTION).putExtra(WifiManager.EXTRA_RESULTS_UPDATED, true))
            pass(1)
        }
        shadowOf(wifi).setStartScanSucceeds(false)
        use(Trigger(kind = Trigger.WIFI_SEEN, name = "Grandma"))
        assertEquals(30, minutes)
        found("Other", "Grandma")
        look()
        assertEquals("found by a search of the system", 45, minutes)
        pass(200)
        assertEquals("nothing newer is known", 45, minutes)
        found("Other")
        look()
        pass(130)
        assertEquals("gone", 30, minutes)
    }

    @Test
    @Suppress("DEPRECATION")
    fun `the Wi-Fi it is on counts as seen`() {
        app.grant(android.Manifest.permission.ACCESS_FINE_LOCATION)
        val wifi = app.getSystemService(WifiManager::class.java)
        val info = wifi.connectionInfo
        shadowOf(info).setSSID("Grandma")
        shadowOf(info).setSupplicantState(android.net.wifi.SupplicantState.COMPLETED)
        shadowOf(wifi).setConnectionInfo(info)
        use(Trigger(kind = Trigger.WIFI_SEEN, name = "Grandma"))
        assertEquals(45, minutes)
    }

    @Test
    fun `a connected car is noticed, and a device that is only called isn't one`() = kotlinx.coroutines.runBlocking {
        val a = app.getSystemService(BluetoothManager::class.java).adapter
        shadowOf(a).setEnabled(true)
        val car = a.getRemoteDevice(CAR)
        shadowOf(car).setBondState(android.bluetooth.BluetoothDevice.BOND_BONDED)
        shadowOf(car).setName("Family car")
        shadowOf(a).setBondedDevices(setOf(car))
        use(Trigger(kind = Trigger.CONNECTED, name = "family CAR"))
        assertEquals(30, minutes)
        app.sendBroadcast(Intent(android.bluetooth.BluetoothDevice.ACTION_ACL_CONNECTED).putExtra(android.bluetooth.BluetoothDevice.EXTRA_DEVICE, car))
        pass(1)
        assertEquals("the event is enough", 45, minutes)
    }

    @Test
    fun `no internet counts only once it lasts`() {
        shadowOf(app.getSystemService(android.net.ConnectivityManager::class.java)).setActiveNetworkInfo(null)
        use(Trigger(kind = Trigger.NO_INTERNET))
        assertEquals(30, minutes)
        pass(10)
        assertEquals(30, minutes)
        pass(10)
        assertEquals(45, minutes)
    }

    private fun Context.grant(p: String) = shadowOf(this as android.app.Application).grantPermissions(p)

    private companion object { const val CAR = "00:11:22:33:AA:BB" }
}
