import XCTest
@testable import AgentRules

final class RulesTests: XCTestCase {
    let start = ISO8601DateFormatter().date(from: "2026-12-22T15:00:00Z")!
    func day(_ d: Date) -> String {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: "America/Toronto")!
        let p = c.dateComponents([.year, .month, .day], from: d)
        return String(format: "%04d-%02d-%02d", p.year!, p.month!, p.day!)
    }

    func step(_ minutes: Double, all: Bool = false, left: Int? = nil, dayLeft: Int? = nil, open: [String] = [], shut: [String] = [], ref: String = "w1") -> Plan.Step {
        let at = start.addingTimeInterval(minutes * 60)
        return .init(at: at, all: all, reason: all ? "no_access" : "", rule: "", open: open, shut: shut, ref: ref, day: day(at), left: left, dayLeft: dayLeft, counts: nil)
    }

    func plan(_ steps: [Plan.Step]) -> Plan {
        Plan(made: start, released: false, child: "kid", steps: steps, groups: [
            .init(id: "phone", name: "Phone", apps: [], left: nil, limit: nil, always: true),
            .init(id: "games", name: "Games", apps: [], left: 600, limit: 1200, always: false),
        ], time: nil, blocked: [], sites: [], keepApps: true, reportUsage: true)
    }

    func force(_ p: Plan, _ m: Meter, _ minutes: Double) -> Force { Force(p, m, at: start.addingTimeInterval(minutes * 60), day: day) }

    /// The JSON is what bridge_test.go sees from the agent, times with nine decimals included.
    func testReadsTheAgentsPlan() throws {
        let json = #"{"made":"2026-12-22T15:00:00.123456789-05:00","released":false,"child":"k","steps":[{"at":"2026-12-22T15:00:00.123456789-05:00","all":true,"reason":"time_up","rule":"Homework","open":["a"],"shut":[],"ref":"w/1/2026-12-22","day":"2026-12-22","left":0,"dayLeft":null}],"groups":[{"id":"a","name":"A","apps":["com.example.A"],"left":null,"limit":null,"always":true}],"blocked":[],"sites":["bad.example"],"keepApps":true,"reportUsage":true}"#
        let p = try Wire.decoder.decode(Plan.self, from: Data(json.utf8))
        XCTAssertEqual(p.made, ISO8601DateFormatter().date(from: "2026-12-22T20:00:00Z"))
        XCTAssertEqual(p.steps[0].left, 0)
        XCTAssertNil(p.steps[0].dayLeft)
        XCTAssertEqual(try Wire.decoder.decode(Plan.self, from: Wire.encoder.encode(p)), p)
    }

    func testStepsFollowEachOther() {
        let p = plan([step(0), step(60, all: true, open: ["phone"]), step(120)])
        XCTAssertFalse(force(p, Meter(), 59).all)
        XCTAssertEqual(force(p, Meter(), 60).open, ["phone"])
        XCTAssertFalse(force(p, Meter(), 5000).all)
        XCTAssertEqual(p.coming(after: start.addingTimeInterval(3600)).count, 1)
        // A clock that was turned back finds the first step, not no rules.
        XCTAssertTrue(force(plan([step(0, all: true)]), Meter(), -500).all)
    }

    func testTimeRunsOut() {
        let p = plan([step(0, left: 600, dayLeft: 3600), step(120)])
        var m = Meter()
        m.begin(p.steps[0], child: "kid", at: start)
        XCTAssertEqual(m.reached(300, group: "", at: start.addingTimeInterval(330)), .counted)
        XCTAssertEqual(force(p, m, 6).left, 300)
        XCTAssertEqual(m.reached(300, group: "", at: start.addingTimeInterval(340)), .old)
        XCTAssertEqual(m.reached(600, group: "", at: start.addingTimeInterval(700)), .counted)
        let f = force(p, m, 12)
        XCTAssertTrue(f.all)
        XCTAssertEqual(f.reason, "time_up")
        XCTAssertEqual(f.open, ["phone"])
        // The next window has its own time.
        XCTAssertFalse(force(p, m, 121).all)
        XCTAssertEqual(m.used, [Used(child: "kid", ref: "w1", group: "", seconds: 300, counted: true, at: start.addingTimeInterval(330)),
                                Used(child: "kid", ref: "w1", group: "", seconds: 300, counted: true, at: start.addingTimeInterval(700))])
        XCTAssertEqual(m.take().count, 2)
        XCTAssertTrue(m.used.isEmpty)
    }

    /// The whole of it is in shared/fixtures/time, for the agent. This is what the app misses while it is closed.
    func testUseCountsInEveryWindowThatCoversIt() {
        let t = { (m: Double) in self.start.addingTimeInterval(m * 60) }
        var p = plan([step(0, left: 1200, ref: "b"), step(60, left: 3000, ref: "a")])
        p.time = .init(windows: [.init(ref: "a", start: t(-120), end: t(300), left: 1800), .init(ref: "b", start: t(0), end: t(60), left: 600)],
                       granted: 0, grantedEnds: t(0), banked: 600, bankedEnds: t(100))
        func used(_ minutes: Int, _ until: Double, _ ref: String) -> Used { Used(child: "kid", ref: ref, group: "", seconds: minutes * 60, counted: true, at: t(until)) }
        var m = Meter()
        m.used = [used(15, 20, "b")]
        XCTAssertEqual(force(p, m, 20).left, 300) // of the banked time
        XCTAssertEqual(force(p, m, 60).left, 900 + 300)
        XCTAssertEqual(force(p, m, 139).left, 900 + 300)
        XCTAssertEqual(force(p, m, 140).left, 900) // returned after two hours
        m.used.append(used(20, 80, "a"))
        XCTAssertTrue(force(p, m, 80).all)
        // Time in a window without a limit is noted too.
        var free = step(0)
        free.counts = true
        m.begin(free, child: "kid", at: start)
        XCTAssertTrue(m.watch!.counted)
    }

    func testTheDaysLimitComesFirst() {
        let p = plan([step(0, left: 3600, dayLeft: 60)])
        var m = Meter()
        m.begin(p.steps[0], child: "kid", at: start)
        _ = m.reached(60, group: "", at: start.addingTimeInterval(70))
        XCTAssertEqual(force(p, m, 2).reason, "daily_limit")
        // It isn't somebody else's time.
        m.used[0].child = "sister"
        XCTAssertFalse(force(p, m, 2).all)
    }

    func testAGroupsOwnLimitStartsAnewEachDay() {
        let p = plan([step(0)])
        var m = Meter()
        m.begin(p.steps[0], child: "kid", at: start)
        _ = m.reached(600, group: "games", at: start.addingTimeInterval(650))
        XCTAssertEqual(force(p, m, 11).shut, ["games"])
        XCTAssertFalse(force(p, m, 11).all)
        XCTAssertEqual(force(p, m, 24 * 60).shut, [])
        XCTAssertEqual(Force.limits(p, m, at: start.addingTimeInterval(24 * 3600), day: day), ["games": 1200])
        XCTAssertFalse(m.used[0].counted)
    }

    /// iOS 26 sometimes tells of a mark the moment it is watched.
    func testMarksThatComeTooSoonDontCount() {
        var m = Meter()
        XCTAssertEqual(m.reached(60, group: "", at: start), .old)
        m.begin(step(0, left: 600), child: "kid", at: start)
        XCTAssertEqual(m.reached(600, group: "", at: start.addingTimeInterval(2)), .tooSoon)
        XCTAssertTrue(m.used.isEmpty)
    }

    func testMarks() {
        XCTAssertEqual(Marks.with(left: 90), [30, 60, 90])
        XCTAssertEqual(Marks.with(left: 0), [])
        let long = Marks.with(left: 5 * 3600)
        XCTAssertLessThan(long.count, 70)
        XCTAssertEqual(long.last, 5 * 3600)
        XCTAssertTrue(long.contains(5 * 3600 - 300))
        XCTAssertEqual(Marks.with(left: nil).count, 96)
        XCTAssertEqual(Marks.warning(left: 300), 5)
        XCTAssertNil(Marks.warning(left: 301))
    }

    func testReleasedMeansNothing() {
        var p = plan([step(0, all: true)])
        p.released = true
        XCTAssertEqual(force(p, Meter(), 1), .nothing)
    }
}
