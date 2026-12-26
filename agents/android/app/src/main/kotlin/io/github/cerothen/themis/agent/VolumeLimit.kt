package io.github.cerothen.themis.agent

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.media.AudioAttributes
import android.media.AudioDeviceCallback
import android.media.AudioDeviceInfo
import android.media.AudioManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import io.github.cerothen.themis.domain.VolumeLimits

/**
 * Turns media down as soon as it is louder than the rules allow on what it plays on. Android has
 * no upper limit an app could set, so this follows every change of the volume and of the outputs,
 * also with the screen off.
 */
class VolumeLimit(private val ctx: Context) {
    private val audio = ctx.getSystemService(AudioManager::class.java)
    private val main = Handler(Looper.getMainLooper())
    @Volatile private var limits = VolumeLimits.NONE

    private val changed = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) = check()
    }

    private val outputs = object : AudioDeviceCallback() {
        override fun onAudioDevicesAdded(added: Array<out AudioDeviceInfo>) = moved()
        override fun onAudioDevicesRemoved(removed: Array<out AudioDeviceInfo>) = moved()

        /** Each output has its own volume, and the sound moves over a moment later. */
        private fun moved() {
            check()
            for (ms in SETTLE_MS) main.postDelayed(::check, ms)
        }
    }

    fun start() {
        val changes = IntentFilter().apply { CHANGES.forEach(::addAction) }
        // Only the system may send these; newer versions want to hear that no other app can.
        if (Build.VERSION.SDK_INT >= 33) ctx.registerReceiver(changed, changes, Context.RECEIVER_NOT_EXPORTED) else ctx.registerReceiver(changed, changes)
        audio.registerAudioDeviceCallback(outputs, main)
    }

    fun stop() {
        runCatching { ctx.unregisterReceiver(changed) }
        audio.unregisterAudioDeviceCallback(outputs)
        limits = VolumeLimits.NONE
    }

    /**
     * What holds from now on. With the screen off nobody is signed in on a shared device, but its
     * music may play on: until the screen is on again, a limit only gets stricter.
     */
    fun set(wanted: VolumeLimits, screenOn: Boolean) {
        val now = if (screenOn) wanted else limits.strictest(wanted)
        if (now != limits) DebugLog.i(TAG, "at most ${now.speaker} % on speakers, ${now.headphones} % on headphones")
        limits = now
        check()
    }

    /** What the rules allow on the output in use, in percent, and whether that is headphones. */
    fun now(): Pair<Int, Boolean> = onHeadphones().let { (if (it) limits.headphones else limits.speaker) to it }

    /** A parent sets the volume once, within the limit; the child can change it again. Returns what came of it. */
    fun setOnce(percent: Int): String {
        check(!audio.isVolumeFixed) { "The volume of this device can't be changed" }
        val headphones = onHeadphones()
        val steps = audio.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
        audio.setStreamVolume(AudioManager.STREAM_MUSIC, limits.chosen(percent, steps, headphones), AudioManager.FLAG_SHOW_UI)
        // Android itself may hold headphones back until somebody confirms a warning.
        val got = audio.getStreamVolume(AudioManager.STREAM_MUSIC)
        return "Volume at ${got * 100 / steps} % on ${if (headphones) "headphones" else "speakers"}"
    }

    fun check() {
        val now = limits
        // The volume belongs to the whole device: only the account on the screen sets it.
        if (now.none || audio.isVolumeFixed || !DeviceUsers.inFront(ctx)) return
        val headphones = onHeadphones()
        val most = now.highest(audio.getStreamMaxVolume(AudioManager.STREAM_MUSIC), headphones)
        val at = audio.getStreamVolume(AudioManager.STREAM_MUSIC)
        if (at <= most) return
        runCatching { audio.setStreamVolume(AudioManager.STREAM_MUSIC, most, 0) }
            .onSuccess { DebugLog.i(TAG, "turned down from $at to $most on ${if (headphones) "headphones" else "speakers"}") }
            .onFailure { DebugLog.w(TAG, "the volume can't be set", it) }
    }

    /** Whether media plays on headphones, which is what everything on Bluetooth counts as. */
    private fun onHeadphones(): Boolean {
        if (Build.VERSION.SDK_INT >= 33) {
            val used = runCatching { audio.getAudioDevicesForAttributes(MEDIA) }.getOrDefault(emptyList())
            if (used.isNotEmpty()) return used.any { it.type in HEADPHONES }
        }
        // Older versions don't say which of the connected ones is used; headphones come first. A
        // watch or a car that only takes calls is no output for media.
        return audio.getDevices(AudioManager.GET_DEVICES_OUTPUTS).any { it.type in HEADPHONES && it.type != AudioDeviceInfo.TYPE_BLUETOOTH_SCO }
    }

    private companion object {
        const val TAG = "Volume"
        val SETTLE_MS = listOf(300L, 1_000L, 3_000L)
        /** Sent by the system for every step, and when a kind of sound moves to another output. */
        val CHANGES = listOf("android.media.VOLUME_CHANGED_ACTION", "android.media.STREAM_DEVICES_CHANGED_ACTION")
        val MEDIA: AudioAttributes = AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).build()
        /** Small adapters for headphones call themselves plain USB devices. */
        val HEADPHONES = setOf(
            AudioDeviceInfo.TYPE_WIRED_HEADSET, AudioDeviceInfo.TYPE_WIRED_HEADPHONES, AudioDeviceInfo.TYPE_USB_HEADSET, AudioDeviceInfo.TYPE_USB_DEVICE,
            AudioDeviceInfo.TYPE_BLUETOOTH_A2DP, AudioDeviceInfo.TYPE_BLUETOOTH_SCO, AudioDeviceInfo.TYPE_HEARING_AID,
            AudioDeviceInfo.TYPE_BLE_HEADSET, AudioDeviceInfo.TYPE_BLE_SPEAKER, AudioDeviceInfo.TYPE_BLE_BROADCAST,
        )
    }
}
