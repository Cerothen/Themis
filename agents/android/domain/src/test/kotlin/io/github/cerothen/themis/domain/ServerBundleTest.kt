package io.github.cerothen.themis.domain

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/** The bundle and PIN hash exactly as the Go server produces them (server/internal/rules). */
class ServerBundleTest {
    private val bundle = """
        {"revision":7,"always_allowed":["com.school"],
         "app_groups":[{"id":"G1","name":"Games","packages":["com.game","org.puzzle"]}],
         "children":[{"id":"C1","name":"Ada","always_allowed":["com.reader"],"credential_kind":"pin","credential_hash":"pbkdf2${'$'}1000${'$'}MDEyMzQ1Njc4OWFiY2RlZg${'$'}imjQBxEeE9WAa1HwKi1UL6Lhnt9Un0JiSp0wZ055Jgo","schedules":[
           {"id":"S1","name":"School days","priority":0,"enabled":true,"windows":[
             {"days":31,"start":"15:00","end":"17:00","mode":"fixed","limit_minutes":60,"scope":"group","group_id":"G1","allow_earning":false,"allow_bank":false,"lock_status_bar":false},
             {"days":31,"start":"20:00","end":"07:00","mode":"no_access","limit_minutes":0,"scope":"device","allow_earning":false,"allow_bank":false,"lock_status_bar":true}]}]}],
         "default_child_id":"C1","login_mode":"default_child",
         "override_pin_hash":"pbkdf2${'$'}1000${'$'}MDEyMzQ1Njc4OWFiY2RlZg${'$'}imjQBxEeE9WAa1HwKi1UL6Lhnt9Un0JiSp0wZ055Jgo"}
    """.trimIndent()

    @Test
    fun decodesServerBundle() {
        val b = RulesBundle.fromJson(bundle)
        assertEquals("C1", b.defaultChildId)
        assertEquals(Scope.GROUP, b.children[0].schedules[0].windows[0].scope)
        assertTrue(b.children[0].schedules[0].windows[1].lockStatusBar)
        val pin = PinHash.decode(b.overridePinHash!!)
        assertTrue(pin.matches("123456"))
        assertEquals("pin", b.children[0].credentialKind)
        assertTrue(PinHash.decode(b.children[0].credentialHash!!).matches("123456"))
        assertFalse(pin.matches("654321"))
    }
}
