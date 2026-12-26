package io.github.cerothen.themis.agent

import android.app.KeyguardManager
import android.content.Context
import android.graphics.Bitmap
import android.os.PowerManager
import android.os.SystemClock
import io.github.cerothen.themis.domain.LivePace
import io.github.cerothen.themis.domain.LiveScreen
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
import java.nio.IntBuffer
import java.util.zip.CRC32

/**
 * Sends pictures of the screen as fast as Android and the connection allow, until the server says
 * nobody is watching, a stop command arrives, the server is out of reach for [PATIENCE_MS] or
 * [MAX_MS] passes. Control turns the screen on and keeps it on until it ends; watching alone leaves
 * the screen as it is. The permanent notice says so the whole time, also when sound goes along.
 */
class LiveShare(private val ctx: Context, private val scope: CoroutineScope, private val notices: Notices) {
    private val app = AgentApp.from(ctx)
    private var job: Job? = null
    @Volatile var control = false
        private set
    /** Whether parents hear what the device plays, too. Off until one asks for it. */
    @Volatile private var sound = false
    val active get() = job?.isActive == true

    /** [pause]: the rules are lifted until control ends. */
    private class Wanted(val control: Boolean = false, val sound: Boolean = false, val pause: Boolean = false)

    /** What the last accepted command asked for, which a live view that is still ending doesn't touch. */
    private var wanted = Wanted()
    private val light = Light()

    @Synchronized
    private fun show() {
        control = wanted.control
        sound = wanted.sound
        app.enforcer.pausedLive = wanted.pause
        notices.live(control, sound)
        if (control) light.on() else light.off()
    }

    /** Nobody watches any more. The rules come back at once. */
    @Synchronized
    private fun hide() {
        control = false
        sound = false
        app.enforcer.pausedLive = false
        notices.live(null)
        light.off()
    }

    /** A picture got through, so the screen stays on for longer if somebody is in control. */
    @Synchronized
    private fun renew() { if (control) light.on() }

    /** A parent turned the rules back on in another way. */
    @Synchronized
    fun resumeRules() {
        wanted = Wanted(wanted.control, wanted.sound)
        app.enforcer.pausedLive = false
    }

    /** The newest command to start or stop. Ids sort by time, and commands sent together can arrive in any order. */
    private var newest = ""

    /** [sound] and [pause] switch sound and the pause of the rules on or off; without them a running live view keeps what it has. */
    @Synchronized
    fun start(control: Boolean, sound: Boolean?, pause: Boolean?, command: String) {
        if (command < newest) return
        newest = command
        val loud = when (sound) {
            null -> active && wanted.sound
            else -> sound && ScreenSound.prepare(ctx)
        }
        wanted = Wanted(control, loud, control && (pause ?: (active && wanted.pause)))
        show()
        if (active) return
        DebugLog.i(TAG, "started, control: $control")
        val before = job
        val now = scope.launch(Dispatchers.Default) {
            // One that was only just stopped still tidies up, which must not end this one.
            before?.join()
            // The end of the old one reset both, and a newer command may have changed what is wanted.
            show()
            try {
                app.enforcer.device.capturing {
                    coroutineScope {
                        val ears = launch(Dispatchers.IO) { ScreenSound.stream(ctx, { this@LiveShare.sound }) { app.client.sendLiveSound(it) } }
                        try { stream() } finally { ears.cancel() }
                    }
                }
            } finally {
                DebugLog.i(TAG, "stopped")
                hide()
                ScreenCapture.done(ctx)
                withContext(NonCancellable) { runCatching { app.client.stopLive() } }
            }
        }
        job = now
        // One that is stopped before it began never gets to tidy up.
        now.invokeOnCompletion { synchronized(this) { if (job === now) hide() } }
    }

    @Synchronized
    fun stop(command: String) {
        if (command < newest) return
        newest = command
        job?.cancel()
    }

    /** [sum] is the CRC-32 of a whole picture, null for changes. */
    private class Sent(val answer: ServerClient.LiveAnswer, val ms: Long, val bytes: Int, val sum: Int?)

    /** Copies the pixels of a picture. True when something changed. */
    private fun LiveScreen.take(picture: Bitmap): Boolean {
        val pixels = room(picture.width * picture.height)
        picture.copyPixelsToBuffer(IntBuffer.wrap(pixels))
        return take(picture.width, picture.height, pixels)
    }

    private fun LiveScreen.Sheet.jpeg(quality: Int): ByteArray {
        val b = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        b.copyPixelsFromBuffer(IntBuffer.wrap(pixels))
        return b.jpeg(quality).also { b.recycle() }
    }

    /** Sends one picture, a whole one first and then what changed, while the next is taken already, so that the slower of the two sets the pace. */
    private suspend fun stream() = coroutineScope {
        val began = SystemClock.elapsedRealtime()
        val pace = LivePace()
        var good = began
        var frames = 0
        var bytes = 0L
        val screen = LiveScreen()
        /** The server lacks what changes build on. */
        var whole = true
        var takesTiles = false
        /** The last whole picture: its sum, how many messages came since, and its size and quality. */
        var sum = 0
        var number = 0
        var step = pace.step
        var sentAt = 0L
        var way: Deferred<Result<Sent>>? = null
        var dark = false
        while (true) {
            val now = SystemClock.elapsedRealtime()
            if (now - began > MAX_MS) { DebugLog.i(TAG, "ended after $MAX_MS ms"); break }
            if (now - good > PATIENCE_MS) { DebugLog.w(TAG, "no picture got through for $PATIENCE_MS ms"); break }
            // Nothing to see, and whoever only watches doesn't turn the screen on. The web app says that it is off.
            val off = !control && !light.isOn
            // The time without pictures counts anew: control may have come just before it was up.
            if (dark && !off) { ScreenCapture.again(); good = now }
            dark = off
            pace.rest(now)
            val wanted = pace.step
            val new = if (off) { delay(DARK_MS); false } else try {
                ScreenCapture.live(ctx, wanted.side) { screen.take(it) } ?: false
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                DebugLog.w(TAG, "no picture", e)
                delay(1000)
                false
            }
            val due = now - sentAt > REPEAT_MS
            if (way != null && (new || due || way.isCompleted)) {
                val sent = way.await()
                way = null
                sent.onSuccess {
                    good = SystemClock.elapsedRealtime()
                    pace.sent(it.ms, it.bytes, it.sum != null, good)
                    if (it.sum != null) sum = it.sum
                    takesTiles = it.answer.tiles
                    if (it.answer.whole) whole = true
                    bytes += it.bytes
                    renew()
                    if (frames++ == 0) DebugLog.i(TAG, "first frame sent")
                    if (!it.answer.keepSharing) { DebugLog.i(TAG, "nobody is watching any more, $frames frames, ${bytes / 1024} KB sent in ${(good - began) / 1000} s"); return@coroutineScope }
                }.onFailure {
                    DebugLog.w(TAG, "live frame failed", it)
                    sentAt = 0
                    whole = true
                    delay(1000)
                }
            }
            if ((new || due) && way == null && !screen.empty) {
                // Another size or quality is for all of the screen.
                val some = if (whole || !takesTiles || wanted != step) null else screen.changes()
                val sheet = some ?: screen.whole()
                screen.sent()
                whole = false
                number = if (some == null) 0 else number + 1
                if (some == null) step = wanted
                val (base, count, w, h) = listOf(sum, number, screen.width, screen.height)
                sentAt = SystemClock.elapsedRealtime()
                way = async(Dispatchers.IO) {
                    try {
                        val jpeg = if (some?.tiles?.isEmpty() == true) ByteArray(0) else sheet.jpeg(wanted.quality)
                        val send = if (some == null) jpeg else LiveScreen.message(base, count, w, h, some.tiles, jpeg)
                        val from = SystemClock.elapsedRealtime()
                        val answer = app.client.sendLiveFrame(send)
                        Result.success(Sent(answer, SystemClock.elapsedRealtime() - from, send.size, if (some == null) CRC32().apply { update(send) }.value.toInt() else null))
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
        val isOn get() = power.isInteractive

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

        fun off() { at = 0; runCatching { if (lock.isHeld) lock.release() } }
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
        /** How often a dark screen is looked at. */
        const val DARK_MS = 500L
    }
}
