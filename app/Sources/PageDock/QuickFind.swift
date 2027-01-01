import SwiftUI

/// ⌘K: jump to any page, category or folder by typing.
struct QuickFind: View {
    @Environment(Store.self) private var store
    @State private var text = ""
    @State private var hits: [SearchHit] = []
    @State private var index = 0
    @FocusState private var focused: Bool

    private struct Item: Identifiable {
        var id, title, detail: String
        var tile: Tile
        var run: () -> Void
    }

    private var items: [Item] {
        let needle = text.trimmingCharacters(in: .whitespaces)
        var out: [Item] = []
        if !needle.isEmpty {
            for c in store.state?.categories ?? [] where c.name.localizedCaseInsensitiveContains(needle) {
                out.append(Item(id: c.id, title: c.name, detail: "Category", tile: Tile(symbol: c.symbol, color: .named(c.color))) { store.place = .category(c.id) })
            }
            for f in store.state?.folders ?? [] where f.name.localizedCaseInsensitiveContains(needle) {
                out.append(Item(id: f.id, title: f.name, detail: store.category(f.categoryId)?.name ?? "", tile: Tile(symbol: "folder.fill", color: .gray)) { store.place = .folder(f.id) })
            }
        }
        let pages: [(Page, String)] = needle.isEmpty
            ? store.pages(in: .all).sorted { ($0.lastOpenedAt ?? $0.updatedAt) > ($1.lastOpenedAt ?? $1.updatedAt) }.map { ($0, "") }
            : hits.compactMap { h in store.page(h.pageId).map { ($0, h.snippet) } }
        for (p, snippet) in pages.prefix(12) {
            out.append(Item(id: p.id, title: p.name, detail: snippet.isEmpty ? store.location(of: p) : snippet, tile: Source.of(p.source).tile) {
                if !store.pages(in: store.place).contains(p) || store.place == .activity { store.place = .all }
                store.pageID = p.id
            })
        }
        return out
    }

    var body: some View {
        let items = items
        ZStack(alignment: .top) {
            Color.black.opacity(0.12).contentShape(Rectangle()).onTapGesture { store.findOpen = false }
            VStack(spacing: 0) {
                HStack(spacing: 10) {
                    Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                    TextField("Find a page, folder or any text inside a page", text: $text)
                        .textFieldStyle(.plain).focused($focused)
                        .onSubmit { pick(items) }
                        .onKeyPress(.downArrow) { index = min(index + 1, max(items.count - 1, 0)); return .handled }
                        .onKeyPress(.upArrow) { index = max(index - 1, 0); return .handled }
                        .onExitCommand { store.findOpen = false }
                }
                .font(.system(size: 17)).padding(.horizontal, 16).frame(height: 50)
                if !items.isEmpty {
                    Divider()
                    VStack(spacing: 1) {
                        ForEach(Array(items.prefix(10).enumerated()), id: \.element.id) { i, item in
                            HStack(spacing: 10) {
                                item.tile
                                Text(item.title).font(.system(size: 13, weight: .medium)).lineLimit(1).layoutPriority(1)
                                Text(item.detail).font(.system(size: 12)).foregroundStyle(.secondary).lineLimit(1)
                                Spacer()
                            }
                            .padding(.horizontal, 10).frame(height: 34)
                            .background(i == index ? Color.accentColor.opacity(0.16) : .clear, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
                            .contentShape(Rectangle())
                            .onHover { if $0 { index = i } }
                            .onTapGesture { index = i; pick(items) }
                            .accessibilityElement(children: .combine).accessibilityAddTraits(.isButton)
                        }
                    }
                    .padding(6)
                } else if !text.isEmpty {
                    Divider()
                    Text("Nothing found").foregroundStyle(.secondary).padding(16)
                }
            }
            .frame(width: 580)
            .background(Color.panel, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).strokeBorder(.primary.opacity(0.1)))
            .shadow(color: .black.opacity(0.25), radius: 30, y: 12)
            .padding(.top, 110)
        }
        .ignoresSafeArea()
        .onAppear { focused = true }
        .task(id: text) {
            index = 0
            let found = text.isEmpty ? [] : await store.find(text)
            if !Task.isCancelled { hits = found }
        }
    }

    private func pick(_ items: [Item]) {
        guard items.indices.contains(index) else { return }
        items[index].run()
        store.findOpen = false
    }
}
