import SwiftUI

let categorySymbols = [
    ("folder.fill", "Folder"),
    ("square.stack.3d.up.fill", "Stack"), ("briefcase.fill", "Work"), ("house.fill", "Home"), ("chart.bar.fill", "Charts"),
    ("book.fill", "Reading"), ("graduationcap.fill", "Study"), ("gamecontroller.fill", "Games"), ("paintbrush.fill", "Design"),
    ("hammer.fill", "Tools"), ("lightbulb.fill", "Ideas"), ("heart.fill", "Health"), ("airplane", "Travel"),
]

/// Opens what the context menu of a category or folder offers, as controls that stay in the accessibility tree.
struct EditPlaceButton: View {
    @Environment(Store.self) private var store
    var place: Place
    var id: String
    var visible = true // a sidebar row shows it only under the pointer
    var edge = Edge.bottom
    @Binding var open: Bool

    var body: some View {
        if let name = store.name(of: place) {
            Button { open = true } label: {
                // Only the drawing goes away, because a view with no opacity leaves the accessibility tree.
                Image(systemName: "pencil").font(.system(size: ui(12, 14))).foregroundStyle(visible || open ? Color.dim : .clear)
                    .frame(width: 24, height: 24).contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .tip(place.isFolder ? "Edit folder" : "Edit category")
            .accessibilityLabel("Edit \(name)").accessibilityIdentifier(id)
            .popover(isPresented: $open, arrowEdge: edge) { PlaceEditor(place: place) { open = false }.environment(store) }
        }
    }
}

/// Changes apply at once. The name is saved when the popover closes, unless Escape closes it.
private struct PlaceEditor: View {
    @Environment(Store.self) private var store
    var place: Place
    var close: () -> Void
    @State private var name = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            TextField("Name", text: $name)
                .textFieldStyle(.roundedBorder).controlSize(.regular)
                .onSubmit { rename(); close() }
                .onExitCommand { name = store.name(of: place) ?? ""; close() }
                .accessibilityLabel("Name").accessibilityIdentifier("edit-name").takesFocus()
            switch place {
            case .category(let id): if let category = store.category(id) { looks(category) }
            case .folder(let id): if let folder = store.folder(id) { home(folder) }
            default: EmptyView()
            }
            Color.line.frame(height: 1)
            HStack(spacing: 0) {
                if case .category(let id) = place, let all = store.state?.categories, let i = all.firstIndex(where: { $0.id == id }) {
                    IconButton("arrow.up", "Move Up", color: .dim) { patch(["position": i - 1]) }
                        .disabled(i == 0).opacity(i == 0 ? 0.4 : 1).accessibilityIdentifier("edit-up")
                    IconButton("arrow.down", "Move Down", color: .dim) { patch(["position": i + 1]) }
                        .disabled(i == all.count - 1).opacity(i == all.count - 1 ? 0.4 : 1).accessibilityIdentifier("edit-down")
                }
                IconButton("folder.badge.plus", place.isFolder ? "New Folder Inside…" : "New Folder…", color: .dim) { after { store.newFolder(in: place) } }
                    .accessibilityIdentifier("edit-new-folder")
                IconButton("trash", "Delete…", color: .dim) { after { store.confirmDelete(place) } }.accessibilityIdentifier("edit-delete")
                Spacer(minLength: 0)
                Button("Done", action: close).buttonStyle(Pill()).accessibilityIdentifier("edit-done")
            }
        }
        .foregroundStyle(Color.ink)
        .padding(16).frame(width: 234)
        .onAppear { name = store.name(of: place) ?? "" }
        .onDisappear(perform: rename)
        .accessibilityElement(children: .contain).accessibilityLabel(place.isFolder ? "Edit Folder" : "Edit Category").accessibilityIdentifier("edit-place")
    }

    @ViewBuilder private func looks(_ c: Category) -> some View {
        group("Color") {
            HStack(spacing: 0) {
                ForEach(Color.choices, id: \.self) { color in
                    let on = c.color == color
                    Button { patch(["color": color]) } label: {
                        Circle().fill(Color.named(color)).frame(width: 15, height: 15)
                            .overlay { if on { Image(systemName: "checkmark").font(.system(size: 8, weight: .bold)).foregroundStyle(.white) } }
                            .frame(width: 20, height: 22).contentShape(Rectangle())
                    }
                    .buttonStyle(.plain).tip(color.capitalized)
                    .accessibilityLabel(color.capitalized).accessibilityAddTraits(on ? .isSelected : []).accessibilityIdentifier("edit-color-\(color)")
                }
            }
        }
        group("Icon") {
            LazyVGrid(columns: Array(repeating: GridItem(.fixed(28), spacing: 0), count: 7), alignment: .leading, spacing: 2) {
                ForEach(categorySymbols, id: \.0) { symbol, title in
                    let on = c.symbol == symbol
                    Button { patch(["symbol": symbol]) } label: {
                        Image(systemName: symbol).font(.system(size: 13)).foregroundStyle(on ? Color.named(c.color) : .dim)
                            .frame(width: 28, height: 26)
                            .background(on ? Color.chosen : .clear, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain).tip(title)
                    .accessibilityLabel(title).accessibilityAddTraits(on ? .isSelected : []).accessibilityIdentifier("edit-icon-\(symbol)")
                }
            }
        }
    }

    private func home(_ f: Folder) -> some View {
        group("Category") {
            ScrollView {
                VStack(spacing: 0) {
                    ForEach(store.state?.categories ?? []) { c in
                        let on = c.id == f.categoryId
                        Button { if !on { patch(["categoryId": c.id, "parentId": ""]) } } label: {
                            HStack(spacing: 8) {
                                Image(systemName: c.symbol).font(.system(size: 12)).foregroundStyle(Color.named(c.color)).frame(width: 16)
                                Text(c.name).font(.system(size: 12)).lineLimit(1)
                                Spacer(minLength: 4)
                                if on { Image(systemName: "checkmark").font(.system(size: 10, weight: .semibold)).foregroundStyle(Color.accent) }
                            }
                            .frame(height: 26).contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(c.name).accessibilityAddTraits(on ? .isSelected : []).accessibilityIdentifier("edit-category-\(c.id)")
                    }
                }
            }
            .frame(maxHeight: 156).fixedSize(horizontal: false, vertical: true)
        }
    }

    private func group(_ title: String, @ViewBuilder _ content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title).font(.system(size: 11, weight: .medium)).foregroundStyle(Color.dim).accessibilityHidden(true)
            content()
        }
        .accessibilityElement(children: .contain).accessibilityLabel(title)
    }

    private func patch(_ body: [String: Any]) {
        switch place {
        case .category(let id): store.send("PATCH", "categories/\(id)", body)
        case .folder(let id): store.send("PATCH", "folders/\(id)", body)
        default: break
        }
    }

    private func rename() {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        if let old = store.name(of: place), !name.isEmpty, name != old { patch(["name": name]) }
    }

    /// A dialog can open only when the popover has gone.
    private func after(_ action: @escaping @MainActor @Sendable () -> Void) {
        close()
        // Not a task, because the question before a delete would hold up every other one.
        Timer.scheduledTimer(withTimeInterval: 0.3, repeats: false) { _ in MainActor.assumeIsolated(action) }
    }
}

extension Place {
    var isFolder: Bool { if case .folder = self { true } else { false } }
}

extension Store {
    /// The name of a category or folder, which people can change. Other places have none.
    func name(of place: Place) -> String? {
        switch place {
        case .category(let id): category(id)?.name
        case .folder(let id): folder(id)?.name
        default: nil
        }
    }

    func newFolder(in place: Place) {
        switch place {
        case .category(let id): naming = Naming(target: .newFolder(category: id, parent: ""))
        case .folder(let id): naming = Naming(target: .newFolder(category: folder(id)?.categoryId ?? "", parent: id))
        default: break
        }
    }

    func confirmDelete(_ place: Place) {
        guard let name = name(of: place) else { return }
        let n = pages(in: place).count
        let detail = n == 0 ? "It has no pages." : "Its \(n == 1 ? "page goes" : "\(n) pages go") to the Trash. Folders served in place are left alone."
        switch place {
        case .category(let id): confirmDelete("Delete “\(name)”?", detail, path: "categories/\(id)")
        case .folder(let id): confirmDelete("Delete “\(name)”?", detail, path: "folders/\(id)")
        default: break
        }
    }
}
