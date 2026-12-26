package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ApkBundleTest {
    private val phone = listOf("arm64-v8a", "armeabi-v7a", "armeabi")

    @Test
    fun `the parts for this processor go together`() {
        val names = listOf("info.json", "icon.png", "base.apk", "split_config.arm64_v8a.apk", "split_config.armeabi_v7a.apk", "split_config.de.apk", "split_config.xxhdpi.apk")
        assertEquals(listOf("base.apk", "split_config.arm64_v8a.apk", "split_config.de.apk", "split_config.xxhdpi.apk"), ApkBundle.parts(names, phone))
        assertEquals(listOf("base.apk", "split_config.armeabi_v7a.apk", "split_config.de.apk", "split_config.xxhdpi.apk"), ApkBundle.parts(names, listOf("armeabi-v7a")))
    }

    @Test
    fun `bundletool's whole apps are left out`() {
        val names = listOf("toc.pb", "splits/base-master.apk", "splits/base-arm64_v8a.apk", "splits/base-x86_64.apk", "standalones/standalone-x86_64.apk")
        assertEquals(listOf("splits/base-master.apk", "splits/base-arm64_v8a.apk"), ApkBundle.parts(names, phone))
        assertEquals(listOf("universal.apk"), ApkBundle.parts(listOf("toc.pb", "universal.apk"), phone))
    }

    @Test
    fun `a file saved from a device with another processor is told apart`() {
        val saved = listOf(null, "config.arm64_v8a", "config.de", "maps.config.arm64_v8a").map(ApkBundle::entry)
        assertEquals(saved, ApkBundle.parts(saved, phone))
        assertEquals(null, ApkBundle.otherProcessor(saved, phone))
        assertEquals("arm64_v8a", ApkBundle.otherProcessor(saved, listOf("armeabi-v7a", "armeabi")))
        assertEquals(null, ApkBundle.otherProcessor(listOf("base.apk", "split_config.de.apk"), phone))
    }

    @Test
    fun `only the button's own word counts`() {
        assertTrue(ApkBundle.isInstallWord(" Installieren "))
        assertFalse(ApkBundle.isInstallWord("Install on more devices"))
        assertFalse(ApkBundle.isInstallWord("Installed"))
    }
}
