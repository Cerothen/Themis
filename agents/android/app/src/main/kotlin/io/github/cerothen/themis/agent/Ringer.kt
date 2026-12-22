package io.github.cerothen.themis.agent

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioManager
import android.media.MediaPlayer
import android.media.RingtoneManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.VibrationEffect
import android.os.Vibrator
import android.os.VibratorManager

/**
 * Find my tablet: plays the alarm sound on a loop at full alarm volume, and vibrates, until it is
 * stopped on the tablet ([AlertActivity]), by the stop_ring command, or after [MAX_MS]. The
 * alarm stream is used because Do Not Disturb lets alarms through and the media volume may be
 * muted. The alarm volume the child had is put back when it stops.
 */
object Ringer {
    private const val MAX_MS = 5 * 60_000L
    private var player: MediaPlayer? = null
    private var savedVolume = -1
    private val main = Handler(Looper.getMainLooper())
    private val timeout = Runnable { stop(appContext ?: return@Runnable) }
    private var appContext: Context? = null

    /** True while ringing; [AlertActivity] closes when it turns false. */
    val state = kotlinx.coroutines.flow.MutableStateFlow(false)
    val ringing get() = state.value

    @Synchronized
    fun start(ctx: Context) {
        val c = ctx.applicationContext
        appContext = c
        if (player == null) {
            val audio = c.getSystemService(AudioManager::class.java)
            savedVolume = audio.getStreamVolume(AudioManager.STREAM_ALARM)
            runCatching { audio.setStreamVolume(AudioManager.STREAM_ALARM, audio.getStreamMaxVolume(AudioManager.STREAM_ALARM), 0) }
            val uri = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_ALARM) ?: RingtoneManager.getDefaultUri(RingtoneManager.TYPE_RINGTONE)
            player = try {
                MediaPlayer().apply {
                    setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_ALARM).setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION).build())
                    setDataSource(c, uri)
                    isLooping = true
                    prepare()
                    start()
                }
            } catch (e: Exception) {
                DebugLog.w("Ringer", "no alarm sound", e)
                null
            }
            vibrator(c)?.vibrate(VibrationEffect.createWaveform(longArrayOf(0, 800, 400), 0))
            state.value = true
            DebugLog.i("Ringer", "ringing, alarm volume was $savedVolume")
            main.removeCallbacks(timeout)
            main.postDelayed(timeout, MAX_MS)
        }
        AlertActivity.show(c, AlertActivity.Kind.RING, c.getString(R.string.ring_title), c.getString(R.string.ring_text))
    }

    @Synchronized
    fun stop(ctx: Context) {
        val c = ctx.applicationContext
        main.removeCallbacks(timeout)
        player?.let { runCatching { it.stop() }; it.release() }
        player = null
        if (ringing) DebugLog.i("Ringer", "stopped")
        state.value = false
        vibrator(c)?.cancel()
        if (savedVolume >= 0) {
            runCatching { c.getSystemService(AudioManager::class.java).setStreamVolume(AudioManager.STREAM_ALARM, savedVolume, 0) }
            savedVolume = -1
        }
        AlertActivity.dismissRing(c)
    }

    private fun vibrator(c: Context): Vibrator? =
        if (Build.VERSION.SDK_INT >= 31) c.getSystemService(VibratorManager::class.java)?.defaultVibrator
        else @Suppress("DEPRECATION") c.getSystemService(Vibrator::class.java)
}
