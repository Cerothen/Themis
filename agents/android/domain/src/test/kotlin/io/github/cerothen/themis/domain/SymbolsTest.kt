package io.github.cerothen.themis.domain

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals

class SymbolsTest {
    /** The web UI offers the symbols in shared/symbols.json; the app must know each of them. */
    @Test
    fun matchesTheSharedList() {
        val file = generateSequence(File("").absoluteFile) { it.parentFile }.map { it.resolve("shared/symbols.json") }.first { it.exists() }
        val shared = Json.parseToJsonElement(file.readText()).jsonObject["symbols"]!!.jsonArray.associate {
            it.jsonObject["id"]!!.jsonPrimitive.content to it.jsonObject["emoji"]!!.jsonPrimitive.content
        }
        assertEquals(shared, Symbols.ALL)
    }
}
