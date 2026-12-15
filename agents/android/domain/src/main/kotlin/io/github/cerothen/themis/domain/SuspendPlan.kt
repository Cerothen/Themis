package io.github.cerothen.themis.domain

/** Which packages to suspend and unsuspend to reach [want] (Device Owner tier). */
data class SuspendPlan(val suspend: Set<String>, val unsuspend: Set<String>) {
    companion object {
        /**
         * With [prev] null (first run after a restart) or [full], every launchable app's state is
         * set outright; otherwise only the changes since [prev] are applied.
         */
        fun of(prev: Set<String>?, want: Set<String>, launchable: Set<String>, full: Boolean): SuspendPlan =
            if (prev == null || full) SuspendPlan(want, launchable - want)
            else SuspendPlan(want - prev, prev - want)
    }
}
