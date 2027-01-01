import SwiftUI

/// Connects AI agents: the drop folder, and the skill that teaches agents to use it.
struct SetupView: View {
    @Environment(Store.self) private var store
    @State private var skill: SkillInfo?
    @State private var copied = false

    var body: some View {
        VStack(alignment: .leading, spacing: 20) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Connect your AI tools").font(.system(size: 20, weight: .bold))
                Text("Any agent on this Mac can save pages here. It writes a file, tells PageDock, and the page shows up right away.")
                    .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            }
            step("folder.fill", .blue, "Drop folder", "Agents write pages here. Folders inside become categories and folders in PageDock.") {
                HStack {
                    Text((store.state?.settings.dropDir ?? "").replacingOccurrences(of: NSHomeDirectory(), with: "~"))
                        .font(.system(size: 12, design: .monospaced)).lineLimit(1).truncationMode(.middle)
                    Spacer()
                    Button("Show") { NSWorkspace.shared.open(URL(filePath: store.state?.settings.dropDir ?? "/")) }
                    Button("Change…") { chooseFolder() }
                }
            }
            step("wand.and.stars", .purple, "Skill", "Teaches agents where to write pages and how to notify PageDock.") {
                VStack(spacing: 8) {
                    ForEach(skill?.targets ?? []) { t in
                        HStack {
                            VStack(alignment: .leading, spacing: 1) {
                                Text(t.name)
                                Text(t.path.replacingOccurrences(of: NSHomeDirectory(), with: "~"))
                                    .font(.system(size: 11)).foregroundStyle(.secondary).lineLimit(1).truncationMode(.middle).help(t.path)
                            }
                            Spacer()
                            if t.installed && !t.outdated {
                                Label("Installed", systemImage: "checkmark.circle.fill").foregroundStyle(.green).font(.system(size: 12))
                                Button("Remove") { set(t, false) }
                            } else {
                                Button(t.outdated ? "Update" : "Install") { set(t, true) }
                            }
                        }
                    }
                    HStack {
                        Text("For another agent, paste the skill into its instructions.").font(.system(size: 11)).foregroundStyle(.secondary)
                        Spacer()
                        Button(copied ? "Copied" : "Copy Skill") {
                            store.copy(skill?.text ?? "")
                            copied = true
                        }
                        .disabled(skill == nil)
                    }
                }
            }
            step("paperplane.fill", .green, "Try it", "Then ask your agent:") {
                Text("Make a one-page HTML dashboard with sample data and save it to PageDock.")
                    .font(.system(size: 12.5)).italic().textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .controlSize(.small)
        .task { skill = await store.skill() }
    }

    private func step(_ symbol: String, _ color: Color, _ title: String, _ detail: String, @ViewBuilder content: () -> some View) -> some View {
        HStack(alignment: .top, spacing: 12) {
            Tile(symbol: symbol, color: color, size: 26)
            VStack(alignment: .leading, spacing: 8) {
                VStack(alignment: .leading, spacing: 1) {
                    Text(title).font(.system(size: 13, weight: .semibold))
                    Text(detail).font(.system(size: 12)).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }
                content()
                    .padding(10)
                    .background(.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
        }
    }

    private func set(_ t: SkillInfo.Target, _ on: Bool) {
        Task { if let next = await store.skill(on ? "PUT" : "DELETE", t.id) { skill = next } }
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
