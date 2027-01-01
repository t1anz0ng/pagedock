import SwiftUI

@main
struct PageDockApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    private let store = Store.shared

    var body: some Scene {
        Window("PageDock", id: "main") {
            MainView().environment(store).frame(minWidth: 900, minHeight: 560)
        }
        .windowStyle(.hiddenTitleBar)
        .defaultSize(width: 1280, height: 820)
        .commands { PageCommands(store: store) }

        Settings { SettingsView().environment(store) }

        MenuBarExtra("PageDock", systemImage: "square.stack.3d.up") { MenuBarItems().environment(store) }
    }
}

final class AppDelegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_: Notification) {
        NSApp.setActivationPolicy(.regular)
        Task { await Store.shared.start() }
    }

    // Pages stay available after the window closes; the menu bar icon shows that PageDock is running.
    func applicationShouldTerminateAfterLastWindowClosed(_: NSApplication) -> Bool { false }

    func applicationWillTerminate(_: Notification) { MainActor.assumeIsolated { Store.shared.stop() } }
}

struct MainView: View {
    @Environment(Store.self) private var store
    @AppStorage("sidebarHidden") private var sidebarHidden = false

    var body: some View {
        @Bindable var store = store
        HStack(spacing: 0) {
            if !sidebarHidden { Sidebar().frame(width: max(ui(224), 204)) }
            content.padding(.vertical, 8).padding(.trailing, 8).padding(.leading, sidebarHidden ? 8 : 0)
                .padding(.top, sidebarHidden ? 24 : 0)
        }
        .font(.system(size: pt(13)))
        .controlSize(Display.shared.size.controls)
        .animation(Motion.layout, value: Display.shared.size)
        .ignoresSafeArea()
        .background(Color.canvas.ignoresSafeArea())
        .overlay {
            ZStack {
                if store.findOpen { QuickFind() }
                if let page = store.filing { PlacePicker(page: page) }
            }
            .animation(Motion.quick, value: store.findOpen)
            .animation(Motion.quick, value: store.filing)
        }
        .animation(Motion.layout, value: store.pageID == nil)
        .sheet(isPresented: $store.setupOpen, onDismiss: { Task { await store.finishSetup() } }) {
            VStack(alignment: .trailing, spacing: 20) {
                SetupView()
                Button("Done") { store.setupOpen = false }.keyboardShortcut(.defaultAction)
            }
            .padding(24).frame(width: 560)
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
            VStack(spacing: 12) {
                Image(systemName: "exclamationmark.triangle").font(.system(size: pt(28))).foregroundStyle(.orange)
                Text(failure).multilineTextAlignment(.center).textSelection(.enabled)
                Button("Start Again") { Task { await store.start() } }
            }
            .padding(40).frame(maxWidth: .infinity, maxHeight: .infinity).panel()
        } else if store.state == nil {
            ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity).panel()
        } else if store.place == .activity {
            ActivityView()
        } else {
            HStack(spacing: 8) {
                if let page = store.pageID.flatMap(store.page) {
                    LibraryView().frame(width: min(ui(340), 350))
                    DetailView(page: page)
                } else {
                    LibraryView()
                }
            }
        }
    }
}

struct PageCommands: Commands {
    var store: Store
    @AppStorage("sidebarHidden") private var sidebarHidden = false
    private var page: Page? { store.pageID.flatMap(store.page) }

    var body: some Commands {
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
            Button("Quick Find") { store.findOpen.toggle() }.keyboardShortcut("k")
            Button("Search List") { NotificationCenter.default.post(name: .focusSearch, object: nil) }.keyboardShortcut("f")
        }
        CommandGroup(replacing: .sidebar) {
            Button(sidebarHidden ? "Show Sidebar" : "Hide Sidebar") { withAnimation(Motion.layout) { sidebarHidden.toggle() } }
                .keyboardShortcut("s", modifiers: [.command, .control])
            DisplaySizePicker()
            Divider()
            Button("All Pages") { store.place = .all }.keyboardShortcut("1")
            Button("Inbox") { store.place = .inbox }.keyboardShortcut("2")
            Button("Favorites") { store.place = .favorites }.keyboardShortcut("3")
            Button("Activity") { store.place = .activity }.keyboardShortcut("4")
        }
        CommandMenu("Page") {
            Group {
                Button("Open in Browser") { if let page { store.open(page) } }.keyboardShortcut("o")
                Button("Copy Link") { if let page { store.copy(page.link) } }.keyboardShortcut("c", modifiers: [.command, .shift])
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

private struct MenuBarItems: View {
    @Environment(Store.self) private var store
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        if let s = store.state {
            Text(s.running ? "Hosting at localhost:\(String(s.settings.port))" : s.error.isEmpty ? "Hosting is paused" : s.error)
            Button(s.settings.hosting ? "Pause Hosting" : "Start Hosting") { store.send("PATCH", "settings", ["hosting": !s.settings.hosting]) }
            Divider()
            let favorites = store.pages(in: .favorites)
            Section(favorites.isEmpty ? "Recent" : "Favorites") {
                ForEach((favorites.isEmpty ? store.pages(in: .all) : favorites).prefix(8)) { p in Button(p.name) { store.open(p) } }
            }
            Button("New Page from Clipboard") { show(); store.addFromClipboard() }
            Divider()
        }
        Button("Open PageDock") { show() }
        Button("Quit PageDock") { NSApp.terminate(nil) }
    }

    private func show() {
        openWindow(id: "main")
        NSApp.activate()
    }
}
