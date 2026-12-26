package io.github.cerothen.themis.agent

import android.app.Activity
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.PixelFormat
import android.hardware.display.DisplayManager
import android.hardware.display.VirtualDisplay
import android.media.ImageReader
import android.media.projection.MediaProjection
import android.media.projection.MediaProjectionManager
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.util.DisplayMetrics
import android.view.Display
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.delay
import kotlinx.coroutines.withTimeout

/**
 * Screen capture through MediaProjection: for a live view, and where the accessibility service can't
 * take screenshots (Android 9 and 10, or accessibility off). Android asks the child each time unless
 * `appops set <package> PROJECT_MEDIA allow` was run during setup. The status bar shows a cast
 * icon while it runs, and it stops after each screenshot or live session.
 */
class ScreenProjection : Service() {
    @Volatile private var projection: MediaProjection? = null
    private var display: VirtualDisplay? = null
    private var reader: ImageReader? = null
    private var width = 0
    private var height = 0
    private var last: Bitmap? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val data = intent?.getParcelableExtra<Intent>(EXTRA_DATA)
        if (intent?.action == ACTION_STOP || data == null) {
            release()
            stopSelf()
            return START_NOT_STICKY
        }
        val type = if (Build.VERSION.SDK_INT >= 29) ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION else 0
        // Android wants a notification here; the permanent one serves both services.
        val app = AgentApp.from(this)
        ServiceCompat.startForeground(this, Notices.STATUS_ID, Notices(this).status(app.enforcer.policy()), type)
        try {
            val mpm = getSystemService(MediaProjectionManager::class.java)
            val p = mpm.getMediaProjection(intent.getIntExtra(EXTRA_CODE, 0), data) ?: throw IllegalStateException("No projection")
            val (w, h) = size(START_SIDE)
            val r = ImageReader.newInstance(w, h, PixelFormat.RGBA_8888, 3)
            p.registerCallback(object : MediaProjection.Callback() {
                override fun onStop() { DebugLog.i(TAG, "ended"); release(); stopSelf() }
            }, Handler(Looper.getMainLooper()))
            display = p.createVirtualDisplay("capture", w, h, resources.displayMetrics.densityDpi,
                DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR, r.surface, null, null)
            projection = p
            reader = r
            width = w
            height = h
            active = this
            ready?.complete(Unit)
            DebugLog.i(TAG, "capturing at ${w}x$h")
        } catch (e: Exception) {
            DebugLog.w(TAG, "projection failed", e)
            ready?.completeExceptionally(e)
            release()
            stopSelf()
        }
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        release()
        super.onDestroy()
    }

    @Synchronized
    private fun release() {
        if (active === this) active = null
        runCatching { display?.release() }
        runCatching { reader?.close() }
        runCatching { projection?.stop() }
        display = null
        reader = null
        projection = null
        last?.recycle()
        last = null
    }

    /**
     * Has [read] look at the newest frame, with [maxSide] pixels on its long side at most, or null when nothing
     * changed since the last one. Android does the scaling. A screen that was turned, or another
     * size, needs a new surface first, whose picture comes with the next call.
     */
    @Synchronized
    private fun <T : Any> frame(maxSide: Int, read: (Bitmap) -> T): T? {
        val (w, h) = size(maxSide)
        if (w != width || h != height) {
            val old = reader
            val new = ImageReader.newInstance(w, h, PixelFormat.RGBA_8888, 3)
            val d = display ?: return null
            d.resize(w, h, resources.displayMetrics.densityDpi)
            d.surface = new.surface
            reader = new
            width = w
            height = h
            runCatching { old?.close() }
            return null
        }
        val image = reader?.acquireLatestImage() ?: return null
        try {
            val plane = image.planes[0]
            val rowPixels = plane.rowStride / plane.pixelStride
            val full = Bitmap.createBitmap(rowPixels, image.height, Bitmap.Config.ARGB_8888)
            full.copyPixelsFromBuffer(plane.buffer)
            val out = Bitmap.createBitmap(full, 0, 0, image.width, image.height)
            if (out !== full) full.recycle()
            last?.recycle()
            last = out
            return read(out)
        } finally {
            image.close()
        }
    }

    /** The last frame once more, for a screen that stands still. */
    @Synchronized
    private fun <T : Any> again(read: (Bitmap) -> T): T? = last?.let(read)

    /** The whole screen as it is turned now, bars included, so that a tap lands where the picture shows it. */
    @Suppress("DEPRECATION")
    private fun size(maxSide: Int): Pair<Int, Int> {
        val m = DisplayMetrics()
        getSystemService(DisplayManager::class.java).getDisplay(Display.DEFAULT_DISPLAY).getRealMetrics(m)
        val scale = minOf(1f, maxSide.toFloat() / maxOf(m.widthPixels, m.heightPixels))
        return (m.widthPixels * scale).toInt() to (m.heightPixels * scale).toInt()
    }

    /** Asks Android for the projection (shows the consent dialog unless PROJECT_MEDIA is allowed). */
    class Consent : Activity() {
        override fun onCreate(savedInstanceState: Bundle?) {
            super.onCreate(savedInstanceState)
            if (savedInstanceState == null) {
                startActivityForResult(getSystemService(MediaProjectionManager::class.java).createScreenCaptureIntent(), 1)
            }
        }

        @Deprecated("Activity result API on a plain Activity")
        override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
            @Suppress("DEPRECATION")
            super.onActivityResult(requestCode, resultCode, data)
            if (resultCode == RESULT_OK && data != null) {
                startForegroundService(Intent(this, ScreenProjection::class.java).putExtra(EXTRA_CODE, resultCode).putExtra(EXTRA_DATA, data))
            } else {
                ready?.completeExceptionally(IllegalStateException("The child didn't allow screen capture"))
            }
            DebugLog.i(TAG, "consent answer: ${if (resultCode == RESULT_OK) "allowed" else "refused"}")
            finish()
        }
    }

    companion object {
        private const val TAG = "ScreenProjection"
        private const val START_SIDE = 1024
        private const val ASK_ID = 31
        private const val EXTRA_CODE = "code"
        private const val EXTRA_DATA = "data"
        private const val ACTION_STOP = "stop"

        @Volatile private var active: ScreenProjection? = null
        @Volatile private var ready: CompletableDeferred<Unit>? = null

        /** Starts capturing (asking the child when needed) and waits until frames can be read. */
        suspend fun start(ctx: Context, waitMs: Long = 90_000) {
            if (active != null) return
            val d = CompletableDeferred<Unit>().also { ready = it }
            val consent = Intent(ctx, Consent::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_NO_ANIMATION)
            try {
                ctx.startActivity(consent)
            } catch (e: Exception) {
                DebugLog.w(TAG, "could not open the consent screen", e)
            }
            // A background start can be refused; a tap on this notice opens the same screen.
            run {
                val pi = PendingIntent.getActivity(ctx, 7, consent, PendingIntent.FLAG_IMMUTABLE)
                val n = NotificationCompat.Builder(ctx, AgentApp.CH_ALERTS)
                    .setSmallIcon(R.drawable.ic_notification)
                    .setContentTitle(ctx.getString(R.string.captured_text))
                    .setContentText(ctx.getString(R.string.capture_allow))
                    .setContentIntent(pi)
                    .setAutoCancel(true)
                    .build()
                runCatching { ctx.getSystemService(android.app.NotificationManager::class.java).notify(ASK_ID, n) }
            }
            try {
                withTimeout(waitMs) { d.await() }
            } finally {
                runCatching { ctx.getSystemService(android.app.NotificationManager::class.java).cancel(ASK_ID) }
            }
        }

        /** One JPEG frame; starts capture first when needed. */
        suspend fun capture(ctx: Context, maxSide: Int = 1600, quality: Int = 70): ByteArray {
            start(ctx)
            repeat(40) {
                active?.frame(maxSide) { it.jpeg(quality) }?.let { return it }
                delay(100)
            }
            active?.again { it.jpeg(quality) }?.let { return it }
            throw IllegalStateException("No frame from screen capture")
        }

        /** Has [read] look at the next frame of a running capture. Null when the screen didn't change. */
        fun <T : Any> next(maxSide: Int, read: (Bitmap) -> T): T? = active?.frame(maxSide, read)

        val running: Boolean get() = active != null

        /** The projection of a running capture, which also gives sound. */
        val current: MediaProjection? get() = active?.projection

        fun stop(ctx: Context) {
            if (active != null) ctx.startService(Intent(ctx, ScreenProjection::class.java).setAction(ACTION_STOP))
        }
    }
}
