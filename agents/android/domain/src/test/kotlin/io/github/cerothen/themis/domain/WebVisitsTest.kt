package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class WebVisitsTest {
    @Test
    fun cleansAddresses() {
        assertEquals("example.com/a?b=1", WebVisitTracker.clean(" https://Example.com/a?b=1 "))
        assertEquals("kids.org", WebVisitTracker.clean("kids.org/"))
        assertEquals("localhost.test:8080/x", WebVisitTracker.clean("http://localhost.test:8080/x"))
        assertNull(WebVisitTracker.clean("how to draw a cat"))
        assertNull(WebVisitTracker.clean("chrome://settings"))
        assertNull(WebVisitTracker.clean("Search or type URL"))
        assertNull(WebVisitTracker.clean("cats"))
    }

    @Test
    fun recordsChangesAndLongRepeats() {
        val t = WebVisitTracker(repeatAfterMs = 1000)
        assertEquals("a.com", t.observe("a.com", 0))
        assertNull(t.observe("https://a.com", 500))
        assertEquals("b.com", t.observe("b.com", 600))
        assertEquals("a.com", t.observe("a.com", 700))
        assertEquals("a.com", t.observe("a.com", 1800))
    }
}
