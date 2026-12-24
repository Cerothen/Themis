import ManagedSettings
import ManagedSettingsUI
import UIKit

/// The words on the page that covers a blocked app.
final class ShieldText: ShieldConfigurationDataSource {
    override func configuration(shielding application: Application) -> ShieldConfiguration { page() }
    override func configuration(shielding application: Application, in category: ActivityCategory) -> ShieldConfiguration { page() }
    override func configuration(shielding webDomain: WebDomain) -> ShieldConfiguration { page() }
    override func configuration(shielding webDomain: WebDomain, in category: ActivityCategory) -> ShieldConfiguration { page() }

    /// The app's accent colour (AccentColor in its assets, which this extension can't read).
    private static let accent = UIColor { $0.userInterfaceStyle == .dark ? UIColor(red: 0x7F / 255, green: 0xBA / 255, blue: 0xB5 / 255, alpha: 1) : UIColor(red: 0x0A / 255, green: 0x6B / 255, blue: 0x63 / 255, alpha: 1) }

    private func page() -> ShieldConfiguration {
        let force = Store.force, known = ["no_child", "outside_windows", "no_access", "time_up", "daily_limit", "always_blocked", "not_in_account"]
        // A group can be shut while the rest is open: its own limit is used up, or a parent turned it off.
        let why = known.contains(force.reason) ? force.reason : "app_limit"
        var text = NSLocalizedString("why_\(why)", comment: "")
        if !force.rule.isEmpty { text += "\n" + String(format: NSLocalizedString("why_rule", comment: ""), force.rule) }
        return ShieldConfiguration(
            backgroundBlurStyle: .systemThickMaterial,
            title: .init(text: NSLocalizedString("not_now", comment: ""), color: .label),
            subtitle: .init(text: text, color: .secondaryLabel),
            primaryButtonLabel: .init(text: NSLocalizedString("ok", comment: ""), color: .white),
            primaryButtonBackgroundColor: UIColor(red: 0x0A / 255, green: 0x6B / 255, blue: 0x63 / 255, alpha: 1),
            secondaryButtonLabel: .init(text: NSLocalizedString("more_time", comment: ""), color: Self.accent)
        )
    }
}
