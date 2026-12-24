import FamilyControls
import SwiftUI

/// Before anything else: Screen Time has to let this app in.
struct Permission: View {
    @State private var problem = ""
    @State private var busy = false

    var body: some View {
        VStack(spacing: 20) {
            Image("Mark")
            Text("allow_title").font(.title2.bold())
            Text("allow_text").multilineTextAlignment(.center)
            Button("allow_child") { ask(true) }.buttonStyle(.borderedProminent).controlSize(.large)
            Text("allow_child_text").font(.footnote).foregroundStyle(.secondary).multilineTextAlignment(.center)
            Button("allow_here") { ask(false) }.buttonStyle(.bordered).controlSize(.large)
            Text("allow_here_text").font(.footnote).foregroundStyle(.secondary).multilineTextAlignment(.center)
            if !problem.isEmpty { Text(problem).foregroundStyle(.red).multilineTextAlignment(.center) }
        }
        .buttonBorderShape(.roundedRectangle(radius: 10)) // as in the other apps (docs/spec/branding.md)
        .overlay { if busy { ProgressView().controlSize(.large) } }
        .disabled(busy)
        .padding(24)
        .frame(maxWidth: 520)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color("Page"))
    }

    private func ask(_ asChild: Bool) {
        (busy, problem) = (true, "")
        Task {
            do { try await Model.shared.ask(asChild: asChild) } catch { problem = error.localizedDescription }
            busy = false
        }
    }
}

/// A parent says which apps on this device belong to each group of the rules. Behind the PIN: only
/// the parents' page opens it.
struct Choose: View {
    @Environment(\.dismiss) private var dismiss
    @ObservedObject private var model = Model.shared
    @State private var picks = Enforcer.picks
    @State private var group: Plan.Group?
    @State private var selection = FamilyActivitySelection(includeEntireCategory: true)

    var body: some View {
        NavigationStack {
            List {
                Section {
                    ForEach(model.plan?.groups ?? []) { g in
                        Button {
                            selection = picks[g.id] ?? FamilyActivitySelection(includeEntireCategory: true)
                            group = g
                        } label: {
                            LabeledContent(g.name.isEmpty ? g.apps.joined(separator: ", ") : g.name) { Text(count(g)) }
                        }
                    }
                } footer: { Text("groups_text") }
            }
            .overlay { if model.plan?.groups.isEmpty ?? true { ContentUnavailableView("groups_none", systemImage: "square.stack.3d.up.slash") } }
            .navigationTitle("groups")
            .toolbar { Button("done") { dismiss() } }
            .familyActivityPicker(isPresented: Binding(get: { group != nil }, set: { if !$0 { keep() } }), selection: $selection)
        }
    }

    private func count(_ g: Plan.Group) -> String {
        let p = picks[g.id], n = (p?.applicationTokens.count ?? 0) + (p?.webDomainTokens.count ?? 0)
        return n == 0 ? NSLocalizedString("groups_empty", comment: "") : String(n)
    }

    private func keep() {
        if let group { picks[group.id] = selection }
        group = nil
        Enforcer.picks = picks
        if let plan = model.plan { Enforcer.follow(plan) }
    }
}
