package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals

class AppUsageTest {
    @Test
    fun addsUpPerDayChildAndApp() {
        val m = AppUsageMeter()
        m.observe(0, "2026-12-15", "kid", "com.game")
        m.observe(15_000, "2026-12-15", "kid", "com.game")
        m.observe(30_500, "2026-12-15", "kid", "com.read")
        m.observe(45_500, "2026-12-15", null, null) // screen off
        m.observe(400_000, "2026-12-15", "kid", "com.game") // long gap after sleep counts nothing
        m.observe(410_000, "2026-12-16", "kid", "com.game")
        val keep = setOf("2026-12-15", "2026-12-16")
        val first = m.drainInto(emptyList(), keep).associateBy { it.day + it.packageName }
        assertEquals(40, first["2026-12-15com.game"]?.seconds) // 15 + 15.5 + 10 → 40 s, 0.5 s kept
        assertEquals(15, first["2026-12-15com.read"]?.seconds)
        m.observe(420_000, "2026-12-16", "kid", "com.game")
        val second = m.drainInto(first.values.toList(), keep).associateBy { it.day + it.packageName }
        assertEquals(40, second["2026-12-15com.game"]?.seconds)
        assertEquals(10, second["2026-12-16com.game"]?.seconds)
        assertEquals(emptyList(), m.drainInto(second.values.toList(), setOf("2026-12-17")))
    }
}
