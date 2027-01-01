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

/// Lists the artifacts in the Claude desktop app's cache, and imports the ticked ones. It opens below the Import row.
struct CachedArtifactsView: View {
    /// Closes the list. True once the ticked pages are imported.
    var close: (Bool) -> Void

    /// Outlives the view, so that an import can finish after the window closes.
    private final class Run { var stopped = false, closed = false }

    @Environment(Store.self) private var store
    @State private var found: CachedArtifacts?
    @State private var problem = ""
    @State private var picked: Set<String> = []
    @State private var offered: Set<String> = [] // ticked once already, so unticking holds
    @State private var slow = false
    @State private var run: Run?
    @State private var done = 0 // pages handled so far while importing
    @State private var total = 0

    private var working: Bool { run != nil }
    private var looking: Bool { found?.done != true && problem.isEmpty }

    var body: some View {
        let rows = found?.rows ?? []
        VStack(alignment: .leading, spacing: 8) {
            Color.line.frame(height: 1)
            Text("Opened in the Claude app on this Mac. For your whole account, use Claude Code.")
                .font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).lineLimit(1).minimumScaleFactor(0.9)
            if !rows.isEmpty {
                // Half a row at the end shows that there is more.
                let height = ui(24, 29)
                ScrollView {
                    VStack(spacing: 0) { ForEach(rows) { row($0).frame(height: height) } }
                }
                .frame(height: height * min(CGFloat(rows.count), 7.5))
            }
            if let text = notice(empty: rows.isEmpty) {
                Text(text).foregroundStyle(problem.isEmpty ? Color.dim : .bad).fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: 8) {
                status.foregroundStyle(Color.dim).monospacedDigit().lineLimit(1)
                Spacer(minLength: 0)
                Button(working ? "Stop" : "Cancel") { if let run { run.stopped = true } else { close(false) } }
                    .keyboardShortcut(.cancelAction)
                Button(picked.isEmpty ? "Import" : "Import \(picked.count)") { bringIn() }
                    .buttonStyle(Pill(primary: true, small: true)).keyboardShortcut(.defaultAction).disabled(picked.isEmpty || working || looking)
            }
        }
        .padding(.horizontal, 10).padding(.bottom, 10)
        .task { await load() }
        .onDisappear { run?.closed = true }
    }

    private func notice(empty: Bool) -> String? {
        if !problem.isEmpty { return problem }
        if looking {
            return slow && (found?.checked ?? 0) == 0
                ? "This is taking long. macOS may be asking whether PageDock can read Claude's files. Look for its window and choose Allow." : nil
        }
        return empty ? "Nothing here yet. Open an artifact in the Claude desktop app, then come back." : nil
    }

    @ViewBuilder private var status: some View {
        if working {
            ProgressView().controlSize(.small)
            Text("Imported \(done) of \(total)")
        } else if looking {
            ProgressView().controlSize(.small)
            if let f = found, f.total > 0 {
                Text("Checked \(f.checked.formatted()) of \(f.total.formatted()) files")
            } else {
                Text("Looking through Claude's files…")
            }
        } else if let n = found?.unread, n > 0 {
            Text("\(n) more couldn't be read.")
        }
    }

    private func row(_ row: CachedArtifacts.Row) -> some View {
        let left = row.left
        let year = Calendar.current.isDate(row.items[0].updated, equalTo: .now, toGranularity: .year)
        let day = Date.FormatStyle.dateTime.day().month(.abbreviated)
        return Toggle(sources: (left.isEmpty ? row.items : left).map(ticked), isOn: \.self) {
            HStack(spacing: 8) {
                Text(row.title).fontWeight(.medium).lineLimit(1).truncationMode(.tail)
                if row.boards { Text("\(row.items.count) boards").foregroundStyle(Color.dim).fixedSize() }
                Spacer(minLength: 0)
                if left.isEmpty {
                    Badge(text: "In PageDock", color: .good)
                } else if left.contains(where: { $0.state == "account" }) {
                    Badge(text: "Needs an agent").help("Its content is on claude.ai. Use Claude Code or Copy Prompt to bring it in.")
                } else if !looking, left.contains(where: { $0.state == "incomplete" }) {
                    Badge(text: "Files missing", color: .bad).help("The Claude app didn't keep some of its files. Open it there again, or use Claude Code.")
                }
                Text(row.items[0].updated.formatted(year ? day : day.year())).foregroundStyle(Color.dim).monospacedDigit().fixedSize()
            }
            .font(.system(size: ui(12, 13)))
        }
        .toggleStyle(.checkbox).disabled(left.isEmpty || working)
        .help(row.boards ? row.items.map(\.title).joined(separator: "\n") : row.title)
    }

    private func ticked(_ item: CachedArtifacts.Item) -> Binding<Bool> {
        Binding(get: { picked.contains(item.id) }, set: { if $0 { picked.insert(item.id) } else { picked.remove(item.id) } })
    }

    private func load() async {
        found?.done = false
        slow = false
        problem = ""
        let timer = Task { try await Task.sleep(for: .seconds(5)); slow = true }
        defer { timer.cancel() }
        do {
            try await store.cachedArtifacts { list in
                found = list
                let ready = Set(list.items.filter { $0.state == "ready" }.map(\.id))
                picked.formUnion(ready.subtracting(offered))
                offered.formUnion(ready)
                if list.done { picked.formIntersection(list.items.filter { $0.state != "imported" }.map(\.id)) }
                if !list.error.isEmpty { problem = list.error }
            }
            if found?.done != true, !Task.isCancelled { problem = "The search stopped early. Close this list and try again." }
        } catch {
            if !Task.isCancelled { problem = error.localizedDescription }
        }
    }

    private func bringIn() {
        let run = Run(), ids = (found?.items ?? []).map(\.id).filter(picked.contains)
        self.run = run
        done = 0
        total = ids.count
        problem = ""
        Task {
            var failed = ""
            // One at a time, because saving a page's web files can take a while.
            for id in ids where !run.stopped {
                if await store.change("POST", "claude-cache", ["ids": [id]]) {
                    picked.remove(id)
                } else {
                    failed = store.message ?? ""
                    store.message = nil
                }
                done += 1
            }
            self.run = nil
            if run.closed {
                if !failed.isEmpty { store.message = failed }
            } else if failed.isEmpty, !run.stopped {
                close(true)
            } else {
                await load()
                if problem.isEmpty { problem = failed }
            }
        }
    }
}
