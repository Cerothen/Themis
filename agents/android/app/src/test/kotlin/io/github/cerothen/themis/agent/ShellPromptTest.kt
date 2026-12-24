package io.github.cerothen.themis.agent

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ShellPromptTest {
    @Test fun `names the device and shows the folder`() {
        val s = ShellPrompt.setup(ShellPrompt.ADB, "themis@Zoë-s-Tab")
        assertTrue(s, s.contains("🤖") && s.contains("themis@Zoë-s-Tab") && s.contains(":\$PWD # '"))
    }

    @Test fun `a name can't bring commands along`() {
        for (bad in listOf("", "a@\$(reboot)", "a@b'; reboot; '", "a@b`reboot`", "a@b\nreboot")) {
            val s = ShellPrompt.setup(ShellPrompt.APP, bad)
            assertTrue(s, s.contains("admin@device"))
            assertFalse(s, s.contains("reboot"))
        }
    }
}
