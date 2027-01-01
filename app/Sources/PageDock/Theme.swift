import SwiftUI

extension Color {
    init(light: UInt32, dark: UInt32) {
        func make(_ v: UInt32) -> NSColor {
            NSColor(srgbRed: CGFloat(v >> 16 & 255) / 255, green: CGFloat(v >> 8 & 255) / 255, blue: CGFloat(v & 255) / 255, alpha: 1)
        }
        self.init(nsColor: NSColor(name: nil) { $0.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? make(dark) : make(light) })
    }

    static let canvas = Color(light: 0xEFEFF1, dark: 0x19191B)
    static let panel = Color(light: 0xFFFFFF, dark: 0x242426)
    static let selectedRow = Color(light: 0xFFFFFF, dark: 0x38383B)
    static let chartBlue = Color(light: 0x257DE0, dark: 0x338CED)

    static let choices = ["blue", "teal", "green", "yellow", "orange", "red", "pink", "purple", "indigo", "gray"]
    static func named(_ name: String) -> Color {
        switch name {
        case "teal": .teal
        case "green": .green
        case "yellow": .yellow
        case "orange": .orange
        case "red": .red
        case "pink": .pink
        case "purple": .purple
        case "indigo": .indigo
        case "gray": .gray
        default: .blue
        }
    }
}

/// Every transition in the app uses one of these.
enum Motion {
    static let quick = Animation.snappy(duration: 0.18)
    static let layout = Animation.snappy(duration: 0.28)
}

struct PanelStyle: ViewModifier {
    func body(content: Content) -> some View {
        content
            .background(Color.panel)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(.primary.opacity(0.07)))
            .shadow(color: .black.opacity(0.04), radius: 2, y: 1)
    }
}

extension View {
    func panel() -> some View { modifier(PanelStyle()) }
}

/// The small coloured app-like icon used in lists.
struct Tile: View {
    var symbol: String?
    var letter = ""
    var color: Color
    var size: CGFloat = 20

    var body: some View {
        let size = ui(self.size)
        RoundedRectangle(cornerRadius: size * 0.27, style: .continuous)
            .fill(color.gradient)
            .frame(width: size, height: size)
            .overlay {
                if let symbol {
                    Image(systemName: symbol).font(.system(size: size * 0.5, weight: .semibold))
                } else {
                    Text(letter).font(.system(size: size * 0.55, weight: .bold, design: .rounded))
                }
            }
            .foregroundStyle(.white)
            .accessibilityHidden(true)
    }
}

/// The AI service or tool a page came from.
struct Source: Identifiable {
    var id, name: String
    var color: Color

    static let known: [Source] = [
        .init(id: "claude", name: "Claude", color: Color(light: 0xD0704F, dark: 0xD0704F)),
        .init(id: "chatgpt", name: "ChatGPT", color: Color(light: 0x1F8F70, dark: 0x1F8F70)),
        .init(id: "gemini", name: "Gemini", color: Color(light: 0x4A7DEB, dark: 0x4A7DEB)),
        .init(id: "cursor", name: "Cursor", color: Color(light: 0x4B4B50, dark: 0x6A6A70)),
        .init(id: "deepseek", name: "DeepSeek", color: .indigo),
        .init(id: "kimi", name: "Kimi", color: Color(light: 0x2F3A52, dark: 0x5A6784)),
        .init(id: "qwen", name: "Qwen", color: .purple),
        .init(id: "doubao", name: "Doubao", color: .cyan),
        .init(id: "grok", name: "Grok", color: Color(light: 0x3A3A3C, dark: 0x636366)),
        .init(id: "v0", name: "v0", color: Color(light: 0x3A3A3C, dark: 0x636366)),
        .init(id: "lovable", name: "Lovable", color: .pink),
        .init(id: "copilot", name: "Copilot", color: .teal),
        .init(id: "perplexity", name: "Perplexity", color: .mint),
        .init(id: "manus", name: "Manus", color: .brown),
    ]

    static func of(_ id: String) -> Source {
        known.first { $0.id == id } ?? Source(id: id, name: id.isEmpty ? "Unknown" : id, color: .gray)
    }

    var tile: Tile {
        id.isEmpty ? Tile(symbol: "doc.richtext", color: .gray) : Tile(letter: String(name.prefix(1)).uppercased(), color: color)
    }
}

struct IconButton: View {
    var symbol: String
    var help: String
    var active = false
    var action: () -> Void
    @State private var hover = false

    init(_ symbol: String, _ help: String, active: Bool = false, action: @escaping () -> Void) {
        self.symbol = symbol
        self.help = help
        self.active = active
        self.action = action
    }

    var body: some View {
        Button(action: action) {
            Image(systemName: symbol)
                .font(.system(size: text(13), weight: .medium))
                .foregroundStyle(active ? Color.accentColor : .secondary)
                .frame(width: ui(26), height: ui(24))
                .background(.primary.opacity(hover ? 0.07 : 0), in: RoundedRectangle(cornerRadius: 6))
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover { hover = $0 }
        .help(help)
        .accessibilityLabel(help)
    }
}

struct Badge: View {
    var text: String
    var color: Color = .secondary
    var body: some View {
        Text(text)
            .font(.system(size: text(10.5), weight: .medium))
            .foregroundStyle(color)
            .padding(.horizontal, ui(6)).padding(.vertical, ui(2))
            .background(color.opacity(0.12), in: Capsule())
            .lineLimit(1)
            .fixedSize()
    }
}

/// What can be dropped on a list or a sidebar row: files from Finder, or a page from the list.
enum Dropped: Transferable {
    case page(String), file(URL)
    static let prefix = "pagedock-page:"

    static var transferRepresentation: some TransferRepresentation {
        ProxyRepresentation(importing: { (url: URL) in Dropped.file(url) })
        ProxyRepresentation(importing: { (text: String) in Dropped.page(text) })
    }

    @MainActor static func handle(_ items: [Dropped], on place: Place?, store: Store) -> Bool {
        var files: [URL] = []
        for item in items {
            switch item {
            case .page(let text) where text.hasPrefix(prefix):
                if let place { store.move(String(text.dropFirst(prefix.count)), to: place) }
            case .file(let url) where url.isFileURL: files.append(url)
            default: break
            }
        }
        if !files.isEmpty { store.add(files, to: place) }
        return true
    }
}
