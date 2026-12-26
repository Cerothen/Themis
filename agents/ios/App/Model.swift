import AudioToolbox
import BackgroundTasks
import Bridge
import FamilyControls
import SwiftUI
import UserNotifications

/// Holds the agent and gives it what it needs from the phone.
@MainActor
final class Model: ObservableObject {
    static let shared = Model()

    @Published var address: URL?
    @Published var allowed = false
    @Published var removed = false
    @Published var problem: String?
    @Published private(set) var plan: Plan?

    private(set) var agent: BridgeAgent?
    private let phone = Phone()
    private var ending = UIBackgroundTaskIdentifier.invalid

    private init() {
        UIDevice.current.isBatteryMonitoringEnabled = true
        plan = Store.plan
        look()
        begin()
    }

    private func begin() {
        let folder = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("agent")
        let version = Bundle.main.object(forInfoDictionaryKey: "AgentVersion") as? String ?? "d0"
        var error: NSError?
        agent = BridgeNew(folder.path, version, phone, &error)
        problem = error?.localizedDescription
        agent?.start()
        show("home")
    }

    func show(_ page: String) { address = agent.flatMap { URL(string: $0.url(page)) } }

    /// The app comes to the screen or leaves it.
    func front(_ on: Bool) {
        look()
        if on {
            handOver()
            finish()
            Task { _ = try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) }
        } else {
            // A few seconds more, so that what just happened still reaches the server.
            finish()
            ending = UIApplication.shared.beginBackgroundTask { [weak self] in MainActor.assumeIsolated { self?.finish() } }
            Task { try? await Task.sleep(for: .seconds(20)); finish() }
            schedule()
        }
        agent?.front(on, lang: Locale.preferredLanguages.first ?? "en")
    }

    private func finish() {
        guard ending != .invalid else { return }
        UIApplication.shared.endBackgroundTask(ending)
        ending = .invalid
    }

    /// The system decides when this happens; asking for every 20 minutes often means a few times a day.
    private func schedule() {
        let request = BGAppRefreshTaskRequest(identifier: AgentApp.refresh)
        request.earliestBeginDate = Date(timeIntervalSinceNow: 20 * 60)
        try? BGTaskScheduler.shared.submit(request)
    }

    func wake() async {
        schedule()
        look()
        handOver()
        agent?.sync()
        try? await Task.sleep(for: .seconds(20))
    }

    /// Gives the agent the time that was measured without it, and works out the plan anew.
    private func handOver() {
        guard let agent else { return }
        let used = Store.locked {
            var meter = Store.meter
            defer { Store.meter = meter }
            return meter.take()
        }
        if !used.isEmpty, let json = try? Wire.encoder.encode(used) { try? agent.count(String(decoding: json, as: UTF8.self)) }
        if agent.enrolled() { follow(agent.plan()) }
    }

    func follow(_ json: String) {
        guard let plan = try? Wire.decoder.decode(Plan.self, from: Data(json.utf8)) else { return }
        self.plan = plan
        if allowed { Enforcer.follow(plan) }
    }

    // MARK: - Permission

    /// Whether Screen Time may be used. The child's own approval can be taken back in Settings.
    private func look() {
        let status = AuthorizationCenter.shared.authorizationStatus
        allowed = status != .notDetermined && status != .denied
        phone.note(allowed: allowed)
    }

    /// With Family Sharing a parent approves on the child's account, and only a parent can undo it.
    /// Otherwise whoever holds the device does.
    func ask(asChild: Bool) async throws {
        defer { look() }
        try await AuthorizationCenter.shared.requestAuthorization(for: asChild ? .child : .individual)
        phone.note(asChild: asChild)
        if let plan { Enforcer.follow(plan) }
    }

    /// The device doesn't belong to a server any more.
    func ended() {
        Enforcer.release()
        AuthorizationCenter.shared.revokeAuthorization { _ in }
        (removed, plan, agent) = (true, nil, nil)
    }
}

/// The agent's Host. It is called from any thread, so what only the main thread may read is kept.
final class Phone: NSObject, BridgeHostProtocol, UNUserNotificationCenterDelegate, @unchecked Sendable {
    override init() {
        super.init()
        UNUserNotificationCenter.current().delegate = self
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse) async {
        guard let page = (response.notification.request.content.userInfo["open"] as? String).flatMap(URL.init) else { return }
        await UIApplication.shared.open(page)
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification) async -> UNNotificationPresentationOptions { [.banner, .sound] }

    private let lock = NSLock()
    private var name = "iPhone", version = "", build = 0, allowed = false, battery: Int?
    private var ringing: Task<Void, Never>?

    @MainActor func note(allowed: Bool) {
        let device = UIDevice.current
        lock.withLock {
            self.allowed = allowed
            name = device.name
            version = "\(device.systemName) \(device.systemVersion)"
            build = Int(device.systemVersion.split(separator: ".").first ?? "") ?? 0
            battery = device.batteryLevel >= 0 ? Int(device.batteryLevel * 100) : nil
        }
    }

    func note(asChild: Bool) { UserDefaults.standard.set(asChild, forKey: "asChild") }

    func facts() -> String {
        struct Facts: Encodable { var name, model, version: String; var build: Int; var tier, zone: String; var battery: Int?; var features, missing: [String] }
        var system = utsname()
        uname(&system)
        let model = withUnsafeBytes(of: &system.machine) { String(decoding: $0.prefix { $0 != 0 }, as: UTF8.self) }
        let asChild = UserDefaults.standard.bool(forKey: "asChild")
        let blocking = ["blocking.app_block", "blocking.time_limits", "blocking.app_daily_limit", "integrity.prevent_uninstall"]
        let facts = lock.withLock {
            Facts(name: name, model: model, version: version, build: build, tier: !allowed ? "notify" : asChild ? "device_owner" : "device_admin", zone: TimeZone.current.identifier, battery: battery,
                  features: allowed ? blocking : [], missing: allowed ? [] : blocking)
        }
        return (try? JSONEncoder().encode(facts)).map { String(decoding: $0, as: UTF8.self) } ?? "{}"
    }

    /// This clock goes on while the device sleeps, and nobody can set it.
    func uptime() -> Int64 { Int64(clock_gettime_nsec_np(CLOCK_MONOTONIC_RAW) / 1_000_000) }

    func open(_ page: String?) { Task { @MainActor in Model.shared.show(page ?? "home") } }
    func notify(_ title: String?, body: String?) { Enforcer.say(title ?? "", body ?? "") }
    /// Only a person can install an app. A tap on the notification opens its page in the store.
    func store(_ id: String?, name: String?, note: String?) {
        guard let id, let page = URL(string: "itms-apps://apps.apple.com/app/id\(id)") else { return }
        Enforcer.say(name ?? "", note ?? "", open: page)
    }
    func ahead(_ plan: String?) { Task { @MainActor in Model.shared.follow(plan ?? "") } }
    func ended() { Task { @MainActor in Model.shared.ended() } }

    private let surroundings = Surroundings()
    func around(_ kinds: String?) -> String { surroundings.around(list(kinds)) }
    func search(_ names: String?) -> String { surroundings.search(list(names)) }
    private func list(_ json: String?) -> [String] { (try? JSONDecoder().decode([String].self, from: Data((json ?? "").utf8))) ?? [] }

    /// Only while the app runs: the system lets no app make a sound from the background just so.
    func ring(_ on: Bool) {
        lock.withLock {
            ringing?.cancel()
            ringing = !on ? nil : Task {
                for _ in 0..<30 where !Task.isCancelled {
                    AudioServicesPlayAlertSound(1005)
                    try? await Task.sleep(for: .seconds(2))
                }
            }
        }
    }
}
