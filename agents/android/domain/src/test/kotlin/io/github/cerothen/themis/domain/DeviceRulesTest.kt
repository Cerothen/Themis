package io.github.cerothen.themis.domain

import kotlin.random.Random
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

class DeviceRulesTest {
    private val day = SilentClock.DAY_MS

    @Test
    fun lockoutCountsRealTimeOnly() {
        val cfg = LockoutConfig(expireDays = 3)
        val start = 1_000_000_000_000L
        var c = SilentClock().contact(start, start, 5_000)
        assertEquals(3, c.daysLeft(cfg))
        // The wall clock jumps a year; the device kept running for an hour.
        c = c.tick(start + 365 * day, 5_000 + 3_600_000)
        assertEquals(3_600_000, c.silentMs)
        // A restart: up to a day of wall time counts, a longer jump does not.
        c = c.tick(start + 365 * day + 7_200_000, 1_000)
        assertEquals(3_600_000 + 7_200_000, c.silentMs)
        c = c.tick(start + 400 * day, 500)
        assertFalse(c.expired(cfg))
        // Network time settles it.
        c = c.tick(start + 400 * day, 900, networkTime = start + 3 * day)
        assertTrue(c.expired(cfg))
        assertEquals(0, c.daysLeft(cfg))
        assertNull(c.daysLeft(LockoutConfig(expireDays = 0)))
        assertFalse(SilentClock().expired(cfg)) // never enrolled
        assertFalse(c.contact(start + 4 * day, 0, 0).expired(cfg))
    }

    @Test
    fun signInSecrets() {
        val hash = PinHash.create("1-5-9-6")
        assertTrue(hash.encode().startsWith("pbkdf2-sha256$"))
        assertTrue(PinHash.decode(hash.encode()).matches("1-5-9-6"))
        assertNull(PinHash.decodeOrNull("nope"))
        assertEquals(40, Symbols.ALL.size)
        repeat(20) { seed ->
            val four = Symbols.choices("cat", Random(seed))
            assertEquals(4, four.toSet().size)
            assertTrue("cat" in four)
        }
        assertEquals(listOf(1, 2, 3), DotPattern.extend(listOf(1), 3)) // passes over 2
        assertEquals(listOf(2, 1, 3), DotPattern.extend(listOf(2, 1), 3))
        assertEquals(listOf(1, 6), DotPattern.extend(listOf(1), 6))
        assertTrue(SecretRules.acceptable(Credential.PATTERN, "1-5-9-6"))
        assertFalse(SecretRules.acceptable(Credential.PATTERN, "1-5-9"))
        assertFalse(SecretRules.acceptable(Credential.PIN, "12a4"))
        assertTrue(SecretRules.acceptable(Credential.SYMBOL, "cat"))
    }

    @Test
    fun fiveWrongTriesAMinute() {
        val l = TryLimit()
        repeat(4) { l.wrong(it * 1_000L) }
        assertEquals(0, l.waitMs(4_000))
        assertEquals(5, l.wrong(4_000))
        assertEquals(56_000, l.waitMs(4_000))
        assertEquals(0, l.waitMs(60_000)) // the first one is a minute old
        l.wrong(60_000)
        assertEquals(1_000, l.waitMs(60_000))
        // A restart keeps them.
        val again = TryLimit(5, 1_000)
        assertEquals(60_000, again.waitMs(1_000))
        assertEquals(0, again.waitMs(61_000))
    }

    @Test
    fun placesTellArrivingFromLeaving() {
        val school = PlaceRule(Place("p", "School", 43.65, -79.38, 150), "both")
        val (s0, e0) = Geofence.step(listOf(school), emptyMap(), 43.70, -79.38, 20.0)
        assertTrue(e0.isEmpty())
        val (s1, e1) = Geofence.step(listOf(school), s0, 43.65, -79.38, 20.0)
        assertEquals(listOf("arrive"), e1.map { it.second })
        // A poor fix just past the edge changes nothing.
        val (s2, e2) = Geofence.step(listOf(school), s1, 43.6516, -79.38, 60.0)
        assertTrue(e2.isEmpty() && s2["p"] == true)
        assertEquals(listOf("leave"), Geofence.step(listOf(school), s2, 43.70, -79.38, 20.0).second.map { it.second })
        assertTrue(Geofence.step(listOf(school.copy(action = "arrive")), s2, 43.70, -79.38, 20.0).second.isEmpty())
    }

    @Test
    fun settingsGuard() {
        assertTrue(SettingsGuard.showsAgent(sequenceOf("Turn off Themis?"), "Themis"))
        assertFalse(SettingsGuard.showsAgent(sequenceOf("Themistocles"), "Themis"))
        val installer = "com.google.android.packageinstaller"
        assertTrue(SettingsGuard.watches("com.android.settings", paused = false) && SettingsGuard.watches(installer, paused = false))
        assertFalse(SettingsGuard.watches("com.android.settings", paused = true)) // a pause opens the settings,
        assertTrue(SettingsGuard.watches(installer, paused = true)) // but not the uninstall prompt
        assertFalse(SettingsGuard.watches(installer, paused = true, updating = true))
    }
}
