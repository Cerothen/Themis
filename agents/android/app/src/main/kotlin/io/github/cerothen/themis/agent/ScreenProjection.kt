package io.github.cerothen.themis.agent

import android.app.Activity
import android.app.Notification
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
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.delay
import kotlinx.coroutines.withTimeout
import java.io.ByteArrayOutputStream

/**
 * Screen capture through MediaProjection, for tablets where the accessibility service can't take
 * screenshots (Android 9 and 10, or accessibility off). Android asks the child each time unless
 * `appops set <package> PROJECT_MEDIA allow` was run during setup. The status bar shows a cast
 * icon while it runs, and it stops after each screenshot or live session.
 */
class ScreenProjection : Service() {
    private var projection: MediaProjection? = null
    private var display: VirtualDisplay? = null
    private var reader: ImageReader? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val data = intent?.getParcelableExtra<Intent>(EXTRA_DATA)
        if (intent?.action == ACTION_STOP || data == null) {
            release()
            stopSelf()
            return START_NOT_STICKY
        }
        val type = if (Build.VERSION.SDK_INT >= 29) ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION else 0
        ServiceCompat.startForeground(this, NOTIFY_ID, notice(), type)
        try {
            val mpm = getSystemService(MediaProjectionManager::class.java)
            val p = mpm.getMediaProjection(intent.getIntExtra(EXTRA_CODE, 0), data) ?: throw IllegalStateException("No projection")
            val m = resources.displayMetrics
            val r = ImageReader.newInstance(m.widthPixels, m.heightPixels, PixelFormat.RGBA_8888, 2)
            p.registerCallback(object : MediaProjection.Callback() {
                override fun onStop() { DebugLog.i(TAG, "ended"); release(); stopSelf() }
            }, Handler(Looper.getMainLooper()))
            display = p.createVirtualDisplay("capture", m.widthPixels, m.heightPixels, m.densityDpi,
                DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR, r.surface, null, null)
            projection = p
            reader = r
            active = this
            ready?.complete(Unit)
            DebugLog.i(TAG, "capturing ${m.widthPixels}x${m.heightPixels}")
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

    private fun release() {
        if (active === this) active = null
        runCatching { display?.release() }
        runCatching { reader?.close() }
        runCatching { projection?.stop() }
        display = null
        reader = null
        projection = null
    }

    private fun notice(): Notification = NotificationCompat.Builder(this, AgentApp.CH_ALERTS)
        .setSmallIcon(R.drawable.ic_shield)
        .setContentTitle(getString(R.string.captured))
        .setContentText(getString(R.string.captured_text))
        .setOngoing(true)
        .setOnlyAlertOnce(true)
        .build()

    /** The newest frame as JPEG, at most [maxSide] pixels on its long side, or null when none came yet. */
    private fun frame(maxSide: Int, quality: Int): ByteArray? {
        val image = reader?.acquireLatestImage() ?: return null
        try {
            val plane = image.planes[0]
            val rowPixels = plane.rowStride / plane.pixelStride
            val full = Bitmap.createBitmap(rowPixels, image.height, Bitmap.Config.ARGB_8888)
            full.copyPixelsFromBuffer(plane.buffer)
            val cropped = Bitmap.createBitmap(full, 0, 0, image.width, image.height)
            if (cropped !== full) full.recycle()
            val scale = maxSide.toFloat() / maxOf(cropped.width, cropped.height)
            val out = if (scale < 1f) {
                Bitmap.createScaledBitmap(cropped, (cropped.width * scale).toInt(), (cropped.height * scale).toInt(), true).also { cropped.recycle() }
            } else cropped
            return ByteArrayOutputStream().use { bytes ->
                out.compress(Bitmap.CompressFormat.JPEG, quality, bytes)
                out.recycle()
                bytes.toByteArray()
            }
        } finally {
            image.close()
        }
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
        private const val NOTIFY_ID = 30
        private const val EXTRA_CODE = "code"
        private const val EXTRA_DATA = "data"
        private const val ACTION_STOP = "stop"

        @Volatile private var active: ScreenProjection? = null
        @Volatile private var ready: CompletableDeferred<Unit>? = null

        /** Starts capturing (asking the child when needed) and waits until frames can be read. */
        private suspend fun start(ctx: Context) {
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
                    .setSmallIcon(R.drawable.ic_shield)
                    .setContentTitle(ctx.getString(R.string.captured_text))
                    .setContentText(ctx.getString(R.string.capture_allow))
                    .setContentIntent(pi)
                    .setAutoCancel(true)
                    .build()
                runCatching { ctx.getSystemService(android.app.NotificationManager::class.java).notify(NOTIFY_ID + 1, n) }
            }
            try {
                withTimeout(90_000) { d.await() }
            } finally {
                runCatching { ctx.getSystemService(android.app.NotificationManager::class.java).cancel(NOTIFY_ID + 1) }
            }
        }

        /** One JPEG frame; starts capture first when needed. */
        suspend fun capture(ctx: Context, maxSide: Int = 1600, quality: Int = 70): ByteArray {
            start(ctx)
            repeat(40) {
                active?.frame(maxSide, quality)?.let { return it }
                delay(100)
            }
            throw IllegalStateException("No frame from screen capture")
        }

        val running: Boolean get() = active != null

        fun stop(ctx: Context) {
            if (active != null) ctx.startService(Intent(ctx, ScreenProjection::class.java).setAction(ACTION_STOP))
        }
    }
}
