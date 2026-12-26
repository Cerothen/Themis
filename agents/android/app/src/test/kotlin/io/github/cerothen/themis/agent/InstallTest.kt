package io.github.cerothen.themis.agent

import android.app.admin.DeviceAdminReceiver
import android.app.admin.DevicePolicyManager
import android.content.ComponentName
import android.content.IntentFilter
import android.content.pm.ApplicationInfo
import android.content.pm.PackageInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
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

/** Updates and installs where Android's own installer doesn't do it, and other copies of this app. */
@ConscryptMode(ConscryptMode.Mode.OFF)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34], application = AgentApp::class)
class InstallTest {
    private val app get() = RuntimeEnvironment.getApplication() as AgentApp
    private val dpm get() = app.getSystemService(DevicePolicyManager::class.java)

    @Before
    fun setUp() {
        FakeKeystore.install()
        app.store.clear()
    }

    private fun part(size: Int) = File.createTempFile("part", ".apk").apply { writeBytes(ByteArray(size)); deleteOnExit() }

    @Test
    fun `pm gets every part of an app and is told to commit`() {
        val said = mutableListOf<Pair<String, Long?>>()
        Installer.throughPm(app, listOf(part(10), part(7))) { command, input ->
            said += command to input?.length()
            if ("create" in command) "Success: created install session [42]" else "Success"
        }
        assertEquals(
            listOf(
                "pm install-create -r -i ${app.packageName} --user 0 -S 17" to null,
                "pm install-write -S 10 42 part0.apk -" to 10L,
                "pm install-write -S 7 42 part1.apk -" to 7L,
                "pm install-commit 42" to null,
            ),
            said,
        )
    }

    @Test
    fun `what pm refuses is given up and said`() {
        val commands = mutableListOf<String>()
        val e = assertThrows(IllegalStateException::class.java) {
            Installer.throughPm(app, listOf(part(1))) { command, _ ->
                commands += command
                when {
                    "create" in command -> "Success: created install session [7]"
                    "commit" in command -> "Failure [INSTALL_FAILED_USER_RESTRICTED: Install canceled by user]"
                    else -> "Success"
                }
            }
        }
        assertEquals("Failure [INSTALL_FAILED_USER_RESTRICTED: Install canceled by user]", e.message)
        assertEquals("pm install-abandon 7", commands.last())
    }

    @Test
    fun `an update is taken by an own key or by a newer one it vouches for`() {
        val old = ServerClient.LatestApp(sha256 = "", signedBy = "b")
        assertTrue(Updater.accepts(listOf("b"), old))
        assertFalse(Updater.accepts(listOf("a"), old))
        assertTrue(Updater.accepts(listOf("a"), old.copy(signers = listOf("a", "b"))))
        assertFalse(Updater.accepts(listOf("c"), old.copy(signers = listOf("a", "b"))))
    }

    @Test
    fun `a refused update waits a day, or a few hours for the right Wi-Fi`() {
        val hour = 3_600_000L
        val p = UpdateProblem(5, "d5", "verification", "not_paired", at = 100 * hour)
        assertFalse(Updater.again(p, 123 * hour))
        assertTrue(Updater.again(p, 124 * hour))
        assertTrue("a clock that was set back", Updater.again(p, 99 * hour))
        assertFalse(Updater.again(p.copy(adb = "no_wifi"), 102 * hour))
        assertTrue(Updater.again(p.copy(adb = "untrusted_wifi"), 103 * hour))
    }

    @Test
    fun `an update problem is over once a newer version runs`() {
        app.store.updateProblem = UpdateProblem(Updater.ownVersion(app) + 1, "d", "tap", at = 0)
        assertEquals("tap", Updater.problem(app)?.reason)
        app.store.updateProblem = UpdateProblem(Updater.ownVersion(app), "d", "tap", at = 0)
        assertNull(Updater.problem(app))
    }

    @Test
    fun `root is never used unless a parent gave it`() {
        assertFalse(Root.given(app))
        assertFalse(Root.works(app))
        assertThrows(java.io.IOException::class.java) { Root.process(app, "id") }
    }

    @Test
    fun `the copy with full control switches another server's off and gives it back`() {
        val other = "app.themis.uid0"
        val pm = shadowOf(app.packageManager)
        for ((pkg, receiver) in listOf(other to AdminReceiver::class.java.name, "com.example.admin" to "com.example.admin.Receiver")) {
            pm.installPackage(PackageInfo().apply { packageName = pkg; applicationInfo = ApplicationInfo().apply { packageName = pkg; name = pkg; flags = ApplicationInfo.FLAG_INSTALLED } })
            val name = ComponentName(pkg, receiver)
            pm.addReceiverIfNotPresent(name)
            pm.addIntentFilterForReceiver(name, IntentFilter(DeviceAdminReceiver.ACTION_DEVICE_ADMIN_ENABLED))
        }
        assertEquals("without full control it is only reported", listOf(other to false), OtherAgents.check(app).map { it.`package` to it.off })
        shadowOf(dpm).setDeviceOwner(app.enforcer.admin)
        assertEquals(listOf(other to true), OtherAgents.check(app).map { it.`package` to it.off })
        assertTrue(dpm.isApplicationHidden(app.enforcer.admin, other))
        assertEquals("and goes on being reported", listOf(other to true), OtherAgents.check(app).map { it.`package` to it.off })
        OtherAgents.letGo(app)
        assertFalse(dpm.isApplicationHidden(app.enforcer.admin, other))
    }
}
