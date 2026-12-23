package io.github.cerothen.themis.agent

import android.app.admin.DeviceAdminReceiver
import android.app.job.JobScheduler
import android.content.Intent
import android.os.UserManager
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode

@RunWith(RobolectricTestRunner::class)
@ConscryptMode(ConscryptMode.Mode.OFF)
@Config(sdk = [34], application = AgentApp::class)
class DeviceUsersTest {
    private val app get() = RuntimeEnvironment.getApplication() as AgentApp
    private val users get() = shadowOf(app.getSystemService(UserManager::class.java))
    private val jobs get() = app.getSystemService(JobScheduler::class.java).allPendingJobs

    private fun handOver() = AdminReceiver().onReceive(
        app,
        Intent(DeviceAdminReceiver.ACTION_DEVICE_ADMIN_ENABLED).putExtra("setup", "{}"),
    )

    @Test
    fun `a new account that is still locked joins once it is unlocked`() {
        users.setUserUnlocked(false)
        handOver()
        assertNull("nothing goes to the storage that is still locked", app.store.pendingAccount)
        assertEquals(0, jobs.size)
        users.setUserUnlocked(true)
        DeviceUsers.resume(app)
        assertEquals("{}", app.store.pendingAccount)
        assertEquals(1, jobs.size)
    }

    @Test
    fun `a new account that is unlocked joins at once`() {
        handOver()
        assertEquals("{}", app.store.pendingAccount)
        assertEquals(1, jobs.size)
    }

    @Test
    fun `the commands for another user name it and leave out what is the main user's`() {
        val list = SelfPromotion.commands(app, 10)
        assertTrue(list.contains("appops set --user 10 ${app.packageName} GET_USAGE_STATS allow"))
        assertTrue(list.any { it.startsWith("settings put --user 10 secure enabled_accessibility_services ") })
        assertTrue("$list", list.all { "--user 10" in it && "device-owner" !in it && "deviceidle" !in it })
    }
}
