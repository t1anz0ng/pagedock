import SwiftUI

@main
struct PageDockApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    private let store = Store.shared

    var body: some Scene {
        Window("PageDock", id: "main") {
            MainView().environment(store).frame(minWidth: 980, minHeight: 600)
        }
        .windowStyle(.hiddenTitleBar)
        .defaultSize(width: 1280, height: 820)
        .commands { PageCommands(store: store) }

        MenuBarExtra { MenuPanel().environment(store) } label: { MenuBarIcon(store: store) }
            .menuBarExtraStyle(.window)
    }
}

extension Notification.Name {
    /// Sent between copies of the app. Its object is the process id of the copy that should come to the front.
    static let showPageDock = Notification.Name("com.t1anz0ng.pagedock.show")
}

final class AppDelegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_: Notification) {
        NSApp.setActivationPolicy(.regular)
        // Otherwise Quit does nothing while a sheet is open.
        NotificationCenter.default.addObserver(forName: NSWindow.didBecomeKeyNotification, object: nil, queue: .main) { _ in
            MainActor.assumeIsolated {
                for window in NSApp.windows { window.preventsApplicationTerminationWhenModal = false }
            }
        }
        // An alert drops the accessibility label of its text field.
        NotificationCenter.default.addObserver(forName: NSWindow.willBeginSheetNotification, object: nil, queue: .main) { _ in
            DispatchQueue.main.async {
                guard Store.shared.naming != nil else { return }
                func name(_ view: NSView) {
                    if let field = view as? NSTextField, field.isEditable {
                        field.setAccessibilityLabel("Name")
                        field.setAccessibilityIdentifier("naming-name")
                    }
                    view.subviews.forEach(name)
                }
                for window in NSApp.windows { if let sheet = window.attachedSheet?.contentView { name(sheet) } }
            }
        }
        // Another copy of the app was opened. It asks this one to show itself, and quits.
        DistributedNotificationCenter.default().addObserver(forName: .showPageDock, object: String(getpid()), queue: .main) { _ in
            MainActor.assumeIsolated { Alerts.shared.showLibrary() }
        }
        Task { await Store.shared.start() }
    }

    func applicationDidBecomeActive(_: Notification) { MainActor.assumeIsolated { Store.shared.focusChanged() } }
    func applicationDidResignActive(_: Notification) { MainActor.assumeIsolated { Store.shared.focusChanged() } }

    // Pages stay available after the window closes; the menu bar icon shows that PageDock is running.
    func applicationShouldTerminateAfterLastWindowClosed(_: NSApplication) -> Bool { false }

    func applicationWillTerminate(_: Notification) { MainActor.assumeIsolated { Store.shared.stop() } }
}

struct MainView: View {
    @Environment(Store.self) private var store

    var body: some View {
        @Bindable var store = store
        HStack(spacing: 0) {
            let settings = store.showsSettings
            if !store.reading || settings {
                Sidebar().modifier(ColumnWidth(column: .sidebar)).transition(Motion.fromLeft)
            }
            // The library stays below Settings, so that it is as it was when Settings closes.
            content.opacity(settings ? 0 : 1).disabled(settings).allowsHitTesting(!settings)
                // Hiding alone leaves the groups inside in the accessibility tree.
                .accessibilityElement(children: settings ? .ignore : .contain).accessibilityHidden(settings)
                .overlay { if settings { SettingsView().transition(.opacity) } }
        }
        .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading) // as wide as the window, also while the columns don't fit yet
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { Columns.shared.window = $0 }
        .overlay(alignment: .leading) {
            let settings = store.showsSettings
            if !store.reading || settings { ColumnEdge(column: .sidebar) }
            if !store.reading && !settings && store.failure == nil && open { ColumnEdge(column: .library) }
        }
        .font(.system(size: ui(13, 14)))
        .controlSize(Display.shared.size.controls)
        .tint(.accent)
        .animation(Motion.popup, value: Display.shared.size)
        .ignoresSafeArea()
        // Clicks don't reach what is behind the palette. A notice stays above it, so the palette isn't modal.
        .accessibilityElement(children: store.findOpen || store.filing != nil ? .ignore : .contain).accessibilityHidden(store.findOpen || store.filing != nil)
        .background(TitleBar(sidebar: !store.reading || store.showsSettings))
        .overlay {
            if store.findOpen { QuickFind() }
            if let page = store.filing { PlacePicker(page: page) }
        }
        .overlay(alignment: .bottomTrailing) { WindowToast() }
        .animation(Motion.fade, value: store.settings)
        .animation(Motion.popup, value: store.findOpen)
        .animation(Motion.popup, value: store.filing)
        .sheet(isPresented: $store.setupOpen, onDismiss: {
            if store.cacheImport.stage != .copying { store.cacheImport.close() }
            Task { await store.finishSetup() }
        }) {
            let importing = store.cacheImport.stage
            VStack(alignment: .leading, spacing: 12) {
                Text("Connect your AI tools").font(.system(size: ui(16, 18), weight: .semibold)).accessibilityAddTraits(.isHeader)
                SetupView()
                HStack {
                    Spacer()
                    Button("Done") { store.setupOpen = false }.buttonStyle(Pill(primary: !importing.active))
                        .keyboardShortcut(importing.active ? nil : .defaultAction) // Return imports then
                        .disabled(importing == .copying).accessibilityIdentifier("setup-done")
                }
            }
            .foregroundStyle(Color.ink).padding(ui(16, 20)).frame(width: ui(470, 530)).background(Color.canvas)
        }
        .alert(store.naming?.title ?? "", isPresented: Binding(get: { store.naming != nil }, set: { if !$0 { store.naming = nil } }), presenting: store.naming) { naming in
            TextField("Name", text: Binding(get: { store.naming?.text ?? "" }, set: { store.naming?.text = $0 }))
            Button("Save") { store.commit(store.naming ?? naming) }
            Button("Cancel", role: .cancel) {}
        }
        .alert("PageDock", isPresented: Binding(get: { store.message != nil }, set: { if !$0 { store.message = nil } })) {
            Button("OK") {}
        } message: { Text(store.message ?? "") }
    }

    @ViewBuilder private var content: some View {
        if let failure = store.failure {
            message {
                Image(systemName: "exclamationmark.triangle").font(.system(size: 28)).foregroundStyle(Color.bad).accessibilityHidden(true)
                Text(failure).multilineTextAlignment(.center).textSelection(.enabled)
                Button("Start again") { Task { await store.start() } }.buttonStyle(Pill(primary: true)).accessibilityIdentifier("start-again")
            }
        } else if store.state == nil {
            message { ProgressView().accessibilityLabel("Starting") }
        } else if store.state?.pages.isEmpty == true {
            EmptyLibrary()
        } else {
            HStack(spacing: 0) {
                if !store.reading {
                    LibraryView().modifier(ColumnWidth(column: .library, fills: !open)).transition(Motion.fromLeft)
                }
                // Without an open page the list has the whole width.
                if let page = store.pageID.flatMap(store.page) {
                    DetailView(page: page).transition(Motion.fromRight)
                }
            }
            .clipped()
            .animation(Motion.layout, value: open)
        }
    }

    private var open: Bool { store.pageID.flatMap(store.page) != nil }

    private func message(@ViewBuilder _ content: () -> some View) -> some View {
        VStack(spacing: 12, content: content).padding(40).frame(maxWidth: .infinity, maxHeight: .infinity).background(Color.canvas)
    }
}

private struct TitleBar: View {
    @AppStorage("sidebarHidden") private var narrow = false
    var sidebar: Bool // on screen
    var body: some View { WindowButtons(barHeight: ui(52, 64), tight: narrow && sidebar) }
}

/// Centres the window's close, minimise and zoom buttons in the taller title bar.
struct WindowButtons: NSViewRepresentable {
    /// Space to leave for the buttons at the left of a bar.
    static let width: CGFloat = 84
    var barHeight: CGFloat
    /// Above the strip of icons the buttons are closer together and nearer the edge.
    var tight: Bool

    final class Finder: NSView {
        var tight = false { didSet { if tight != oldValue { place(moving: !Motion.reduced) } } }
        var barHeight: CGFloat = 52 { didSet { place() } }
        private var watching: [NSObjectProtocol] = []

        override func viewDidMoveToWindow() {
            watching.forEach(NotificationCenter.default.removeObserver)
            watching = []
            guard let window else { return }
            for name in [NSWindow.didResizeNotification, NSWindow.didBecomeKeyNotification, NSWindow.didResignKeyNotification, NSWindow.didExitFullScreenNotification] {
                watching.append(NotificationCenter.default.addObserver(forName: name, object: window, queue: .main) { [weak self] _ in
                    MainActor.assumeIsolated { self?.place() }
                })
            }
            // The system puts them back in its own place at times, such as when the screen is being shared.
            if let close = window.standardWindowButton(.closeButton) {
                close.postsFrameChangedNotifications = true
                watching.append(NotificationCenter.default.addObserver(forName: NSView.frameDidChangeNotification, object: close, queue: nil) { [weak self] _ in
                    DispatchQueue.main.async { self?.placeAgain() }
                })
            }
            DispatchQueue.main.async { [weak self] in self?.place() }
        }

        private func placeAgain() {
            guard let close = window?.standardWindowButton(.closeButton), close.frame.origin != origin(0, close) else { return }
            place()
        }

        private func origin(_ i: Int, _ button: NSButton) -> NSPoint {
            NSPoint(x: tight ? 7 + CGFloat(i) * 18 : 18 + CGFloat(i) * 20, y: (barHeight - button.frame.height) / 2)
        }

        private func place(moving: Bool = false) {
            guard let window, !window.styleMask.contains(.fullScreen),
                  let close = window.standardWindowButton(.closeButton), let bar = close.superview, let container = bar.superview else { return }
            container.frame = NSRect(x: 0, y: window.frame.height - barHeight, width: container.frame.width, height: barHeight)
            bar.frame.size.height = barHeight
            for (i, kind) in [NSWindow.ButtonType.closeButton, .miniaturizeButton, .zoomButton].enumerated() {
                guard let button = window.standardWindowButton(kind) else { continue }
                let origin = origin(i, button)
                if moving {
                    NSAnimationContext.runAnimationGroup {
                        $0.duration = 0.24
                        $0.timingFunction = CAMediaTimingFunction(controlPoints: 0.2, 0.8, 0.2, 1)
                        button.animator().setFrameOrigin(origin)
                    }
                } else {
                    button.setFrameOrigin(origin)
                }
            }
        }
    }

    func makeNSView(context: Context) -> Finder { Finder() }
    func updateNSView(_ view: Finder, context: Context) {
        view.barHeight = barHeight
        view.tight = tight
    }
}

/// By itself, so that it doesn't build the whole menu bar again while the sidebar moves.
private struct SidebarCommand: View {
    @AppStorage("sidebarHidden") private var hidden = false
    var body: some View {
        Button(hidden ? "Expand Sidebar" : "Collapse Sidebar") { hidden.toggle() }.keyboardShortcut("s", modifiers: [.command, .control])
    }
}

struct PageCommands: Commands {
    var store: Store
    /// The page on screen. Settings covers it, and then no command may change it.
    private var page: Page? { store.settings ? nil : store.pageID.flatMap(store.page) }

    var body: some Commands {
        CommandGroup(replacing: .appSettings) {
            SettingsButton { Text("Settings…") }.keyboardShortcut(",")
        }
        CommandGroup(replacing: .newItem) {
            Button("Add Files…") { store.chooseFiles() }.keyboardShortcut("n")
            Button("New Page from Clipboard") { store.addFromClipboard() }.keyboardShortcut("v", modifiers: [.command, .shift])
            Button("Serve Folder in Place…") { store.chooseFiles(link: true) }
            Divider()
            Button("New Folder…") { store.newFolder() }.keyboardShortcut("n", modifiers: [.command, .shift])
            Button("New Category…") { store.naming = .init(target: .newCategory) }.keyboardShortcut("n", modifiers: [.command, .option])
            Divider()
            Button("Connect AI Tools…") { store.setupOpen = true }
        }
        CommandGroup(after: .textEditing) {
            Button("Quick Open") { store.findOpen.toggle() }.keyboardShortcut("k")
            Button("Find Pages…") { store.findOpen = true }.keyboardShortcut("f")
        }
        CommandGroup(replacing: .sidebar) {
            SidebarCommand()
            DisplaySizePicker()
            Divider()
            Button("All Pages") { store.go(.all) }.keyboardShortcut("1")
            Button("Inbox") { store.go(.inbox) }.keyboardShortcut("2")
            Button("Recent") { store.go(.recent) }.keyboardShortcut("3")
            Button("Favorites") { store.go(.favorites) }.keyboardShortcut("4")
        }
        CommandMenu("Page") {
            Button("Open in Browser") { if let page { store.open(page) } }.keyboardShortcut("o").disabled(page == nil)
            Group {
                Button("Copy Link") { if let page = store.foundPage ?? page { store.copyLink(page) } }.keyboardShortcut("c", modifiers: [.command, .shift])
                Button("Copy for Agent") { if let page = store.foundPage ?? page { store.copyForAgent(page) } }.keyboardShortcut("c", modifiers: [.command, .option])
            }
            .disabled((store.foundPage ?? page) == nil)
            Group {
                Button(store.reading ? "Back to Library" : "Read") { withAnimation(Motion.layout) { store.reading.toggle() } }
                Button("Reload Preview") { NotificationCenter.default.post(name: .reloadPreview, object: nil) }.keyboardShortcut("r")
                Divider()
                Button("Move to…") { store.filing = page }.keyboardShortcut("m", modifiers: [.command, .shift])
                Button("Rename…") { if let page { store.naming = .init(target: .page(page.id), text: page.name) } }
                Button("Add New Version…") { if let page { store.chooseFiles(version: page) } }.disabled(page?.isLinked == true)
                Button("Delete…") { if let page { store.delete(page) } }.keyboardShortcut(.delete)
            }
            .disabled(page == nil)
        }
    }
}

/// What the menu bar icon shows.
private struct MenuPanel: View {
    @Environment(Store.self) private var store
    @Environment(\.openWindow) private var openWindow
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 9) {
                Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 24, height: 24).accessibilityHidden(true)
                Text("PageDock").font(.system(size: 15, weight: .semibold))
                Spacer()
                IconButton("gearshape", "Settings", color: .dim) { store.settings = true; show() }.accessibilityIdentifier("menu-settings")
            }
            .padding(.horizontal, 6)
            if let s = store.state {
                let status = ServerStatus(s)
                HStack(spacing: 8) {
                    status.dot
                    Text(status == .running ? "localhost:\(String(s.settings.port))" : status == .failed ? s.error : "Server").lineLimit(2)
                    Spacer()
                    Button(status == .running ? "Stop" : status == .failed ? "Retry" : "Start") {
                        if status == .failed { store.send("POST", "retry") } else { store.send("PATCH", "settings", ["hosting": status == .stopped]) }
                    }
                    .buttonStyle(Pill())
                    .accessibilityLabel(status == .running ? "Stop Server" : status == .failed ? "Retry" : "Start Server").accessibilityIdentifier("menu-server-switch")
                }
                .font(.system(size: 12)).foregroundStyle(Color.dim).padding(.horizontal, 6).padding(.vertical, 6)
                let pages = store.pages(in: .all).prefix(4)
                if !pages.isEmpty {
                    Text("Latest").font(.system(size: 11, weight: .medium)).foregroundStyle(Color.dim).padding(.leading, 6).padding(.bottom, 2).accessibilityAddTraits(.isHeader)
                    ForEach(pages) { page in MenuPage(page: page) { store.open(page); dismiss() } }
                }
            }
            Color.line.frame(height: 1).padding(.vertical, 6)
            MenuLine(id: "menu-library", title: "Open library", symbol: "square.grid.2x2") { show() }
            MenuLine(id: "menu-quick-open", title: "Quick open", symbol: "magnifyingglass") { show(); store.findOpen = true }
            MenuLine(id: "menu-paste", title: "New page from clipboard", symbol: "doc.on.clipboard") { show(); store.addFromClipboard() }
            MenuLine(id: "menu-quit", title: "Quit PageDock", symbol: "power") { NSApp.terminate(nil) }
        }
        .foregroundStyle(Color.ink)
        .padding(10).frame(width: 300)
    }

    private func show() {
        openWindow(id: "main")
        NSApp.activate()
        dismiss()
    }
}

private struct MenuPage: View {
    @Environment(Store.self) private var store
    var page: Page
    var open: () -> Void
    @State private var hover = false
    @State private var copied = 0 // how often, so that each time counts anew
    @State private var showsCopied = false

    var body: some View {
        HStack(spacing: 10) {
            HStack(spacing: 10) {
                Thumb(page: page, width: 46, height: 34, radius: 6)
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text(page.name).font(.system(size: 13, weight: .semibold)).lineLimit(1)
                        if let news = store.news(page) { Badge(text: news.rawValue, color: news == .new ? .accent : .good) }
                    }
                    Text(store.location(of: page)).font(.system(size: 11)).foregroundStyle(Color.dim).lineLimit(1)
                }
                Spacer(minLength: 0)
            }
            .accessibilityElement(children: .ignore).accessibilityLabel(page.name)
            .accessibilityValue([store.news(page)?.rawValue, store.location(of: page)].compactMap { $0 }.joined(separator: ", "))
            .accessibilityAddTraits(.isButton).accessibilityHint("Opens in the browser")
            .accessibilityIdentifier("menu-page-\(page.id)").accessibilityAction(.default, open)
            // The window may be closed, so the button itself says that it worked.
            IconButton(showsCopied ? "checkmark" : "doc.on.doc", "Copy Link", color: showsCopied ? .good : .dim) {
                store.copy(page.link)
                copied += 1
            }
            .accessibilityValue(showsCopied ? "Copied" : "").accessibilityIdentifier("menu-copy-link-\(page.id)")
            .task(id: copied) {
                showsCopied = copied > 0
                try? await Task.sleep(for: .seconds(1.5))
                if !Task.isCancelled { showsCopied = false }
            }
        }
        .padding(.horizontal, 6).frame(height: 49)
        .background(hover ? Color.wash : .clear, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
        .contentShape(Rectangle()).onTapGesture(perform: open).onHover { hover = $0 }
    }
}

private struct MenuLine: View {
    var id, title, symbol: String
    var action: () -> Void
    @State private var hover = false

    var body: some View {
        Button(action: action) {
            HStack(spacing: 10) {
                Image(systemName: symbol).frame(width: 18).accessibilityHidden(true)
                Text(title)
                Spacer()
            }
            .font(.system(size: 13)).padding(.horizontal, 6).frame(height: 30)
            .background(hover ? Color.wash : .clear, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain).onHover { hover = $0 }.accessibilityIdentifier(id)
    }
}
