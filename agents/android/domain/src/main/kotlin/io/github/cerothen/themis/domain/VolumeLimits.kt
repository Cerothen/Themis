package io.github.cerothen.themis.domain

import kotlin.math.roundToInt

/**
 * How loud speakers and headphones may get, in percent of full volume; 100 is no limit. The
 * Windows agent has the same in `rules/volume.go`.
 */
data class VolumeLimits(val speaker: Int = 100, val headphones: Int = 100) {
    val none: Boolean get() = speaker >= 100 && headphones >= 100

    /** The lower of both, for each output. */
    fun strictest(other: VolumeLimits) = VolumeLimits(minOf(speaker, other.speaker), minOf(headphones, other.headphones))

    /** The highest of a device's [steps] of volume that is allowed. Only 0 % is silent. */
    fun highest(steps: Int, onHeadphones: Boolean): Int {
        val percent = (if (onHeadphones) headphones else speaker).coerceIn(0, 100)
        return if (percent == 0) 0 else (steps * percent / 100).coerceAtLeast(1)
    }

    /** Which of a device's [steps] of volume comes closest to [percent], as a parent sets it once, within the limit. */
    fun chosen(percent: Int, steps: Int, onHeadphones: Boolean): Int =
        if (percent <= 0) 0 else (steps * percent.coerceAtMost(100) / 100f).roundToInt().coerceAtLeast(1).coerceAtMost(highest(steps, onHeadphones))

    companion object {
        val NONE = VolumeLimits()

        fun of(rules: ChildRules) = VolumeLimits(rules.int("device.volume_speaker_max", 100), rules.int("device.volume_headphones_max", 100))
    }
}
