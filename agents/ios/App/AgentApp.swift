import BackgroundTasks
import SwiftUI

@main
struct AgentApp: App {
    @Environment(\.scenePhase) private var phase
    @StateObject private var model = Model.shared
    @State private var settingUp = false

    /// Also in Info.plist (project.yml).
    static let refresh = "\(Bundle.main.bundleIdentifier ?? "").refresh"

    var body: some Scene {
        WindowGroup {
            Group {
                if let problem = model.problem {
                    ContentUnavailableView(problem, systemImage: "exclamationmark.triangle")
                } else if model.removed {
                    ContentUnavailableView("removed", systemImage: "checkmark.circle", description: Text("removed_text"))
                } else if !model.allowed {
                    Permission()
                } else {
                    Pages(address: model.address, onSetup: { settingUp = true }).ignoresSafeArea(.container, edges: .bottom)
                }
            }
            .sheet(isPresented: $settingUp) { Choose() }
        }
        .onChange(of: phase, initial: true) { _, now in
            switch now {
            case .active: model.front(true)
            case .background: model.front(false)
            default: break
            }
        }
        .backgroundTask(.appRefresh(Self.refresh)) { await Model.shared.wake() }
    }
}
