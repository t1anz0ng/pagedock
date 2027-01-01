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

/// How far importing from the Claude app is. The view around the list needs to know, for its own buttons.
enum ImportStage {
    case closed, choosing, copying, finished
    /// The list's buttons are in use, so Return belongs to them.
    var active: Bool { self == .choosing || self == .copying }
}

/// Lists the artifacts in the Claude desktop app's cache, and imports the ticked ones. It opens below the Import row.
struct CachedArtifactsView: View {
    @Binding var stage: ImportStage

    /// Outlives the view, so that an import can go on after the window closes.
    private final class Run { var stopped = false, gone = false }

    @Environment(Store.self) private var store
    @State private var found: CachedArtifacts?
    @State private var problem = "" // with the search
    @State private var failure = "" // with the last import
    @State private var attempt = 0 // at searching
    @State private var picked: Set<String> = []
    @State private var offered: Set<String> = [] // ticked once already, so unticking holds
    @State private var opened: Set<String> = [] // designs that show their boards
    @State private var slow = false
    @State private var run: Run?
    @State private var done = 0 // pages handled so far while importing
    @State private var total = 0

    private var looking: Bool { found?.done != true && problem.isEmpty }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Color.line.frame(height: 1)
            if stage == .finished { summary } else { results }
        }
        .padding(.horizontal, 10).padding(.bottom, 10)
        .task(id: attempt) { await load() }
        .onDisappear {
            run?.gone = true
            if stage == .closed { run?.stopped = true }
        }
    }

    private var summary: some View {
        HStack(spacing: 6) {
            Image(systemName: "checkmark.circle.fill").foregroundStyle(Color.good).accessibilityHidden(true)
            Text("Import complete").fontWeight(.medium)
            Text("Imported \(total) page\(total == 1 ? "" : "s") to Inbox.").foregroundStyle(Color.dim)
            Spacer(minLength: 0)
            Button("Close") { stage = .closed }.keyboardShortcut(.cancelAction)
        }
        .lineLimit(1)
    }

    @ViewBuilder private var results: some View {
        let rows = found?.rows ?? []
        Text("Opened in the Claude app on this Mac. For your whole account, use Claude Code.")
            .font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).lineLimit(1).minimumScaleFactor(0.9)
        if !rows.isEmpty {
            let height = ui(24, 29)
            let lines = rows.count + rows.filter { opened.contains($0.id) }.map(\.items.count).reduce(0, +)
            ScrollView {
                VStack(spacing: 0) {
                    ForEach(rows) { row in
                        if row.boards { design(row).frame(height: height) } else { page(row.items[0]).frame(height: height) }
                        if row.boards, opened.contains(row.id) {
                            ForEach(row.items) { page($0, in: row).padding(.leading, 40).frame(height: height) }
                        }
                    }
                }
            }
            .frame(height: min(height * CGFloat(lines), ui(210, 230)))
        }
        ForEach([failure, problem, note(empty: rows.isEmpty)].filter { !$0.isEmpty }, id: \.self) { text in
            Text(text).foregroundStyle(text == failure || text == problem ? Color.bad : .dim).fixedSize(horizontal: false, vertical: true)
        }
        HStack(spacing: 8) {
            status.foregroundStyle(Color.dim).monospacedDigit().lineLimit(1)
            Spacer(minLength: 0)
            Button("Cancel") { stage = .closed }.keyboardShortcut(.cancelAction)
            if !looking, rows.isEmpty || !problem.isEmpty { Button("Try again") { attempt += 1 } }
            if !rows.isEmpty || looking {
                Button(run != nil ? "Importing…" : picked.isEmpty ? "Import" : "Import \(picked.count)") { bringIn() }
                    .buttonStyle(Pill(primary: true, small: true)).keyboardShortcut(.defaultAction).disabled(picked.isEmpty || run != nil || looking)
            }
        }
    }

    private func note(empty: Bool) -> String {
        if looking {
            return slow && (found?.checked ?? 0) == 0 ? "macOS may be asking for access to Claude's files. Look for its window and choose Allow." : ""
        }
        return empty && problem.isEmpty ? "Nothing here yet. Open an artifact in the Claude desktop app, then try again." : ""
    }

    @ViewBuilder private var status: some View {
        if run != nil {
            ProgressView().controlSize(.small)
            Text("Importing \(min(done + 1, total)) of \(total). Cancel keeps finished pages.")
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

    /// One checkbox for all boards of a design. Its title shows them.
    private func design(_ row: CachedArtifacts.Row) -> some View {
        let left = row.left, open = opened.contains(row.id)
        return HStack(spacing: 6) {
            Toggle(sources: (left.isEmpty ? row.items : left).map(ticked), isOn: \.self) { Text(row.title) }
                .labelsHidden().toggleStyle(.checkbox).disabled(left.isEmpty || looking || run != nil)
            Button { if open { opened.remove(row.id) } else { opened.insert(row.id) } } label: {
                HStack(spacing: 6) {
                    Image(systemName: "chevron.right").font(.system(size: 8, weight: .bold)).foregroundStyle(Color.dim)
                        .rotationEffect(.degrees(open ? 90 : 0)).frame(width: 10)
                    Text(row.title).fontWeight(.medium).lineLimit(1)
                    Spacer(minLength: 0)
                    if left.isEmpty { Badge(text: "In PageDock", color: .good) }
                    Text("\(row.items.count) boards").foregroundStyle(Color.dim).fixedSize()
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain).help(row.title).accessibilityValue(open ? "Open" : "Closed")
        }
        .font(.system(size: ui(12, 13)))
    }

    private func page(_ item: CachedArtifacts.Item, in row: CachedArtifacts.Row? = nil) -> some View {
        let prefix = item.design + " · "
        let title = row != nil && item.title.hasPrefix(prefix) ? String(item.title.dropFirst(prefix.count)) : item.title
        let year = Calendar.current.isDate(item.updated, equalTo: .now, toGranularity: .year)
        let day = Date.FormatStyle.dateTime.day().month(.abbreviated)
        return Toggle(isOn: ticked(item)) {
            HStack(spacing: 8) {
                Text(title).fontWeight(row == nil ? .medium : .regular).lineLimit(1)
                Spacer(minLength: 0)
                switch item.state {
                case "imported": Badge(text: "In PageDock", color: .good)
                case "account": Badge(text: "Needs an agent").help("Its content is on claude.ai. Use Claude Code or Copy Prompt to bring it in.")
                case "incomplete" where !looking:
                    Badge(text: "Files missing", color: .bad).help("The Claude app didn't keep some of its files. Open it there again, or use Claude Code.")
                default: EmptyView()
                }
                if row == nil { Text(item.updated.formatted(year ? day : day.year())).foregroundStyle(Color.dim).monospacedDigit().fixedSize() }
            }
            .font(.system(size: ui(12, 13)))
        }
        .toggleStyle(.checkbox).disabled(item.state == "imported" || looking || run != nil)
        .help(item.title)
    }

    private func ticked(_ item: CachedArtifacts.Item) -> Binding<Bool> {
        Binding(get: { picked.contains(item.id) }, set: { if $0 { picked.insert(item.id) } else { picked.remove(item.id) } })
    }

    private func load() async {
        if run == nil { stage = .choosing } // the view may be new while an earlier import goes on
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
            if found?.done != true, !Task.isCancelled { problem = "The search stopped early. Try again." }
        } catch {
            if !Task.isCancelled { problem = error.localizedDescription }
        }
    }

    private func bringIn() {
        let run = Run(), ids = (found?.items ?? []).map(\.id).filter(picked.contains)
        self.run = run
        stage = .copying
        done = 0
        total = ids.count
        failure = ""
        Task {
            var failed = 0, reason = ""
            // One at a time, because saving a page's web files can take a while.
            for id in ids where !run.stopped {
                if await store.change("POST", "claude-cache", ["ids": [id]]) {
                    picked.remove(id)
                } else {
                    failed += 1
                    reason = store.message ?? ""
                    store.message = nil
                }
                done += 1
            }
            self.run = nil
            if run.gone {
                if failed > 0 { store.message = reason }
                if !run.stopped, stage == .copying { stage = .closed }
            } else if failed == 0 {
                stage = .finished
            } else {
                failure = "Imported \(ids.count - failed), \(failed) failed. \(reason)"
                stage = .choosing
                attempt += 1
            }
        }
    }
}
