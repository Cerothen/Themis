import DeviceActivity
import FamilyControls
import Foundation
import ManagedSettings
import UserNotifications

/// Puts the plan in force with Apple's Screen Time, from the app and from the monitor alike.
///
/// Apple shows no app which apps are installed: a parent picks the members of a group on the device,
/// and what the app gets are tokens that mean nothing elsewhere. Only an app that is blocked for good
/// can also be named by its bundle id.
enum Enforcer {
    static let store = ManagedSettingsStore()
    static let center = DeviceActivityCenter()
    /// More aren't accepted by the system.
    private static let most = 50
    private static let using = DeviceActivityName("use")
    /// The system refuses shorter ones.
    private static let shortest: TimeInterval = 16 * 60

    /// The apps a parent picked for each group on this device.
    static var picks: [String: FamilyActivitySelection] {
        get { Store.read([String: FamilyActivitySelection].self, "picks.json") ?? [:] }
        set { Store.write(newValue, "picks.json") }
    }

    /// A new plan, or time was handed to the agent: everything is set up afresh.
    static func follow(_ plan: Plan, at now: Date = Date()) {
        Store.locked {
            Store.plan = plan
            var meter = Store.meter
            apply(plan, meter, at: now)
            watch(plan, &meter, at: now)
            Store.meter = meter
        }
    }

    /// The moment came at which a step begins, or a long watch ran out.
    static func turn(at now: Date = Date()) {
        guard let plan = Store.plan else { return }
        Store.locked {
            var meter = Store.meter
            apply(plan, meter, at: now)
            count(plan, &meter, at: now)
            Store.meter = meter
        }
    }

    /// The system tells that use went past a mark.
    static func reached(_ event: DeviceActivityEvent.Name, at now: Date = Date()) {
        guard let plan = Store.plan, let (group, seconds) = mark(event) else { return }
        Store.locked {
            var meter = Store.meter
            let before = Force(plan, meter, at: now, day: day).left
            switch meter.reached(seconds, group: group, at: now) {
            case .old: return
            case .tooSoon: count(plan, &meter, at: now)
            case .counted:
                let force = apply(plan, meter, at: now)
                if group.isEmpty, force.left != before { warn(force) }
            }
            Store.meter = meter
        }
    }

    /// Nothing is restricted any more.
    static func release() {
        Store.locked {
            center.stopMonitoring()
            store.clearAllSettings()
            for name in ["plan.json", "meter.json", "force.json"] { Store.remove(name) }
        }
    }

    // MARK: - What is blocked

    @discardableResult
    private static func apply(_ plan: Plan, _ meter: Meter, at now: Date) -> Force {
        let force = Force(plan, meter, at: now, day: day)
        Store.force = force
        guard !plan.released else { store.clearAllSettings(); return force }
        let picks = self.picks
        func tokens(_ groups: [String]) -> FamilyActivitySelection {
            groups.compactMap { picks[$0] }.reduce(into: FamilyActivitySelection()) { all, one in
                all.applicationTokens.formUnion(one.applicationTokens)
                all.categoryTokens.formUnion(one.categoryTokens)
                all.webDomainTokens.formUnion(one.webDomainTokens)
            }
        }
        if force.all {
            // A picked category can't be left out, only its apps, which the picker lists one by one.
            let open = tokens(force.open)
            store.shield.applications = nil
            store.shield.applicationCategories = .all(except: open.applicationTokens)
            store.shield.webDomains = nil
            store.shield.webDomainCategories = .all(except: open.webDomainTokens)
        } else {
            let shut = tokens(force.shut)
            store.shield.applications = shut.applicationTokens.isEmpty ? nil : shut.applicationTokens
            store.shield.applicationCategories = shut.categoryTokens.isEmpty ? nil : .specific(shut.categoryTokens)
            store.shield.webDomains = shut.webDomainTokens.isEmpty ? nil : shut.webDomainTokens
            store.shield.webDomainCategories = shut.categoryTokens.isEmpty ? nil : .specific(shut.categoryTokens)
        }
        // Apps that are off by their bundle id disappear from the Home Screen until the rule ends.
        let names = Set(plan.blocked + plan.groups.filter { force.shut.contains($0.id) && $0.limit == nil }.flatMap(\.apps))
        store.application.blockedApplications = names.isEmpty ? nil : Set(names.sorted().prefix(most).map { Application(bundleIdentifier: $0) })
        store.webContent.blockedByFilter = plan.sites.isEmpty ? nil : .specific(Set(plan.sites.prefix(most).map { WebDomain(domain: $0) }))
        store.application.denyAppRemoval = plan.keepApps ? true : nil
        // Turning the clock would turn the rules.
        store.dateAndTime.requireAutomaticDateAndTime = true
        return force
    }

    private static func warn(_ force: Force) {
        guard !force.all, let minutes = Marks.warning(left: force.left) else { return }
        say(String(format: NSLocalizedString("min_left", comment: ""), minutes), "")
    }

    static func say(_ title: String, _ body: String, open page: URL? = nil) {
        let note = UNMutableNotificationContent()
        (note.title, note.body, note.sound) = (title, body, .default)
        if let page { note.userInfo["open"] = page.absoluteString }
        UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: UUID().uuidString, content: note, trigger: nil))
    }

    // MARK: - When the system calls

    /// One activity starts with each step to come; one more counts use until then.
    private static func watch(_ plan: Plan, _ meter: inout Meter, at now: Date) {
        center.stopMonitoring()
        for (i, step) in plan.coming(after: now).enumerated() {
            begin(DeviceActivityName("step.\(i)"), from: step.at, until: step.at + shortest, [:])
        }
        count(plan, &meter, at: now)
    }

    private static func count(_ plan: Plan, _ meter: inout Meter, at now: Date) {
        center.stopMonitoring([using])
        meter.watch = nil
        let force = Force(plan, meter, at: now, day: day)
        guard !plan.released, !force.all, !plan.child.isEmpty, let step = plan.step(at: now) else { return }
        var events: [DeviceActivityEvent.Name: DeviceActivityEvent] = [:]
        if plan.reportUsage || force.left != nil {
            for s in Marks.with(left: force.left) { events[name("", s)] = DeviceActivityEvent(threshold: DateComponents(second: s)) }
        }
        let picks = self.picks
        for (id, left) in Force.limits(plan, meter, at: now, day: day) {
            guard let apps = picks[id], left > 0 else { continue }
            for s in Marks.with(left: left) {
                events[name(id, s)] = DeviceActivityEvent(applications: apps.applicationTokens, categories: apps.categoryTokens, webDomains: apps.webDomainTokens, threshold: DateComponents(second: s))
            }
        }
        guard !events.isEmpty else { return }
        meter.begin(step, child: plan.child, at: now)
        let next = plan.coming(after: now).first?.at ?? now + 20 * 3600
        begin(using, from: now, until: max(min(next, now + 20 * 3600), now + shortest), events)
    }

    private static func begin(_ name: DeviceActivityName, from: Date, until: Date, _ events: [DeviceActivityEvent.Name: DeviceActivityEvent]) {
        let parts: Set<Calendar.Component> = [.year, .month, .day, .hour, .minute, .second]
        let calendar = Calendar.current
        do {
            try center.startMonitoring(name, during: DeviceActivitySchedule(intervalStart: calendar.dateComponents(parts, from: from), intervalEnd: calendar.dateComponents(parts, from: until), repeats: false), events: events)
        } catch {
            NSLog("monitoring %@ failed: %@", name.rawValue, String(describing: error))
        }
    }

    private static func name(_ group: String, _ seconds: Int) -> DeviceActivityEvent.Name { .init("\(seconds).\(group)") }

    private static func mark(_ event: DeviceActivityEvent.Name) -> (String, Int)? {
        let parts = event.rawValue.split(separator: ".", maxSplits: 1, omittingEmptySubsequences: false)
        guard parts.count == 2, let seconds = Int(parts[0]) else { return nil }
        return (String(parts[1]), seconds)
    }
}
