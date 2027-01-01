import SwiftUI

/// Opens Claude Code with a short prompt that points to the full one, which PageDock keeps in a file.
@MainActor enum AgentLink {
    static var claudeCode: URL? {
        let prompt = "Read ~/.pagedock/migrate.md and follow it. It is PageDock's prompt for bringing my existing pages in."
        var terminal = URLComponents(string: "claude-cli://open")!
        terminal.queryItems = [.init(name: "q", value: prompt), .init(name: "cwd", value: NSHomeDirectory())]
        var desktop = URLComponents(string: "claude://code/new")!
        desktop.queryItems = [.init(name: "q", value: prompt), .init(name: "folder", value: NSHomeDirectory())]
        return [terminal.url, desktop.url].compactMap { $0 }.first { NSWorkspace.shared.urlForApplication(toOpen: $0) != nil }
    }
}

/// Lists the artifacts in the Claude desktop app's cache, and imports the ticked ones.
struct CachedArtifactsView: View {
    @Environment(Store.self) private var store
    @Environment(\.dismiss) private var dismiss
    @State private var found: CachedArtifacts?
    @State private var problem = ""
    @State private var picked: Set<String> = []
    @State private var done = 0 // pages handled so far while importing
    @State private var working = false

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Artifacts from the Claude app").font(.system(size: ui(16, 18), weight: .bold))
                Text("These were opened in the Claude desktop app on this Mac. The list can include ones that others shared with you.")
                    .foregroundStyle(Color.dim).fixedSize(horizontal: false, vertical: true)
            }
            list.frame(height: 300).frame(maxWidth: .infinity)
                .background(.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            if !problem.isEmpty, found?.items.isEmpty == false {
                Text(problem).foregroundStyle(Color.bad).fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: 8) {
                if let n = found?.unread, n > 0 {
                    Text("\(n) more couldn't be read.").font(.system(size: ui(11, 12))).foregroundStyle(Color.dim)
                }
                Spacer()
                if working {
                    ProgressView().controlSize(.small)
                    Text("\(done) of \(picked.count)").monospacedDigit().foregroundStyle(Color.dim)
                }
                Button("Cancel") { dismiss() }.buttonStyle(Pill()).keyboardShortcut(.cancelAction)
                Button(picked.isEmpty ? "Import" : "Import \(picked.count)") { bringIn() }
                    .buttonStyle(Pill(primary: true)).keyboardShortcut(.defaultAction).disabled(picked.isEmpty || working)
            }
        }
        .font(.system(size: ui(12, 13))).foregroundStyle(Color.ink)
        .padding(20).frame(width: 480)
        .task { await load() }
    }

    @ViewBuilder private var list: some View {
        if let items = found?.items, !items.isEmpty {
            ScrollView {
                VStack(spacing: 0) {
                    ForEach(items) { item in
                        row(item)
                        Color.line.frame(height: 1)
                    }
                }
            }
        } else if found == nil && problem.isEmpty {
            ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            Text(problem.isEmpty ? "Nothing here yet. Open an artifact in the Claude desktop app, then come back." : problem)
                .foregroundStyle(Color.dim).multilineTextAlignment(.center).padding(24).frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }

    private func row(_ item: CachedArtifacts.Item) -> some View {
        let note = switch item.state {
        case "account": "Its content is on claude.ai. Import it with an agent to keep that too."
        case "incomplete": "Some of its files aren't on this Mac."
        default: ""
        }
        return Toggle(isOn: Binding(get: { picked.contains(item.id) }, set: { if $0 { picked.insert(item.id) } else { picked.remove(item.id) } })) {
            HStack(spacing: 8) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(item.title).fontWeight(.medium).lineLimit(1)
                    Text(item.updated.formatted(date: .abbreviated, time: .shortened) + (note.isEmpty ? "" : " · " + note))
                        .font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).lineLimit(2)
                }
                Spacer(minLength: 0)
                if item.state == "imported" { Badge(text: "In PageDock", color: .good) }
            }
        }
        .toggleStyle(.checkbox).disabled(item.state == "imported")
        .padding(.horizontal, 12).padding(.vertical, 8)
    }

    private func load() async {
        do {
            let list = try await store.cachedArtifacts()
            found = list
            picked = Set(list.items.filter { $0.state == "ready" }.map(\.id))
        } catch {
            problem = error.localizedDescription
        }
    }

    private func bringIn() {
        working = true
        done = 0
        problem = ""
        Task {
            // One at a time, because saving a page's web files can take a while.
            for item in found?.items ?? [] where picked.contains(item.id) {
                if await !store.change("POST", "claude-cache", ["ids": [item.id]]) {
                    problem = store.message ?? ""
                    store.message = nil
                }
                done += 1
            }
            working = false
            if problem.isEmpty { dismiss() } else { await load() }
        }
    }
}
