package io.github.cerothen.themis.agent

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.nio.file.Files

class ShellGuardTest {
    private val me = "app.themis.uid0f8fad5bd9cb469fa16570867728950e"
    private val bin = Files.createTempDirectory("bin").toFile().apply {
        for (t in listOf("pm", "am", "cmd", "svc", "rm")) File(this, t).apply { writeText("#!/bin/sh\necho ran $t \"$@\"\n"); setExecutable(true) }
        deleteOnExit()
    }
    private val guard = File(bin, "guard").apply { writeText(ShellGuard.script(listOf(me, "io.heckel.ntfy"), bin.path)) }

    private fun run(line: String): String =
        ProcessBuilder("sh", "-c", "g() { sh ${guard.path} \"$@\"; }; g $line").redirectErrorStream(true).start().run { inputStream.bufferedReader().readText().trim() }

    @Test fun `what would cut the device off isn't run`() {
        for (c in listOf(
            "pm uninstall $me", "pm uninstall --user 0 -k $me", "pm uninstall '$me'", "pm clear $me", "pm clear io.heckel.ntfy", "pm disable-user --user 0 $me",
            "pm disable $me/.AdminReceiver", "am force-stop $me", "svc wifi disable",
            "cmd package uninstall $me", "cmd -w 5 package clear $me", "cmd activity force-stop $me", "cmd wifi set-wifi-enabled disabled",
            "rm -rf /data/data/$me/", "rm -r $me", "rm /data/user/0/$me/shared_prefs/agent.xml", "rm -rf /data", "rm -rf /", "rm /data/system/device_owner_2.xml",
        )) assertTrue("$c: ${run(c)}", run(c).startsWith("Not run: "))
    }

    @Test fun `everything else runs as typed`() {
        for (c in listOf(
            "pm uninstall com.example.game", "pm clear io.github.cerothen.themis", "pm clear ${me}x", "pm path $me", "pm grant $me android.permission.CAMERA", "pm list packages -3",
            "am force-stop com.example.game", "svc wifi enable", "svc bluetooth disable", "cmd package list packages", "cmd wifi set-wifi-enabled enabled", "cmd -l",
            "rm -r /sdcard/Download/old", "rm /data/local/tmp/a.apk", "rm -rf /data/data/com.example.game",
        )) assertEquals("ran $c", run(c))
        assertEquals("ran am start -d a  b", run("am start -d 'a  b'"))
    }

    @Test fun `a signal reaches what runs in the shell`() {
        val shell = ProcessBuilder("sh", "-c", "trap '' INT; sh -c 'trap - INT; sleep 60; :'; echo over; read -r x").redirectErrorStream(true).start()
        Thread.sleep(500)
        assertEquals(0, ProcessBuilder("sh", "-c", ShellGuard.signal(shell.pid().toInt(), "TERM").substringBeforeLast(";")).start().waitFor())
        assertTrue(shell.inputStream.bufferedReader().readLine().let { "over" in it || "erminated" in it })
        shell.destroy()
    }

    @Test fun `the adb library takes only ASCII, in single quotes`() {
        val s = ShellGuard.script(listOf(me, "a'; reboot"))
        assertTrue(s.all { it.code < 128 } && '\'' !in s && "reboot" !in s)
    }
}
