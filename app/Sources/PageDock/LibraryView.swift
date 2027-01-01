import SwiftUI

/// The middle panel: the pages in the selected place, or search results.
struct LibraryView: View {
    @Environment(Store.self) private var store
    @State private var targeted = false
    @FocusState private var searching: Bool
    @FocusState private var listFocused: Bool

    private struct Group: Identifiable {
        var id, title: String
        var pages: [Page]
    }

    private var groups: [Group] {
        if let hits = store.hits {
            return [Group(id: "hits", title: "", pages: hits.compactMap { store.page($0.pageId) })]
        }
        let pages = store.pages(in: store.place)
        func split(_ key: (Page) -> String, _ order: [(String, String)]) -> [Group] {
            let by = Dictionary(grouping: pages, by: key)
            return order.compactMap { id, title in by[id].map { Group(id: id, title: title, pages: $0) } }
        }
        switch store.place {
        case .all:
            return split(\.categoryId, [("", "Inbox")] + (store.state?.categories.map { ($0.id, $0.name) } ?? []))
        case .category(let c), .folder(let c):
            let isFolder = store.folder(c) != nil
            return split(\.folderId, [("", "")] + (store.state?.folders.map { ($0.id, isFolder && $0.id == c ? "" : $0.name) } ?? []))
        default:
            return [Group(id: "all", title: "", pages: pages)]
        }
    }

    var body: some View {
        @Bindable var store = store
        let groups = groups
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                heading
                Spacer(minLength: 8)
                if store.busy > 0 { ProgressView().controlSize(.small) }
            }
            .padding(.horizontal, ui(18)).padding(.top, ui(18)).padding(.bottom, ui(12))

            HStack(spacing: 6) {
                Image(systemName: "magnifyingglass").font(.system(size: text(12))).foregroundStyle(.secondary)
                TextField("Search names, tags and page text", text: $store.query)
                    .textFieldStyle(.plain).font(.system(size: text(13))).focused($searching)
                    .onExitCommand { store.query = ""; searching = false }
                if !store.query.isEmpty {
                    Button { store.query = "" } label: { Image(systemName: "xmark.circle.fill").foregroundStyle(.tertiary) }
                        .buttonStyle(.plain).accessibilityLabel("Clear search")
                }
            }
            .padding(.horizontal, ui(9)).frame(height: ui(28))
            .background(.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 7, style: .continuous))
            .padding(.horizontal, ui(14)).padding(.bottom, ui(8))

            if groups.allSatisfy(\.pages.isEmpty) {
                empty
            } else {
                ScrollViewReader { proxy in
                    ScrollView {
                        LazyVStack(alignment: .leading, spacing: 1) {
                            ForEach(groups) { group in
                                if !group.title.isEmpty {
                                    VStack(alignment: .leading, spacing: 5) {
                                        Text(group.title).font(.system(size: text(13), weight: .semibold)).foregroundStyle(Color.accentColor)
                                        Divider()
                                    }
                                    .padding(.horizontal, ui(8)).padding(.top, ui(16)).padding(.bottom, ui(4))
                                }
                                ForEach(group.pages) { page in
                                    PageRow(page: page, snippet: store.hits?.first { $0.pageId == page.id }?.snippet ?? "") { listFocused = true }
                                        .id(page.id)
                                }
                            }
                        }
                        .padding(.horizontal, ui(10)).padding(.bottom, ui(16))
                    }
                    .onChange(of: store.pageID) { _, id in if let id { proxy.scrollTo(id) } }
                }
                .focusable()
                .focusEffectDisabled()
                .focused($listFocused)
                .onKeyPress(characters: .decimalDigits) { press in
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
                .onAppear { listFocused = true }
                .onMoveCommand { direction in
                    let ids = groups.flatMap(\.pages).map(\.id)
                    let at = ids.firstIndex { $0 == store.pageID }
                    switch direction {
                    case .up: store.pageID = at.map { ids[max($0 - 1, 0)] } ?? ids.last
                    case .down: store.pageID = at.map { ids[min($0 + 1, ids.count - 1)] } ?? ids.first
                    default: break
                    }
                }
            }
            if store.place == .inbox, let page = store.pageID.flatMap(store.page), page.categoryId.isEmpty { FilingBar(page: page) }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .panel()
        .overlay {
            if targeted { RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(Color.accentColor, lineWidth: 2) }
        }
        .dropDestination(for: Dropped.self) { items, _ in
            Dropped.handle(items, on: nil, store: store)
        } isTargeted: { targeted = $0 }
        .onReceive(NotificationCenter.default.publisher(for: .focusSearch)) { _ in searching = true }
    }

    @ViewBuilder private var heading: some View {
        switch store.place {
        case .category(let id):
            if let c = store.category(id) { title(c.name, Tile(symbol: c.symbol, color: .named(c.color), size: 24)) }
        case .folder(let id):
            if let f = store.folder(id) { title(f.name, Tile(symbol: "folder.fill", color: .named(store.category(f.categoryId)?.color ?? ""), size: 24)) }
        case .source(let id):
            let s = Source.of(id)
            title(s.name, Tile(letter: String(s.name.prefix(1)).uppercased(), color: s.color, size: 24))
        case .inbox: title("Inbox", Tile(symbol: "tray.fill", color: .teal, size: 24))
        case .favorites: title("Favorites", Tile(symbol: "star.fill", color: .yellow, size: 24))
        default: title("All Pages", Tile(symbol: "square.stack.fill", color: .blue, size: 24))
        }
    }

    private func title(_ text: String, _ tile: Tile) -> some View {
        HStack(spacing: 10) {
            tile
            Text(text).font(.system(size: text(21), weight: .bold)).lineLimit(1)
        }
        .accessibilityAddTraits(.isHeader)
    }

    private var empty: some View {
        VStack(spacing: 12) {
            Spacer()
            if store.hits != nil {
                Text("No pages match “\(store.query)”").foregroundStyle(.secondary)
            } else {
                Image(systemName: "square.and.arrow.down.on.square").font(.system(size: text(30), weight: .light)).foregroundStyle(.tertiary)
                Text("Drop HTML files, folders or zips here").font(.system(size: text(14), weight: .medium))
                Text("Artifacts you download from Claude, ChatGPT or any other AI work too.")
                    .font(.system(size: text(12))).foregroundStyle(.secondary).multilineTextAlignment(.center)
                HStack {
                    Button("Paste HTML") { store.addFromClipboard() }
                    Button("Connect AI Tools…") { store.setupOpen = true }
                }
                .padding(.top, ui(4))
            }
            Spacer()
            Spacer()
        }
        .padding(ui(24))
        .frame(maxWidth: .infinity)
    }
}

/// Shown in the Inbox: the number keys that file the selected page.
private struct FilingBar: View {
    @Environment(Store.self) private var store
    var page: Page

    var body: some View {
        VStack(spacing: 0) {
            Divider().opacity(0.6)
            ScrollView(.horizontal) {
                HStack(spacing: 6) {
                    ForEach(Array((store.state?.categories ?? []).prefix(9).enumerated()), id: \.element.id) { i, c in
                        key("\(i + 1)", c.name) { store.file(page, to: .category(c.id)) }
                    }
                    key("M", "Choose…") { store.filing = page }
                }
                .padding(.horizontal, ui(12)).padding(.vertical, ui(8))
            }
            .scrollIndicators(.never)
        }
    }

    private func key(_ key: String, _ name: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 5) {
                Text(key).font(.system(size: text(10.5), weight: .semibold, design: .rounded)).foregroundStyle(.secondary)
                    .frame(width: ui(16), height: ui(16)).background(.primary.opacity(0.08), in: RoundedRectangle(cornerRadius: 4))
                Text(name).font(.system(size: text(12))).lineLimit(1)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help("File in \(name)")
    }
}

private struct PageRow: View {
    @Environment(Store.self) private var store
    var page: Page
    var snippet: String
    var onSelect: () -> Void
    @State private var hover = false

    var body: some View {
        let selected = store.pageID == page.id
        HStack(spacing: 10) {
            Source.of(page.source).tile
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 6) {
                    Text(page.name).font(.system(size: text(13), weight: .medium)).lineLimit(1)
                    if page.favorite { Image(systemName: "star.fill").font(.system(size: text(9))).foregroundStyle(.yellow).accessibilityLabel("Favorite") }
                }
                Text(snippet.isEmpty ? detail : snippet).font(.system(size: text(11.5))).foregroundStyle(.secondary).lineLimit(1)
            }
            Spacer(minLength: 4)
            if hover {
                IconButton("safari", "Open in Browser") { store.open(page) }
            } else if page.missing {
                Badge(text: "Missing", color: .red)
            } else if !page.enabled {
                Badge(text: "Off")
            } else if page.current > 1 {
                Badge(text: "v\(page.current)")
            }
        }
        .padding(.horizontal, ui(8))
        .frame(height: ui(44))
        .background {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(selected ? Color.accentColor.opacity(0.13) : .primary.opacity(hover ? 0.035 : 0))
        }
        .opacity(page.enabled ? 1 : 0.6)
        .contentShape(Rectangle())
        .onTapGesture(count: 2) { store.open(page) }
        .simultaneousGesture(TapGesture().onEnded { store.pageID = page.id; onSelect() })
        .onHover { hover = $0 }
        .draggable(Dropped.prefix + page.id)
        .contextMenu { PageMenu(page: page) }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(selected ? [.isButton, .isSelected] : .isButton)
        .accessibilityAction { store.pageID = page.id }
    }

    private var detail: String {
        let when = page.updatedAt.formatted(.relative(presentation: .named))
        return ([store.location(of: page), when] + page.tags.map { "#" + $0 }).joined(separator: " · ")
    }
}

struct PageMenu: View {
    @Environment(Store.self) private var store
    var page: Page

    var body: some View {
        Button("Open in Browser") { store.open(page) }
        Button("Copy Link") { store.copy(page.link) }
        Button("Show in Finder") { NSWorkspace.shared.activateFileViewerSelecting([URL(filePath: page.root)]) }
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
    static let focusSearch = Notification.Name("PageDockFocusSearch")
    static let reloadPreview = Notification.Name("PageDockReloadPreview")
}
