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

/// Finds the artifacts in the Claude desktop app's cache and imports the ticked ones.
/// It goes on when Settings closes, and shows how far it is when Settings opens again. Only Cancel stops it.
@MainActor @Observable
final class CacheImport {
    private final class Run { var stopped = false }

    private(set) var stage = ImportStage.closed
    private(set) var found: CachedArtifacts?
    private(set) var problem = "" // with the search
    private(set) var failure = "" // with the last import
    var picked: Set<String> = []
    var opened: Set<String> = [] // designs that show their boards
    private(set) var slow = false
    private(set) var done = 0 // pages handled so far while importing
    private(set) var total = 0
    private var offered: Set<String> = [] // ticked once already, so unticking holds
    private var run: Run?
    private var searching: Task<Void, Never>?

    var looking: Bool { found?.done != true && problem.isEmpty }
    var copying: Bool { run != nil }

    func open() {
        (found, failure, picked, opened, offered) = (nil, "", [], [], [])
        withAnimation(Motion.arrive) { search() }
    }

    /// Stops the search, or the import after the page it is at. Finished pages stay.
    func close() {
        searching?.cancel()
        run?.stopped = true
        run = nil
        withAnimation(Motion.popup) { stage = .closed }
    }

    func search() {
        stage = .choosing
        found?.done = false
        slow = false
        problem = ""
        searching?.cancel()
        searching = Task {
            let timer = Task { try await Task.sleep(for: .seconds(5)); slow = true }
            defer { timer.cancel() }
            do {
                try await Store.shared.cachedArtifacts { list in
                    guard !Task.isCancelled else { return }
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
    }

    func bringIn() {
        let run = Run(), ids = (found?.items ?? []).map(\.id).filter(picked.contains), store = Store.shared
        self.run = run
        stage = .copying
        done = 0
        total = ids.count
        failure = ""
        Task {
            var failed = 0, reason = ""
            // One at a time, because saving a page's web files can take a while.
            for id in ids where !run.stopped {
                let ok = await store.change("POST", "claude-cache", ["ids": [id]])
                if !ok {
                    failed += 1
                    reason = store.message ?? ""
                    store.message = nil
                }
                if run.stopped { break } // the list may be a new one by now
                if ok { picked.remove(id) }
                done += 1
            }
            if run.stopped {
                if failed > 0 { store.message = reason }
                return
            }
            self.run = nil
            if failed == 0 {
                withAnimation(Motion.popup) { stage = .finished }
            } else {
                failure = "Imported \(ids.count - failed), \(failed) failed. \(reason)"
                search()
            }
        }
    }
}

/// The list and buttons of an import from the Claude app. It opens below the Import row.
struct CachedArtifactsView: View {
    var model: CacheImport

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Color.line.frame(height: 1)
            if model.stage == .finished { summary } else { results }
        }
        .padding(.horizontal, 10).padding(.bottom, 10)
        .accessibilityElement(children: .contain).accessibilityLabel("Import from the Claude app").accessibilityIdentifier("import")
    }

    private var summary: some View {
        HStack(spacing: 6) {
            Image(systemName: "checkmark.circle.fill").foregroundStyle(Color.good).accessibilityHidden(true)
            Text("Import complete").fontWeight(.medium)
            Text("Imported \(model.total) page\(model.total == 1 ? "" : "s") to Inbox.").foregroundStyle(Color.dim)
            Spacer(minLength: 0)
            Button("Close") { model.close() }.keyboardShortcut(.cancelAction).accessibilityLabel("Close Import").accessibilityIdentifier("import-close")
        }
        .lineLimit(1)
    }

    @ViewBuilder private var results: some View {
        let rows = model.found?.rows ?? []
        Text(model.copying ? "Cancel keeps the pages that are finished." : "Opened in the Claude app on this Mac. For your whole account, use Claude Code.")
            .font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).lineLimit(1).minimumScaleFactor(0.9)
        if !rows.isEmpty {
            let height = ui(24, 29)
            let lines = rows.count + rows.filter { model.opened.contains($0.id) }.map(\.items.count).reduce(0, +)
            ScrollView {
                VStack(spacing: 0) {
                    ForEach(rows) { row in
                        if row.boards { design(row).frame(height: height) } else { page(row.items[0]).frame(height: height) }
                        if row.boards, model.opened.contains(row.id) {
                            ForEach(row.items) { page($0, in: row).padding(.leading, 40).frame(height: height) }
                        }
                    }
                }
            }
            .frame(height: min(height * CGFloat(lines), ui(210, 230)))
        }
        ForEach([model.failure, model.problem, note(empty: rows.isEmpty)].filter { !$0.isEmpty }, id: \.self) { text in
            Text(text).foregroundStyle(text == model.failure || text == model.problem ? Color.bad : .dim).fixedSize(horizontal: false, vertical: true)
        }
        HStack(spacing: 8) {
            status.foregroundStyle(Color.dim).monospacedDigit().lineLimit(1)
            Spacer(minLength: 0)
            Button("Cancel") { model.close() }.keyboardShortcut(.cancelAction).accessibilityLabel("Cancel Import").accessibilityIdentifier("import-cancel")
            if !model.looking, rows.isEmpty || !model.problem.isEmpty { Button("Try again") { model.search() }.accessibilityIdentifier("import-retry") }
            if !rows.isEmpty || model.looking {
                Button(model.copying ? "Importing…" : model.picked.isEmpty ? "Import" : "Import \(model.picked.count)") { model.bringIn() }
                    .buttonStyle(Pill(primary: true, small: true)).keyboardShortcut(.defaultAction).disabled(model.picked.isEmpty || model.copying || model.looking)
                    .accessibilityIdentifier("import-start")
            }
        }
    }

    private func note(empty: Bool) -> String {
        if model.looking {
            return model.slow && (model.found?.checked ?? 0) == 0 ? "macOS may be asking for access to Claude's files. Look for its window and choose Allow." : ""
        }
        return empty && model.problem.isEmpty ? "Nothing here yet. Open an artifact in the Claude desktop app, then try again." : ""
    }

    @ViewBuilder private var status: some View {
        if model.copying {
            ProgressView().controlSize(.small).accessibilityHidden(true) // the text says it
            Text("Importing \(min(model.done + 1, model.total)) of \(model.total)")
        } else if model.looking {
            ProgressView().controlSize(.small).accessibilityHidden(true) // the text says it
            if let f = model.found, f.total > 0 {
                Text("Checked \(f.checked.formatted()) of \(f.total.formatted()) files")
            } else {
                Text("Looking through Claude's files…")
            }
        } else if let n = model.found?.unread, n > 0 {
            Text("\(n) more couldn't be read.")
        }
    }

    /// One checkbox for all boards of a design. Its title shows them.
    private func design(_ row: CachedArtifacts.Row) -> some View {
        let left = row.left, open = model.opened.contains(row.id)
        return HStack(spacing: 6) {
            Toggle(sources: (left.isEmpty ? row.items : left).map(ticked), isOn: \.self) { Text(row.title) }
                .labelsHidden().toggleStyle(.checkbox).disabled(left.isEmpty || model.looking || model.copying)
                .accessibilityLabel(row.title).accessibilityIdentifier("import-pick-\(row.id)")
            Button { withAnimation(Motion.popup) { if open { model.opened.remove(row.id) } else { model.opened.insert(row.id) } } } label: {
                HStack(spacing: 6) {
                    Image(systemName: "chevron.right").font(.system(size: 8, weight: .bold)).foregroundStyle(Color.dim)
                        .rotationEffect(.degrees(open ? 90 : 0)).frame(width: 10).accessibilityHidden(true)
                    Text(row.title).fontWeight(.medium).lineLimit(1)
                    Spacer(minLength: 0)
                    if left.isEmpty { Badge(text: "In PageDock", color: .good) }
                    Text(left.isEmpty || left.count == row.items.count ? "\(row.items.count) boards" : "\(left.count) of \(row.items.count) left").foregroundStyle(Color.dim).fixedSize()
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain).help(row.title).accessibilityValue(open ? "Open" : "Closed").accessibilityIdentifier("import-boards-\(row.id)")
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
                case "incomplete" where !model.looking:
                    Badge(text: "Files missing", color: .bad).help("The Claude app didn't keep some of its files. Open it there again, or use Claude Code.")
                default: EmptyView()
                }
                if row == nil { Text(item.updated.formatted(year ? day : day.year())).foregroundStyle(Color.dim).monospacedDigit().fixedSize() }
            }
            .font(.system(size: ui(12, 13)))
        }
        .toggleStyle(.checkbox).disabled(item.state == "imported" || model.looking || model.copying)
        .help(item.title).accessibilityIdentifier("import-pick-\(item.id)")
    }

    private func ticked(_ item: CachedArtifacts.Item) -> Binding<Bool> {
        Binding(get: { model.picked.contains(item.id) }, set: { if $0 { model.picked.insert(item.id) } else { model.picked.remove(item.id) } })
    }
}
