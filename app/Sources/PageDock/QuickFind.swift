import SwiftUI

struct PaletteItem: Identifiable {
    enum Icon { case page(Page), tile(Tile) }
    var id, section, title, detail: String
    var icon: Icon
    var run: () -> Void

    var page: Page? { if case .page(let page) = icon { page } else { nil } }
}

/// A floating search field with a list that the arrow keys move through.
struct Palette: View {
    @Environment(Store.self) private var store
    var prompt: String
    @Binding var text: String
    var items: [PaletteItem]
    var close: () -> Void
    @State private var index = 0
    @FocusState private var focused: Bool

    var body: some View {
        ZStack(alignment: .top) {
            Color(light: 0x101E39, dark: 0x000000).opacity(0.22).contentShape(Rectangle()).onTapGesture(perform: close)
                .transition(.opacity)
            VStack(spacing: 0) {
                HStack(spacing: ui(12, 14)) {
                    Image(systemName: "magnifyingglass").foregroundStyle(Color.dim).accessibilityHidden(true)
                    TextField(prompt, text: $text)
                        .textFieldStyle(.plain).focused($focused)
                        .onSubmit(pick)
                        .onKeyPress(.downArrow) { index = min(index + 1, max(items.count - 1, 0)); return .handled }
                        .onKeyPress(.upArrow) { index = max(index - 1, 0); return .handled }
                        .onExitCommand(perform: close)
                        .accessibilityLabel(prompt).accessibilityIdentifier("palette-search").takesFocus()
                    Button(action: close) { Key("esc") }.buttonStyle(.plain).accessibilityLabel("Close").accessibilityIdentifier("palette-close")
                }
                .font(.system(size: ui(18, 21))).padding(.horizontal, ui(18, 22)).frame(height: ui(59, 72))
                Color.line.frame(height: 1)
                if items.isEmpty {
                    Text(text.isEmpty ? "No pages yet" : "Nothing found for “\(text)”").foregroundStyle(Color.dim).padding(40)
                } else {
                    results
                }
                Color.line.frame(height: 1)
                HStack(spacing: 7) {
                    Key("↑"); Key("↓"); Text("Select").padding(.trailing, 8)
                    Key("↵"); Text("Open").padding(.trailing, 8)
                    if current?.page != nil { Key("⇧⌘C"); Text("Copy link") }
                    Spacer()
                }
                .font(.system(size: ui(11, 12))).foregroundStyle(Color.dim)
                .padding(.horizontal, ui(18, 22)).frame(height: ui(40, 48)).accessibilityHidden(true)
            }
            .foregroundStyle(Color.ink)
            .clipShape(RoundedRectangle(cornerRadius: ui(18, 22), style: .continuous))
            .floatingGlass(ui(18, 22))
            .frame(width: ui(540, 608))
            .padding(.top, ui(72, 86))
            .transition(Motion.rise)
            .accessibilityElement(children: .contain).accessibilityLabel(prompt).accessibilityIdentifier("palette")
            .accessibilityAction(.escape, close)
        }
        .ignoresSafeArea()
        .onAppear { focused = true }
        .onChange(of: text) { index = 0 }
        .onChange(of: current?.id, initial: true) { store.foundPage = current?.page }
        .onDisappear { store.foundPage = nil }
    }

    private var current: PaletteItem? { items.indices.contains(index) ? items[index] : nil }

    private var results: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 0) {
                    ForEach(Array(items.enumerated()), id: \.element.id) { i, item in
                        if i == 0 || items[i - 1].section != item.section {
                            Text(item.section).font(.system(size: ui(11, 12), weight: .medium)).foregroundStyle(Color.dim)
                                .padding(.leading, 10).padding(.top, 8).padding(.bottom, 4).accessibilityAddTraits(.isHeader)
                        }
                        row(item, on: i == index).id(item.id)
                            .onTapGesture { index = i; pick() }
                            .accessibilityAction { index = i; pick() }
                    }
                }
                .padding(.horizontal, ui(9, 12)).padding(.bottom, ui(9, 12))
            }
            .frame(maxHeight: ui(340, 390)).fixedSize(horizontal: false, vertical: true)
            .onChange(of: index) { if let current { proxy.scrollTo(current.id) } }
        }
    }

    private func row(_ item: PaletteItem, on: Bool) -> some View {
        HStack(spacing: ui(10, 14)) {
            switch item.icon {
            case .page(let page): Thumb(page: page, width: ui(46, 58), height: ui(34, 42), radius: ui(6, 7))
            case .tile(let tile): tile.frame(width: ui(46, 58))
            }
            VStack(alignment: .leading, spacing: ui(2, 4)) {
                HStack(spacing: 6) {
                    Text(item.title).font(.system(size: ui(13, 15), weight: .semibold)).lineLimit(1)
                    if let page = item.page, let news = store.news(page) {
                        Badge(text: news.rawValue, color: on ? .white : news == .new ? .accent : .good)
                    }
                }
                Text(item.detail).font(.system(size: ui(11, 12))).foregroundStyle(on ? Color.white.opacity(0.85) : .dim).lineLimit(1)
            }
            Spacer(minLength: 4)
            if on {
                Image(systemName: "return").font(.system(size: 12))
            } else if item.page?.favorite == true {
                Image(systemName: "star.fill").font(.system(size: ui(11, 13))).foregroundStyle(Color.gold)
            }
        }
        .foregroundStyle(on ? Color.white : .ink)
        .padding(.horizontal, 10).frame(height: ui(56, 66))
        .background(on ? Color.button : .clear, in: RoundedRectangle(cornerRadius: ui(10, 12), style: .continuous))
        .contentShape(Rectangle())
        .accessibilityElement(children: .ignore).accessibilityLabel(item.title)
        .accessibilityValue([item.page.flatMap(store.news)?.rawValue, item.detail, item.page?.favorite == true ? "Favorite" : nil].compactMap { $0 }.joined(separator: ", "))
        .accessibilityAddTraits(on ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("palette-\(item.id)")
    }

    private func pick() {
        guard let current else { return }
        close()
        current.run()
    }
}

private struct Key: View {
    var name: String
    init(_ name: String) { self.name = name }
    var body: some View {
        Text(name).font(.system(size: ui(11, 12))).foregroundStyle(Color.dim)
            .padding(.horizontal, 6).padding(.vertical, 2)
            .background(Color.wash, in: RoundedRectangle(cornerRadius: 6, style: .continuous))
            .overlay { RoundedRectangle(cornerRadius: 6, style: .continuous).strokeBorder(Color.line) }
    }
}

/// ⌘K: jump to any page, place or tool by typing. Also finds text inside pages.
struct QuickFind: View {
    @Environment(Store.self) private var store
    @State private var text = UserDefaults.standard.string(forKey: "quickOpen") ?? "" // set only to take screenshots
    @State private var hits: [SearchHit] = []

    private var items: [PaletteItem] {
        let needle = text.trimmingCharacters(in: .whitespaces)
        if needle.isEmpty {
            return store.pages(in: .all)
                .sorted { (store.lastOpened($0) ?? $0.updatedAt) > (store.lastOpened($1) ?? $1.updatedAt) }
                .prefix(12).map { item($0, "Recent", "") }
        }
        let found = hits.compactMap { h in store.page(h.pageId).map { ($0, h.snippet) } }
        var out = found.filter { $0.1.isEmpty }.prefix(20).map { item($0.0, "Pages", "") }
        out += found.filter { !$0.1.isEmpty }.prefix(20).map { item($0.0, "Found in the text", $0.1) }
        func place(_ id: String, _ title: String, _ detail: String, _ tile: Tile, _ place: Place) {
            guard title.localizedCaseInsensitiveContains(needle) else { return }
            out.append(PaletteItem(id: id, section: "Go to", title: title, detail: detail, icon: .tile(tile)) { store.go(place) })
        }
        for c in store.state?.categories ?? [] { place(c.id, c.name, "Category", Tile(symbol: c.symbol, emoji: c.emoji, color: .named(c.color), size: 24), .category(c.id)) }
        for f in store.state?.folders ?? [] {
            place(f.id, f.name, store.category(f.categoryId)?.name ?? "", Tile(symbol: "folder", color: .gray, size: 24), .folder(f.id))
        }
        for id in Set(store.pages(in: .all).map(\.source)).filter({ !$0.isEmpty }).sorted() {
            let source = Source.of(id)
            place("source:" + id, source.name, "Made with", source.tile(size: 24), .source(id))
        }
        return out
    }

    private func item(_ p: Page, _ section: String, _ snippet: String) -> PaletteItem {
        PaletteItem(id: p.id, section: section, title: p.name, detail: snippet.isEmpty ? store.location(of: p) : snippet, icon: .page(p)) {
            store.leaveSettings()
            if !store.pages(in: store.place).contains(p) { store.place = .all }
            store.pageID = p.id
        }
    }

    var body: some View {
        Palette(prompt: "Search pages, folders, or tools", text: $text, items: items) { withAnimation(Motion.popup) { store.findOpen = false } }
            .task(id: text) {
                let found = text.isEmpty ? [] : await store.find(text)
                if !Task.isCancelled { hits = found }
            }
    }
}

/// Picks a category or folder for a page.
struct PlacePicker: View {
    @Environment(Store.self) private var store
    var page: Page
    @State private var text = ""

    private var items: [PaletteItem] {
        var out: [PaletteItem] = []
        for c in store.state?.categories ?? [] {
            out.append(PaletteItem(id: c.id, section: "Move to", title: c.name, detail: "Category", icon: .tile(Tile(symbol: c.symbol, emoji: c.emoji, color: .named(c.color), size: 24))) { store.file(page, to: .category(c.id)) })
            for f in store.state?.folders ?? [] where f.categoryId == c.id {
                out.append(PaletteItem(id: f.id, section: "Move to", title: f.name, detail: c.name, icon: .tile(Tile(symbol: "folder", color: .gray, size: 24))) { store.file(page, to: .folder(f.id)) })
            }
        }
        let needle = text.trimmingCharacters(in: .whitespaces)
        return needle.isEmpty ? out : out.filter { ($0.title + " " + $0.detail).localizedCaseInsensitiveContains(needle) }
    }

    var body: some View {
        Palette(prompt: "Move “\(page.name)” to…", text: $text, items: items) { withAnimation(Motion.popup) { store.filing = nil } }
    }
}
