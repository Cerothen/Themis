package io.github.cerothen.themis.domain

import kotlin.math.roundToInt

/** How the bar with the last minutes looks. The Windows agent has the same in `rules/countdown.go`. */
object CountdownLook {
    /** Half of one flash: the colour changes this often in the last minute, slowly enough for everybody. */
    const val FLASH_MS = 500L
    private const val ORANGE = 0xFF9417
    private const val RED = 0xE02020
    private const val PALE = 0xFF8A80
    private const val DARK = 0xD9241A16.toInt()
    private const val GLOW = 0xF2B01414.toInt()

    /** How much of the bar is filled, 0 to 1. */
    fun part(ms: Long): Float = (ms / (Policy.LAST_SECONDS * 1000f)).coerceIn(0f, 1f)

    /** Minutes and seconds, "4:09". It says 0:00 only when nothing is left. */
    fun text(ms: Long): String = ((ms + 999) / 1000).coerceAtLeast(0).let { "${it / 60}:${(it % 60).toString().padStart(2, '0')}" }

    private fun flash(ms: Long, runs: Boolean) = runs && ms <= 60_000 && ms / FLASH_MS % 2 == 0L

    /** Behind the filled part. In the last minute that part is small, so all of the bar flashes. ARGB. */
    fun back(ms: Long, runs: Boolean): Int = if (flash(ms, runs)) GLOW else DARK

    /** Orange at first, red from the last minute on, which also flashes while time [runs]. ARGB. */
    fun color(ms: Long, runs: Boolean): Int {
        if (ms <= 60_000) return OPAQUE or if (flash(ms, runs)) PALE else RED
        val f = ((ms - 60_000) / ((Policy.LAST_SECONDS - 60) * 1000f)).coerceIn(0f, 1f)
        fun mix(shift: Int): Int { val (o, r) = (ORANGE shr shift and 255) to (RED shr shift and 255); return (r + (o - r) * f).roundToInt() shl shift }
        return OPAQUE or mix(16) or mix(8) or mix(0)
    }

    private const val OPAQUE = 0xFF shl 24
}
