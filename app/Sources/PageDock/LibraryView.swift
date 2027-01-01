import SwiftUI

/// The pages in the selected place: a column of rows beside the open page, and cards while none is open.
struct LibraryView: View {
    @Environment(Store.self) private var store
    @AppStorage("groupBy") private var groupBy = "date"
    @AppStorage("importSeen") private var importSeen = 0.0
    @State private var fitting = 4 // cards side by side
    @State private var targeted = false
    @State private var editing = false
    @FocusState private var listFocused: Bool

    private struct Group: Identifiable {
        var id, title: String
        var pages: [Page]
    }

    private var groups: [Group] {
        let pages = store.pages(in: store.place)
        if groupBy == "category" {
            func split(_ key: (Page) -> String, _ order: [(String, String)]) -> [Group] {
                let by = Dictionary(grouping: pages, by: key)
                return order.compactMap { id, title in by[id].map { Group(id: id, title: title, pages: $0) } }
            }
            switch store.place {
            case .category(let c), .folder(let c):
                let isFolder = store.folder(c) != nil
                return split(\.folderId, [("", "")] + (store.state?.folders.map { ($0.id, isFolder && $0.id == c ? "" : $0.name) } ?? []))
            default:
                return split(\.categoryId, [("", "Inbox")] + (store.state?.categories.map { ($0.id, $0.name) } ?? []))
            }
        }
        // Pages are sorted by this date already, so each day is one run.
        let recent = store.place == .recent
        var out: [Group] = []
        for page in pages {
            let day = Calendar.current.startOfDay(for: recent ? store.lastOpened(page) ?? page.updatedAt : page.updatedAt)
            let id = "\(day.timeIntervalSince1970)"
            if out.last?.id == id { out[out.count - 1].pages.append(page) } else { out.append(Group(id: id, title: Self.name(day), pages: [page])) }
        }
        return out
    }

    private static func name(_ day: Date) -> String {
        if Calendar.current.isDateInToday(day) { return "Today" }
        if Calendar.current.isDateInYesterday(day) { return "Yesterday" }
        let sameYear = Calendar.current.isDate(day, equalTo: .now, toGranularity: .year)
        return day.formatted(sameYear ? .dateTime.month(.abbreviated).day() : .dateTime.month(.abbreviated).day().year())
    }

    var body: some View {
        let groups = groups
        VStack(spacing: 0) {
            SearchButton().padding(.horizontal, ui(14, 19)).frame(height: ui(52, 64))

            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(title).font(.system(size: ui(19, 23), weight: .semibold)).tracking(-0.4).lineLimit(1).accessibilityAddTraits(.isHeader)
                let count = groups.reduce(0) { $0 + $1.pages.count }
                Text("\(count)").font(.system(size: ui(12, 14))).monospacedDigit().foregroundStyle(Color.dim)
                    .accessibilityLabel(count == 1 ? "1 page" : "\(count) pages")
                Spacer(minLength: 4)
                if store.busy > 0 { ProgressView().controlSize(.mini).accessibilityLabel("Working") }
                EditPlaceButton(place: store.place, id: "library-edit", open: $editing).padding(.vertical, -4)
                Menu {
                    Picker("Group by", selection: $groupBy) {
                        Text("Date").tag("date")
                        Text("Category").tag("category")
                    }
                    .pickerStyle(.inline)
                } label: {
                    Image(systemName: "line.3.horizontal.decrease").font(.system(size: ui(12, 14))).foregroundStyle(Color.dim)
                }
                .menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize().tint(Color.dim)
                .tip("Group pages").accessibilityLabel("Group pages").accessibilityValue(groupBy.capitalized).accessibilityIdentifier("group-pages")
            }
            .padding(.leading, ui(18, 24)).padding(.trailing, ui(16, 22)).padding(.top, ui(8, 12)).padding(.bottom, ui(4, 8))

            VaultCard()
            ImportCard()
            if groups.isEmpty { empty } else { rows(groups) }
            if store.place == .inbox, let page = store.pageID.flatMap(store.page), page.categoryId.isEmpty { FilingBar(page: page) }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .animation(Motion.popup, value: importSeen)
        .animation(Motion.popup, value: store.state?.vault.news)
        .background(Color.list)
        .overlay(alignment: .trailing) { Color.line.frame(width: 1) }
        .overlay {
            if targeted { Rectangle().strokeBorder(Color.accent, lineWidth: 2) }
        }
        .dropDestination(for: Dropped.self) { items, _ in
            Dropped.handle(items, on: nil, store: store)
        } isTargeted: { targeted = $0 }
        .onChange(of: store.place) { editing = false }
        .accessibilityElement(children: .contain).accessibilityLabel("Pages").accessibilityIdentifier("library")
    }

    fileprivate static var gap: CGFloat { ui(4, 6) }

    private func rows(_ groups: [Group]) -> some View {
        let cards = store.pageID.flatMap(store.page) == nil
        let columns = cards ? Array(repeating: GridItem(.flexible(), spacing: Self.gap, alignment: .top), count: fitting) : [GridItem(.flexible(), spacing: 0)]
        return ScrollViewReader { proxy in
            ScrollView {
                // One grid for both, so that the pages move from one place to the other.
                LazyVGrid(columns: columns, alignment: .leading, spacing: cards ? Self.gap : 0) {
                    ForEach(groups) { group in
                        Section {
                            ForEach(group.pages) { page in
                                PageRow(page: page, byDate: groupBy == "date", card: cards) { listFocused = true }
                                    .id(page.id).transition(Motion.fromTop)
                            }
                        } header: {
                            if !group.title.isEmpty {
                                Text(group.title).font(.system(size: ui(11, 12), weight: .medium)).foregroundStyle(Color.dim)
                                    .padding(.horizontal, ui(9, 12)).padding(.top, group.id == groups.first?.id ? ui(6, 8) : ui(14, 22)).padding(.bottom, ui(4, 6))
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .accessibilityAddTraits(.isHeader)
                            }
                        }
                    }
                }
                .padding(.horizontal, cards ? ui(10, 14) : ui(9, 12)).padding(.bottom, ui(12, 16))
            }
            .scrollIndicators(.automatic)
            .modifier(CardFit(on: cards, count: $fitting))
            .animation(Motion.popup, value: fitting)
            .onChange(of: store.pageID) { old, new in
                guard let id = new ?? old else { return }
                proxy.scrollTo(id)
                guard old == nil || new == nil else { return }
                // Between cards and rows every page gets another place, which is only known once they are laid out.
                Task {
                    for wait in [0, Motion.layoutSeconds] {
                        try? await Task.sleep(for: .seconds(wait))
                        if store.pageID == new { proxy.scrollTo(id, anchor: wait == 0 ? .center : nil) }
                    }
                }
            }
            .onChange(of: Display.shared.size) { if let id = store.pageID { proxy.scrollTo(id, anchor: .center) } }
            .onAppear { if let id = store.pageID { proxy.scrollTo(id) } }
        }
        .focusable()
        .focusEffectDisabled()
        .focused($listFocused)
        .onKeyPress(characters: .decimalDigits, phases: .down) { press in // holding a key down must not file one page after another
            let categories = store.state?.categories ?? []
            guard press.modifiers.isEmpty, let n = Int(press.characters), categories.indices.contains(n - 1),
                  let page = store.pageID.flatMap(store.page) else { return .ignored }
            store.file(page, to: .category(categories[n - 1].id))
            return .handled
        }
        .onKeyPress("m") {
            guard let page = store.pageID.flatMap(store.page) else { return .ignored }
            store.filing = page
            return .handled
        }
        .onKeyPress(.return) {
            guard store.pageID != nil else { return .ignored }
            withAnimation(Motion.layout) { store.reading = true }
            return .handled
        }
        .onKeyPress(.escape) {
            guard store.pageID != nil else { return .ignored }
            store.pageID = nil
            return .handled
        }
        .onAppear { listFocused = true }
        .onChange(of: store.showsSettings) { _, covered in listFocused = !covered }
        .onMoveCommand { direction in
            let ids = groups.flatMap(\.pages).map(\.id)
            let at = ids.firstIndex { $0 == store.pageID }
            switch direction {
            case .up:  store.pageID = at.map { ids[max($0 - 1, 0)] } ?? ids.last
            case .down:  store.pageID = at.map { ids[min($0 + 1, ids.count - 1)] } ?? ids.first
            default: break
            }
        }
    }

    private var title: String {
        switch store.place {
        case .category(let id): store.category(id)?.name ?? ""
        case .folder(let id): store.folder(id)?.name ?? ""
        case .source(let id): Source.of(id).name
        case .inbox: "Inbox"
        case .recent: "Recent"
        case .favorites: "Favorites"
        case .online: "Needs internet"
        default: "All pages"
        }
    }

    private var empty: some View {
        let words: (String, String) = switch store.place {
        case .inbox: ("Inbox is empty", "New pages without a category arrive here.")
        case .recent: ("Nothing opened yet", "Pages you open show up here.")
        case .favorites: ("No favorites yet", "Star a page to keep it here.")
        default: ("No pages here", "Drop an HTML file, folder or zip, or drag a page onto this place in the sidebar.")
        }
        return VStack(spacing: 6) {
            Text(words.0).font(.system(size: ui(13, 15), weight: .semibold))
            Text(words.1).font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).multilineTextAlignment(.center)
        }
        .padding(24).frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// Says once that the pages of an older library are in the Vault now.
private struct VaultCard: View {
    @Environment(Store.self) private var store

    var body: some View {
        if let state = store.state, state.vault.news {
            HStack(spacing: 6) {
                Image(systemName: "folder").foregroundStyle(Color.accent).accessibilityHidden(true)
                Text("Pages are in the Vault").lineLimit(1)
                    .help("Every page now has a file in this folder. To back up or move your pages, copy the folder.")
                Spacer(minLength: 0)
                Button("Show") {
                    NSWorkspace.shared.open(URL(filePath: state.settings.dropDir))
                    store.send("PATCH", "settings", ["vaultSeen": true])
                }
                .buttonStyle(Pill()).help("Show in Finder").accessibilityLabel("Show Vault in Finder").accessibilityIdentifier("vault-card-show")
                IconButton("xmark", "Dismiss", color: .dim) { store.send("PATCH", "settings", ["vaultSeen": true]) }.accessibilityIdentifier("vault-card-dismiss")
            }
            .font(.system(size: ui(12, 13)))
            .padding(.leading, 12).padding(.trailing, 8).padding(.vertical, 4)
            .background(Color.accent.opacity(0.08), in: RoundedRectangle(cornerRadius: ui(10, 12), style: .continuous))
            .padding(.horizontal, ui(9, 12)).padding(.vertical, 4)
            .transition(.opacity)
        }
    }
}

/// Says how an import went: how many pages came in, and how many of them work offline.
private struct ImportCard: View {
    @Environment(Store.self) private var store
    @AppStorage("importSeen") private var seen = 0.0

    var body: some View {
        if let last = store.state?.import, last.pageIds.count > 1, last.time.timeIntervalSince1970 > seen {
            let pages = last.pageIds.compactMap(store.page)
            let online = pages.filter { !$0.online.isEmpty }.count
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    Image(systemName: "tray.and.arrow.down").foregroundStyle(Color.accent).accessibilityHidden(true)
                    Text("\(pages.count) pages came in").fontWeight(.semibold)
                    Spacer(minLength: 0)
                    IconButton("xmark", "Dismiss", color: .dim) { seen = Date.now.timeIntervalSince1970 }
                        .accessibilityIdentifier("import-card-dismiss")
                }
                HStack(spacing: 6) {
                    Text(online == 0 ? "All of them work offline." : "\(pages.count - online) \(pages.count - online == 1 ? "works" : "work") offline. \(online) \(online == 1 ? "needs" : "need") internet.")
                        .foregroundStyle(Color.dim).fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 0)
                    if online > 0, store.place != .online { Button("Show") { store.place = .online }.buttonStyle(Pill()).accessibilityLabel("Show Pages That Need Internet").accessibilityIdentifier("import-card-show") }
                }
            }
            .font(.system(size: ui(12, 13)))
            .padding(.leading, 12).padding(.trailing, 8).padding(.top, 4).padding(.bottom, 8)
            .background(Color.accent.opacity(0.08), in: RoundedRectangle(cornerRadius: ui(10, 12), style: .continuous))
            .padding(.horizontal, ui(9, 12)).padding(.vertical, 4)
            .transition(.opacity)
        }
    }
}

/// Looks like a search field and opens Quick Open, the one place to search.
struct SearchButton: View {
    @Environment(Store.self) private var store
    var body: some View {
        Button { store.findOpen = true } label: {
            HStack(spacing: 7) {
                Image(systemName: "magnifyingglass").font(.system(size: ui(12, 14)))
                Text("Search pages").font(.system(size: ui(12, 13))).lineLimit(1)
                Spacer(minLength: 4)
                Text("⌘K").font(.system(size: ui(11, 12)))
            }
            .foregroundStyle(Color.dim)
            .padding(.horizontal, 11).frame(height: ui(29, 34))
            .background(Color.wash, in: Capsule())
            .overlay { Capsule().strokeBorder(Color.line) }
            .contentShape(Capsule())
        }
        .buttonStyle(.plain).accessibilityLabel("Search pages").accessibilityIdentifier("search")
    }
}

/// Shown in place of the library while it has no pages.
struct EmptyLibrary: View {
    @Environment(Store.self) private var store
    @State private var targeted = false

    var body: some View {
        let folder = (store.state?.settings.dropDir ?? "").replacingOccurrences(of: NSHomeDirectory(), with: "~")
        VStack(spacing: ui(12, 16)) {
            Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: ui(52, 72), height: ui(52, 72)).accessibilityHidden(true)
            Text("No pages yet").font(.system(size: ui(16, 22), weight: .semibold)).accessibilityAddTraits(.isHeader)
            Text("Save an HTML file in this folder, or drop one here.\nYou can also ask your agent to save it.")
                .font(.system(size: ui(12, 13))).lineSpacing(4).foregroundStyle(Color.dim).multilineTextAlignment(.center)
            Button { NSWorkspace.shared.open(URL(filePath: store.state?.settings.dropDir ?? "/")) } label: {
                Label(folder, systemImage: "folder")
            }
            .buttonStyle(Pill()).accessibilityLabel("Show Vault in Finder").accessibilityValue(folder).accessibilityIdentifier("empty-vault")
            HStack(spacing: 8) {
                Button("Paste Code") { store.addFromClipboard() }.buttonStyle(Pill()).accessibilityIdentifier("empty-paste")
                Button("Connect AI tools…") { store.setupOpen = true }.buttonStyle(Pill(primary: true)).accessibilityIdentifier("empty-connect")
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.canvas)
        .overlay { if targeted { Rectangle().strokeBorder(Color.accent, lineWidth: 2) } }
        .dropDestination(for: Dropped.self) { items, _ in
            Dropped.handle(items, on: nil, store: store)
        } isTargeted: { targeted = $0 }
    }
}

/// Shown in the Inbox: the number keys that file the selected page.
private struct FilingBar: View {
    @Environment(Store.self) private var store
    var page: Page

    var body: some View {
        VStack(spacing: 0) {
            Color.line.frame(height: 1)
            ScrollView(.horizontal) {
                HStack(spacing: 6) {
                    ForEach(Array((store.state?.categories ?? []).prefix(9).enumerated()), id: \.element.id) { i, c in
                        key("\(i + 1)", c.name) { store.file(page, to: .category(c.id)) }
                    }
                    key("M", "Choose…") { store.filing = page }
                }
                .padding(.horizontal, ui(12, 16)).padding(.vertical, 8)
            }
            .scrollIndicators(.never)
        }
    }

    private func key(_ key: String, _ name: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 5) {
                Text(key).font(.system(size: 10, weight: .semibold)).foregroundStyle(Color.dim)
                    .frame(width: 16, height: 16).background(Color.primary.opacity(0.08), in: RoundedRectangle(cornerRadius: 4))
                Text(name).font(.system(size: ui(11, 12))).lineLimit(1)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help(key == "M" ? "Move to…" : "File in \(name)").accessibilityLabel(key == "M" ? "Move to…" : "File in \(name)").accessibilityIdentifier("file-\(key.lowercased())")
    }
}

/// Counts how many cards fit side by side. A new count moves all of them, so it waits until the sidebar is still.
private struct CardFit: ViewModifier {
    var on: Bool
    @Binding var count: Int
    @State private var room = 4

    func body(content: Content) -> some View {
        let gap = LibraryView.gap, edges = 2 * ui(10, 14), least = ui(216, 256), settled = Columns.shared.settled
        content
            .onGeometryChange(for: Int.self) { max(1, Int(($0.size.width - edges + gap) / (least + gap))) } action: { room = $0 }
            .onChange(of: [on ? 1 : 0, settled ? 1 : 0, room]) { if on, settled, count != room { count = room } }
    }
}

private struct PageRow: View {
    @Environment(Store.self) private var store
    var page: Page
    var byDate: Bool
    var card: Bool // with a large picture above the words
    var onSelect: () -> Void
    @State private var hover = false

    var body: some View {
        let selected = store.pageID == page.id
        let badge = badge
        let inset = card ? ui(8, 10) : ui(10, 12)
        let layout = card ? AnyLayout(VStackLayout(alignment: .leading, spacing: ui(8, 10))) : AnyLayout(HStackLayout(spacing: ui(10, 14)))
        layout {
            Thumb(page: page, width: card ? nil : ui(58, 73), height: card ? nil : ui(42, 52), radius: card ? ui(9, 11) : ui(7, 8))
            HStack(spacing: ui(10, 14)) {
                VStack(alignment: .leading, spacing: ui(3, 5)) {
                    HStack(spacing: 6) {
                        Text(page.name).font(.system(size: ui(13, 15), weight: .semibold)).tracking(-0.1).lineLimit(1)
                            .truncationMode(page.name.contains(" · ") ? .middle : .tail) // keeps a design's board names apart
                            .foregroundStyle(selected ? Color.accent : .ink)
                        badge
                    }
                    Text(detail).font(.system(size: ui(11, 12))).monospacedDigit().foregroundStyle(Color.dim).lineLimit(1)
                }
                Spacer(minLength: 0)
                if let why = page.needsInternet {
                    Image(systemName: "wifi").font(.system(size: ui(11, 13))).foregroundStyle(Color.dim).help(why)
                }
                if page.favorite {
                    Image(systemName: "star.fill").font(.system(size: ui(11, 13))).foregroundStyle(Color.gold)
                }
            }
        }
        .padding(.horizontal, inset).padding(.vertical, card ? inset : 0)
        .frame(height: card ? nil : ui(64, 80))
        .background {
            RoundedRectangle(cornerRadius: ui(10, 12), style: .continuous)
                .fill(selected ? Color.chosen : hover ? Color.wash : .clear)
        }
        .opacity(page.enabled ? 1 : 0.6)
        .contentShape(Rectangle())
        .onTapGesture(count: 2) { store.open(page) }
        .simultaneousGesture(TapGesture().onEnded {
            // The first click on a card moves the pages, so the second click of a double click may be on another one.
            guard NSApp.currentEvent?.clickCount ?? 1 < 2 || store.pageID == nil else { return }
            store.pageID = page.id
            onSelect()
        })
        .onHover { hover = $0 }
        .draggable(Dropped.prefix + page.id) { dragged }
        .contextMenu { PageMenu(page: page) }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(page.name)
        .accessibilityValue([badge?.text, detail, page.needsInternet, page.favorite ? "Favorite" : nil].compactMap { $0 }.joined(separator: ", "))
        .accessibilityAddTraits(selected ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("page-\(page.id)")
        .accessibilityAction { store.pageID = page.id; onSelect() }
        // What a double click and a drag do. The context menu has the rest.
        .accessibilityAction(named: "Open in Browser") { store.open(page) }
        .accessibilityAction(named: "Move to…") { store.filing = page }
    }

    /// Small, so that it doesn't cover the categories it can be dropped on.
    private var dragged: some View {
        HStack(spacing: 8) {
            Thumb(page: page, width: 44, height: 32, radius: 6)
            Text(page.name).font(.system(size: ui(12, 13), weight: .semibold)).foregroundStyle(Color.ink).lineLimit(1)
        }
        .padding(.leading, 6).padding(.trailing, 12).padding(.vertical, 6).frame(maxWidth: 240, alignment: .leading).fixedSize()
        .background(Color.list, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
        .environment(store)
    }

    private var badge: Badge? {
        if page.missing { return Badge(text: "Missing", color: .bad) }
        if !page.missingFiles.isEmpty { return Badge(text: "Incomplete", color: .bad) }
        if !page.enabled { return Badge(text: "Off") }
        return store.news(page).map { Badge(text: $0.rawValue, color: $0 == .new ? .accent : .good) }
    }

    private var detail: String {
        let date = store.place == .recent ? store.lastOpened(page) ?? page.updatedAt : page.updatedAt
        let today = Calendar.current.isDateInToday(date)
        let when = byDate || today ? date.formatted(date: .omitted, time: .shortened) : date.formatted(.dateTime.month(.abbreviated).day())
        return store.shelf(of: page) + " · " + when
    }
}

struct PageMenu: View {
    @Environment(Store.self) private var store
    var page: Page

    var body: some View {
        Button("Open in Browser") { store.open(page) }
        Button("Copy Link") { store.copyLink(page) }
        Button("Copy for Agent") { store.copyForAgent(page) }
        Button("Show in Finder") { store.showInFinder(page) }.disabled(page.file.isEmpty)
        Divider()
        Button(page.favorite ? "Remove from Favorites" : "Add to Favorites") { store.patch(page, ["favorite": !page.favorite]) }
        Button("Rename…") { store.naming = .init(target: .page(page.id), text: page.name) }
        Menu("Move to") { PlaceItems { store.file(page, to: $0) } }
        if !page.isLinked { Button("Add New Version…") { store.chooseFiles(version: page) } }
        Button(page.enabled ? "Stop Hosting" : "Host") { store.patch(page, ["enabled": !page.enabled]) }
        Divider()
        Button("Delete…", role: .destructive) { store.delete(page) }
    }
}

/// Every category and folder, as menu items.
struct PlaceItems: View {
    @Environment(Store.self) private var store
    var pick: (Place) -> Void

    var body: some View {
        Button("Inbox") { pick(.inbox) }
        ForEach(store.state?.categories ?? []) { c in
            let folders = flat(c.id)
            if folders.isEmpty {
                Button(c.name) { pick(.category(c.id)) }
            } else {
                Section(c.name) {
                    Button(c.name) { pick(.category(c.id)) }
                    ForEach(folders, id: \.0) { id, name in Button(name) { pick(.folder(id)) } }
                }
            }
        }
    }

    private func flat(_ category: String, parent: String = "", prefix: String = "") -> [(String, String)] {
        store.folders(in: category, parent: parent).flatMap { f in
            [(f.id, prefix + f.name)] + flat(category, parent: f.id, prefix: prefix + f.name + " / ")
        }
    }
}

extension Notification.Name {
    static let reloadPreview = Notification.Name("PageDockReloadPreview")
}
