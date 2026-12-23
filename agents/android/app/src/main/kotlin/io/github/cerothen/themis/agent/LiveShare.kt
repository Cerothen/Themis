package io.github.cerothen.themis.agent

import android.content.Context
import android.os.SystemClock
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Sends about one frame a second until the server says nobody is watching, a stop command
 * arrives, or [MAX_MS] passes. The permanent notice says so the whole time.
 */
class LiveShare(private val ctx: Context, private val scope: CoroutineScope, private val notices: Notices) {
    private val app = AgentApp.from(ctx)
    private var job: Job? = null
    @Volatile var control = false
        private set
    val active get() = job?.isActive == true

    fun start(control: Boolean) {
        this.control = control
        notices.live(control)
        if (active) return
        DebugLog.i(TAG, "started, control: $control")
        val before = job
        job = scope.launch {
            // One that was only just stopped still tidies up, which must not end this one.
            before?.join()
            this@LiveShare.control = control
            notices.live(control)
            val until = SystemClock.elapsedRealtime() + MAX_MS
            try {
                var failures = 0
                var frames = 0
                while (SystemClock.elapsedRealtime() < until && failures < 3) {
                    val started = SystemClock.elapsedRealtime()
                    val keep = runCatching {
                        val jpeg = app.enforcer.device.capturing { ScreenCapture.frame(ctx, maxSide = 1024, quality = 50) }
                        app.client.sendLiveFrame(jpeg).also { failures = 0; if (frames++ == 0) DebugLog.i(TAG, "first frame sent, ${jpeg.size / 1024} KB") }
                    }.getOrElse { e -> DebugLog.w(TAG, "live frame failed", e); failures++; true }
                    if (!keep) { DebugLog.i(TAG, "nobody is watching any more, $frames frames sent"); break }
                    delay((1000 - (SystemClock.elapsedRealtime() - started)).coerceAtLeast(350))
                }
            } finally {
                DebugLog.i(TAG, "stopped")
                this@LiveShare.control = false
                notices.live(null)
                ScreenCapture.done(ctx)
                withContext(NonCancellable) { runCatching { app.client.stopLive() } }
            }
        }
    }

    fun stop() { job?.cancel() }

    private companion object {
        const val TAG = "LiveShare"
        const val MAX_MS = 15 * 60_000L
    }
}
