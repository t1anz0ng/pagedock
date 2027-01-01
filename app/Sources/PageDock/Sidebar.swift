import SwiftUI

/// The library's places. Collapsed, it is a strip of icons that explain themselves.
struct Sidebar: View {
    @Environment(Store.self) private var store
    @AppStorage("closedCategories") private var closed = ""
    @AppStorage("sidebarHidden") private var narrow = false

    /// The strip is only as wide as the window's buttons above the icons, which move together for it.
    static func width(narrow: Bool) -> CGFloat { narrow ? Columns.strip : Columns.shared.width(.sidebar, strip: false) }

    private var closedIDs: Set<String> { Set(closed.split(separator: ",").map(String.init)) }

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Spacer()
                if !narrow {
                    IconButton("sidebar.left", "Collapse Sidebar (⌃⌘S)", color: .dim) { narrow = true }
                        .accessibilityIdentifier("sidebar-toggle")
                }
            }
            .padding(.trailing, ui(8, 12))
            .frame(height: ui(52, 64))

            if narrow {
                IconButton("sidebar.left", "Expand Sidebar (⌃⌘S)", color: .dim) { narrow = false }
                    .accessibilityIdentifier("sidebar-toggle")
                    .padding(.bottom, ui(8, 12))
            } else {
                HStack(spacing: 10) {
                    Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: ui(29, 32), height: ui(29, 32)).accessibilityHidden(true)
                    Text("PageDock").font(.system(size: ui(18, 21), weight: .semibold)).tracking(-0.5).fixedSize()
                    Spacer()
                }
                .padding(.horizontal, ui(18, 21)).padding(.top, ui(4, 8)).padding(.bottom, ui(12, 18))
            }

            ScrollView {
                VStack(alignment: .leading, spacing: 2) {
                    row(.all, "All pages", "square.grid.2x2", count: store.pages(in: .all).count)
                    row(.inbox, "Inbox", "tray", count: store.pages(in: .inbox).count)
                    row(.recent, "Recent", "clock", count: store.pages(in: .recent).count)
                    row(.favorites, "Favorites", "star", count: store.pages(in: .favorites).count)
                    let online = store.pages(in: .online).count
                    if online > 0 { row(.online, "Needs internet", "wifi", count: online) }

                    if narrow {
                        divider
                    } else {
                        HStack {
                            caption("Categories")
                            Spacer()
                            AddMenu()
                        }
                        .padding(.top, ui(8, 14))
                    }
                    ForEach(store.state?.categories ?? []) { category in
                        categoryRow(category)
                        if !narrow && !closedIDs.contains(category.id) {
                            ForEach(tree(category.id), id: \.folder.id) { item in folderRow(item.folder, depth: item.depth) }
                        }
                    }
                    if narrow { AddMenu().frame(maxWidth: .infinity) }

                    let sources = sourceCounts
                    if !sources.isEmpty {
                        if narrow { divider } else { caption("Made with").padding(.top, ui(10, 18)).padding(.bottom, 3) }
                        ForEach(sources, id: \.0) { id, count in
                            let source = Source.of(id)
                            SidebarRow(place: .source(id), title: source.name, count: count) { source.tile(size: ui(16, 18)) }
                        }
                    }
                }
                .padding(.horizontal, ui(10, 13))
                .padding(.bottom, 12)
                .animation(Motion.popup, value: closed)
            }
            .scrollIndicators(.never)

            VStack(spacing: ui(4, 8)) {
                ServerRow().padding(.horizontal, ui(8, 10))
                SettingsRow()
            }
            .padding(.horizontal, ui(10, 13)).padding(.top, 8).padding(.bottom, ui(10, 14))
        }
        .foregroundStyle(Color.ink)
        .background(SidebarGlass())
        .overlay(alignment: .trailing) { Color.line.frame(width: 1) }
        .accessibilityElement(children: .contain).accessibilityLabel("Sidebar").accessibilityIdentifier("sidebar")
    }

    private var divider: some View {
        Color.line.frame(width: 24, height: 1).frame(maxWidth: .infinity).padding(.vertical, ui(6, 8)).accessibilityHidden(true)
    }

    private func caption(_ text: String) -> some View {
        Text(text).font(.system(size: ui(11, 12), weight: .medium)).foregroundStyle(Color.dim).fixedSize()
            .padding(.leading, ui(8, 12)).accessibilityAddTraits(.isHeader)
    }

    private var sourceCounts: [(String, Int)] {
        Dictionary(grouping: store.pages(in: .all).filter { !$0.source.isEmpty }, by: \.source)
            .map { ($0.key, $0.value.count) }
            .sorted { $0.1 != $1.1 ? $0.1 > $1.1 : $0.0 < $1.0 }
    }

    private func tree(_ category: String, parent: String = "", depth: Int = 0) -> [(folder: Folder, depth: Int)] {
        store.folders(in: category, parent: parent).flatMap { [($0, depth)] + tree(category, parent: $0.id, depth: depth + 1) }
    }

    private func row(_ place: Place, _ title: String, _ symbol: String, count: Int = 0) -> some View {
        SidebarRow(place: place, title: title, count: count) {
            Image(systemName: symbol).font(.system(size: ui(13, 15))).foregroundStyle(Color.accent)
        }
    }

    private func categoryRow(_ c: Category) -> some View {
        let isClosed = closedIDs.contains(c.id)
        return SidebarRow(place: .category(c.id), title: c.name, count: store.pages(in: .category(c.id)).count, holdsPlace: narrow && holdsPlace(c)) {
            CategoryIcon(c, size: ui(13, 15))
        }
        .overlay(alignment: .leading) {
            if !narrow && !store.folders(in: c.id).isEmpty {
                Button {
                    var ids = closedIDs
                    if isClosed { ids.remove(c.id) } else { ids.insert(c.id) }
                    closed = ids.sorted().joined(separator: ",")
                } label: {
                    Image(systemName: "chevron.right").font(.system(size: 8, weight: .bold)).foregroundStyle(Color.dim)
                        .rotationEffect(.degrees(isClosed ? 0 : 90)).frame(width: 18, height: ui(30, 37)).contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .tip(isClosed ? "Show folders" : "Hide folders")
                .accessibilityLabel(isClosed ? "Show folders in \(c.name)" : "Hide folders in \(c.name)")
                .accessibilityIdentifier("sidebar-folders-\(c.id)")
            }
        }
        .accessibilityActions {
            if narrow { ForEach(tree(c.id), id: \.folder.id) { item in Button("Go to \(item.folder.name)") { store.go(.folder(item.folder.id)) } } }
        }
        .contextMenu {
            let folders = narrow ? tree(c.id) : []
            if !folders.isEmpty {
                Menu("Folders") {
                    ForEach(folders, id: \.folder.id) { item in
                        Button(String(repeating: "    ", count: item.depth) + item.folder.name) { store.go(.folder(item.folder.id)) }
                    }
                }
                Divider()
            }
            Button("New Folder…") { store.newFolder(in: .category(c.id)) }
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
                Divider()
                Menu("Emoji") {
                    ForEach(Emoji.common) { emoji in
                        Button("\(emoji.id)  \(emoji.name)") { store.send("PATCH", "categories/\(c.id)", ["emoji": emoji.id]) }
                    }
                }
            }
            if let all = store.state?.categories, let i = all.firstIndex(of: c) {
                Button("Move Up") { store.send("PATCH", "categories/\(c.id)", ["position": i - 1]) }.disabled(i == 0)
                Button("Move Down") { store.send("PATCH", "categories/\(c.id)", ["position": i + 1]) }.disabled(i == all.count - 1)
            }
            Divider()
            Button("Delete…", role: .destructive) { store.confirmDelete(.category(c.id)) }
        }
    }

    /// The selected place is a folder in this category. The strip has no rows for folders, so the category stands for them.
    private func holdsPlace(_ c: Category) -> Bool {
        if case .folder(let id) = store.place { store.folder(id)?.categoryId == c.id } else { false }
    }

    private func folderRow(_ f: Folder, depth: Int) -> some View {
        SidebarRow(place: .folder(f.id), title: f.name, count: store.pages(in: .folder(f.id)).count, depth: depth + 1) {
            Image(systemName: "folder").font(.system(size: ui(12, 14))).foregroundStyle(Color.dim)
        }
        .contextMenu {
            Button("New Folder Inside…") { store.newFolder(in: .folder(f.id)) }
            Button("Rename…") { store.naming = .init(target: .folder(f.id), text: f.name) }
            Menu("Move to") {
                ForEach(store.state?.categories ?? []) { c in
                    Button(c.name) { store.send("PATCH", "folders/\(f.id)", ["categoryId": c.id, "parentId": ""]) }
                }
            }
            Divider()
            Button("Delete…", role: .destructive) { store.confirmDelete(.folder(f.id)) }
        }
    }
}

private struct SidebarRow<Icon: View>: View {
    @Environment(Store.self) private var store
    var place: Place
    var title: String
    var count: Int
    var depth = 0
    var holdsPlace = false
    @ViewBuilder var icon: Icon
    @AppStorage("sidebarHidden") private var narrow = false
    @State private var targeted = false
    @State private var hover = false
    @State private var editing = false

    var body: some View {
        let editable = !narrow && store.name(of: place) != nil
        let selected = (store.place == place || holdsPlace) && !store.settings
        let full = Sidebar.width(narrow: false) - 2 * ui(10, 13)
        HStack(spacing: ui(8, 11)) {
            icon.frame(width: ui(16, 18)).accessibilityHidden(true)
            // The words stay in place and only fade, so that the icon is never apart from them on the way.
            Group {
                Text(title).font(.system(size: depth > 0 ? ui(12, 13) : ui(13, 14), weight: selected ? .semibold : .medium)).lineLimit(1)
                Spacer(minLength: 4)
                if count > 0 {
                    Text("\(count)").font(.system(size: ui(11, 12), weight: selected ? .semibold : .regular)).monospacedDigit()
                        .foregroundStyle(selected ? Color.accent : .dim)
                        .opacity(editable && (hover || editing) ? 0 : 1) // the edit button takes its place
                }
            }
            .opacity(narrow ? 0 : 1)
        }
        .foregroundStyle(selected ? Color.accent : .ink)
        .padding(.leading, narrow ? 12 : depth > 0 ? ui(39, 43) + CGFloat(depth - 1) * 14 : 19)
        .padding(.trailing, ui(10, 12))
        .frame(width: full, height: depth > 0 ? ui(27, 32) : ui(30, 37))
        .frame(width: narrow ? ui(40, 44) : full, alignment: .leading)
        .clipped()
        .background { SidebarHighlight(selected: selected, hover: hover, targeted: targeted) }
        .contentShape(Rectangle())
        .onTapGesture { store.go(place) }
        .dropDestination(for: Dropped.self) { items, _ in
            Dropped.handle(items, on: place, store: store)
        } isTargeted: { targeted = $0 }
        .tip(!narrow ? "" : count > 0 ? "\(title) · \(count)" : title, beside: true, now: targeted)
        .frame(maxWidth: .infinity)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(title)
        .accessibilityValue(count == 0 ? "" : count == 1 ? "1 page" : "\(count) pages")
        .accessibilityAddTraits(selected ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("sidebar-\(place.saved)")
        .accessibilityAction { store.go(place) }
        .overlay(alignment: .trailing) {
            if editable { EditPlaceButton(place: place, id: "sidebar-edit-\(place.saved)", visible: hover, edge: .trailing, open: $editing).padding(.trailing, ui(3, 5)) }
        }
        .onHover { hover = $0 }
        .onChange(of: editing) { if !editing { hover = false } } // the row isn't told when the pointer left during the popover
    }
}

private struct SidebarHighlight: View {
    var selected, hover: Bool
    var targeted = false

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: ui(8, 10), style: .continuous)
        if targeted {
            shape.fill(Color.accent.opacity(0.2))
        } else if selected {
            shape.fill(Color(light: 0xFFFFFF, dark: 0x2E4C75).opacity(0.7)).shadow(color: .black.opacity(0.07), radius: 1.5, y: 1)
        } else if hover {
            shape.fill(Color.wash)
        }
    }
}

/// Settings, at the bottom of the sidebar. It is selected like a place while it is open.
private struct SettingsRow: View {
    @Environment(Store.self) private var store
    @AppStorage("sidebarHidden") private var narrow = false
    @State private var hover = false

    var body: some View {
        let selected = store.settings
        SettingsButton {
            HStack(spacing: ui(8, 10)) {
                Image(systemName: "gearshape").font(.system(size: ui(13, 15))).frame(width: ui(16, 18))
                if !narrow {
                    Text("Settings").font(.system(size: ui(12, 13), weight: selected ? .semibold : .medium)).fixedSize()
                    Spacer()
                }
            }
            .foregroundStyle(selected ? Color.accent : .ink)
            .padding(.horizontal, narrow ? 0 : ui(8, 10)).frame(width: narrow ? ui(40, 44) : nil, height: ui(28, 32))
            .background { SidebarHighlight(selected: selected, hover: hover) }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain).onHover { hover = $0 }
        .tip(narrow ? "Settings (⌘,)" : "", beside: true)
        .accessibilityLabel("Settings").accessibilityAddTraits(selected ? .isSelected : []).accessibilityIdentifier("sidebar-settings")
    }
}

struct AddMenu: View {
    @Environment(Store.self) private var store
    var body: some View {
        Menu {
            Button("Add Files…", systemImage: "doc.badge.plus") { store.chooseFiles() }
            Button("Paste Code", systemImage: "doc.on.clipboard") { store.addFromClipboard() }
            Button("Serve Folder in Place…", systemImage: "link") { store.chooseFiles(link: true) }
            Divider()
            Button("New Category…", systemImage: "square.stack.3d.up") { store.naming = .init(target: .newCategory) }
            Button("New Folder…", systemImage: "folder.badge.plus") { store.newFolder() }
        } label: {
            Image(systemName: "plus").font(.system(size: ui(12, 14), weight: .medium)).foregroundStyle(Color.dim)
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
        .tint(Color.dim)
        .fixedSize()
        .frame(width: ui(24, 28), height: ui(24, 28))
        .tip("Add", "Pages, folders and categories.")
        .accessibilityLabel("Add").accessibilityIdentifier("add")
    }
}

enum ServerStatus {
    case running, stopped, failed

    init(_ s: LibraryState) { self = s.running ? .running : s.error.isEmpty ? .stopped : .failed }

    var name: String {
        switch self {
        case .running: "Running"
        case .stopped: "Stopped"
        case .failed: "Failed"
        }
    }

    var dot: some View {
        let color: Color = switch self {
        case .running: Color(light: 0x21B565, dark: 0x21B565)
        case .stopped: .gray
        case .failed: Color(light: 0xF47732, dark: 0xF47732)
        }
        return Circle().fill(color).frame(width: 7, height: 7)
    }
}

/// One quiet line at the bottom of the sidebar. The address, switch and errors are a click away.
private struct ServerRow: View {
    @Environment(Store.self) private var store
    @AppStorage("sidebarHidden") private var narrow = false

    var body: some View {
        @Bindable var store = store
        if let s = store.state {
            let status = ServerStatus(s)
            Button { store.serverOpen.toggle() } label: {
                HStack(spacing: 7) {
                    if narrow {
                        // Without the words, the state needs a shape as well as a color.
                        switch status {
                        case .running: status.dot
                        case .stopped: Circle().strokeBorder(Color.dim, lineWidth: 1.5).frame(width: 8, height: 8)
                        case .failed: Image(systemName: "exclamationmark.triangle").font(.system(size: ui(13, 15)))
                        }
                    } else {
                        status.dot.frame(width: ui(16, 18))
                        Text("Server").font(.system(size: ui(11, 12))).fixedSize()
                        Spacer()
                        Text(status.name).font(.system(size: ui(11, 12))).fixedSize()
                        Image(systemName: "chevron.right").font(.system(size: 8, weight: .semibold))
                    }
                }
                .foregroundStyle(status == .failed ? Color.bad : .dim)
                .frame(width: narrow ? ui(40, 44) : nil, height: ui(26, 29)).contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .tip(narrow ? "Server · \(status.name)" : "", beside: true)
            .accessibilityLabel("Server").accessibilityValue(status.name).accessibilityIdentifier("sidebar-server")
            .popover(isPresented: $store.serverOpen, arrowEdge: narrow ? .trailing : .top) { ServerPopover(state: s).environment(store) }
        }
    }
}

struct ServerPopover: View {
    @Environment(Store.self) private var store
    var state: LibraryState

    var body: some View {
        let status = ServerStatus(state)
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                status.dot
                Text(status.name).font(.system(size: 13, weight: .semibold))
                Spacer()
                Group {
                    switch status {
                    case .running: Button("Stop") { store.send("PATCH", "settings", ["hosting": false]) }.buttonStyle(Pill()).accessibilityLabel("Stop Server")
                    case .stopped: Button("Start") { store.send("PATCH", "settings", ["hosting": true]) }.buttonStyle(Pill(primary: true)).accessibilityLabel("Start Server")
                    case .failed: Button("Retry") { store.send("POST", "retry") }.buttonStyle(Pill(primary: true))
                    }
                }
                .accessibilityIdentifier("server-switch")
            }
            address(state.baseUrl)
            if !state.lanUrl.isEmpty { address(state.lanUrl) }
            if !state.portNote.isEmpty {
                Text(state.portNote).font(.system(size: 12)).foregroundStyle(Color.dim).fixedSize(horizontal: false, vertical: true)
            }
            if status == .failed {
                VStack(alignment: .leading, spacing: 6) {
                    Label(state.error, systemImage: "exclamationmark.triangle").foregroundStyle(Color.bad).fixedSize(horizontal: false, vertical: true)
                    Button("Use another port") { store.send("PATCH", "settings", ["nextPort": true]) }
                        .buttonStyle(.plain).foregroundStyle(Color.accent).accessibilityIdentifier("server-next-port")
                }
                .font(.system(size: 12)).padding(10).frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.bad.opacity(0.1), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
            }
            SettingsButton(activity: true) { Text("Show activity") }.buttonStyle(.plain).font(.system(size: 12)).foregroundStyle(Color.accent)
                .accessibilityIdentifier("server-activity")
        }
        .padding(16).frame(width: 234)
    }

    private func address(_ url: String) -> some View {
        HStack(spacing: 2) {
            Button(url.replacingOccurrences(of: "http://", with: "")) {
                if let u = URL(string: url) { NSWorkspace.shared.open(u) }
            }
            .buttonStyle(.plain).font(.system(size: 12)).monospacedDigit().foregroundStyle(Color.dim)
            .disabled(!state.running).help("Open the library in your browser").accessibilityIdentifier("server-open")
            Spacer()
            IconButton("doc.on.doc", "Copy Address", color: .dim) { store.copy(url, said: "Address copied") }.accessibilityIdentifier("server-copy")
        }
    }
}
