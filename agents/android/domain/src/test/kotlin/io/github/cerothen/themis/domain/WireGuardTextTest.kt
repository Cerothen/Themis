package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class WireGuardTextTest {
    private val base = "[Interface]\nPrivateKey = k\nAddress = 10.9.0.2/32\n\n[Peer]\nPublicKey = p\nEndpoint = vpn.example:51820\nAllowedIPs = 0.0.0.0/0\n"

    @Test
    fun addsTheAgentToExcludedApplications() {
        val out = WireGuardText.excludeApp(base, "agent.pkg")
        assertTrue(out.startsWith("[Interface]\nExcludedApplications = agent.pkg\nPrivateKey = k"))
        assertEquals(out, WireGuardText.excludeApp(out, "agent.pkg"))
    }

    @Test
    fun extendsAnExistingListAndLeavesIncludedListsAlone() {
        val ex = base.replace("Address = 10.9.0.2/32", "Address = 10.9.0.2/32\nExcludedApplications = a.b")
        assertTrue("ExcludedApplications = a.b, agent.pkg" in WireGuardText.excludeApp(ex, "agent.pkg"))
        val inc = base.replace("Address = 10.9.0.2/32", "Address = 10.9.0.2/32\nIncludedApplications = com.browser")
        assertEquals(inc.trimEnd('\n'), WireGuardText.excludeApp(inc, "agent.pkg").trimEnd('\n'))
        assertEquals("no sections", WireGuardText.excludeApp("no sections", "agent.pkg"))
    }
}
