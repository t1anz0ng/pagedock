import SwiftUI

/// Connects AI agents: the drop folder, and the skill that teaches agents to use it.
struct SetupView: View {
    @Environment(Store.self) private var store
    @State private var skill: SkillInfo?
    @State private var copied = "" // which copy button was pressed last
    @State private var picked: Set<String> = []
    @State private var choosing = false // artifacts from the Claude app

    var body: some View {
        VStack(alignment: .leading, spacing: 20) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Connect your AI tools").font(.system(size: ui(18, 20), weight: .bold))
                Text("Any agent on this Mac can save pages here. It writes a file, tells PageDock, and the page shows up right away.")
                    .foregroundStyle(Color.dim).fixedSize(horizontal: false, vertical: true)
            }
            step("folder.fill", .blue, "Drop folder", "Agents write pages here. Folders inside become categories and folders in PageDock.") {
                HStack {
                    Text((store.state?.settings.dropDir ?? "").replacingOccurrences(of: NSHomeDirectory(), with: "~"))
                        .font(.system(size: ui(12, 13), design: .monospaced)).lineLimit(1).truncationMode(.middle)
                    Spacer()
                    Button("Show") { NSWorkspace.shared.open(URL(filePath: store.state?.settings.dropDir ?? "/")) }
                    Button("Change…") { chooseFolder() }
                }
            }
            step("wand.and.stars", .purple, "Skill", "Teaches agents where to write pages and how to notify PageDock.") {
                VStack(spacing: 8) {
                    ForEach(skill?.targets ?? []) { t in
                        HStack {
                            if !t.installed {
                                Toggle(t.name, isOn: Binding(get: { picked.contains(t.id) }, set: { if $0 { picked.insert(t.id) } else { picked.remove(t.id) } }))
                                    .toggleStyle(.checkbox).labelsHidden()
                            }
                            VStack(alignment: .leading, spacing: 1) {
                                HStack(spacing: 6) {
                                    Text(t.name)
                                    if t.detected && !t.installed { Badge(text: "Found on this Mac") }
                                }
                                Text(t.path.replacingOccurrences(of: NSHomeDirectory(), with: "~"))
                                    .font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).lineLimit(1).truncationMode(.middle).help(t.path)
                            }
                            Spacer()
                            if t.outdated { Button("Update") { set([t.id], true) } }
                            if t.installed {
                                if !t.outdated { Label("Installed", systemImage: "checkmark.circle.fill").foregroundStyle(Color.good).font(.system(size: ui(12, 13))) }
                                Button("Remove") { set([t.id], false) }
                            }
                        }
                    }
                    if skill?.targets.contains(where: { !$0.installed }) == true {
                        HStack {
                            Spacer()
                            Button("Install Skill") { set(picked.sorted(), true) }.disabled(picked.isEmpty)
                        }
                    }
                    Divider()
                    HStack {
                        Text("For another agent, paste the skill into its instructions.").font(.system(size: ui(11, 12))).foregroundStyle(Color.dim)
                        Spacer()
                        copyButton("Copy Skill", skill?.text)
                    }
                }
            }
            step("tray.and.arrow.down.fill", .orange, "Bring in existing pages", "You see a list first, and choose. Originals stay where they are.") {
                VStack(spacing: 8) {
                    way("With an agent", "Finds pages on this Mac and the artifacts in your Claude account.") {
                        if let link = AgentLink.claudeCode { Button("Import with Claude Code") { NSWorkspace.shared.open(link) } }
                        copyButton("Copy Prompt", skill?.migratePrompt)
                    }
                    Divider()
                    way("From the Claude app", "Artifacts you have opened in the Claude desktop app on this Mac. No agent needed.") {
                        Button("Choose…") { choosing = true }
                    }
                }
            }
            step("paperplane.fill", .green, "Try it", "Ask your agent:") {
                Text("Make a one-page HTML dashboard with sample data and save it to PageDock.")
                    .font(.system(size: ui(12, 13))).italic().textSelection(.enabled).fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .controlSize(.small)
        .buttonStyle(Pill())
        .foregroundStyle(Color.ink)
        .sheet(isPresented: $choosing) { CachedArtifactsView() }
        .task {
            skill = await store.skill()
            picked = Set(skill?.targets.filter { $0.detected && !$0.installed }.map(\.id) ?? [])
        }
    }

    private func step(_ symbol: String, _ color: Color, _ title: String, _ detail: String, @ViewBuilder content: () -> some View) -> some View {
        HStack(alignment: .top, spacing: 12) {
            Tile(symbol: symbol, color: color, size: 26)
            VStack(alignment: .leading, spacing: 8) {
                VStack(alignment: .leading, spacing: 1) {
                    Text(title).font(.system(size: ui(13, 14), weight: .semibold))
                    Text(detail).font(.system(size: ui(12, 13))).foregroundStyle(Color.dim).fixedSize(horizontal: false, vertical: true)
                }
                content()
                    .padding(10)
                    .background(.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
        }
    }

    private func way(_ title: String, _ detail: String, @ViewBuilder buttons: () -> some View) -> some View {
        HStack {
            VStack(alignment: .leading, spacing: 1) {
                Text(title)
                Text(detail).font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).fixedSize(horizontal: false, vertical: true)
            }
            Spacer()
            buttons()
        }
    }

    private func copyButton(_ title: String, _ text: String?) -> some View {
        Button(copied == title ? "Copied" : title) {
            store.copy(text ?? "")
            copied = title
        }
        .disabled(text == nil)
    }

    private func set(_ ids: [String], _ on: Bool) {
        Task {
            for id in ids {
                if let next = await store.skill(on ? "PUT" : "DELETE", id) {
                    skill = next
                    picked.remove(id)
                }
            }
        }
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
