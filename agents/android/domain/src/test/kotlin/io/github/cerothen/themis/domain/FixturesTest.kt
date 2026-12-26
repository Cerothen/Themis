package io.github.cerothen.themis.domain

import kotlinx.serialization.Serializable
import java.io.File
import java.time.Instant
import java.time.ZoneId
import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

/** Bundles and answers made by the server's own tests, so both sides agree. */
class FixturesTest {
    @Serializable
    private data class Expect(
        val at: String, val childId: String? = null, val mode: Mode, val windowRef: String, val limitMinutes: Int = 0,
        val earningId: String = "", val app: String? = null, val appAllowed: Boolean? = null, val active: Set<String> = emptySet(),
    )

    @Serializable
    private data class Fixture(val description: String, val bundle: RulesBundle, val expect: List<Expect>)

    @Serializable
    private data class Signed(val ca: String, val chain: List<String>, val method: String, val path: String, val body: String, val nonce: String, val time: Long, val signature: String, val device: String)

    private val dir = generateSequence(File("").absoluteFile) { it.parentFile }.map { File(it, "shared/fixtures") }.first { it.isDirectory }

    @Test
    fun theSameWindowAndAppDecisionsAsTheServer() {
        val files = File(dir, "bundle-v2").listFiles { f -> f.extension == "json" }!!
        assertTrue(files.size >= 3)
        for (f in files) {
            val x = RulesBundle.json.decodeFromString(Fixture.serializer(), f.readText())
            val zone = ZoneId.of(x.bundle.device.timezone)
            for (e in x.expect) {
                val what = "${f.name} ${e.at} ${e.childId} ${e.active}"
                val bundle = x.bundle.during(e.active)
                val now = Segment.parseInstant(e.at)
                val rules = if (e.childId == null) bundle.noChild else bundle.child(e.childId)!!
                val slot = assertNotNull(Timeline.at(rules, now, zone), what)
                assertEquals(e.mode, slot.mode, what)
                assertEquals(e.windowRef, slot.ref, what)
                assertEquals(e.limitMinutes, slot.segment.limitMinutes, what)
                assertEquals(e.earningId, slot.segment.earningId, what)
                if (e.app != null) {
                    val v = Policy(bundle, e.childId, now, zone, emptyList(), emptySet(), localTemp = emptyList()).verdict(e.app)
                    val blockedByRule = v is Verdict.Block && v.reason == BlockReason.ALWAYS_BLOCKED
                    if (e.childId != null) assertEquals(e.appAllowed, !blockedByRule, "$what ${e.app}")
                }
            }
        }
    }

    @Serializable
    private data class Match(val name: String, val `when`: Trigger, val facts: Facts, val met: Boolean, val search: Boolean)

    @Serializable
    private data class Step(val at: Long, val met: Set<String>, val active: Set<String>, val next: Long)

    @Serializable
    private data class Run(val name: String, val policies: Set<String>, val steps: List<Step>)

    @Serializable
    private data class TriggerCases(val description: String, val match: List<Match>, val clock: List<Run>)

    @Test
    fun triggersAsInEveryAgent() {
        val x = RulesBundle.json.decodeFromString(TriggerCases.serializer(), File(dir, "triggers.json").readText())
        for (m in x.match) {
            assertEquals(m.met, m.`when`.met(m.facts), m.name)
            assertEquals(m.search, m.`when`.needsSearch(m.facts), "${m.name}: search")
        }
        for (r in x.clock) {
            var clock = TriggerClock()
            for (s in r.steps) {
                clock = clock.checked(s.at * 1000, r.policies, s.met)
                assertEquals(s.active, clock.active, "${r.name} at ${s.at}")
                assertEquals(s.next * 1000, clock.nextAt, "${r.name} after ${s.at}")
            }
            assertEquals(emptySet(), clock.checked(10_000_000, emptySet(), r.policies).active, "a policy taken away")
        }
    }

    @Test
    fun variantsChangeOnlyWhatTheySay() {
        val b = RulesBundle.json.decodeFromString(Fixture.serializer(), File(dir, "bundle-v2/triggers.json").readText()).bundle
        assertEquals(b, b.during(emptySet()))
        assertEquals(b, b.during(setOf("unknown")))
        val kid = b.children[0]
        val car = b.during(setOf("car")).children[0]
        assertEquals(30, kid.software.first().limitMinutes)
        assertEquals(45, car.software.first().limitMinutes)
        assertEquals(listOf(kid.id, kid.name, kid.credential, kid.chores), listOf(car.id, car.name, car.credential, car.chores))
        assertEquals(kid, b.during(setOf("car")).during(emptySet()).children[0].copy(segments = kid.segments, week = kid.week, software = kid.software, earnings = kid.earnings), "nothing else changes")
        assertEquals(RulesBundle.fromJson(b.toJson()), b)
    }

    @Serializable
    private data class Quick(val passed: Boolean, val ms: Long)

    @Serializable
    private data class QuickCase(val name: String, val answers: List<Quick>, val revoked: Int)

    @Serializable
    private data class QuickCases(val description: String, val cases: List<QuickCase>)

    @Test
    fun clickingThroughIsNoticedAsInEveryAgent() {
        val all = RulesBundle.json.decodeFromString(QuickCases.serializer(), File(dir, "clicked-through.json").readText()).cases
        for (c in all) {
            val answers = c.answers.mapIndexed { i, a -> Answer("$i", "kid", "w", a.passed, a.ms, 0) }
            assertEquals(answers.takeLast(c.revoked), ClickingThrough.find(answers), c.name)
        }
    }

    @Serializable
    private data class VarietyCase(val name: String, val repeatPenaltyPct: Int, val repeatForgetAfter: Int, val played: List<String>, val weights: List<Int>)

    @Serializable
    private data class VarietyCases(val description: String, val cases: List<VarietyCase>)

    @Test
    fun repeatedGamesGetLessLikelyAsInEveryAgent() {
        for (c in RulesBundle.json.decodeFromString(VarietyCases.serializer(), File(dir, "game-variety.json").readText()).cases) {
            val profile = EarningProfile("e", repeatPenaltyPct = c.repeatPenaltyPct, repeatForgetAfter = c.repeatForgetAfter)
            assertEquals(c.weights, EarningMix.varied(profile, listOf(WeightedGame("a", 1), WeightedGame("b", 3)), c.played).map { it.weight }, c.name)
        }
    }

    @Serializable
    private data class CreditCase(val name: String, val secondsPerCorrect: Int, val games: List<WeightedGame>, val game: String, val seconds: Long)

    @Serializable
    private data class CreditCases(val description: String, val cases: List<CreditCase>)

    @Test
    fun aGameIsWorthTheSameInEveryAgent() {
        for (c in RulesBundle.json.decodeFromString(CreditCases.serializer(), File(dir, "game-credit.json").readText()).cases) {
            val profile = EarningProfile("e", secondsPerCorrect = c.secondsPerCorrect, games = c.games)
            assertEquals(c.seconds, profile.creditSeconds(c.game), c.name)
        }
    }

    @Test
    fun offlineLongerThanTheBundleRepeatsThePlainWeek() {
        val x = RulesBundle.json.decodeFromString(Fixture.serializer(), File(dir, "bundle-v2/layering.json").readText())
        val zone = ZoneId.of(x.bundle.device.timezone)
        val rules = x.bundle.children[0]
        val inside = Segment.parseInstant("2026-12-22T09:00:00-05:00")
        val fresh = Timeline.at(rules, inside, zone)!!
        val later = Timeline.at(rules, inside.atZone(zone).plusWeeks(13).toInstant(), zone)!! // across the clock change
        assertTrue(later.stale)
        assertEquals(fresh.mode, later.mode)
        assertEquals("${fresh.ref.substringBeforeLast('/')}/2027-03-23", later.ref)
        assertEquals(fresh.startsAt.atZone(zone).toLocalTime(), later.startsAt.atZone(zone).toLocalTime())
        // Holidays are not repeated.
        val h = RulesBundle.json.decodeFromString(Fixture.serializer(), File(dir, "bundle-v2/holidays.json").readText()).bundle.children[0]
        assertTrue(h.segments.any { it.holidayId.isNotEmpty() } && h.week.none { it.holidayId.isNotEmpty() })
    }

    @Test
    fun answersMustBeSignedByThePinnedServer() {
        val s = RulesBundle.json.decodeFromString(Signed.serializer(), File(dir, "signed-response.json").readText())
        val chain = s.chain.map { Base64.getDecoder().decode(it) }
        val id = ServerTrust.identity(chain, s.ca)
        val body = s.body.toByteArray()
        ServerTrust.check(id, s.method, s.path, body, s.nonce, s.time, s.signature, s.time + 60)
        assertFailsWith<UntrustedServerException> { ServerTrust.check(id, s.method, s.path, body, s.nonce, s.time, s.signature, s.time + 900) }
        assertFailsWith<UntrustedServerException> { ServerTrust.check(id, s.method, s.path, "{}".toByteArray(), s.nonce, s.time, s.signature, s.time) }
        assertFailsWith<UntrustedServerException> { ServerTrust.check(id, s.method, s.path, body, "other", s.time, s.signature, null) }
        assertFailsWith<UntrustedServerException> { ServerTrust.identity(chain, "00".repeat(32)) }
        assertFailsWith<UntrustedServerException> { ServerTrust.identity(chain.take(1), s.ca) }
        // A device of the same server can't answer for it.
        assertFailsWith<UntrustedServerException> { ServerTrust.identity(listOf(Base64.getDecoder().decode(s.device)) + chain.drop(1), s.ca) }
    }
}
