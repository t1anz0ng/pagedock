import SwiftUI

struct Sidebar: View {
    @Environment(Store.self) private var store
    @AppStorage("closedCategories") private var closed = ""

    private var closedIDs: Set<String> { Set(closed.split(separator: ",").map(String.init)) }

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 2) {
                Spacer()
                IconButton("magnifyingglass", "Quick Find (⌘K)") { store.findOpen = true }
                AddMenu()
            }
            .frame(height: 28) // lines up with the window buttons, which don't scale
            .padding(.trailing, 8)
            .padding(.top, 6)

            ScrollView {
                VStack(alignment: .leading, spacing: 1) {
                    row(.all, "All Pages", Tile(symbol: "square.stack.fill", color: .blue), count: store.pages(in: .all).count)
                    row(.inbox, "Inbox", Tile(symbol: "tray.fill", color: .teal), count: store.pages(in: .inbox).count)
                    row(.favorites, "Favorites", Tile(symbol: "star.fill", color: .yellow), count: store.pages(in: .favorites).count)
                    row(.activity, "Activity", Tile(symbol: "waveform.path.ecg", color: .pink))

                    ForEach(store.state?.categories ?? []) { category in
                        categoryRow(category)
                        if !closedIDs.contains(category.id) {
                            ForEach(tree(category.id), id: \.folder.id) { item in folderRow(item.folder, depth: item.depth) }
                        }
                    }

                    let sources = sourceCounts
                    if !sources.isEmpty {
                        Text("Made with").font(.system(size: pt(11), weight: .medium)).foregroundStyle(.secondary)
                            .padding(.leading, ui(10)).padding(.top, ui(18)).padding(.bottom, ui(4))
                        ForEach(sources, id: \.0) { id, count in
                            let source = Source.of(id)
                            row(.source(id), source.name, source.tile, count: count)
                        }
                    }
                }
                .padding(.horizontal, ui(8))
                .padding(.top, ui(10))
                .padding(.bottom, ui(16))
            }
            .scrollIndicators(.never)

            HostStatus()
        }
    }

    private var sourceCounts: [(String, Int)] {
        Dictionary(grouping: store.pages(in: .all).filter { !$0.source.isEmpty }, by: \.source)
            .map { ($0.key, $0.value.count) }
            .sorted { $0.1 != $1.1 ? $0.1 > $1.1 : $0.0 < $1.0 }
    }

    private func tree(_ category: String, parent: String = "", depth: Int = 0) -> [(folder: Folder, depth: Int)] {
        store.folders(in: category, parent: parent).flatMap { [($0, depth)] + tree(category, parent: $0.id, depth: depth + 1) }
    }

    private func row(_ place: Place, _ title: String, _ tile: Tile, count: Int = 0) -> some View {
        SidebarRow(place: place, title: title, count: count, indent: 0) { tile }
    }

    private func categoryRow(_ c: Category) -> some View {
        SidebarRow(place: .category(c.id), title: c.name, count: 0, indent: 0, heading: true) {
            Image(systemName: c.symbol).font(.system(size: pt(12), weight: .semibold)).foregroundStyle(Color.named(c.color)).frame(width: ui(20))
        } trailing: {
            let isClosed = closedIDs.contains(c.id)
            Button {
                var ids = closedIDs
                if isClosed { ids.remove(c.id) } else { ids.insert(c.id) }
                withAnimation(Motion.quick) { closed = ids.sorted().joined(separator: ",") }
            } label: {
                Image(systemName: "chevron.right").font(.system(size: pt(9), weight: .bold)).foregroundStyle(.tertiary)
                    .rotationEffect(.degrees(isClosed ? 0 : 90)).frame(width: ui(16), height: ui(16)).contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .opacity(store.folders(in: c.id).isEmpty ? 0 : 1)
            .accessibilityLabel(isClosed ? "Show folders" : "Hide folders")
        }
        .padding(.top, ui(14))
        .contextMenu {
            Button("New Folder…") { store.naming = .init(target: .newFolder(category: c.id, parent: "")) }
            Button("Rename…") { store.naming = .init(target: .category(c.id), text: c.name) }
            Menu("Color") {
                ForEach(Color.choices, id: \.self) { name in
                    Button(name.capitalized) { store.send("PATCH", "categories/\(c.id)", ["color": name]) }
                }
            }
            Menu("Icon") {
                ForEach(categorySymbols, id: \.0) { symbol, name in
                    Button { store.send("PATCH", "categories/\(c.id)", ["symbol": symbol]) } label: { Label(name, systemImage: symbol) }
                }
            }
            if let all = store.state?.categories, let i = all.firstIndex(of: c) {
                Button("Move Up") { store.send("PATCH", "categories/\(c.id)", ["position": i - 1]) }.disabled(i == 0)
                Button("Move Down") { store.send("PATCH", "categories/\(c.id)", ["position": i + 1]) }.disabled(i == all.count - 1)
            }
            Divider()
            Button("Delete…", role: .destructive) {
                store.confirmDelete("Delete “\(c.name)”?", contents(store.pages(in: .category(c.id)).count), path: "categories/\(c.id)")
            }
        }
    }

    private func folderRow(_ f: Folder, depth: Int) -> some View {
        SidebarRow(place: .folder(f.id), title: f.name, count: store.pages(in: .folder(f.id)).count, indent: CGFloat(depth) * ui(14)) {
            Image(systemName: "folder.fill").font(.system(size: pt(12))).foregroundStyle(.secondary).frame(width: ui(20))
        }
        .contextMenu {
            Button("New Folder Inside…") { store.naming = .init(target: .newFolder(category: f.categoryId, parent: f.id)) }
            Button("Rename…") { store.naming = .init(target: .folder(f.id), text: f.name) }
            Menu("Move to") {
                ForEach(store.state?.categories ?? []) { c in
                    Button(c.name) { store.send("PATCH", "folders/\(f.id)", ["categoryId": c.id, "parentId": ""]) }
                }
            }
            Divider()
            Button("Delete…", role: .destructive) {
                store.confirmDelete("Delete “\(f.name)”?", contents(store.pages(in: .folder(f.id)).count), path: "folders/\(f.id)")
            }
        }
    }

    private func contents(_ n: Int) -> String {
        n == 0 ? "It has no pages." : "Its \(n == 1 ? "page goes" : "\(n) pages go") to the Trash. Folders served in place are left alone."
    }
}

private let categorySymbols = [
    ("square.stack.3d.up.fill", "Stack"), ("briefcase.fill", "Work"), ("house.fill", "Home"), ("chart.bar.fill", "Charts"),
    ("book.fill", "Reading"), ("graduationcap.fill", "Study"), ("gamecontroller.fill", "Games"), ("paintbrush.fill", "Design"),
    ("hammer.fill", "Tools"), ("lightbulb.fill", "Ideas"), ("heart.fill", "Health"), ("airplane", "Travel"),
]

private struct SidebarRow<Icon: View, Trailing: View>: View {
    @Environment(Store.self) private var store
    var place: Place
    var title: String
    var count: Int
    var indent: CGFloat
    var heading = false
    @ViewBuilder var icon: Icon
    @ViewBuilder var trailing: Trailing
    @State private var targeted = false
    @State private var hover = false

    var body: some View {
        let selected = store.place == place
        HStack(spacing: 8) {
            icon
            Text(title).font(.system(size: pt(13), weight: heading ? .semibold : .regular)).lineLimit(1)
            Spacer(minLength: 4)
            if count > 0 { Text("\(count)").font(.system(size: pt(11))).monospacedDigit().foregroundStyle(.secondary) }
            trailing
        }
        .padding(.leading, ui(6) + indent)
        .padding(.trailing, ui(8))
        .frame(height: ui(28))
        .background {
            let shape = RoundedRectangle(cornerRadius: 7, style: .continuous)
            if targeted {
                shape.fill(Color.accentColor.opacity(0.2))
            } else if selected {
                shape.fill(Color.selectedRow).shadow(color: .black.opacity(0.1), radius: 1.5, y: 0.5)
            } else if hover {
                shape.fill(.primary.opacity(0.045))
            }
        }
        .contentShape(Rectangle())
        .onTapGesture { store.place = place }
        .onHover { hover = $0 }
        .dropDestination(for: Dropped.self) { items, _ in
            Dropped.handle(items, on: place, store: store)
        } isTargeted: { targeted = $0 }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(selected ? [.isButton, .isSelected] : .isButton)
        .accessibilityAction { store.place = place }
    }
}

extension SidebarRow where Trailing == EmptyView {
    init(place: Place, title: String, count: Int, indent: CGFloat, @ViewBuilder icon: () -> Icon) {
        self.init(place: place, title: title, count: count, indent: indent, icon: icon, trailing: { EmptyView() })
    }
}

struct AddMenu: View {
    @Environment(Store.self) private var store
    var body: some View {
        Menu {
            Button("Add Files…", systemImage: "doc.badge.plus") { store.chooseFiles() }
            Button("Paste HTML", systemImage: "doc.on.clipboard") { store.addFromClipboard() }
            Button("Serve Folder in Place…", systemImage: "link") { store.chooseFiles(link: true) }
            Divider()
            Button("New Category…", systemImage: "square.stack.3d.up") { store.naming = .init(target: .newCategory) }
            Button("New Folder…", systemImage: "folder.badge.plus") { store.newFolder() }
        } label: {
            Image(systemName: "plus").font(.system(size: pt(13), weight: .medium)).foregroundStyle(.secondary)
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
        .frame(width: ui(26), height: ui(24))
        .help("Add")
        .accessibilityLabel("Add")
    }
}

/// The server switch and address at the bottom of the sidebar.
private struct HostStatus: View {
    @Environment(Store.self) private var store
    @Environment(\.openSettings) private var openSettings

    var body: some View {
        if let s = store.state {
            VStack(alignment: .leading, spacing: 8) {
                if !s.error.isEmpty {
                    Text(s.error).font(.system(size: pt(11))).foregroundStyle(.red).fixedSize(horizontal: false, vertical: true)
                    HStack {
                        Button("Try Again") { store.send("POST", "retry") }
                        Button("Use Another Port") { store.send("PATCH", "settings", ["nextPort": true]) }
                    }
                    .controlSize(.small)
                }
                HStack(spacing: 8) {
                    Circle().fill(s.running ? Color.green : s.error.isEmpty ? .gray : .red).frame(width: ui(7), height: ui(7))
                    VStack(alignment: .leading, spacing: 1) {
                        Text(s.running ? "Hosting" : s.error.isEmpty ? "Paused" : "Not hosting").font(.system(size: pt(12), weight: .medium))
                        Text(verbatim: (s.lanUrl.isEmpty ? s.baseUrl : s.lanUrl).replacingOccurrences(of: "http://", with: ""))
                            .font(.system(size: pt(11))).foregroundStyle(.secondary).lineLimit(1)
                            .onTapGesture { if let u = URL(string: s.baseUrl) { NSWorkspace.shared.open(u) } }
                            .help("Open the library in your browser")
                    }
                    .layoutPriority(1)
                    Spacer(minLength: 0)
                    IconButton("gearshape", "Settings") { openSettings() }
                    Toggle("Hosting", isOn: Binding(get: { s.settings.hosting }, set: { store.send("PATCH", "settings", ["hosting": $0]) }))
                        .toggleStyle(.switch).controlSize(.mini).labelsHidden()
                }
            }
            .padding(.horizontal, ui(14))
            .padding(.vertical, ui(12))
        }
    }
}
