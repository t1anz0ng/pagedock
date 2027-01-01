import SwiftUI

/// Connects AI agents: the drop folder, and the skill that teaches agents to use it.
struct SetupView: View {
    /// Whether the list of artifacts from the Claude app is open, below the Import row.
    @Binding var importing: Bool
    @Environment(Store.self) private var store
    @State private var skill: SkillInfo?
    @State private var finished = "" // which button says for a moment that it is done
    @State private var explaining = false // what Claude Code will do

    var body: some View {
        VStack(spacing: 0) {
            row("folder.fill", .blue, "Drop folder", "Agents write pages here. Folders inside become categories and folders in PageDock.") {
                let dir = store.state?.settings.dropDir ?? ""
                Button(dir.replacingOccurrences(of: NSHomeDirectory(), with: "~")) { NSWorkspace.shared.open(URL(filePath: dir)) }
                    .buttonStyle(.plain).foregroundStyle(Color.dim).lineLimit(1).truncationMode(.middle).help("Show in Finder")
                Button("Change…") { chooseFolder() }
            }
            row("wand.and.stars", .purple, "Skill", "Teaches agents where to write pages and how to tell PageDock.") {
                ForEach(skill?.targets ?? []) { t in
                    Toggle(t.id == "claude" ? t.name : "Other agents", isOn: Binding(get: { t.installed }, set: { set(t.id, $0) }))
                        .toggleStyle(.checkbox).fixedSize().help("\(t.name)\n\(t.path)")
                }
                if let old = skill?.targets.filter(\.outdated), !old.isEmpty {
                    Button("Update") { Task { for t in old { if let next = await store.skill("PUT", t.id) { skill = next } } } }.help("The installed skill is from an older version of PageDock.")
                }
                copyButton("skill", "Copy Skill", "Copy the skill, to paste into another agent's instructions", skill?.text)
            }
            row("tray.and.arrow.down.fill", .orange, "Import", "You see a list first, and choose. Originals stay where they are.", last: true) {
                Button { importing.toggle() } label: {
                    label("import", "Imported") {
                        HStack(spacing: 4) {
                            Text("Claude app")
                            Image(systemName: importing ? "chevron.up" : "chevron.down").font(.system(size: 8, weight: .bold)).foregroundStyle(Color.dim)
                        }
                    }
                }
                .accessibilityValue(importing ? "Open" : "Closed")
                .help("Artifacts you have opened in the Claude desktop app on this Mac. No agent needed.")
                if let link = AgentLink.claudeCode {
                    Button("Claude Code…") { explaining = true }
                        .help("Pages on this Mac, and all artifacts in your Claude account.")
                        .alert("Import with Claude Code", isPresented: $explaining) {
                            Button("Open Claude Code") { NSWorkspace.shared.open(link) }.keyboardShortcut(.defaultAction)
                            Button("Cancel", role: .cancel) {}
                        } message: {
                            Text("Finds pages on this Mac, and all artifacts in your Claude account. Claude Code opens with the prompt filled in. Press Return there to start.")
                        }
                }
                copyButton("prompt", "Copy Prompt", "Copy the import prompt, for another agent", skill?.migratePrompt)
            }
            if importing {
                CachedArtifactsView { imported in
                    importing = false
                    if imported { confirm("import") }
                }
            }
        }
        .background(.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
        .font(.system(size: ui(12, 13)))
        .controlSize(.small)
        .buttonStyle(Pill(small: true))
        .foregroundStyle(Color.ink)
        .onDisappear { importing = false }
        .task { skill = await store.skill() }
    }

    private func row(_ symbol: String, _ color: Color, _ title: String, _ detail: String, last: Bool = false, @ViewBuilder content: () -> some View) -> some View {
        HStack(spacing: 8) {
            Tile(symbol: symbol, color: color, size: ui(18, 20))
            Text(title).fontWeight(.medium).fixedSize().help(detail)
            Spacer(minLength: 8)
            content()
        }
        .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading) // a long row must not widen the window
        .padding(.horizontal, 10).frame(height: ui(39, 47))
        .overlay(alignment: .bottom) { if !last { Color.line.frame(height: 1).padding(.leading, 36) } }
    }

    private func copyButton(_ id: String, _ title: String, _ help: String, _ text: String?) -> some View {
        Button {
            store.copy(text ?? "")
            confirm(id)
        } label: {
            label(id, "Copied") { Text(title) }
        }
        .help(help)
        .disabled(text == nil)
    }

    private func label(_ id: String, _ done: String, @ViewBuilder _ normal: () -> some View) -> some View {
        ZStack { // the button keeps its width when the text changes
            normal().opacity(finished == id ? 0 : 1)
            Text(done).foregroundStyle(Color.good).opacity(finished == id ? 1 : 0)
        }
    }

    private func confirm(_ id: String) {
        finished = id
        Task {
            try? await Task.sleep(for: .seconds(2.6))
            if finished == id { finished = "" }
        }
    }

    private func set(_ id: String, _ on: Bool) {
        Task { if let next = await store.skill(on ? "PUT" : "DELETE", id) { skill = next } }
    }

    private func chooseFolder() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.canCreateDirectories = true
        panel.prompt = "Use Folder"
        if panel.runModal() == .OK, let url = panel.url {
            store.send("PATCH", "settings", ["dropDir": url.path(percentEncoded: false)])
        }
    }
}
