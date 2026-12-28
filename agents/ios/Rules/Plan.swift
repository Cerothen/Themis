import Foundation

/// What the rules will say over the next days, as the agent worked it out (agents/windows/core/ahead.go).
/// The extensions work through it while the app doesn't run.
public struct Plan: Codable, Equatable {
    public struct Step: Codable, Equatable {
        public var at: Date
        /// Every app is blocked except the groups in `open`; otherwise only those in `shut` are.
        public var all: Bool
        public var reason: String
        public var rule: String
        public var open: [String]
        public var shut: [String]
        public var ref: String
        public var day: String
        public var left: Int?
        public var dayLeft: Int?
        /// Use has to be noted, also without a limit now; missing in a plan of an app from before 2026-12-28.
        public var counts: Bool?
    }

    /// What time is paid from, in this order: what is left of the window's own, granted time, and
    /// withdrawn banked time. All use counts in every window that covers it.
    public struct Pots: Codable, Equatable {
        public struct Window: Codable, Equatable {
            public var ref: String
            public var start: Date
            public var end: Date
            public var left: Int
        }
        public var windows: [Window]
        public var granted: Int
        /// Without use until then.
        public var grantedEnds: Date
        public var banked: Int
        public var bankedEnds: Date

        /// What is left for a window after some more use; nil when it isn't one of these.
        func left(in ref: String, after used: [Used], at now: Date) -> Int? {
            guard windows.contains(where: { $0.ref == ref }) else { return nil }
            var own = Dictionary(windows.map { ($0.ref, $0.left) }, uniquingKeysWith: { a, _ in a })
            var granted = granted, banked = banked, grantedEnds = grantedEnds, bankedEnds = bankedEnds
            func idle(_ t: Date) {
                if t >= grantedEnds { granted = 0 }
                if t >= bankedEnds { banked = 0 }
            }
            for u in used.sorted(by: { $0.at < $1.at }) {
                let from = u.at.addingTimeInterval(-Double(u.seconds))
                idle(from)
                if let mine = own[u.ref] {
                    var n = u.seconds - min(mine, u.seconds)
                    let given = min(granted, n)
                    granted -= given
                    n -= given
                    banked -= min(banked, n)
                }
                for w in windows {
                    let n = w.ref == u.ref ? u.seconds : Int(min(u.at, w.end).timeIntervalSince(max(from, w.start)))
                    if n > 0 { own[w.ref] = max((own[w.ref] ?? 0) - n, 0) }
                }
                grantedEnds = max(grantedEnds, u.at.addingTimeInterval(30 * 60))
                bankedEnds = max(bankedEnds, u.at.addingTimeInterval(2 * 3600))
            }
            idle(now)
            return (own[ref] ?? 0) + granted + banked
        }
    }

    public struct Group: Codable, Equatable, Identifiable {
        public var id: String
        public var name: String
        public var apps: [String]
        public var left: Int?
        public var limit: Int?
        public var always: Bool
    }

    public var made: Date
    public var released: Bool
    public var child: String
    public var steps: [Step]
    public var groups: [Group]
    public var time: Pots?
    public var blocked: [String]
    public var sites: [String]
    public var keepApps: Bool
    public var reportUsage: Bool

    /// The step at a moment. The last one stays in force when the plan runs out.
    public func step(at now: Date) -> Step? { steps.last { $0.at <= now } ?? steps.first }

    /// The steps still to come.
    public func coming(after now: Date) -> [Step] { steps.filter { $0.at > now } }
}

/// JSON as Go writes and reads it: times with or without fractions of a second.
public enum Wire {
    public static let decoder: JSONDecoder = {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .custom { from in
            let text = try from.singleValueContainer().decode(String.self)
            guard let date = date(text) else {
                throw DecodingError.dataCorrupted(.init(codingPath: from.codingPath, debugDescription: "not a time: \(text)"))
            }
            return date
        }
        return d
    }()

    public static let encoder: JSONEncoder = {
        let e = JSONEncoder()
        e.dateEncodingStrategy = .iso8601
        return e
    }()

    /// Go writes up to nine decimals, which Foundation doesn't read; a second is exact enough here.
    static func date(_ text: String) -> Date? {
        let plain = text.replacingOccurrences(of: #"\.\d+"#, with: "", options: .regularExpression)
        return ISO8601DateFormatter().date(from: plain)
    }
}
