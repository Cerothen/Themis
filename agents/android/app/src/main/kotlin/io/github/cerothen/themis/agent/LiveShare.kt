package io.github.cerothen.themis.agent

import android.app.KeyguardManager
import android.content.Context
import android.os.PowerManager
import android.os.SystemClock
import io.github.cerothen.themis.domain.LivePace
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Sends pictures of the screen as fast as Android and the connection allow, until the server says
 * nobody is watching, a stop command arrives, the server is out of reach for [PATIENCE_MS] or
 * [MAX_MS] passes. The screen is turned on and kept on meanwhile. The permanent notice says so the
 * whole time, also when sound goes along.
 */
class LiveShare(private val ctx: Context, private val scope: CoroutineScope, private val notices: Notices) {
    private val app = AgentApp.from(ctx)
    private var job: Job? = null
    @Volatile var control = false
        private set
    /** Whether parents hear what the device plays, too. Off until one asks for it. */
    @Volatile private var sound = false
    val active get() = job?.isActive == true

    private class Wanted(val control: Boolean, val sound: Boolean)

    /** What the last accepted command asked for, which a live view that is still ending doesn't touch. */
    private var wanted = Wanted(control = false, sound = false)

    @Synchronized
    private fun show() {
        control = wanted.control
        sound = wanted.sound
        notices.live(control, sound)
    }

    /** The newest command to start or stop. Ids sort by time, and commands sent together can arrive in any order. */
    private var newest = ""

    /** [sound] switches sound on or off; without it a running live view keeps what it has. */
    @Synchronized
    fun start(control: Boolean, sound: Boolean?, command: String) {
        if (command < newest) return
        newest = command
        val loud = when (sound) {
            null -> active && wanted.sound
            else -> sound && ScreenSound.prepare(ctx)
        }
        wanted = Wanted(control, loud)
        show()
        if (active) return
        DebugLog.i(TAG, "started, control: $control")
        val before = job
        job = scope.launch(Dispatchers.Default) {
            // One that was only just stopped still tidies up, which must not end this one.
            before?.join()
            // The end of the old one reset both, and a newer command may have changed what is wanted.
            show()
            val light = Light()
            try {
                light.on()
                app.enforcer.device.capturing {
                    coroutineScope {
                        val ears = launch(Dispatchers.IO) { ScreenSound.stream(ctx, { this@LiveShare.sound }) { app.client.sendLiveSound(it) } }
                        try { stream(light) } finally { ears.cancel() }
                    }
                }
            } finally {
                DebugLog.i(TAG, "stopped")
                light.off()
                this@LiveShare.control = false
                this@LiveShare.sound = false
                notices.live(null)
                ScreenCapture.done(ctx)
                withContext(NonCancellable) { runCatching { app.client.stopLive() } }
            }
        }
    }

    @Synchronized
    fun stop(command: String) {
        if (command < newest) return
        newest = command
        job?.cancel()
    }

    private class Sent(val keep: Boolean, val ms: Long)

    /** Sends one picture while the next is taken already, so that the slower of the two sets the pace. */
    private suspend fun stream(light: Light) = coroutineScope {
        val began = SystemClock.elapsedRealtime()
        val pace = LivePace()
        var good = began
        var frames = 0
        var last: ByteArray? = null
        var sentAt = 0L
        var way: Deferred<Result<Sent>>? = null
        while (true) {
            val now = SystemClock.elapsedRealtime()
            if (now - began > MAX_MS) { DebugLog.i(TAG, "ended after $MAX_MS ms"); break }
            if (now - good > PATIENCE_MS) { DebugLog.w(TAG, "no picture got through for $PATIENCE_MS ms"); break }
            val shot = try {
                ScreenCapture.live(ctx, pace.step.side, pace.step.quality)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                DebugLog.w(TAG, "no picture", e)
                delay(1000)
                null
            }
            val new = shot != null && !shot.contentEquals(last)
            val due = now - sentAt > REPEAT_MS
            if (way != null && (new || due || way.isCompleted)) {
                val sent = way.await()
                way = null
                sent.onSuccess {
                    good = SystemClock.elapsedRealtime()
                    pace.sent(it.ms)
                    light.on()
                    if (frames++ == 0) DebugLog.i(TAG, "first frame sent")
                    if (!it.keep) { DebugLog.i(TAG, "nobody is watching any more, $frames frames sent in ${(good - began) / 1000} s"); return@coroutineScope }
                }.onFailure {
                    DebugLog.w(TAG, "live frame failed", it)
                    sentAt = 0
                    delay(1000)
                }
            }
            val send = if (new) shot else last.takeIf { due }
            if (send != null && way == null) {
                last = send
                sentAt = SystemClock.elapsedRealtime()
                way = async(Dispatchers.IO) {
                    val from = SystemClock.elapsedRealtime()
                    try {
                        Result.success(Sent(app.client.sendLiveFrame(send), SystemClock.elapsedRealtime() - from))
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: Exception) {
                        Result.failure(e)
                    }
                }
            }
            delay((GAP_MS - (SystemClock.elapsedRealtime() - now)).coerceAtLeast(5))
        }
    }

    /**
     * Keeps the screen on. The hold ends by itself, so it has to be renewed with every picture that
     * gets through; without the server the screen goes off as usual.
     */
    private inner class Light {
        private val power = ctx.getSystemService(PowerManager::class.java)
        @Suppress("DEPRECATION") // the flag for windows needs a window
        private val lock = power.newWakeLock(PowerManager.SCREEN_BRIGHT_WAKE_LOCK or PowerManager.ACQUIRE_CAUSES_WAKEUP, "themis:live").apply { setReferenceCounted(false) }
        private var at = 0L

        fun on() {
            val now = SystemClock.elapsedRealtime()
            if (at != 0L && now - at < RENEW_MS) return
            val dark = !power.isInteractive
            at = now
            runCatching {
                lock.acquire(PATIENCE_MS + RENEW_MS)
                // A lock screen without a PIN would be all there is to see.
                if (dark && !ctx.getSystemService(KeyguardManager::class.java).isKeyguardSecure) Offboarding.unlockScreen(ctx)
            }.onFailure { DebugLog.w(TAG, "could not turn the screen on", it) }
        }

        fun off() { runCatching { if (lock.isHeld) lock.release() } }
    }

    private companion object {
        const val TAG = "LiveShare"
        const val MAX_MS = 4 * 3_600_000L
        const val PATIENCE_MS = 30_000L
        const val RENEW_MS = 5_000L
        /** A screen that stays the same is still sent this often. */
        const val REPEAT_MS = 3_000L
        /** At most about 15 pictures a second. */
        const val GAP_MS = 66L
    }
}
