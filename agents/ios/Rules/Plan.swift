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
