package io.github.cerothen.themis.domain

import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonPrimitive
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlin.random.Random
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class PolicyTest {
    private val zone = ZoneId.of("America/Toronto")
    private val game = "com.game"
    private val chat = "com.chat"
    private val day = LocalDate.of(2026, 12, 21) // a Monday

    private fun at(h: Int, m: Int = 0, d: LocalDate = day): Instant = d.atTime(h, m).atZone(zone).toInstant()

    private fun seg(from: Int, to: Int, mode: Mode, limit: Int = 0, ref: String = "s/0/$day", bank: Boolean = false, earn: String = "", group: String = "") =
        Segment(at(from).toString(), at(to % 24, 0, if (to == 24) day.plusDays(1) else day).toString(), mode, limit, earn.isNotEmpty(), earn, bank, softwareGroup = group, windowRef = ref).let { if (bank) it.copy(windowStart = it.start, windowEnd = it.end) else it }

    private fun bundle(segments: List<Segment>, settings: Map<String, JsonElement> = emptyMap(), software: List<Rule> = emptyList(), earnings: List<EarningProfile> = emptyList(), groups: Map<String, List<String>> = emptyMap()) =
        RulesBundle(children = listOf(ChildRules("kid", "Sam", "3", settings = settings, software = software, segments = segments, earnings = earnings.associateBy { it.id }, windowGroups = groups)))

    private fun entry(kind: LedgerKind, seconds: Long, ref: String? = "s/0/$day", seq: Long = 1, t: Instant = at(16)) = LedgerEntry(kind, seconds, ref, "kid", seq, t.toString())

    private fun policy(b: RulesBundle, now: Instant, entries: List<LedgerEntry> = emptyList(), used: Map<String, Long> = emptyMap(), child: String? = "kid", temp: List<LocalTempWindow> = emptyList(), paused: Boolean = false, bank: Long = 0) =
        Policy(b, child, now, zone, entries, setOf("com.phone"), paused, used, temp, bank = bank)

    @Test
    fun limitedWindowCountsBlocksAndGrows() {
        val b = bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 60)))
        assertEquals(3600, policy(b, at(16)).remainingSeconds)
        assertEquals(Verdict.Allow(true), policy(b, at(16)).verdict(game))
        val used = listOf(entry(LedgerKind.USED, 3600))
        val p = policy(b, at(16), used)
        assertEquals(BlockReason.TIME_UP, p.blockReason)
        assertEquals(Verdict.Block(BlockReason.TIME_UP), p.verdict(game))
        assertEquals(Verdict.Allow(false), p.verdict("com.phone"))
        assertEquals(600, policy(b, at(16), used + entry(LedgerKind.GRANTED, 600)).remainingSeconds)
        assertEquals(setOf(game), p.suspendSet(listOf(game, "com.phone")))
        assertEquals(100, policy(b, at(16), used + entry(LedgerKind.USED, 100)).overBy)
    }

    @Test fun `parts of the system count and show only when a policy says so`() {
        val home = "com.home"; val settings = "com.settings"; val phone = "com.phone"
        val used = mapOf(home to 600L, settings to 300L, phone to 120L, game to 60L)
        val shared = SharedState(devices = mapOf("d2" to "Tablet", "d3" to "Phone"), children = listOf(SharedChild("kid", usage = listOf(
            SharedUsage("$day", home, 200, "d2", system = true), SharedUsage("$day", game, 20, "d3")))))
        fun p(on: Boolean, vararg software: Rule, h: Int = 16) = Policy(
            bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 60)), mapOf("time.count_system_apps" to JsonPrimitive(on)), software.toList()), "kid", at(h), zone, emptyList(),
            essential = setOf(home, phone), usedToday = used, launcher = setOf(home), system = { it == home || it == settings })
        fun Policy.home() = TodaySummary.of(this, emptyList(), shared, "This", emptyList())!!

        val off = p(false)
        assertEquals(listOf(false, false, false, true), listOf(home, settings, phone, game).map { (off.verdict(it) as Verdict.Allow).counted })
        off.home().let {
            assertEquals(60, it.usedSeconds)
            assertEquals(listOf(game to 60L), it.topApps)
            assertEquals(listOf("This" to 40L, "Phone" to 20L), it.perDevice)
        }
        val on = p(true)
        assertEquals(listOf(true, true, false, true), listOf(home, settings, phone, game).map { (on.verdict(it) as Verdict.Allow).counted })
        assertEquals(960, on.home().usedSeconds)
        assertEquals(listOf("This" to 740L, "Tablet" to 200L, "Phone" to 20L), on.home().perDevice)
        // The home screen stays open without time, and then uses none.
        assertEquals(Verdict.Allow(false), p(true, h = 21).verdict(home))
        // A software group decides by itself.
        assertEquals(Verdict.Allow(true), p(false, Rule(Rule.SCHEDULE, entries = listOf(settings))).verdict(settings))
        assertTrue(p(false, Rule(Rule.SCHEDULE, entries = listOf(settings))).shows(settings))
        assertFalse(p(true, Rule(Rule.ALLOW, entries = listOf(settings))).shows(settings))
    }

    @Test fun `the last five minutes`() {
        val bed = seg(20, 24, Mode.NO_ACCESS, ref = "bed/0/$day")
        val b = bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 60, bank = true), bed))
        fun used(minutes: Int) = entry(LedgerKind.USED, minutes * 60L)
        assertNull(policy(b, at(16), listOf(used(54))).ending(300))
        assertEquals(Policy.Ending(300, false), policy(b, at(16), listOf(used(55))).ending(300))
        // Banked time the child chose comes on top; what it can't reach doesn't.
        assertNull(policy(b, at(16), listOf(used(55), entry(LedgerKind.WITHDRAWN, 60))).ending(300))
        assertEquals(Policy.Ending(240, false), policy(b, at(16), listOf(used(57), entry(LedgerKind.WITHDRAWN, 60))).ending(300))
        // The window ends before its time is used up.
        assertEquals(Policy.Ending(120, true), policy(b, at(19, 58)).ending(300))
        assertEquals(Policy.Ending(60, false), policy(b, at(19, 58), listOf(used(59))).ending(300))
        assertNull(policy(b, at(20, 1)).ending(300))
        // Also a window without a limit.
        assertEquals(Policy.Ending(180, true), policy(bundle(listOf(seg(15, 20, Mode.UNLIMITED), bed)), at(19, 57)).ending(300))
        // Another window with time follows: nothing ends.
        assertNull(policy(bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 60), seg(20, 24, Mode.TIME_LIMITED, 30, ref = "late/0/$day"))), at(19, 58)).ending(300))
        assertEquals(Policy.Ending(180, false), policy(bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 60), seg(20, 24, Mode.TIME_LIMITED, 1, ref = "late/0/$day"))), at(19, 58)).ending(300))
        // Granted time goes on after the window.
        val granted = listOf(entry(LedgerKind.USED, 3000, t = at(19, 55)), entry(LedgerKind.GRANTED, 1800, t = at(19, 50)))
        assertNull(policy(b, at(19, 58), granted).ending(300))
    }

    @Test fun `the volume stays at the highest step a limit allows`() {
        fun limits(vararg settings: Pair<String, JsonElement>) = VolumeLimits.of(bundle(emptyList(), settings.toMap()).children[0])
        assertTrue(limits().none)
        val l = limits("device.volume_speaker_max" to JsonPrimitive(60), "device.volume_headphones_max" to JsonPrimitive(50))
        assertEquals(VolumeLimits(60, 50), l)
        assertEquals(9, l.highest(15, onHeadphones = false))
        assertEquals(7, l.highest(15, onHeadphones = true)) // rounded down
        assertEquals(listOf(0, 1, 15), listOf(0, 1, 100).map { VolumeLimits(speaker = it).highest(15, false) })
        // Set once by a parent: the closest step, never over the limit.
        assertEquals(listOf(0, 1, 5, 7), listOf(0, 1, 33, 90).map { l.chosen(it, 15, onHeadphones = true) })
        assertEquals(VolumeLimits(40, 50), l.strictest(VolumeLimits(40, 90)))
    }

    @Test fun `Wi-Fi and Bluetooth stay as the rules want`() {
        fun radios(hardware: Map<String, HardwareDecision> = emptyMap(), vararg settings: Pair<String, JsonElement>) =
            Radios.of(bundle(emptyList(), settings.toMap()).children[0].copy(hardware = hardware))
        assertEquals(Radios.FREE, radios())
        assertFalse(Radios.FREE.noAirplane)
        val on = "hardware.bluetooth_power" to JsonPrimitive("on")
        assertEquals(Radios(wifiOn = true, bluetooth = true), radios(emptyMap(), "wifi.keep_on" to JsonPrimitive(true), on))
        assertEquals(false, radios(emptyMap(), "hardware.bluetooth_power" to JsonPrimitive("off")).bluetooth)
        assertFalse(Radios(bluetooth = false).noAirplane)
        // A group that blocks Bluetooth wins; one that blocks something else doesn't matter.
        assertEquals(false, radios(mapOf("bluetooth" to HardwareDecision(action = "block")), on).bluetooth)
        assertEquals(true, radios(mapOf("bluetooth" to HardwareDecision(action = "allow"), "*" to HardwareDecision(action = "block")), on).bluetooth)
    }

    @Test fun `the countdown turns from orange to red and then flashes`() {
        fun look(vararg settings: Pair<String, JsonElement>) = CountdownLook.of(bundle(emptyList(), settings.toMap()).children[0])
        val on = "time.countdown" to JsonPrimitive(true)
        assertNull(look())
        assertEquals(CountdownLook(300_000, 60_000), look(on))
        assertEquals(CountdownLook(600_000, 0), look(on, "time.countdown_minutes" to JsonPrimitive(10), "time.countdown_flash_percent" to JsonPrimitive(0)))
        assertEquals(listOf("5:00", "4:09", "0:01", "0:00"), listOf(300_000L, 248_001, 1, 0).map(CountdownLook::text))
        val l = look(on)!!
        assertEquals(0xFFFF9417.toInt(), l.color(300_000, true))
        assertEquals(0xFFE02020.toInt(), l.color(60_001, true))
        val end = 0L..59_500 step 500
        assertEquals(2, end.map { l.color(it, true) }.toSet().size)
        assertEquals(1, end.map { l.color(it, false) }.toSet().size)
        assertEquals(2, end.map { l.back(it, true) }.toSet().size)
        assertEquals(l.back(30_000, false), l.back(90_000, true))
        assertEquals(0.5f, l.part(150_000))
        // Flashing all the time, and never.
        assertEquals(2, (0L..300_000 step 500).map { CountdownLook(300_000, 300_000).color(it, true) }.toSet().size)
        assertEquals(1, (1L..300_000 step 500).map { CountdownLook(300_000, 0).back(it, true) }.toSet().size)
    }

    @Test fun `granted time goes on after its window while it is used, banked time does not`() {
        val b = bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 60, bank = true), seg(20, 24, Mode.NO_ACCESS, ref = "bed/0/$day")))
        val kid = b.children[0]
        val after = "extra/${seg(15, 20, Mode.TIME_LIMITED).windowRef}"
        fun e(kind: LedgerKind, minutes: Int, h: Int, m: Int, ref: String = after.removePrefix("extra/")) = LedgerEntry(kind, minutes * 60L, ref, "kid", 0, at(h, m).toString())
        fun check(h: Int, m: Int, entries: List<LedgerEntry>, bundle: RulesBundle = b, temp: List<LocalTempWindow> = emptyList()) =
            policy(bundle, at(h, m), entries.filter { it.time!! <= at(h, m) }, temp = temp)
        // 50 of the 60 minutes used: all of the granted time is left at 20:00.
        val early = listOf(e(LedgerKind.USED, 50, 19, 55), e(LedgerKind.GRANTED, 30, 19, 50))
        assertEquals(2400, check(19, 59, early).remainingSeconds)
        val p = check(20, 10, early)
        assertEquals(null, p.blockReason)
        assertEquals(1800, p.remainingSeconds)
        assertTrue(p.slot!!.extra)
        assertFalse(p.usesBank)
        assertEquals(BlockReason.NO_ACCESS, check(20, 25, early).blockReason, "30 minutes without use")
        // Used after the window, it lasts as long as it was granted for.
        val on = early + e(LedgerKind.USED, 20, 20, 20, after)
        assertEquals(600, check(20, 45, on).remainingSeconds)
        assertEquals(BlockReason.NO_ACCESS, check(20, 50, on).blockReason)
        assertEquals(BlockReason.NO_ACCESS, check(20, 30, on + e(LedgerKind.USED, 10, 20, 30, after)).blockReason)
        // The window's own time first, then the granted time.
        assertEquals(600, check(20, 1, listOf(e(LedgerKind.USED, 80, 19, 59), e(LedgerKind.GRANTED, 30, 19, 0))).remainingSeconds)
        // Inside the window it ends the same way, and time granted later is whole.
        val left = listOf(e(LedgerKind.USED, 60, 16, 0), e(LedgerKind.GRANTED, 30, 16, 0), e(LedgerKind.USED, 20, 16, 20))
        assertEquals(600, check(16, 49, left).remainingSeconds)
        assertEquals(BlockReason.TIME_UP, check(16, 50, left).blockReason)
        assertEquals(1800, check(18, 0, left + e(LedgerKind.GRANTED, 30, 18, 0)).remainingSeconds)
        // The window's own time stays, also when the child comes back to it.
        val back = listOf(e(LedgerKind.USED, 10, 15, 10), e(LedgerKind.GRANTED, 30, 15, 10), e(LedgerKind.USED, 5, 17, 0))
        assertEquals(2700, check(17, 0, back).remainingSeconds)
        // Banked time doesn't open what is closed.
        val drawn = listOf(e(LedgerKind.USED, 60, 19, 58), e(LedgerKind.GRANTED, 30, 18, 0), e(LedgerKind.WITHDRAWN, 1, 19, 58))
        assertEquals(60, check(19, 59, drawn).remainingSeconds)
        assertEquals(BlockReason.NO_ACCESS, check(20, 0, drawn).blockReason)
        assertEquals(BlockReason.NO_ACCESS, check(20, 1, early.take(1)).blockReason, "the window's own time ends with it")
        // What a parent starts for a while has its own rules.
        val bed = LocalTempWindow("t", "kid", Mode.NO_ACCESS, startsAt = at(20, 5).toString(), endsAt = at(21).toString())
        assertEquals(BlockReason.NO_ACCESS, check(20, 10, early, temp = listOf(bed)).blockReason)
        // A new window's own time comes off it: 40 minutes left and 30 new ones make 30 and then 10.
        val late = "late/0/$day"
        val forty = listOf(e(LedgerKind.USED, 60, 19, 50), e(LedgerKind.GRANTED, 40, 19, 50))
        fun next(limit: Int) = bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 60), seg(20, 22, Mode.TIME_LIMITED, limit, ref = late), seg(22, 24, Mode.NO_ACCESS, ref = "bed/0/$day")))
        assertEquals(2400, check(20, 0, forty, next(30)).remainingSeconds)
        val used = forty + e(LedgerKind.USED, 30, 20, 35, late)
        assertEquals(600, check(20, 35, used, next(30)).remainingSeconds)
        assertEquals(BlockReason.TIME_UP, check(21, 5, used, next(30)).blockReason, "30 minutes without use")
        assertEquals(BlockReason.TIME_UP, check(20, 46, used + e(LedgerKind.USED, 10, 20, 45, late), next(30)).blockReason)
        assertEquals(BlockReason.TIME_UP, check(20, 55, forty + e(LedgerKind.USED, 45, 20, 50, late), next(45)).blockReason, "less left than the new window has")
        // One without a limit takes its place altogether.
        val open = bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 60), seg(20, 21, Mode.UNLIMITED, ref = "free/0/$day"), seg(21, 24, Mode.NO_ACCESS, ref = "bed/0/$day")))
        assertEquals(null, check(20, 10, forty, open).remainingSeconds)
        assertEquals(BlockReason.NO_ACCESS, check(21, 1, forty + e(LedgerKind.USED, 60, 21, 0, "free/0/$day"), open).blockReason)
        // A daily limit grows by the granted time, less what lapsed.
        val daily = b.copy(children = listOf(kid.copy(settings = mapOf("time.daily_limit_minutes" to JsonPrimitive(60)))))
        assertEquals(1200, check(20, 21, on, daily).dailyRemaining)
        assertEquals(600, check(21, 0, on, daily).dailyRemaining)
        // An interrupted window has not ended.
        val split = bundle(listOf(seg(15, 17, Mode.TIME_LIMITED, 60), seg(17, 18, Mode.NO_ACCESS, ref = "x/0/$day"), seg(18, 20, Mode.TIME_LIMITED, 60)))
        assertEquals(BlockReason.NO_ACCESS, check(17, 5, listOf(e(LedgerKind.GRANTED, 30, 17, 0)), split).blockReason)
    }

    @Test fun `a user account with an app list only allows those apps`() {
        val open = bundle(listOf(seg(0, 24, Mode.UNLIMITED)), software = listOf(Rule(Rule.ALLOW, entries = listOf(chat)), Rule(Rule.DENY, entries = listOf(game))))
        val b = open.copy(device = open.device.copy(onlyApps = OnlyApps("g", "School", listOf(game, "org.school"))))
        val p = policy(b, at(12))
        assertEquals(BlockReason.NOT_IN_ACCOUNT, (p.verdict(chat) as Verdict.Block).reason)
        assertEquals(BlockReason.ALWAYS_BLOCKED, (p.verdict(game) as Verdict.Block).reason, "the rules still count for apps in the list")
        assertTrue(p.verdict("org.school") is Verdict.Allow)
        p.essential.forEach { assertTrue(p.verdict(it) is Verdict.Allow, it) }
    }

    @Test fun `software on schedule follows the time and software always allowed does not`() {
        val rules = listOf(Rule(Rule.SCHEDULE, entries = listOf(game)), Rule(Rule.ALLOW, entries = listOf(chat)))
        val strict = mapOf("software.unmatched" to JsonPrimitive("deny"))
        val b = bundle(listOf(seg(0, 24, Mode.TIME_LIMITED, 60)), strict, rules)
        assertEquals(Verdict.Allow(true), policy(b, at(12)).verdict(game), "a listed app is no app in no group")
        assertEquals(Verdict.Allow(false), policy(b, at(12)).verdict(chat))
        val closed = LocalTempWindow("t", "kid", Mode.NO_ACCESS, startsAt = at(11).toString(), endsAt = at(13).toString())
        val p = policy(b, at(12), temp = listOf(closed))
        assertEquals(BlockReason.NO_ACCESS, (p.verdict(game) as Verdict.Block).reason)
        assertEquals(Verdict.Allow(false), p.verdict(chat))
        assertEquals(setOf(game), p.suspendSet(listOf(game, chat)))
    }

    @Test fun `whoever signs in takes the place of the default child`() {
        val b = RulesBundle(device = BundleDevice(defaultChildId = "a"), children = listOf(ChildRules(id = "a"), ChildRules(id = "b")))
        assertEquals("a", b.current(null)?.id)
        assertEquals("b", b.current("b")?.id)
        assertEquals("a", b.current("gone")?.id)
        val asks = b.copy(device = b.device.copy(loginMode = "ask"))
        assertNull(asks.current(null))
        assertEquals("b", asks.current("b")?.id)
        // A policy can make every device ask, also one with a child of its own.
        val must = b.copy(noChild = b.noChild.copy(settings = mapOf("device.no_child_access" to JsonPrimitive("must_sign_in"))))
        assertNull(must.current(null))
        assertEquals("b", must.current("b")?.id)
    }

    @Test
    fun firstMatchingGroupDecides() {
        val b = bundle(
            listOf(seg(0, 24, Mode.NO_ACCESS, group = "g9")), groups = mapOf("g9" to listOf("com.read")),
            software = listOf(Rule(Rule.ALLOW, entries = listOf("com.clock")), Rule(Rule.DENY, entries = listOf(chat, "com.clock"), source = Source(blockName = "Chat apps"))),
        )
        val p = policy(b, at(12))
        assertEquals(Verdict.Allow(false), p.verdict("com.clock"))
        assertEquals("Chat apps", (p.verdict(chat) as Verdict.Block).source?.label)
        assertEquals(BlockReason.NO_ACCESS, (p.verdict(game) as Verdict.Block).reason)
        assertEquals(Verdict.Allow(false), p.verdict("com.read"))
        val closed = bundle(listOf(seg(0, 24, Mode.UNLIMITED)), mapOf("software.unmatched" to JsonPrimitive("deny")), listOf(Rule(Rule.LIMIT, 1, listOf(game, chat))))
        assertEquals(BlockReason.ALWAYS_BLOCKED, (policy(closed, at(12)).verdict("com.other") as Verdict.Block).reason)
        assertEquals(20, policy(closed, at(12), used = mapOf(game to 40)).appSecondsLeft(chat))
        assertEquals(BlockReason.APP_LIMIT, (policy(closed, at(12), used = mapOf(game to 40, chat to 20)).verdict(chat) as Verdict.Block).reason)
        assertEquals(Verdict.Allow(false), policy(closed, at(12), used = mapOf(game to 400), paused = true).verdict(chat))
    }

    @Test
    fun dailyLimitSpansWindowsAndOnlyGrantsExtendIt() {
        val b = bundle(listOf(seg(8, 12, Mode.UNLIMITED, ref = "a/0/$day"), seg(12, 20, Mode.TIME_LIMITED, 60, ref = "b/0/$day", bank = true)), mapOf("time.daily_limit_minutes" to JsonPrimitive(90)))
        val morning = policy(b, at(9))
        assertTrue(morning.counting)
        assertEquals(5400, morning.remainingSeconds)
        val e = listOf(entry(LedgerKind.USED, 4800, "a/0/$day"))
        assertEquals(600, policy(b, at(13), e).remainingSeconds)
        val full = e + entry(LedgerKind.USED, 600, "b/0/$day")
        val p = policy(b, at(13), full)
        assertEquals(BlockReason.DAILY_LIMIT, p.blockReason)
        assertFalse(policy(b, at(13), full, bank = 1000).offersBank())
        assertEquals(300, policy(b, at(13), full + entry(LedgerKind.GRANTED, 300, "temp/x", t = at(12, 30))).dailyRemaining)
    }

    @Test
    fun nobodySignedIn() {
        val b = RulesBundle(noChild = ChildRules(segments = listOf(seg(0, 24, Mode.NO_ACCESS, ref = "outside/$day"))), children = bundle(emptyList()).children)
        assertEquals(Verdict.Block(BlockReason.NO_CHILD), policy(b, at(12), child = null).verdict(game))
        val open = b.copy(noChild = b.noChild.copy(settings = mapOf("device.no_child_access" to JsonPrimitive("unrestricted")), software = listOf(Rule(Rule.DENY, entries = listOf(chat)))))
        assertEquals(Verdict.Allow(false), policy(open, at(12), child = null).verdict(game))
        assertTrue(policy(open, at(12), child = null).verdict(chat) is Verdict.Block)
    }

    @Test
    fun temporaryWindowsOutrankAndEnd() {
        val b = bundle(listOf(seg(0, 24, Mode.NO_ACCESS)))
        val t = LocalTempWindow("t1", "kid", Mode.UNLIMITED, startsAt = at(12).toString(), endsAt = at(13).toString())
        assertNull(policy(b, at(12, 30), temp = listOf(t)).blockReason)
        assertEquals(BlockReason.NO_ACCESS, policy(b, at(13), temp = listOf(t)).blockReason)
        assertTrue(policy(b, at(12, 30), temp = listOf(t.copy(mode = Mode.PAUSE))).paused)
        assertEquals(at(12), Timeline.nextChange(b.children[0], at(11), zone, listOf(t)))
        // Once the bundle carries it, the bundle's version counts.
        val carried = bundle(listOf(seg(12, 13, Mode.TIME_LIMITED, 5, ref = "temp/t1")))
        assertEquals(300, policy(carried, at(12, 30), temp = listOf(t)).remainingSeconds)
    }

    @Test
    fun aNewTemporaryWindowReplacesTheOneBeforeForGood() {
        val day = seg(0, 24, Mode.TIME_LIMITED, 60)
        val old = bundle(listOf(seg(9, 18, Mode.NO_ACCESS, ref = "temp/old")))
        val b = old.copy(children = old.children.map { it.copy(week = listOf(day)) })
        val t = LocalTempWindow("new", "kid", Mode.UNLIMITED, startsAt = at(12).toString(), endsAt = at(13).toString())
        fun ref(h: Int, m: Int = 0, bundle: RulesBundle = b) = policy(bundle, at(h, m), temp = listOf(t)).slot!!
        assertEquals("temp/old", ref(11).ref)
        assertEquals("temp/new", ref(12, 30).ref)
        assertEquals(day.windowRef, ref(13).ref)
        assertFalse(ref(13).stale)
        // One started later elsewhere counts at once.
        assertEquals("temp/later", ref(12, 45, bundle(listOf(seg(12, 13, Mode.NO_ACCESS, ref = "temp/later").copy(start = at(12, 40).toString())))).ref)
    }

    /** What is in the bank before [entries]. */
    private fun bankPolicy(entries: List<LedgerEntry>, now: Instant = at(16), daily: Int = 0, before: Long = 2400) =
        policy(bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 60, bank = true)), mapOf("time.daily_limit_minutes" to JsonPrimitive(daily))), now, entries, bank = TimeAccount.bank(entries, before, 0))

    @Test
    fun withdrawnTimeIsPartOfTheTimeLeftUntilItReturns() {
        fun Policy.sums() = listOf(remainingSeconds, bankedSeconds, freeBank, bankAdded, plannedBank)
        val used = listOf(entry(LedgerKind.USED, 1800))
        val out = entry(LedgerKind.WITHDRAWN, 1200)
        assertEquals(listOf<Long?>(1800, 0, 2400, 0, 0), bankPolicy(used).sums())
        assertEquals(listOf<Long?>(3000, 1200, 1200, 1200, 1200), bankPolicy(used + out).sums())
        assertEquals(TimeBar(3000, 4800), TimeBar.of(bankPolicy(used + out)))
        assertEquals(listOf<Long?>(1170, 1170, 1200, 1200, 1170), bankPolicy(listOf(out, entry(LedgerKind.USED, 3630))).sums())
        assertEquals(listOf<Long?>(1800, 0, 2400, 0, 0), bankPolicy(used + out + entry(LedgerKind.RETURNED, 1200, t = at(16))).sums())
        assertEquals(600, bankPolicy(used + out, daily = 40).remainingSeconds, "the day's limit holds")
        // After two hours without use it is in the bank again, before the server notes that and after.
        assertEquals(listOf<Long?>(1200, 1200), bankPolicy(listOf(out), at(17, 59)).run { listOf(plannedBank, freeBank) })
        assertEquals(listOf<Long?>(0, 2400), bankPolicy(listOf(out), at(18, 1)).run { listOf(plannedBank, freeBank) })
        assertEquals(2400, bankPolicy(listOf(out, entry(LedgerKind.RETURNED, 1200, TimeAccount.AUTO, 0, at(18))), at(18, 1), before = 3600).freeBank)
        // The question comes when little is left, and not from a server that can't take note of the answer.
        assertTrue(bankPolicy(listOf(entry(LedgerKind.USED, 3500))).offersBank())
        assertFalse(bankPolicy(used).offersBank())
        val old = seg(15, 20, Mode.TIME_LIMITED, 60, bank = true).copy(windowStart = null, windowEnd = null)
        assertFalse(policy(bundle(listOf(old)), at(16), bank = 2400).usesBank)
        // The server's balance already holds entries up to its seq.
        assertEquals(130, TimeAccount.bank(listOf(entry(LedgerKind.EARNED, 500, seq = 1), entry(LedgerKind.EARNED, 60, seq = 2), entry(LedgerKind.BANK_SPENT, 30, seq = 3)), 100, 1))
    }

    /** How time counts is tested with shared/fixtures/time; here, that the policy finds the windows. */
    @Test
    fun allUseCountsInTheWindow() {
        val a = "a/0/$day"
        val inner = seg(11, 13, Mode.TIME_LIMITED, 90, ref = "b/0/$day")
        val nested = listOf(seg(8, 11, Mode.TIME_LIMITED, 60, ref = a), inner, seg(13, 16, Mode.TIME_LIMITED, 60, ref = a))
        val before = entry(LedgerKind.USED, 2400, a, t = at(9))
        fun left(segments: List<Segment>, e: LedgerEntry, temp: List<LocalTempWindow> = emptyList()): Long? {
            val now = policy(bundle(segments), at(13), listOf(before, e), temp = temp).remainingSeconds
            // Offline for four weeks, the plain week tells the same.
            fun later(t: Instant) = t.atZone(zone).plusWeeks(4).toInstant()
            val b = RulesBundle(children = listOf(ChildRules("kid", week = segments)))
            val es = listOf(before, e).map { x -> x.copy(at = later(x.time!!).toString(), ref = x.ref!!.replace("$day", "${day.plusWeeks(4)}")) }
            val moved = temp.map { it.copy(startsAt = later(it.slot().startsAt).toString(), endsAt = later(it.slot().endsAt).toString()) }
            assertEquals(now, policy(b, later(at(13)), es, temp = moved).remainingSeconds)
            return now
        }
        assertEquals(600, left(nested, entry(LedgerKind.USED, 600, inner.windowRef, t = at(12))))
        assertEquals(0, left(nested, entry(LedgerKind.USED, 3000, inner.windowRef, t = at(12))))
        val free = LocalTempWindow("free", "kid", Mode.UNLIMITED, startsAt = at(11).toString(), endsAt = at(13).toString())
        val day = listOf(seg(8, 16, Mode.TIME_LIMITED, 60, ref = a))
        assertEquals(600, left(day, entry(LedgerKind.USED, 600, free.ref, t = at(12)), listOf(free)))
        assertEquals(Verdict.Allow(true), policy(bundle(day), at(12), temp = listOf(free)).verdict(game), "time in a window without a limit is noted")
        // A window that another replaced here ended then, and use in it still counts.
        val next = LocalTempWindow("next", "kid", Mode.NO_ACCESS, startsAt = at(12).toString(), endsAt = at(13).toString())
        val cut = Timeline.windows(bundle(day).children[0], at(13), zone, listOf(free, next), emptyList()).first { it.ref == free.ref }
        assertEquals(at(12) to true, cut.end to cut.stopped)
    }

    @Test
    fun earningGoesToTheBankUpToTheCap() {
        val e = EarningProfile("e", secondsPerCorrect = 90, maxMinutesPerWindow = 2, minSeconds = 3, skips = 2, skipWindowMinutes = 60)
        val b = bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 10, earn = "e")), earnings = listOf(e))
        val p = policy(b, at(16))
        assertEquals(e, p.earning)
        assertEquals(120, TimeAccount.earnable(p.slot, p.earning, emptyList()))
        assertEquals(30, TimeAccount.earnable(p.slot, p.earning, listOf(entry(LedgerKind.EARNED, 90))))
        val t = at(16)
        assertEquals(90, EarningRules.credit(e, "math", true, t, t.plusSeconds(5), false, 120))
        assertEquals(30, EarningRules.credit(e, "math", true, t, t.plusSeconds(5), false, 30))
        assertEquals(0, EarningRules.credit(e, "math", true, t, t.plusSeconds(1), false, 120))
        assertEquals(0, EarningRules.credit(e, "math", true, t, t.plusSeconds(5), true, 120))
        assertEquals(1, EarningRules.skipsLeft(e, listOf(t, t.minusSeconds(7200)), t.plusSeconds(1)))
        assertEquals(listOf(LedgerKind.EARNED to 90L), TimeAccount.earned(p.slot!!, e, 90))
        val lost = e.copy(bankable = false)
        val now = TimeAccount.earned(p.slot!!, lost, 90).map { (k, s) -> entry(k, s) }
        assertEquals(690, policy(b, at(16), now).remainingSeconds)
        assertEquals(emptyList(), TimeAccount.earned(policy(bundle(listOf(seg(0, 24, Mode.UNLIMITED))), at(9)).slot!!, lost, 90))
    }

    @Test
    fun clickingThroughTakesTheTimeBackAndEndsEarning() {
        val e = EarningProfile("e", maxMinutesPerWindow = 30)
        fun p(entries: List<LedgerEntry>, bank: Long = 0, profile: EarningProfile = e) = policy(bundle(listOf(seg(15, 20, Mode.TIME_LIMITED, 10, earn = "e")), earnings = listOf(profile)), at(16), entries, bank = bank)
        val slot = p(emptyList()).slot!!
        val earned = listOf(entry(LedgerKind.EARNED, 90))
        // No more than the bank still has, and nothing is owed afterwards.
        assertEquals(LedgerKind.REVOKED to 90L, p(earned, 200).revoked(90))
        assertEquals(LedgerKind.REVOKED to 40L, p(earned, 40).revoked(90))
        assertEquals(110, TimeAccount.bank(listOf(entry(LedgerKind.REVOKED, 90)), 200, 0))
        // Even nothing taken back ends earning, but only in this window.
        assertEquals(0, TimeAccount.earnable(slot, e, earned + entry(LedgerKind.REVOKED, 0)))
        assertEquals(1710, TimeAccount.earnable(slot, e, earned + entry(LedgerKind.REVOKED, 90, "s/1/$day")))
        // Time that went straight into the window comes out of the window.
        val lost = e.copy(bankable = false)
        val now = TimeAccount.earned(slot, lost, 90).map { (k, s) -> entry(k, s) }
        val back = p(now, profile = lost).revoked(200)
        assertEquals(LedgerKind.REVOKED_WINDOW to 90L, back)
        assertEquals(600, p(now + entry(back.first, back.second)).remainingSeconds)
        assertEquals(LedgerKind.REVOKED_WINDOW to 20L, p(now + entry(LedgerKind.USED, 670), profile = lost).revoked(90))
    }

    @Test
    fun mixUsesOffsetsAndWeights() {
        val e = EarningProfile("e", games = listOf(WeightedGame("math", 3, 1), WeightedGame("custom:x", 1), WeightedGame("off", 0)))
        val games = EarningMix.games(e, "3") { key, grade -> key != "math" || grade == "4" }
        assertEquals(listOf("math", "custom:x"), games.map { it.key })
        assertEquals("custom:x", EarningMix.pick(games, Random(1), last = "math")!!.key)
        assertEquals("8", EarningMix.level("8", 2))
        assertEquals("JK", EarningMix.level("SK", -2))
        assertNull(EarningMix.pick(emptyList(), Random(1)))
    }

    @Test
    fun choresCallsAndWarnings() {
        val c = Chore("c", "Bed", 600, days = 1, expiresAt = at(18).toString())
        assertTrue(c.dueOn(day.dayOfWeek, at(9)))
        assertFalse(c.dueOn(day.plusDays(1).dayOfWeek, at(9)))
        assertFalse(c.dueOn(day.dayOfWeek, at(18)))
        assertEquals(listOf(5), Policy.warningsCrossed(310, 290))

        val r = ChildRules(
            settings = mapOf("calling.restrict_incoming" to JsonPrimitive(true), "calling.all_calls" to JsonPrimitive("none"), "calling.unknown_calls" to JsonPrimitive("incoming")),
            phones = listOf(Rule(Rule.ALLOW, entries = listOf("+14165550100")), Rule(Rule.DENY, entries = listOf("416 555 0100", "6475550000"))),
        )
        fun ok(rules: ChildRules, n: String?, incoming: Boolean = true, known: Boolean = false, last: Long? = null) = CallPolicy.allows(rules, n, incoming, known, false, last, 10_000_000)
        assertTrue(ok(r, "4165550100"))
        assertFalse(ok(r, "6475550000", known = true))
        assertTrue(ok(r, "6475550000", incoming = false)) // outgoing is not restricted
        assertFalse(ok(r, null))
        assertTrue(ok(r, "9055551234", known = true))
        assertTrue(ok(r, null, last = 9_999_000))
        val all = r.copy(settings = r.settings + ("calling.all_calls" to JsonPrimitive("both")) + ("calling.restrict_outgoing" to JsonPrimitive(true)))
        assertFalse(ok(all, "9055551234", known = true))
        for (n in listOf("911", "112", "+999")) assertTrue(ok(all, n, incoming = false))
    }

    @Test
    fun usageMeterUsesMonotonicTime() {
        val m = UsageMeter()
        m.observe(0, true, "w")
        m.observe(10_500, true, "w")
        m.observe(20_000, false, "w")
        m.observe(30_000, true, "w", screenOn = false)
        m.observe(40_000, true, "w")
        assertEquals(mapOf("w" to 20L), m.drain())
    }
}
