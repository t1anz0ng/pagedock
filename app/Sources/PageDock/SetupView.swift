import SwiftUI

/// Connects AI agents: the Vault, and the skill that teaches agents to use it.
struct SetupView: View {
    @Environment(Store.self) private var store
    @State private var skill: SkillInfo?
    @State private var copied = "" // which copy button was pressed last
    @State private var explaining = false // what Claude Code will do

    var body: some View {
        let importing = store.cacheImport
        VStack(spacing: 0) {
            row("folder.fill", .blue, "Vault", "Agents write pages here. Folders inside become categories and folders in PageDock.") {
                let dir = store.state?.settings.dropDir ?? ""
                Button(dir.replacingOccurrences(of: NSHomeDirectory(), with: "~")) { NSWorkspace.shared.open(URL(filePath: dir)) }
                    .buttonStyle(.plain).foregroundStyle(Color.dim).lineLimit(1).truncationMode(.middle).help("Show in Finder")
                    .accessibilityLabel("Show Vault in Finder").accessibilityValue(dir).accessibilityIdentifier("setup-vault")
                if let vault = store.state?.vault, let problem = vault.problem {
                    Image(systemName: "exclamationmark.triangle").foregroundStyle(Color.bad).help(problem).accessibilityLabel(problem)
                    if vault.create { Button("Create Again") { store.send("POST", "vault/create") }.help("Creates the folder and puts all your pages in it.").accessibilityIdentifier("setup-vault-create") }
                    if !vault.gone { Button("Retry") { store.send("POST", "vault/retry") }.help(problem).accessibilityIdentifier("setup-vault-retry") }
                }
                Button("Change…") { chooseFolder() }.help("Copies the Vault to another folder. The old folder stays.")
                    .accessibilityLabel("Change Vault…").accessibilityIdentifier("setup-vault-change")
            }
            row("wand.and.stars", .purple, "Skill", "Teaches agents where to write pages and how to tell PageDock.") {
                ForEach(skill?.targets ?? []) { t in
                    Toggle(t.id == "claude" ? t.name : "Other agents", isOn: Binding(get: { t.installed }, set: { set(t.id, $0) }))
                        .toggleStyle(.checkbox).fixedSize().help("\(t.name)\n\(t.path)" + (t.edited ? "\nYou edited this copy, so it isn't updated. To get the current skill, turn this off and on. Your copy is kept beside it." : "")).accessibilityIdentifier("setup-skill-\(t.id)")
                }
                if let old = skill?.targets.filter(\.outdated), !old.isEmpty {
                    Button("Update") { Task { for t in old { if let next = await store.skill("PUT", t.id) { skill = next } } } }.help("The installed skill is from an older version of PageDock.")
                        .accessibilityLabel("Update Skill").accessibilityIdentifier("setup-skill-update")
                }
                copyButton("skill", "Copy Skill", "Copy the skill, to paste into another agent's instructions", skill?.text)
            }
            row("tray.and.arrow.down.fill", .orange, "Import", "You see a list first, and choose. Originals stay where they are.") {
                Button { if importing.stage == .closed { importing.open() } else { importing.close() } } label: {
                    HStack(spacing: 4) {
                        Text("Claude app")
                        Image(systemName: importing.stage == .closed ? "chevron.down" : "chevron.up").font(.system(size: 8, weight: .bold)).foregroundStyle(Color.dim)
                    }
                }
                .accessibilityLabel("Import from the Claude app").accessibilityValue(importing.stage == .closed ? "Closed" : "Open").accessibilityIdentifier("setup-import-claude-app")
                .help("Artifacts you have opened in the Claude desktop app on this Mac. No agent needed.")
                if let link = AgentLink.claudeCode {
                    Button("Claude Code…") { explaining = true }
                        .help("Pages on this Mac, and all artifacts in your Claude account.")
                        .accessibilityLabel("Import with Claude Code…").accessibilityIdentifier("setup-import-claude-code")
                        .alert("Import with Claude Code", isPresented: $explaining) {
                            Button("Open Claude Code") { NSWorkspace.shared.open(link) }.keyboardShortcut(.defaultAction)
                            Button("Cancel", role: .cancel) {}
                        } message: {
                            Text("Finds pages on this Mac, and all artifacts in your Claude account. Claude Code opens with the prompt filled in. Press Return there to start.")
                        }
                }
                copyButton("prompt", "Copy Prompt", "Copy the import prompt, for another agent", skill?.migratePrompt)
            }
            if importing.stage != .closed { CachedArtifactsView(model: importing).transition(.opacity) }
        }
        .groupPaper()
        .font(.system(size: ui(12, 13)))
        .controlSize(.small)
        .buttonStyle(Pill(small: true))
        .foregroundStyle(Color.ink)
        .task { skill = await store.skill() }
    }

    private func row(_ symbol: String, _ color: Color, _ title: String, _ detail: String, @ViewBuilder content: () -> some View) -> some View {
        HStack(spacing: 8) {
            Tile(symbol: symbol, color: color, size: ui(18, 20))
            Text(title).fontWeight(.medium).fixedSize().help(detail)
            Spacer(minLength: 8)
            content()
        }
        .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading) // a long row must not widen the window
        .padding(.horizontal, 10).frame(height: ui(39, 42))
    }

    private func copyButton(_ id: String, _ title: String, _ help: String, _ text: String?) -> some View {
        Button {
            store.copy(text ?? "")
            copied = id
            Task {
                try? await Task.sleep(for: .seconds(2.6))
                if copied == id { copied = "" }
            }
        } label: {
            ZStack { // the button keeps its width when the text changes
                Text(title).opacity(copied == id ? 0 : 1)
                Text("Copied").foregroundStyle(Color.good).opacity(copied == id ? 1 : 0)
            }
        }
        .help(help)
        .accessibilityLabel(title).accessibilityValue(copied == id ? "Copied" : "").accessibilityIdentifier("setup-copy-\(id)")
        .disabled(text == nil)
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
