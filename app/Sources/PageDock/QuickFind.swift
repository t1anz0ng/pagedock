import SwiftUI

struct PaletteItem: Identifiable {
    var id, title, detail: String
    var tile: Tile
    var run: () -> Void
}

/// A floating search field with a list that the arrow keys move through.
struct Palette: View {
    var prompt: String
    @Binding var text: String
    var items: [PaletteItem]
    var close: () -> Void
    @State private var index = 0
    @FocusState private var focused: Bool

    var body: some View {
        ZStack(alignment: .top) {
            Color.black.opacity(0.12).contentShape(Rectangle()).onTapGesture(perform: close)
            VStack(spacing: 0) {
                HStack(spacing: 10) {
                    Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                    TextField(prompt, text: $text)
                        .textFieldStyle(.plain).focused($focused)
                        .onSubmit(pick)
                        .onKeyPress(.downArrow) { index = min(index + 1, max(min(items.count, 10) - 1, 0)); return .handled }
                        .onKeyPress(.upArrow) { index = max(index - 1, 0); return .handled }
                        .onExitCommand(perform: close)
                }
                .font(.system(size: text(17))).padding(.horizontal, ui(16)).frame(height: ui(50))
                if !items.isEmpty {
                    Divider()
                    VStack(spacing: 1) {
                        ForEach(Array(items.prefix(10).enumerated()), id: \.element.id) { i, item in
                            HStack(spacing: 10) {
                                item.tile
                                Text(item.title).font(.system(size: text(13), weight: .medium)).lineLimit(1).layoutPriority(1)
                                Text(item.detail).font(.system(size: text(12))).foregroundStyle(.secondary).lineLimit(1)
                                Spacer()
                            }
                            .padding(.horizontal, ui(10)).frame(height: ui(34))
                            .background(i == index ? Color.accentColor.opacity(0.16) : .clear, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
                            .contentShape(Rectangle())
                            .onHover { if $0 { index = i } }
                            .onTapGesture { index = i; pick() }
                            .accessibilityElement(children: .combine).accessibilityAddTraits(.isButton)
                        }
                    }
                    .padding(ui(6))
                } else if !text.isEmpty {
                    Divider()
                    Text("Nothing found").foregroundStyle(.secondary).padding(ui(16))
                }
            }
            .frame(width: ui(580))
            .background(Color.panel, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).strokeBorder(.primary.opacity(0.1)))
            .shadow(color: .black.opacity(0.25), radius: 30, y: 12)
            .padding(.top, ui(110))
        }
        .ignoresSafeArea()
        .onAppear { focused = true }
        .onChange(of: text) { index = 0 }
        .transition(.opacity.combined(with: .scale(scale: 0.98)))
    }

    private func pick() {
        guard items.indices.contains(index) else { return }
        let item = items[index]
        close()
        item.run()
    }
}

/// ⌘K: jump to any page, category or folder by typing.
struct QuickFind: View {
    @Environment(Store.self) private var store
    @State private var text = ""
    @State private var hits: [SearchHit] = []

    private var items: [PaletteItem] {
        let needle = text.trimmingCharacters(in: .whitespaces)
        var out: [PaletteItem] = []
        if !needle.isEmpty {
            for c in store.state?.categories ?? [] where c.name.localizedCaseInsensitiveContains(needle) {
                out.append(PaletteItem(id: c.id, title: c.name, detail: "Category", tile: Tile(symbol: c.symbol, color: .named(c.color))) { store.place = .category(c.id) })
            }
            for f in store.state?.folders ?? [] where f.name.localizedCaseInsensitiveContains(needle) {
                out.append(PaletteItem(id: f.id, title: f.name, detail: store.category(f.categoryId)?.name ?? "", tile: Tile(symbol: "folder.fill", color: .gray)) { store.place = .folder(f.id) })
            }
        }
        let pages: [(Page, String)] = needle.isEmpty
            ? store.pages(in: .all).sorted { ($0.lastOpenedAt ?? $0.updatedAt) > ($1.lastOpenedAt ?? $1.updatedAt) }.map { ($0, "") }
            : hits.compactMap { h in store.page(h.pageId).map { ($0, h.snippet) } }
        for (p, snippet) in pages.prefix(12) {
            out.append(PaletteItem(id: p.id, title: p.name, detail: snippet.isEmpty ? store.location(of: p) : snippet, tile: Source.of(p.source).tile) {
                if !store.pages(in: store.place).contains(p) || store.place == .activity { store.place = .all }
                store.pageID = p.id
            })
        }
        return out
    }

    var body: some View {
        Palette(prompt: "Find a page, folder or any text inside a page", text: $text, items: items) { store.findOpen = false }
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
            out.append(PaletteItem(id: c.id, title: c.name, detail: "Category", tile: Tile(symbol: c.symbol, color: .named(c.color))) { store.file(page, to: .category(c.id)) })
            for f in store.state?.folders ?? [] where f.categoryId == c.id {
                out.append(PaletteItem(id: f.id, title: f.name, detail: c.name, tile: Tile(symbol: "folder.fill", color: .gray)) { store.file(page, to: .folder(f.id)) })
            }
        }
        let needle = text.trimmingCharacters(in: .whitespaces)
        return needle.isEmpty ? out : out.filter { ($0.title + " " + $0.detail).localizedCaseInsensitiveContains(needle) }
    }

    var body: some View {
        Palette(prompt: "Move “\(page.name)” to…", text: $text, items: items) { store.filing = nil }
    }
}
