package io.github.cerothen.themis.agent

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioPlaybackCaptureConfiguration
import android.media.AudioRecord
import android.media.projection.MediaProjection
import android.os.Build
import android.os.SystemClock
import androidx.annotation.RequiresApi
import io.github.cerothen.themis.domain.LiveSound
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive

/**
 * What the device's apps play, for a live view. It comes from the same MediaProjection as the
 * pictures. Android wants the microphone permission for it, but a recorder with an
 * [AudioPlaybackCaptureConfiguration] gets only what is played, never the microphone. Apps can keep
 * their sound to themselves, and calls are left out.
 */
object ScreenSound {
    private const val TAG = "ScreenSound"
    private const val POLL_MS = 30L
    private const val AGAIN_MS = 2_000L

    fun permitted(ctx: Context) = ctx.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED

    /** Why a live view of this device has no sound, or null when it can have it. */
    fun missing(ctx: Context): String? {
        val e = AgentApp.from(ctx).enforcer
        return when {
            Build.VERSION.SDK_INT < Build.VERSION_CODES.Q -> "needs Android 10"
            ScreenCapture.withoutProjection(ctx) -> "needs screen capture without a question (part of the USB setup)"
            !permitted(ctx) && !e.ownsUser -> "needs the permission for sound (part of the USB setup, or one tap in Admin info)"
            else -> null
        }
    }

    /** Whether there will be sound. The owner of the user account gives itself the permission. */
    fun prepare(ctx: Context): Boolean {
        val e = AgentApp.from(ctx).enforcer
        if (!permitted(ctx) && e.ownsUser) runCatching { e.grantSelf(Manifest.permission.RECORD_AUDIO) }.onFailure { DebugLog.w(TAG, "no permission", it) }
        val why = missing(ctx) ?: if (permitted(ctx)) null else "Android refused the permission"
        if (why != null) DebugLog.w(TAG, "no sound: $why")
        return why == null
    }

    /** Sends sound for as long as [wanted] says so, whenever a projection runs. Ends when it is cancelled. */
    suspend fun stream(ctx: Context, wanted: () -> Boolean, send: (ByteArray) -> Unit) {
        while (currentCoroutineContext().isActive) {
            val projection = ScreenProjection.current
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q || !wanted() || projection == null) { delay(200); continue }
            try {
                record(ctx, projection, { wanted() && ScreenProjection.current === projection }, send)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                DebugLog.w(TAG, "sound failed", e)
                delay(AGAIN_MS)
            }
        }
    }

    @RequiresApi(Build.VERSION_CODES.Q)
    private suspend fun record(ctx: Context, projection: MediaProjection, on: () -> Boolean, send: (ByteArray) -> Unit) {
        if (!permitted(ctx)) throw SecurityException("no permission")
        val what = AudioPlaybackCaptureConfiguration.Builder(projection)
            .addMatchingUsage(AudioAttributes.USAGE_MEDIA)
            .addMatchingUsage(AudioAttributes.USAGE_GAME)
            .addMatchingUsage(AudioAttributes.USAGE_UNKNOWN)
            .build()
        val format = AudioFormat.Builder().setEncoding(AudioFormat.ENCODING_PCM_16BIT).setSampleRate(LiveSound.RATE).setChannelMask(AudioFormat.CHANNEL_IN_MONO).build()
        // Half a second of room, for when this is held up.
        val recorder = AudioRecord.Builder().setAudioFormat(format).setBufferSizeInBytes(LiveSound.RATE).setAudioPlaybackCaptureConfig(what).build()
        try {
            check(recorder.state == AudioRecord.STATE_INITIALIZED) { "no recorder" }
            recorder.startRecording()
            check(recorder.recordingState == AudioRecord.RECORDSTATE_RECORDING) { "Android doesn't record" }
            DebugLog.i(TAG, "sound on")
            val sound = LiveSound()
            val samples = ShortArray(LiveSound.CHUNK)
            var n = 0
            var heard = false
            while (on()) {
                // Not blocking: a projection that ends could leave this waiting.
                val got = recorder.read(samples, n, samples.size - n, AudioRecord.READ_NON_BLOCKING)
                check(got >= 0) { "reading sound failed: $got" }
                n += got
                if (n < samples.size) { delay(POLL_MS); continue }
                sound.message(samples, n, SystemClock.elapsedRealtime())?.let {
                    if (!heard && samples.any { s -> s != 0.toShort() }) { heard = true; DebugLog.i(TAG, "first sound") }
                    send(it)
                }
                n = 0
            }
        } finally {
            runCatching { recorder.stop() }
            recorder.release()
            DebugLog.i(TAG, "sound off")
        }
    }
}
