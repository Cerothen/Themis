package io.github.cerothen.themis.domain

import io.github.cerothen.themis.domain.DockButton.*
import kotlinx.serialization.json.JsonPrimitive
import java.time.Instant
import java.time.ZoneOffset
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class HomeScreenTest {
    private val now = Instant.parse("2026-12-21T16:00:00Z")

    private fun policy(mode: Mode = Mode.TIME_LIMITED, vararg settings: Pair<String, Any>, used: Long = 0, granted: Long = 0, software: List<Rule> = emptyList(), paused: Boolean = false, child: String? = "k") = Policy(
        RulesBundle(children = listOf(ChildRules("k", settings = settings.associate { (k, v) -> k to if (v is Boolean) JsonPrimitive(v) else if (v is Int) JsonPrimitive(v) else JsonPrimitive("$v") }, software = software,
            segments = listOf(Segment("2026-12-21T15:00:00Z", "2026-12-21T20:00:00Z", mode, 60, windowRef = "s/0/2026-12-21"))))),
        child, now, ZoneOffset.UTC,
        listOf(LedgerEntry(LedgerKind.USED, used, "s/0/2026-12-21", "k", 1, "$now"), LedgerEntry(LedgerKind.GRANTED, granted, "s/0/2026-12-21", "k", 2, "$now")).filter { it.seconds > 0 },
        essential = setOf("phone", "home"), paused = paused,
    )

    @Test fun `the policy says whose home screen it is`() {
        val managed = "home.launcher" to "managed"
        val other = "home.handover_app" to "nova"
        assertEquals(HomeOwner.Free, HomeOwner.of(null))
        assertEquals(HomeOwner.Free, HomeOwner.of(policy()))
        assertEquals(HomeOwner.Free, HomeOwner.of(policy(paused = true)))
        assertEquals(HomeOwner.Own(false), HomeOwner.of(policy(Mode.TIME_LIMITED, managed, other)))
        assertEquals(HomeOwner.Own(false), HomeOwner.of(policy(Mode.NO_ACCESS, managed, other, "home.handover_unlimited" to true)))
        assertEquals(HomeOwner.Own(true), HomeOwner.of(policy(Mode.TIME_LIMITED, "home.launcher" to "locked")))
        assertEquals(HomeOwner.Other("nova"), HomeOwner.of(policy(Mode.TIME_LIMITED, managed, other, paused = true)))
        assertEquals(HomeOwner.Other(null), HomeOwner.of(policy(Mode.PAUSE, managed)))
        assertEquals(HomeOwner.Own(false), HomeOwner.of(policy(Mode.UNLIMITED, managed, other)))
        assertEquals(HomeOwner.Other("nova"), HomeOwner.of(policy(Mode.UNLIMITED, managed, other, "home.handover_unlimited" to true)))
        // A limit for the whole day is a limit.
        assertEquals(HomeOwner.Own(false), HomeOwner.of(policy(Mode.UNLIMITED, managed, other, "home.handover_unlimited" to true, "time.daily_limit_minutes" to 60)))
        assertEquals(HomeOwner.Other(null), HomeOwner.of(policy(Mode.TIME_LIMITED, managed), failed = true))
        assertEquals(HomeOwner.Other(null), HomeOwner.of(policy(), released = true))
    }

    @Test fun `apps appear as the rules have it`() {
        val groups = listOf(Rule(Rule.ALLOW, entries = listOf("reader")), Rule(Rule.SCHEDULE, entries = listOf("game", "clock")), Rule(Rule.DENY, entries = listOf("bad", "store")))
        fun tiles(p: Policy) = listOf("reader", "game", "other", "bad", "store", "clock", "files", "phone").map { HomeScreen.tile(p, it, blockable = it !in setOf("store", "clock", "files")) }
        assertEquals(listOf(Tile.OPEN, Tile.OPEN, Tile.OPEN, Tile.HIDDEN, Tile.HIDDEN, Tile.OPEN, Tile.HIDDEN, Tile.HIDDEN), tiles(policy(software = groups)))
        assertEquals(listOf(Tile.OPEN, Tile.CLOSED, Tile.CLOSED, Tile.HIDDEN, Tile.HIDDEN, Tile.CLOSED, Tile.HIDDEN, Tile.HIDDEN), tiles(policy(used = 3600, software = groups)))
        assertEquals(listOf(Tile.OPEN) + List(7) { Tile.HIDDEN }, tiles(policy(Mode.NO_ACCESS, "home.closed_apps" to "hide", software = groups)))
        assertEquals(Tile.HIDDEN, HomeScreen.tile(policy(Mode.TIME_LIMITED, "software.unmatched" to "deny"), "other", true))
        assertEquals(Tile.OPEN, HomeScreen.tile(policy(software = listOf(Rule(Rule.ALLOW, entries = listOf("phone")))), "phone", true))
        assertEquals(Tile.HIDDEN, HomeScreen.tile(policy(), "game", true, byHand = true))
        assertEquals(Tile.HIDDEN, HomeScreen.tile(policy(child = null), "game", true))
        assertEquals(Tile.OPEN, HomeScreen.tile(policy(paused = true, software = groups), "bad", true))
    }

    @Test fun `the time bar empties, and more time fills it again`() {
        assertEquals(TimeBar(3600, 3600), TimeBar.of(policy()))
        assertEquals(0.25f, TimeBar.of(policy(used = 2700))!!.share)
        assertEquals(TimeBar(1800, 4500), TimeBar.of(policy(used = 2700, granted = 900)))
        assertEquals(TimeBar(0, 3600), TimeBar.of(policy(used = 3600)))
        assertNull(TimeBar.of(policy(Mode.UNLIMITED)))
        assertEquals(TimeBar(300, 1200), TimeBar.of(policy(Mode.TIME_LIMITED, "time.daily_limit_minutes" to 20, used = 900)))
        assertEquals(listOf(false, true), listOf(601L, 600L).map { TimeBar(it, 3600).low })
        assertEquals(1, TimeBar(20, 3600).minutes)
    }

    @Test fun `the layout fits every space`() {
        for (w in 320..1920 step 40) for (h in 320..1920 step 40) for (text in listOf(0.85f, 1f, 1.3f, 2f)) {
            val l = HomeLayout.of(w, h, text)
            val at = "$w x $h, text $text: $l"
            val side = if (l.dockAtSide) HomeLayout.SIDE + HomeLayout.EDGE else 0
            assertTrue(l.gridWidth + side + 2 * HomeLayout.EDGE <= w, at)
            assertTrue(l.gridWidth / l.columns >= l.icon + 16, at)
            val cells = l.rows * HomeLayout.cellHeight(l.icon, text)
            val rest = h - HomeLayout.topHeight(l.dockAtSide, text) - if (l.dockAtSide) 0 else HomeLayout.dockHeight(text)
            if (h >= 440 || text < 2f) assertTrue(cells <= rest, at)
            assertTrue(l.columns >= if (text > 1.5f) 1 else if (l.dockAtSide) 2 else 3, at)
            assertTrue(l.dockRoom >= 3, at)
        }
        assertEquals(listOf(5, 5), HomeLayout.of(360, 760).let { listOf(it.columns, it.rows) })
        assertEquals(listOf(9, 5), HomeLayout.of(1280, 752).let { listOf(it.columns, it.rows) })
        assertEquals(listOf(5, false), HomeLayout.of(360, 760).let { listOf(it.columns, it.dockAtSide) })
        assertEquals(true, HomeLayout.of(800, 340).dockAtSide)
        assertEquals(1080, HomeLayout.of(1920, 1100).gridWidth)
    }

    @Test fun `the first app stays in view after a turn`() {
        val tall = HomeLayout.of(360, 700); val wide = HomeLayout.of(760, 340)
        for (first in 0 until 60) for (l in listOf(tall, wide)) assertTrue(first in l.pageOf(first).let { it * l.perPage until (it + 1) * l.perPage })
        assertEquals(listOf(1, 1, 2), listOf(0, tall.perPage, tall.perPage + 1).map(tall::pages))
    }

    @Test fun `buttons that don't fit go behind More, and never the call`() {
        val all = listOf(CALL, EARN, ASK, CHORES, GAMES, BANK, SWITCH)
        assertEquals(all to emptyList(), HomeLayout.dock(all, 7))
        assertEquals(listOf(CALL, EARN, ASK, CHORES, GAMES) to emptyList(), HomeLayout.dock(all, 5))
        assertEquals(listOf(CALL, EARN, MORE) to listOf(ASK, CHORES, GAMES), HomeLayout.dock(all, 3))
        assertEquals(listOf(CALL, MORE), HomeLayout.dock(all, 2).first)
    }

    @Test fun `three crashes in five minutes are too many`() {
        var l = emptyList<Long>()
        fun crash(minute: Double) = HomeCrashes.add(l, (minute * 60_000).toLong()).also { l = it.first }.second
        assertEquals(listOf(false, false, false, true), listOf(1.0, 3.0, 6.5, 7.0).map(::crash))
    }
}
