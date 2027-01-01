import ServiceManagement
import SwiftUI

struct SettingsView: View {
    @Environment(Store.self) private var store
    @AppStorage("settingsTab") private var tab = "general"
    @State private var port = ""
    @State private var atLogin = SMAppService.mainApp.status == .enabled
    @State private var importing = ImportStage.closed

    var body: some View {
        TabView(selection: $tab) {
            general.tabItem { Label("General", systemImage: "gearshape") }.tag("general")
            SetupView(importing: $importing).padding(20).tabItem { Label("AI Tools", systemImage: "wand.and.stars") }.tag("tools")
            ActivityView().tabItem { Label("Activity", systemImage: "waveform.path.ecg") }.tag("activity")
        }
        .frame(width: tab == "activity" ? 620 : 510)
    }

    @ViewBuilder private var general: some View {
        if let s = store.state?.settings {
            Form {
                Section("Appearance") { DisplaySizePicker().pickerStyle(.segmented) }
                AlertSettings()
                Section("Hosting") {
                    TextField("Port", text: $port).onSubmit(savePort)
                        .onAppear { port = String(s.port) }
                        .onChange(of: s.port) { _, new in port = String(new) }
                    toggle("Share on local network", "Phones and computers on the same Wi-Fi can open your pages.", s.lan, "lan")
                }
                Section("Pages") {
                    toggle("Save web files for offline use", "Scripts, styles, fonts and images that a new page loads from the web are kept with it.", s.offline, "offline")
                    Picker("Versions kept for each page", selection: Binding(get: { s.keepVersions }, set: { store.send("PATCH", "settings", ["keepVersions": $0]) })) {
                        ForEach([5, 20, 50, 100], id: \.self) { Text("Latest \($0)").tag($0) }
                        Text("All").tag(0)
                    }
                    LabeledContent("Library") {
                        Button("Show in Finder") { NSWorkspace.shared.open(URL(filePath: store.state?.dataDir ?? "/")) }
                    }
                }
                Section {
                    Toggle("Open at login", isOn: $atLogin).onChange(of: atLogin) { _, on in
                        do {
                            if on { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
                        } catch {
                            store.message = error.localizedDescription
                            atLogin = SMAppService.mainApp.status == .enabled
                        }
                    }
                }
            }
            .formStyle(.grouped)
            .fixedSize(horizontal: false, vertical: true)
        }
    }

    private func toggle(_ title: String, _ detail: String, _ on: Bool, _ key: String) -> some View {
        Toggle(isOn: Binding(get: { on }, set: { store.send("PATCH", "settings", [key: $0]) })) {
            Text(title)
            Text(detail)
        }
    }

    private func savePort() {
        guard let n = Int(port) else { port = String(store.state?.settings.port ?? 0); return }
        Task {
            if await !store.change("PATCH", "settings", ["port": n]) { port = String(store.state?.settings.port ?? 0) }
        }
    }
}
