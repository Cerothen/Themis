package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals

class SuspendPlanTest {
    private val apps = setOf("a", "b", "c")

    @Test
    fun firstRunSuspendsEverythingWanted() {
        // Regression: the first run used to treat every app as already suspended, so nothing was blocked.
        assertEquals(SuspendPlan(apps, emptySet()), SuspendPlan.of(null, apps, apps, full = false))
        assertEquals(SuspendPlan(setOf("a"), setOf("b", "c")), SuspendPlan.of(null, setOf("a"), apps, full = false))
    }

    @Test
    fun laterRunsApplyChanges() {
        assertEquals(SuspendPlan(setOf("b"), setOf("a")), SuspendPlan.of(setOf("a"), setOf("b"), apps, full = false))
        assertEquals(SuspendPlan(emptySet(), emptySet()), SuspendPlan.of(apps, apps, apps, full = false))
        assertEquals(SuspendPlan(apps, emptySet()), SuspendPlan.of(apps, apps, apps, full = true))
    }
}
