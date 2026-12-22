import Foundation

/// What the app and its extensions share: small files in the app group's folder.
enum Store {
    /// Set by project.yml, so that a build under another name has its own.
    static let group = Bundle.main.object(forInfoDictionaryKey: "AppGroup") as? String ?? ""
    static let folder = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: group) ?? FileManager.default.temporaryDirectory

    static func read<T: Decodable>(_ type: T.Type, _ name: String) -> T? {
        (try? Data(contentsOf: folder.appendingPathComponent(name))).flatMap { try? Wire.decoder.decode(type, from: $0) }
    }

    /// Readable once the device was unlocked after a restart, because the extensions run behind the lock screen.
    static func write<T: Encodable>(_ value: T, _ name: String) {
        guard let data = try? Wire.encoder.encode(value) else { return }
        try? data.write(to: folder.appendingPathComponent(name), options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }

    static func remove(_ name: String) { try? FileManager.default.removeItem(at: folder.appendingPathComponent(name)) }

    /// The app and an extension can run at the same moment; one waits for the other.
    static func locked<T>(_ work: () throws -> T) rethrows -> T {
        let file = open(folder.appendingPathComponent("lock").path, O_CREAT | O_RDWR, 0o600)
        if file >= 0 { flock(file, LOCK_EX) }
        defer { if file >= 0 { flock(file, LOCK_UN); close(file) } }
        return try work()
    }

    static var plan: Plan? {
        get { read(Plan.self, "plan.json") }
        set { if let newValue { write(newValue, "plan.json") } else { remove("plan.json") } }
    }
    static var meter: Meter {
        get { read(Meter.self, "meter.json") ?? Meter() }
        set { write(newValue, "meter.json") }
    }
    /// What the shield says.
    static var force: Force {
        get { read(Force.self, "force.json") ?? .nothing }
        set { write(newValue, "force.json") }
    }
}

/// The day as the agent names it, by the device's clock and time zone.
func day(_ date: Date) -> String {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = .current
    let p = calendar.dateComponents([.year, .month, .day], from: date)
    return String(format: "%04d-%02d-%02d", p.year ?? 0, p.month ?? 0, p.day ?? 0)
}
