package io.github.cerothen.themis.domain

import io.github.cerothen.themis.domain.games.CustomConfig
import io.github.cerothen.themis.domain.games.CustomPackage
import io.github.cerothen.themis.domain.games.CustomResult
import io.github.cerothen.themis.domain.games.GameAccessibility
import io.github.cerothen.themis.domain.games.Insets
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test

class CustomGamesV2Test {
    @Test
    fun readsGradedResultsLeniently() {
        val r = CustomResult.parse("""{"passed":true,"score":850,"maxScore":1000,"stars":3,"durationMs":38400,"telemetry":{"nodes":3}}""")
        assertEquals(850.0, r.score)
        assertEquals(3, r.stars)
        assertEquals(38400L, r.durationMs)
        assertEquals("3", r.telemetry!!["nodes"]!!.jsonPrimitive.content)
        // 1.x replay state, junk and out-of-range values give nothing rather than failing.
        assertNull(CustomResult.parse("not json").score)
        assertNull(CustomResult.parse("""{"stars":9,"score":"high"}""").stars)
        assertNull(CustomResult.parse("""{"stars":9,"score":"high"}""").score)
    }

    @Test
    fun configCarriesBothSpecVersions() {
        val c = CustomConfig.build("42", "G3", JsonObject(emptyMap()), "en-CA", 800, 600,
            accessibility = GameAccessibility(reducedMotion = true), insets = Insets(top = 24))
        assertEquals("en-CA", c["locale"]!!.jsonPrimitive.content)
        assertEquals("true", c["accessibilityPrefs"]!!.jsonObject["reducedMotion"]!!.jsonPrimitive.content)
        assertEquals("24", c["safeAreaInsets"]!!.jsonObject["top"]!!.jsonPrimitive.content)
        assertEquals("800", c["viewport"]!!.jsonObject["width"]!!.jsonPrimitive.content)
        assertEquals("false", c["replayMode"]!!.jsonPrimitive.content)
    }

    @Test
    fun picksALocaleTheGameHas() {
        assertEquals("fr-CA", CustomConfig.locale("fr-CA", listOf("en", "fr")))
        assertEquals("en", CustomConfig.locale("de-DE", listOf("en", "fr")))
    }

    @Test
    fun reachesOnlyAllowedHosts() {
        val p = CustomPackage(gameId = "a", version = "1", packageHash = "h", hosts = listOf("api.example.org", "*.songs.org"))
        assertEquals(listOf(true, false, false, true, false, false), listOf("API.example.org", "example.org", "api.example.org.evil.com", "x.songs.org", "songs.org", "xsongs.org").map(p::reaches))
        assertEquals(p.origin("kid"), p.origin("kid"))
        assertEquals(false, p.origin("kid") == p.origin("sister"))
        assertEquals(true, "wss://api.example.org" in p.csp())
    }

    @Test
    fun bundlesWithoutPermissionsGiveNone() {
        val p = Json { ignoreUnknownKeys = true }.decodeFromString(CustomPackage.serializer(), """{"id":"a","version":"1","packageHash":"h","madeUp":1}""")
        assertEquals("ANY", p.orientation)
        assertEquals(emptyList<String>(), p.permissions + p.hosts)
        assertFalse(p.arcade)
    }
}
