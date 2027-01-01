import ServiceManagement
import SwiftUI

/// Settings takes the place of the page list and the preview in the library window.
struct SettingsView: View {
    @Environment(Store.self) private var store
    @AppStorage("sidebarHidden") private var sidebarHidden = false
    @FocusState private var typing: Bool

    var body: some View {
        VStack(spacing: 0) {
            bar
            GeometryReader { space in
                ScrollViewReader { proxy in
                    ScrollView {
                        VStack(spacing: 10) {
                            groups(wide: space.size.width >= ui(900, 1010))
                            ActivityView().id("activity")
                        }
                        .padding(.horizontal, inset).padding(.top, 4).padding(.bottom, ui(16, 21))
                        .frame(minHeight: space.size.height)
                    }
                    .onChange(of: store.showsActivity, initial: true) { _, wanted in
                        guard wanted else { return }
                        store.showsActivity = false
                        Task { withAnimation(Motion.popup) { proxy.scrollTo("activity", anchor: .top) } } // after the first layout
                    }
                }
            }
        }
        .foregroundStyle(Color.ink)
        .background(Color.canvas)
        .accessibilityElement(children: .contain).accessibilityLabel("Settings").accessibilityIdentifier("settings")
    }

    private let inset: CGFloat = 24

    private var bar: some View {
        HStack(spacing: 8) {
            Text("Settings").font(.system(size: ui(20, 24), weight: .semibold)).tracking(-0.4).accessibilityAddTraits(.isHeader)
            Spacer()
            // With the whole sidebar on screen, its rows lead back too. Esc always does.
            Button("Done") { store.settings = false }.buttonStyle(Pill()).keyboardShortcut(escTaken ? nil : .cancelAction)
                .opacity(sidebarHidden ? 1 : 0).allowsHitTesting(sidebarHidden).accessibilityIdentifier("settings-done")
        }
        .padding(.horizontal, inset)
        .frame(height: ui(52, 64))
    }

    /// Something else on screen closes with Esc first.
    private var escTaken: Bool {
        typing || store.findOpen || store.serverOpen || store.cacheImport.stage != .closed
    }

    @ViewBuilder private func groups(wide: Bool) -> some View {
        if wide {
            HStack(alignment: .top, spacing: 16) {
                VStack(spacing: 16) { tools; AlertSettings() }
                VStack(spacing: 16) { GeneralSettings(); HostingSettings(typing: $typing) }
            }
        } else {
            VStack(spacing: 16) { tools; GeneralSettings(); HostingSettings(typing: $typing); AlertSettings() }
        }
    }

    private var tools: some View {
        VStack(alignment: .leading, spacing: 6) {
            GroupTitle(text: "AI Tools")
            SetupView()
        }
        .accessibilityElement(children: .contain).accessibilityLabel("AI Tools")
    }
}

/// Opens Settings in the library window.
struct SettingsButton<Label: View>: View {
    @Environment(\.openWindow) private var openWindow
    var activity: Bool
    var label: Label

    init(activity: Bool = false, @ViewBuilder label: () -> Label) {
        self.activity = activity
        self.label = label()
    }

    var body: some View {
        Button {
            let store = Store.shared
            store.serverOpen = false
            store.findOpen = false
            store.settings = true
            if activity { store.showsActivity = true }
            openWindow(id: "main")
        } label: { label }
    }
}

private struct GeneralSettings: View {
    @Environment(Store.self) private var store
    @State private var atLogin = SMAppService.mainApp.status == .enabled

    var body: some View {
        @Bindable var display = Display.shared
        SettingsGroup(title: "General") {
            SettingsLine(title: "Interface size") {
                Segments(label: "Interface size", id: "settings-size", value: $display.size, options: DisplaySize.allCases.map { ($0, $0.name, "") })
            }
            SettingsSwitch(id: "open-at-login", title: "Open at login", on: $atLogin).onChange(of: atLogin) { _, on in
                guard on != (SMAppService.mainApp.status == .enabled) else { return }
                do {
                    if on { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
                } catch {
                    store.message = error.localizedDescription
                    atLogin = SMAppService.mainApp.status == .enabled
                }
            }
        }
    }
}

private struct HostingSettings: View {
    @Environment(Store.self) private var store
    var typing: FocusState<Bool>.Binding
    @State private var port = ""

    var body: some View {
        if let s = store.state?.settings {
            SettingsGroup(title: "Hosting and pages") {
                SettingsLine(title: "Port") { portField(s.port) }
                toggle("Share on local network", "Devices on the same Wi-Fi can open all hosted pages.", s.lan, "lan", shown: s.lan)
                toggle("Save web files for offline use", "Keep scripts, styles, fonts and images with new pages.", s.offline, "offline")
                SettingsLine(title: "Versions kept for each page") {
                    Menu(s.keepVersions == 0 ? "All" : "Latest \(s.keepVersions)") {
                        Picker("Versions kept for each page", selection: Binding(get: { s.keepVersions }, set: { store.send("PATCH", "settings", ["keepVersions": $0]) })) {
                            ForEach([5, 20, 50, 100], id: \.self) { Text("Latest \($0)").tag($0) }
                            Text("All").tag(0)
                        }
                        .pickerStyle(.inline).labelsHidden()
                    }
                    .menuStyle(.borderlessButton).fixedSize()
                    .accessibilityLabel("Versions kept for each page").accessibilityValue(s.keepVersions == 0 ? "All" : "Latest \(s.keepVersions)").accessibilityIdentifier("settings-keep-versions")
                }
                SettingsLine(title: "Library") {
                    Button("Show in Finder") { NSWorkspace.shared.open(URL(filePath: store.state?.dataDir ?? "/")) }.buttonStyle(Pill(small: true))
                        .accessibilityLabel("Show Library in Finder").accessibilityIdentifier("settings-library")
                }
            }
        }
    }

    private func portField(_ saved: Int) -> some View {
        let shape = RoundedRectangle(cornerRadius: 7, style: .continuous)
        return TextField("Port", text: $port)
            .textFieldStyle(.plain).monospacedDigit().multilineTextAlignment(.trailing).focused(typing)
            .accessibilityLabel("Port").accessibilityIdentifier("settings-port")
            .padding(.horizontal, 9).frame(width: 72, height: ui(25, 29))
            .background(Color.wash, in: shape)
            .overlay { shape.strokeBorder(typing.wrappedValue ? Color.accent : .line, lineWidth: typing.wrappedValue ? 2 : 1) }
            .onSubmit(savePort)
            .onExitCommand { port = String(saved); typing.wrappedValue = false }
            .onAppear { port = String(saved) }
            .onChange(of: saved) { _, new in port = String(new) }
    }

    private func toggle(_ title: String, _ detail: String, _ on: Bool, _ key: String, shown: Bool = false) -> some View {
        SettingsSwitch(id: key, title: title, detail: detail, shown: shown, on: Binding(get: { on }, set: { store.send("PATCH", "settings", [key: $0]) }))
    }

    private func savePort() {
        guard let n = Int(port) else { port = String(store.state?.settings.port ?? 0); return }
        Task {
            if await !store.change("PATCH", "settings", ["port": n]) { port = String(store.state?.settings.port ?? 0) }
        }
    }
}

struct GroupTitle: View {
    var text: String
    var body: some View {
        Text(text).font(.system(size: ui(12, 13), weight: .semibold)).foregroundStyle(Color.dim).accessibilityAddTraits(.isHeader)
    }
}

/// A white group of settings with its name above it.
struct SettingsGroup<Content: View>: View {
    var title: String
    var note = ""
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            GroupTitle(text: title)
            VStack(spacing: 0) { content }.groupPaper()
            if !note.isEmpty { Text(note).font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).fixedSize(horizontal: false, vertical: true) }
        }
        .accessibilityElement(children: .contain).accessibilityLabel(title)
    }
}

extension View {
    /// The white sheet below a few rows.
    func groupPaper() -> some View { padding(.horizontal, 4).padding(.vertical, 3).paper() }
}

struct SettingsLine<Control: View>: View {
    var title: String
    var detail = "" // a tooltip, or a second line
    var shown = false
    @ViewBuilder var control: Control

    var body: some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 1) {
                Text(title).lineLimit(1)
                if shown { Text(detail).font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).lineLimit(1) }
            }
            Spacer(minLength: 12)
            control
        }
        .font(.system(size: ui(12, 13)))
        .padding(.horizontal, 10).frame(height: ui(39, 47))
        .contentShape(Rectangle()).help(detail)
    }
}

struct SettingsSwitch: View {
    var id, title: String
    var detail = ""
    var shown = false
    @Binding var on: Bool

    var body: some View {
        SettingsLine(title: title, detail: detail, shown: shown) { Toggle(title, isOn: $on).rowSwitch().accessibilityHint(detail).accessibilityIdentifier("settings-\(id)") }
    }
}
