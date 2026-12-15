package io.github.cerothen.themis.domain

import java.time.Duration
import java.time.Instant

/**
 * Earning rules for one answered question (docs/spec/earning.md): one try per question, a
 * minimum time before an answer counts, no credit if the child left the screen, and never more
 * than the window's remaining earnable time.
 */
object EarningRules {
    /** Seconds to credit for an answer. [earnable] comes from [TimeAccount.earnable]. */
    fun credit(
        config: EarningConfig,
        correct: Boolean,
        shownAt: Instant,
        answeredAt: Instant,
        leftScreen: Boolean,
        earnable: Long,
    ): Long {
        if (!correct || leftScreen) return 0
        if (Duration.between(shownAt, answeredAt).seconds < config.minSecondsPerQuestion) return 0
        return minOf(config.minutesPerCorrect * 60L, earnable).coerceAtLeast(0)
    }

    /** Skips the child has left, given when earlier skips happened. */
    fun skipsLeft(config: EarningConfig, skips: List<Instant>, now: Instant): Int {
        val since = now.minus(Duration.ofMinutes(config.skipWindowMinutes.toLong()))
        return (config.skipsPerWindow - skips.count { it.isAfter(since) }).coerceAtLeast(0)
    }
}
