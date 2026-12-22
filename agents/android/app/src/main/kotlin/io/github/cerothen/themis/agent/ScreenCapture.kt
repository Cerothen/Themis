package io.github.cerothen.themis.agent

import android.content.Context
import android.os.Build

/**
 * Screenshots and live frames: the accessibility service on Android 11+ (silent apart from the
 * child's notice), otherwise MediaProjection, which shows a cast icon and may ask the child.
 */
object ScreenCapture {
    private fun viaAccessibility() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.R && BlockerAccessibilityService.captureUnavailable() == null

    private var last: Boolean? = null

    suspend fun frame(ctx: Context, maxSide: Int = 1600, quality: Int = 70): ByteArray =
        if (viaAccessibility().also { ok -> if (ok != last) { last = ok; DebugLog.i("ScreenCapture", if (ok) "using the accessibility service" else "using screen projection: ${BlockerAccessibilityService.captureUnavailable()}") } }) BlockerAccessibilityService.capture(maxSide, quality) else ScreenProjection.capture(ctx, maxSide, quality)

    /** Ends a MediaProjection session, if one runs. */
    fun done(ctx: Context) = ScreenProjection.stop(ctx)
}
