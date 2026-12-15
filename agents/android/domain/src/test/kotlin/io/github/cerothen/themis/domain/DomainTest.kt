package io.github.cerothen.themis.domain

import org.junit.jupiter.api.Test
import java.time.LocalDateTime
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

class DomainTest {
    private val essential = setOf("agent", "launcher")

    // 2026-12-14 is a Monday.
    private fun at(day: Int, hm: String) = LocalDateTime.parse("2026-12-%02dT%s".format(day, hm))

    private val afterSchool = Schedule(
        id = "s1", priority = 0,
        windows = listOf(
            Window(Window.WEEKDAYS, "16:00", "20:00", Mode.FIXED, limitMinutes = 60),
            Window(Window.WEEKEND, "08:00", "20:00", Mode.FLEXIBLE, limitMinutes = 120, allowEarning = true, allowBank = true),
        ),
    )
    private val bedtime = Schedule(
        id = "s2", priority = 10,
        windows = listOf(Window(Window.EVERY_DAY, "19:30", "07:00", Mode.NO_ACCESS, lockStatusBar = true)),
    )
    private val child = ChildRules(
        id = "c1", schedules = listOf(afterSchool, bedtime), alwaysAllowed = setOf("reader"),
        earning = EarningConfig(minutesPerCorrect = 2, maxMinutesPerBlock = 20, bankable = true),
    )
    private val bundle = RulesBundle(
        revision = 1, alwaysAllowed = setOf("clock"),
        appGroups = listOf(AppGroup("g1", "Games", setOf("game"))), children = listOf(child),
    )

    private var seq = 0L
    private fun entry(kind: LedgerKind, seconds: Long, ref: String?) =
        LedgerEntry(kind, seconds, ref, "c1", "d1", ++seq, "2026-12-14T00:00:00Z")

    @Test
    fun bundleRoundTripsAsJson() {
        val text = bundle.toJson()
        assertTrue("\"no_access\"" in text && "\"limit_minutes\"" in text)
        assertEquals(bundle, RulesBundle.fromJson(text))
    }

    @Test
    fun picksWindowAndPriority() {
        assertEquals(Mode.FIXED, ScheduleEvaluator.active(child, at(14, "17:00"))?.window?.mode)
        // Bedtime overlaps the end of the weekday window and has higher priority.
        assertEquals(Mode.NO_ACCESS, ScheduleEvaluator.active(child, at(14, "19:45"))?.window?.mode)
        // Overnight window started the day before.
        val early = ScheduleEvaluator.active(child, at(15, "06:59"))!!
        assertEquals("s2/0/2026-12-14", early.ref)
        assertNull(ScheduleEvaluator.active(child, at(15, "07:00")))
        assertEquals(Mode.FLEXIBLE, ScheduleEvaluator.active(child, at(19, "09:00"))?.window?.mode)
        assertEquals(at(15, "16:00"), ScheduleEvaluator.nextChange(child, at(15, "07:00")))
    }

    @Test
    fun fixedLimitCountsAndBlocks() {
        val now = at(14, "17:00")
        val ref = ScheduleEvaluator.active(child, now)!!.ref
        val fresh = Policy(bundle, "c1", now, emptyList(), essential)
        assertEquals(3600L, fresh.remainingSeconds)
        assertEquals(Verdict.Allow(counted = true), fresh.verdict("game"))
        assertEquals(Verdict.Allow(counted = false), fresh.verdict("reader"))

        val used = listOf(entry(LedgerKind.USED, 3000, ref), entry(LedgerKind.GRANTED, 300, ref))
        assertEquals(900L, Policy(bundle, "c1", now, used, essential).remainingSeconds)

        val spent = used + entry(LedgerKind.USED, 900, ref)
        val p = Policy(bundle, "c1", now, spent, essential)
        assertEquals(BlockReason.TIME_UP, p.blockReason)
        assertEquals(setOf("game", "video"), p.suspendSet(listOf("game", "video", "reader", "clock", "agent")))
        assertEquals(Verdict.Allow(false), Policy(bundle, "c1", now, spent, essential, paused = true).verdict("game"))
    }

    @Test
    fun alwaysBlockedWinsInsideWindows() {
        val b = bundle.copy(
            alwaysBlocked = setOf("casino", "launcher"),
            children = listOf(child.copy(alwaysBlocked = setOf("reader", "chat"))),
        )
        val p = Policy(b, "c1", at(14, "17:00"), emptyList(), essential)
        assertEquals(null, p.blockReason)
        assertEquals(Verdict.Block(BlockReason.ALWAYS_BLOCKED), p.verdict("chat"))
        assertEquals(Verdict.Block(BlockReason.ALWAYS_BLOCKED), p.verdict("casino"))
        // Beats always-allowed, but never blocks an essential app.
        assertEquals(Verdict.Block(BlockReason.ALWAYS_BLOCKED), p.verdict("reader"))
        assertEquals(Verdict.Allow(false), p.verdict("launcher"))
        assertEquals(Verdict.Allow(true), p.verdict("game"))
        assertEquals(setOf("chat", "casino", "reader"), p.suspendSet(listOf("chat", "casino", "reader", "launcher", "game")))
        // A pause lifts it like every other rule.
        assertEquals(Verdict.Allow(false), Policy(b, "c1", at(14, "17:00"), emptyList(), essential, paused = true).verdict("chat"))
    }

    @Test
    fun exceptionDays() {
        val c = child.copy(
            dayExceptions = listOf(
                DayException("2026-12-14", "2026-12-15", DayException.KIND_AS_DAY, weekday = 6, name = "Break"),
                DayException("2026-12-16", "2026-12-16", DayException.KIND_UNLIMITED),
                DayException("2026-12-17", "2026-12-18", DayException.KIND_NO_ACCESS),
                DayException("2026-12-18", "2026-12-18", DayException.KIND_UNLIMITED, name = "child's own wins"),
            ),
        )
        // Monday run as a Saturday: the weekend window, from 08:00.
        val mon = ScheduleEvaluator.active(c, at(14, "10:00"))!!
        assertEquals(Mode.FLEXIBLE, mon.window.mode)
        assertEquals(null, ScheduleEvaluator.active(child, at(14, "10:00")))
        // Unlimited all day, above bedtime.
        val wed = Policy(bundle.copy(children = listOf(c)), "c1", at(16, "22:00"), emptyList(), essential)
        assertEquals(Mode.UNLIMITED, wed.occurrence!!.window.mode)
        assertEquals(Verdict.Allow(false), wed.verdict("game"))
        assertEquals(BlockReason.NO_ACCESS, Policy(bundle.copy(children = listOf(c)), "c1", at(17, "17:00"), emptyList(), essential).blockReason)
        assertEquals(Mode.UNLIMITED, ScheduleEvaluator.active(c, at(18, "12:00"))!!.window.mode)
        // The day boundary is a change point.
        assertEquals(at(17, "00:00"), ScheduleEvaluator.nextChange(c, at(16, "22:00")))
    }

    @Test
    fun dailyAppLimits() {
        val b = bundle.copy(children = listOf(child.copy(appLimits = listOf(AppLimit(packageName = "video", minutes = 30), AppLimit(groupId = "g1", minutes = 20), AppLimit(packageName = "reader", minutes = 0)))))
        val now = at(14, "17:00")
        val fresh = Policy(b, "c1", now, emptyList(), essential, usedToday = mapOf("video" to 600L))
        assertEquals(1200L, fresh.appSecondsLeft("video"))
        assertEquals(1200L, fresh.appSecondsLeft("game"))
        assertEquals(null, fresh.appSecondsLeft("chat"))
        assertEquals(Verdict.Allow(true), fresh.verdict("video"))
        // Always allowed beats a limit, even a zero one.
        assertEquals(Verdict.Allow(false), fresh.verdict("reader"))
        val spent = Policy(b, "c1", now, emptyList(), essential, usedToday = mapOf("video" to 1800L, "game" to 1200L))
        assertEquals(Verdict.Block(BlockReason.APP_LIMIT), spent.verdict("video"))
        assertEquals(Verdict.Block(BlockReason.APP_LIMIT), spent.verdict("game"))
        assertEquals(Verdict.Allow(true), spent.verdict("chat"))
        assertEquals(null, spent.blockReason)
        assertEquals(setOf("video", "game"), spent.suspendSet(listOf("video", "game", "chat", "reader")))
    }

    @Test
    fun outsideWindowsAndNoChild() {
        val p = Policy(bundle, "c1", at(14, "12:00"), emptyList(), essential)
        assertEquals(Verdict.Block(BlockReason.OUTSIDE_WINDOWS), p.verdict("game"))
        assertEquals(Verdict.Allow(false), p.verdict("launcher"))
        assertEquals(BlockReason.NO_CHILD, Policy(bundle, null, at(14, "17:00"), emptyList(), essential).blockReason)
        assertTrue(Policy(bundle, "c1", at(14, "22:00"), emptyList(), essential).lockStatusBar)
    }

    @Test
    fun groupScopeOnlyLimitsGroup() {
        val g = child.copy(schedules = listOf(Schedule("s3", windows = listOf(
            Window(Window.EVERY_DAY, "00:00", "00:00", Mode.FIXED, limitMinutes = 1, scope = Scope.GROUP, groupId = "g1"),
        ))))
        val b = bundle.copy(children = listOf(g))
        val now = at(14, "12:00")
        val ref = ScheduleEvaluator.active(g, now)!!.ref
        val p = Policy(b, "c1", now, listOf(entry(LedgerKind.USED, 60, ref)), essential)
        assertEquals(Verdict.Block(BlockReason.TIME_UP), p.verdict("game"))
        assertEquals(Verdict.Allow(false), p.verdict("video"))
    }

    @Test
    fun flexibleEarningAndBank() {
        val occ = ScheduleEvaluator.active(child, at(19, "10:00"))!!
        val ref = occ.ref
        val cfg = child.earning!!
        val entries = mutableListOf(entry(LedgerKind.EARNED, 900, ref), entry(LedgerKind.USED, 7200, ref))
        assertEquals(900L, TimeAccount.remaining(occ, entries))
        assertEquals(300L, TimeAccount.earnable(occ, cfg, entries))
        assertEquals(900L, TimeAccount.toBankAtEnd(occ, cfg, entries))
        entries += entry(LedgerKind.BANKED, 900, null)
        entries += entry(LedgerKind.BANK_SPENT, 600, "other")
        assertEquals(300L, TimeAccount.bank(entries))
        assertEquals(0L, TimeAccount.toBankAtEnd(occ, cfg.copy(bankable = false), entries))
    }

    @Test
    fun todaySummary() {
        val now = at(19, "10:00")
        val occ = ScheduleEvaluator.active(child, now)!!
        val day = now.toLocalDate().toString()
        val es = listOf(
            LedgerEntry(LedgerKind.EARNED, 300, occ.ref, "c1", "d1", 1, "${day}T09:00:00Z"),
            LedgerEntry(LedgerKind.GRANTED, 600, occ.ref, "c1", "d1", 2, "${day}T09:10:00Z"),
            LedgerEntry(LedgerKind.TAKEN, 120, occ.ref, "c1", "d1", 3, "${day}T09:20:00Z"),
            LedgerEntry(LedgerKind.EARNED, 999, occ.ref, "c1", "d1", 4, "2020-01-01T09:00:00Z"),
        )
        val p = Policy(bundle, "c1", now, es, essential, usedToday = mapOf("game" to 1800L, "video" to 600L, "clock" to 30L))
        val s = TodaySummary.of(p, es, java.time.ZoneOffset.UTC, TimeAccount.bankOf("a", es))!!
        assertEquals(2430L, s.usedSeconds)
        assertEquals(listOf("game" to 1800L, "video" to 600L), s.topApps)
        assertEquals(300L, s.earnedSeconds)
        assertEquals(480L, s.bonusSeconds)
        assertEquals(occ.endsAt, s.windowEnds)
        assertEquals(null, TodaySummary.of(Policy(bundle, null, now, es, essential), es, java.time.ZoneOffset.UTC, 0))
    }

    @Test
    fun settingsGuard() {
        assertEquals(true, SettingsGuard.watches("com.android.settings", paused = false, hasRules = true))
        assertEquals(false, SettingsGuard.watches("com.android.settings", paused = true, hasRules = true))
        assertEquals(false, SettingsGuard.watches("com.example.game", paused = false, hasRules = true))
        assertEquals(true, SettingsGuard.showsAgent(sequenceOf("Downloaded apps", "Themis", null), "Themis"))
        assertEquals(true, SettingsGuard.showsAgent(sequenceOf("Uninstall Themis?"), "themis"))
        assertEquals(false, SettingsGuard.showsAgent(sequenceOf("Themistocles"), "Themis"))
        assertEquals(false, SettingsGuard.showsAgent(sequenceOf("Anything"), ""))
    }

    @Test
    fun choreDays() {
        val weekend = Chore("c", "Bed", 150, listOf(6, 7))
        assertEquals(true, weekend.dueOn(java.time.DayOfWeek.SUNDAY))
        assertEquals(false, weekend.dueOn(java.time.DayOfWeek.MONDAY))
        assertEquals(true, Chore("d", "Dishes", 600).dueOn(java.time.DayOfWeek.MONDAY))
        val parsed = kotlinx.serialization.json.Json { ignoreUnknownKeys = true }
            .decodeFromString(ChildRules.serializer(), """{"id":"k","chores":[{"id":"c","name":"Bed","seconds":150,"days":[6]}]}""")
        assertEquals(150L, parsed.chores.single().seconds)
    }

    @Test
    fun guardianAdjustments() {
        val occ = ScheduleEvaluator.active(child, at(19, "10:00"))!!
        val entries = mutableListOf(entry(LedgerKind.EARNED, 900, occ.ref), entry(LedgerKind.USED, 7200, occ.ref))
        assertEquals(TimeAccount.Adjustment(LedgerKind.GRANTED, 120, occ.ref), TimeAccount.adjustment(occ, 120, entries))
        val take = TimeAccount.adjustment(occ, -5000, entries)!!
        assertEquals(TimeAccount.Adjustment(LedgerKind.TAKEN, 900, occ.ref), take)
        entries += entry(LedgerKind.TAKEN, 300, occ.ref)
        assertEquals(600L, TimeAccount.remaining(occ, entries))
        assertEquals(null, TimeAccount.adjustment(null, 60, entries))
        entries += entry(LedgerKind.USED, 600, occ.ref)
        assertEquals(null, TimeAccount.adjustment(occ, -60, entries)) // nothing left to take
    }

    @Test
    fun warnings() {
        assertEquals(listOf(10, 5), Policy.warningsCrossed(700, 290))
        assertEquals(emptyList(), Policy.warningsCrossed(null, 10))
    }

    @Test
    fun usageMeterUsesMonotonicTime() {
        val m = UsageMeter()
        m.observe(0, counted = true, ref = "r")
        m.observe(1_500, counted = false, ref = "r") // 1.5 s counted
        m.observe(5_000, counted = true, ref = "r") // uncounted gap
        m.observe(6_000, counted = true, ref = "r", screenOn = false) // 1 s counted, then screen off
        m.observe(60_000, counted = true, ref = "r")
        assertEquals(mapOf("r" to 2L), m.drain())
        m.observe(60_500, counted = true, ref = "r")
        assertEquals(mapOf("r" to 1L), m.drain()) // the leftover 0.5 s carried over
    }

    @Test
    fun pinGuardLocksOut() {
        val h = PinHash.create("2468")
        val guard = PinGuard(PinHash.decode(h.encode()))
        assertEquals(PinGuard.Result.Ok, guard.check("2468", 0))
        repeat(4) { assertIs<PinGuard.Result.Wrong>(guard.check("0000", 0)) }
        assertEquals(PinGuard.Result.LockedOut(30_000), guard.check("0000", 0))
        assertIs<PinGuard.Result.LockedOut>(guard.check("2468", 10_000))
        assertEquals(PinGuard.Result.Ok, guard.check("2468", 30_000))
    }
}
