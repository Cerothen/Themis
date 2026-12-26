package io.github.cerothen.themis.agent

import android.app.AppOpsManager
import android.content.Context
import android.graphics.Bitmap
import android.os.Build
import android.os.Process
import android.os.SystemClock
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import java.io.ByteArrayOutputStream

/**
 * Screenshots and live frames. A single picture comes from the accessibility service on Android 11+
 * (silent apart from the child's notice). It gives only one to three a second, so a live view uses
 * MediaProjection where setup allowed that without a question. MediaProjection shows a cast icon,
 * and is also what is left without the accessibility service, where it may ask the child.
 */
object ScreenCapture {
    private const val TAG = "ScreenCapture"
    private fun viaAccessibility() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.R && BlockerAccessibilityService.captureUnavailable() == null

    /** Whether setup allowed MediaProjection without asking (`appops set <package> PROJECT_MEDIA allow`). */
    fun projectionAllowed(ctx: Context): Boolean = runCatching {
        val ops = ctx.getSystemService(AppOpsManager::class.java)
        @Suppress("DEPRECATION")
        ops.checkOpNoThrow("android:project_media", Process.myUid(), ctx.packageName) == AppOpsManager.MODE_ALLOWED
    }.getOrDefault(false)

    /** Whether a live view does without MediaProjection from the start, and so without sound. */
    fun withoutProjection(ctx: Context) = viaAccessibility() && !projectionAllowed(ctx)

    /** MediaProjection failed or was stopped during this live view: go on without it. */
    @Volatile private var projectionOut = false
    @Volatile private var began = false
    private var seen = false
    private var startedAt = 0L
    private var secret = false
    private var lookedAt = 0L
    private var shotAt = 0L
    private var last: String? = null

    private fun using(what: String) { if (what != last) { last = what; DebugLog.i(TAG, "using $what") } }

    suspend fun frame(ctx: Context, maxSide: Int = 1600, quality: Int = 70): ByteArray =
        if (viaAccessibility()) BlockerAccessibilityService.capture(maxSide) { it.jpeg(quality) }
        else ScreenProjection.capture(ctx, maxSide, quality)

    /** Has [read] look at the next picture of a live view. Null when the screen didn't change or it is too early for another. */
    suspend fun <T : Any> live(ctx: Context, maxSide: Int, read: (Bitmap) -> T): T? {
        val quiet = viaAccessibility()
        if (began && !projectionOut && !ScreenProjection.running) { began = false; projectionOut = quiet }
        if (!quiet || !projectionOut && projectionAllowed(ctx) && !hidden()) {
            try {
                if (!ScreenProjection.running) ScreenProjection.start(ctx, if (quiet) 8_000 else 90_000)
                val now = SystemClock.elapsedRealtime()
                if (!began) { began = true; seen = false; startedAt = now }
                using("screen projection")
                val shot = ScreenProjection.next(maxSide, read)
                if (shot != null) seen = true
                if (shot != null || seen || !quiet || now - startedAt < FIRST_MS) return shot
                DebugLog.w(TAG, "screen projection sends nothing")
                projectionOut = true
                ScreenProjection.stop(ctx)
            } catch (e: CancellationException) {
                if (e !is kotlinx.coroutines.TimeoutCancellationException) throw e
                if (!quiet) throw IllegalStateException("Nobody allowed screen capture on the device")
                projectionOut = true
            } catch (e: Exception) {
                if (!quiet) throw e
                DebugLog.w(TAG, "screen projection failed", e)
                projectionOut = true
            }
        }
        using("the accessibility service")
        // Android refuses pictures that come too soon: 1 second on Android 11, a third of one later.
        val early = shotAt + INTERVAL_MS - SystemClock.elapsedRealtime()
        if (early > 0) delay(early)
        return try {
            val at = SystemClock.elapsedRealtime()
            BlockerAccessibilityService.capture(maxSide, read).also { shotAt = at }
        } catch (e: ScreenshotTooSoon) {
            delay(50)
            null
        }
    }

    /** From Android 15 on a projection blacks out windows with a password field; the accessibility service still sees them. */
    private fun hidden(): Boolean {
        if (Build.VERSION.SDK_INT < 35) return false
        val now = SystemClock.elapsedRealtime()
        if (now - lookedAt > 1000) { lookedAt = now; secret = runCatching { BlockerAccessibilityService.showsPassword() }.getOrDefault(false) }
        return secret
    }

    /** The screen came on again. Newer Androids end a projection when it goes off, so what failed then says nothing. */
    fun again() {
        if (!ScreenProjection.running) began = false
        projectionOut = false
    }

    /** Ends a MediaProjection session, if one runs. */
    fun done(ctx: Context) {
        began = false
        projectionOut = false
        ScreenProjection.stop(ctx)
    }

    private const val INTERVAL_MS = 340L
    /** A projection whose first picture takes longer won't send any. */
    private const val FIRST_MS = 3_000L
}

fun Bitmap.jpeg(quality: Int): ByteArray = ByteArrayOutputStream().use { compress(Bitmap.CompressFormat.JPEG, quality, it); it.toByteArray() }
