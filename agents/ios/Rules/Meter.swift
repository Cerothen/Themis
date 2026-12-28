import Foundation

/// Time that was used while the app didn't run (core.Used).
public struct Used: Codable, Equatable {
    public var child: String
    public var ref: String
    /// Of a group with its own limit; empty for the whole device.
    public var group: String
    public var seconds: Int
    public var counted: Bool
    /// When it ended.
    public var at: Date
}

/// Counts time from what the system tells: that some use has gone past a mark since watching began.
/// It never says more, so the marks are close together where it matters.
public struct Meter: Codable, Equatable {
    /// What is being watched now. A new watch counts from zero.
    public struct Watch: Codable, Equatable {
        public var began: Date
        public var child: String
        public var ref: String
        public var day: String
        public var counted: Bool
        /// The highest mark passed, in seconds, by group; "" is the whole device.
        public var passed: [String: Int]
    }

    public enum Mark: Equatable {
        case counted
        /// The system said it sooner than so much time can have passed. iOS 26 does that at times.
        case tooSoon
        case old
    }

    /// Measured, and not handed to the agent yet.
    public var used: [Used] = []
    public var watch: Watch?

    public init() {}

    public mutating func begin(_ step: Plan.Step, child: String, at now: Date) {
        watch = Watch(began: now, child: child, ref: step.ref, day: step.day, counted: step.counts ?? (step.left != nil || step.dayLeft != nil), passed: [:])
    }

    /// Notes that use of a group, or of the device, reached a mark.
    public mutating func reached(_ mark: Int, group: String, at now: Date) -> Mark {
        guard var w = watch else { return .old }
        // A little slack: the system rounds.
        if now.timeIntervalSince(w.began) + 20 < Double(mark) { return .tooSoon }
        let before = w.passed[group] ?? 0
        guard mark > before else { return .old }
        w.passed[group] = mark
        watch = w
        if let i = used.lastIndex(where: { $0.child == w.child && $0.ref == w.ref && $0.group == group && $0.counted == w.counted && $0.seconds < 300 && now.timeIntervalSince($0.at) < 300 && now >= $0.at }) {
            used[i].seconds += mark - before
            used[i].at = now
        } else {
            used.append(Used(child: w.child, ref: w.ref, group: group, seconds: mark - before, counted: w.counted, at: now))
        }
        return .counted
    }

    /// Everything measured so far, to hand over.
    public mutating func take() -> [Used] {
        defer { used = [] }
        return used
    }

    func seconds(_ fits: (Used) -> Bool) -> Int { used.filter(fits).reduce(0) { $0 + $1.seconds } }
}

/// What is in force at one moment.
public struct Force: Codable, Equatable {
    public var all: Bool
    public var reason: String
    public var rule: String
    public var open: [String]
    public var shut: [String]
    /// Seconds of use left now; nil without a limit.
    public var left: Int?

    public static let nothing = Force(all: false, reason: "", rule: "", open: [], shut: [], left: nil)

    /// Works it out from the plan and what was measured since it was made.
    public init(_ plan: Plan, _ meter: Meter, at now: Date, day: (Date) -> String) {
        guard !plan.released, let step = plan.step(at: now) else { self = .nothing; return }
        self.init(all: step.all, reason: step.reason, rule: step.rule, open: step.open, shut: step.shut, left: nil)
        let today = day(now), mine = meter.used.filter { $0.child == plan.child }
        let since = mine.filter { $0.group.isEmpty && $0.counted }
        let window = step.left.map { plan.time?.left(in: step.ref, after: since, at: now) ?? $0 - since.filter { $0.ref == step.ref }.reduce(0) { $0 + $1.seconds } }
        let daily = step.dayLeft.map { $0 - since.filter { day($0.at) == today }.reduce(0) { $0 + $1.seconds } }
        left = [window, daily].compactMap { $0 }.min().map { max($0, 0) }
        if !all, left == 0 {
            all = true
            reason = daily.map { $0 <= 0 } == true ? "daily_limit" : "time_up"
            open = plan.groups.filter { $0.always && !step.shut.contains($0.id) }.map(\.id)
            shut = []
        }
        for g in plan.groups {
            guard let n = Force.left(of: g, plan, mine, today: today, day: day), n <= 0 else { continue }
            if all { open.removeAll { $0 == g.id } } else if !shut.contains(g.id) { shut.append(g.id) }
        }
    }

    init(all: Bool, reason: String, rule: String, open: [String], shut: [String], left: Int?) {
        (self.all, self.reason, self.rule, self.open, self.shut, self.left) = (all, reason, rule, open, shut, left)
    }

    /// What is left today of a group's own limit. A day after the plan was made starts with all of it.
    static func left(of g: Plan.Group, _ plan: Plan, _ used: [Used], today: String, day: (Date) -> String) -> Int? {
        guard let start = day(plan.made) == today ? g.left : g.limit else { return nil }
        return start - used.filter { $0.group == g.id && day($0.at) == today }.reduce(0) { $0 + $1.seconds }
    }

    /// What is left of each group's own limit now.
    public static func limits(_ plan: Plan, _ meter: Meter, at now: Date, day: (Date) -> String) -> [String: Int] {
        var out: [String: Int] = [:]
        let mine = meter.used.filter { $0.child == plan.child }
        for g in plan.groups { if let n = left(of: g, plan, mine, today: day(now), day: day) { out[g.id] = max(n, 0) } }
        return out
    }
}

/// Where to ask the system to tell us.
public enum Marks {
    /// Seconds of use after which to be told: every minute while little is left, and at the very end.
    public static func with(left: Int?) -> [Int] {
        guard let left else { return Array(stride(from: 300, through: 8 * 3600, by: 300)) }
        guard left > 0 else { return [] }
        let step = max(60, (left / 60 + 59) / 60 * 60)
        var out = Set(stride(from: step, to: left, by: step))
        for before in [600, 300, 60] where left > before { out.insert(left - before) }
        out.insert(left)
        return out.sorted()
    }

    /// The minutes left at which the child is told, when this mark is one of those moments.
    public static func warning(left: Int?) -> Int? { [600: 10, 300: 5, 60: 1][left ?? -1] }
}
