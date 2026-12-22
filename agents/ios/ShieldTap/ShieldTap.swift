import Foundation
import ManagedSettings

/// What the two buttons on that page do: close the app, or go where a child earns or asks for time.
final class ShieldTap: ShieldActionDelegate {
    override func handle(action: ShieldAction, for application: ApplicationToken, completionHandler: @escaping (ShieldActionResponse) -> Void) { completionHandler(answer(action)) }
    override func handle(action: ShieldAction, for webDomain: WebDomainToken, completionHandler: @escaping (ShieldActionResponse) -> Void) { completionHandler(answer(action)) }
    override func handle(action: ShieldAction, for category: ActivityCategoryToken, completionHandler: @escaping (ShieldActionResponse) -> Void) { completionHandler(answer(action)) }

    private func answer(_ action: ShieldAction) -> ShieldActionResponse {
        guard action == .secondaryButtonPressed else { return .close }
        if #available(iOS 26.5, *) { return .openParentalControlsApp }
        // Before, a shield couldn't open an app. A notification can.
        Enforcer.say(NSLocalizedString("more_time", comment: ""), NSLocalizedString("tap_here", comment: ""))
        return .none
    }
}
