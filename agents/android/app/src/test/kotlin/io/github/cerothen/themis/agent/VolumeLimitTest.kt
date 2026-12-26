package io.github.cerothen.themis.agent

import android.content.Intent
import android.media.AudioDeviceInfo
import android.media.AudioManager
import io.github.cerothen.themis.domain.VolumeLimits
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.ConscryptMode
import org.robolectric.shadows.AudioDeviceInfoBuilder
import org.robolectric.shadows.ShadowLooper

/** Media is turned down to what the rules allow on speakers and on headphones. */
@ConscryptMode(ConscryptMode.Mode.OFF)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [30], application = AgentApp::class)
class VolumeLimitTest {
    private val app get() = RuntimeEnvironment.getApplication() as AgentApp
    private val audio get() = app.getSystemService(AudioManager::class.java)
    private val max get() = audio.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
    private lateinit var limit: VolumeLimit

    private fun turnTo(v: Int): Int {
        audio.setStreamVolume(AudioManager.STREAM_MUSIC, v, 0)
        app.sendBroadcast(Intent("android.media.VOLUME_CHANGED_ACTION"))
        ShadowLooper.idleMainLooper()
        return audio.getStreamVolume(AudioManager.STREAM_MUSIC)
    }

    private fun plug(vararg types: Int) =
        shadowOf(audio).setOutputDevices(types.map { AudioDeviceInfoBuilder.newBuilder().setType(it).build() })

    @Before
    fun setUp() {
        FakeKeystore.install()
        plug(AudioDeviceInfo.TYPE_BUILTIN_SPEAKER)
        limit = VolumeLimit(app).apply { start() }
    }

    @After
    fun tearDown() = limit.stop()

    @Test
    fun `each output has its own limit`() {
        assertEquals("no limit", max, turnTo(max))
        limit.set(VolumeLimits(60, 40), screenOn = true)
        assertEquals("at once", max * 60 / 100, audio.getStreamVolume(AudioManager.STREAM_MUSIC))
        assertEquals("quieter is up to the child", 2, turnTo(2))
        assertEquals(max * 60 / 100, turnTo(max))
        for (type in listOf(AudioDeviceInfo.TYPE_WIRED_HEADPHONES, AudioDeviceInfo.TYPE_USB_HEADSET, AudioDeviceInfo.TYPE_BLUETOOTH_A2DP)) {
            plug(AudioDeviceInfo.TYPE_BUILTIN_SPEAKER, type)
            assertEquals("output $type", max * 40 / 100, turnTo(max))
        }
        plug(AudioDeviceInfo.TYPE_BUILTIN_SPEAKER, AudioDeviceInfo.TYPE_BLUETOOTH_SCO)
        assertEquals("a watch that only takes calls", max * 60 / 100, turnTo(max))
        val alarm = audio.getStreamMaxVolume(AudioManager.STREAM_ALARM)
        audio.setStreamVolume(AudioManager.STREAM_ALARM, alarm, 0)
        limit.check()
        assertEquals("alarms stay", alarm, audio.getStreamVolume(AudioManager.STREAM_ALARM))
    }

    @Test
    fun `a parent sets it once, within the limit`() {
        limit.set(VolumeLimits(60, 40), screenOn = true)
        assertEquals(60 to false, limit.now())
        assertEquals("Volume at ${max * 60 / 100 * 100 / max} % on speakers", limit.setOnce(100))
        assertEquals(max * 60 / 100, audio.getStreamVolume(AudioManager.STREAM_MUSIC))
        limit.setOnce(0)
        assertEquals(0, audio.getStreamVolume(AudioManager.STREAM_MUSIC))
        assertEquals("the child can change it again", 3, turnTo(3))
        plug(AudioDeviceInfo.TYPE_WIRED_HEADPHONES)
        assertEquals(40 to true, limit.now())
    }

    @Test
    fun `with the screen off a limit only gets stricter`() {
        limit.set(VolumeLimits(60, 60), screenOn = true)
        limit.set(VolumeLimits.NONE, screenOn = false)
        assertEquals(max * 60 / 100, turnTo(max))
        limit.set(VolumeLimits(20, 20), screenOn = false)
        assertEquals(max * 20 / 100, turnTo(max))
        limit.set(VolumeLimits.NONE, screenOn = true)
        assertEquals(max, turnTo(max))
    }
}
