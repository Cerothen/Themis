package io.github.cerothen.themis.domain

/**
 * When a device checks in while its screen is off. The first wait is device.checkin_minutes. If the
 * server can wake the device with a push, nothing urgent waits for a check-in, so the waits grow:
 * 20, 40, 80, then 160 minutes each time. Without a push they stay at the first wait.
 */
object SleepSchedule {
    private const val DOUBLINGS = 3
    private const val DAY = 24 * 60

    /** Minutes to wait after [done] check-ins since the screen went off. */
    fun minutes(first: Int, done: Int, push: Boolean): Int =
        (first.coerceAtLeast(1) shl (if (push) done.coerceIn(0, DOUBLINGS) else 0)).coerceAtMost(maxOf(DAY, first))

    /** Every other check-in brings a fresh location, starting with the second. */
    fun locates(done: Int): Boolean = done % 2 == 1
}
