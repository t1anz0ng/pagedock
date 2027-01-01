import SwiftUI

extension Color {
    init(light: UInt32, dark: UInt32) {
        func make(_ v: UInt32) -> NSColor {
            NSColor(srgbRed: CGFloat(v >> 16 & 255) / 255, green: CGFloat(v >> 8 & 255) / 255, blue: CGFloat(v & 255) / 255, alpha: 1)
        }
        self.init(nsColor: NSColor(name: nil) { $0.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? make(dark) : make(light) })
    }

    static let ink = Color(light: 0x20252D, dark: 0xF1F3F7)
    static let dim = Color(light: 0x616B79, dark: 0xB0B7C3)
    static let accent = Color(light: 0x1666DC, dark: 0x80B8FF)
    static let button = Color(light: 0x1767DE, dark: 0x1767DE)
    static let chosen = Color(light: 0xE4EFFF, dark: 0x293F61)
    static let list = Color(light: 0xFFFFFF, dark: 0x24252A)
    static let canvas = Color(light: 0xF5F6F9, dark: 0x1C1D21)
    static let good = Color(light: 0x16824D, dark: 0x51DE93)
    static let bad = Color(light: 0xB6431B, dark: 0xFFAD7E)
    static let gold = Color(light: 0xEA9B0D, dark: 0xFFC252)
    static let line = Color.primary.opacity(0.09)
    static let wash = Color.primary.opacity(0.05)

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

/// Every transition in the app uses one of these. With Reduce Motion they are short fades.
@MainActor enum Motion {
    static var reduced: Bool { NSWorkspace.shared.accessibilityDisplayShouldReduceMotion }
    static var fade: Animation { ease(0.14) }
    static var popup: Animation { ease(0.16) }
    static var notice: Animation { ease(0.18) }
    static var arrive: Animation { ease(0.22) }
    static var layout: Animation { ease(layoutSeconds) }

    static let layoutSeconds = 0.24
    static let curve = UnitCurve.bezier(startControlPoint: UnitPoint(x: 0.2, y: 0.8), endControlPoint: UnitPoint(x: 0.2, y: 1))

    private static func ease(_ seconds: Double) -> Animation { .timingCurve(curve, duration: reduced ? 0.09 : seconds) }

    /// The sidebar's words and icons while `Columns` moves its edge. With Reduce Motion all of it changes at once.
    static var columns: Animation? { reduced ? nil : ease(0.16) }

    static var leave: Animation { .linear(duration: reduced ? 0.09 : 0.14) }

    /// Floating panels rise a little and grow to full size.
    static var rise: AnyTransition { reduced ? .opacity : .opacity.combined(with: .offset(y: 8)).combined(with: .scale(scale: 0.98)) }
    static var fromLeft: AnyTransition { reduced ? .opacity : .opacity.combined(with: .offset(x: -12)) }
    static var fromRight: AnyTransition { reduced ? .opacity : .opacity.combined(with: .move(edge: .trailing)) }
    static var fromBelow: AnyTransition { reduced ? .opacity : .asymmetric(insertion: .opacity.combined(with: .offset(y: 7)), removal: .opacity) }
    static var fromNotch: AnyTransition {
        reduced ? .opacity : .asymmetric(insertion: .opacity.combined(with: .modifier(active: Squeeze(x: 0.86, y: 0.68), identity: Squeeze(x: 1, y: 1))), removal: .opacity)
    }
    static var fromTop: AnyTransition { reduced ? .opacity : .asymmetric(insertion: .opacity.combined(with: .offset(y: -8)), removal: .opacity) }
}

// `withAnimation` does nothing for a value in `@AppStorage`. What such a value changes needs `.animation(_:value:)` around it.

private struct Squeeze: ViewModifier {
    var x, y: CGFloat
    func body(content: Content) -> some View { content.scaleEffect(x: x, y: y, anchor: .top) }
}

/// Blurs what is behind the window.
private struct Backdrop: NSViewRepresentable {
    func makeNSView(context: Context) -> NSVisualEffectView {
        let view = NSVisualEffectView()
        view.material = .sidebar
        view.blendingMode = .behindWindow
        return view
    }

    func updateNSView(_: NSVisualEffectView, context: Context) {}
}

struct SidebarGlass: View {
    @Environment(\.accessibilityReduceTransparency) private var solid
    var body: some View {
        if solid {
            Color.canvas
        } else {
            Backdrop().overlay(Color(light: 0xEAF2FF, dark: 0x242C3D).opacity(0.78))
        }
    }
}

/// The look of floating controls and panels: bright inside edge, fine outline, short shadow.
private struct Glass<S: InsettableShape>: ViewModifier {
    @Environment(\.accessibilityReduceTransparency) private var solid
    @Environment(\.colorScheme) private var scheme
    var shape: S
    var floating: Bool
    var shadow = true

    func body(content: Content) -> some View {
        let fill = Color(light: 0xFFFFFF, dark: floating ? 0x2D3038 : 0x383A40)
        content
            .background {
                ZStack {
                    if floating && !solid { shape.fill(.regularMaterial) }
                    shape.fill(solid ? Color.list : fill.opacity(floating ? 0.95 : scheme == .dark ? 0.9 : 0.73))
                }
                .shadow(color: .black.opacity(!shadow ? 0 : floating ? 0.22 : 0.08), radius: floating ? 28 : 2, y: floating ? 14 : 1)
            }
            .overlay { shape.strokeBorder(.white.opacity(solid ? 0 : scheme == .dark ? 0.1 : 0.85)) }
            .overlay { shape.strokeBorder(Color.line).padding(-1) }
    }
}

extension View {
    func capsuleGlass() -> some View { modifier(Glass(shape: Capsule(), floating: false)) }
    func floatingGlass(_ radius: CGFloat, shadow: Bool = true) -> some View {
        modifier(Glass(shape: RoundedRectangle(cornerRadius: radius, style: .continuous), floating: true, shadow: shadow))
    }

    /// The white sheet that holds a page or its details.
    func paper() -> some View {
        let shape = RoundedRectangle(cornerRadius: ui(13, 16), style: .continuous)
        return background(Color.list).clipShape(shape)
            .overlay { shape.strokeBorder(Color.line) }
            .shadow(color: .black.opacity(0.05), radius: 2, y: 1)
    }
}

extension View {
    /// A switch at the end of a row that already names it.
    func rowSwitch() -> some View {
        toggleStyle(.switch).controlSize(Display.shared.size == .compact ? .mini : .small).labelsHidden().tint(Color.button)
    }
}

extension View {
    /// Puts the cursor in this text field when it appears, also in a popover and in the background. SwiftUI's own focus
    /// waits there, so an agent that works behind other apps would have to click the field first.
    func takesFocus() -> some View { background { FocusTaker().accessibilityHidden(true) } }
}

private struct FocusTaker: NSViewRepresentable {
    final class Marker: NSView {
        override func hitTest(_: NSPoint) -> NSView? { nil }

        override func viewDidMoveToWindow() {
            DispatchQueue.main.async { [weak self] in
                guard let self, let window else { return }
                let middle = convert(NSPoint(x: bounds.midX, y: bounds.midY), to: nil)
                func field(in view: NSView) -> NSTextField? {
                    if let field = view as? NSTextField, field.isEditable, field.convert(field.bounds, to: nil).contains(middle) { return field }
                    return view.subviews.lazy.compactMap(field).first
                }
                guard let field = window.contentView.flatMap(field), field.currentEditor() == nil else { return }
                window.makeKey() // a popover has a window of its own
                window.makeFirstResponder(field)
            }
        }
    }

    func makeNSView(context: Context) -> Marker { Marker() }
    func updateNSView(_: Marker, context: Context) {}
}

/// The small coloured app-like icon used in lists.
struct Tile: View {
    var symbol: String?
    var emoji = ""
    var letter = ""
    var color: Color
    var size: CGFloat = 20

    var body: some View {
        RoundedRectangle(cornerRadius: size * 0.27, style: .continuous)
            .fill(emoji.isEmpty ? AnyShapeStyle(color.gradient) : AnyShapeStyle(color.opacity(0.22))) // pale, to keep an emoji clear
            .frame(width: size, height: size)
            .overlay {
                if !emoji.isEmpty {
                    Text(emoji).font(.system(size: size * 0.58)).fixedSize()
                } else if let symbol {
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

    func tile(size: CGFloat) -> Tile {
        id.isEmpty ? Tile(symbol: "doc.richtext", color: .gray, size: size) : Tile(letter: String(name.prefix(1)).uppercased(), color: color, size: size)
    }
}

struct IconButton: View {
    var symbol: String
    var help: String
    var about: String
    var color: Color
    var glass: Bool
    var action: () -> Void
    @State private var hover = false

    init(_ symbol: String, _ help: String, about: String = "", color: Color = .ink, glass: Bool = false, action: @escaping () -> Void) {
        self.symbol = symbol
        self.help = help
        self.about = about
        self.color = color
        self.glass = glass
        self.action = action
    }

    var body: some View {
        let size = ui(28, 32)
        Button(action: action) {
            let icon = Image(systemName: symbol)
                .font(.system(size: ui(13, 15)))
                .foregroundStyle(color)
                .frame(width: size, height: size)
                .background(hover ? Color.wash : .clear, in: Circle())
                .contentShape(Circle())
            if glass { icon.capsuleGlass() } else { icon }
        }
        .buttonStyle(.plain)
        .onHover { hover = $0 }
        .tip(help, about)
        .accessibilityLabel(help.replacing(#/ \([^)]*\)$/#, with: "")) // the shortcut isn't part of the name
    }
}

/// A capsule button: blue when it is the main action, glass otherwise.
struct Pill: ButtonStyle {
    var primary = false
    var small = false // inside a row of settings
    @Environment(\.isEnabled) private var enabled

    func makeBody(configuration: Configuration) -> some View {
        let label = configuration.label
            .font(.system(size: ui(12, 13), weight: .medium)).lineLimit(1).fixedSize()
            .foregroundStyle(primary ? Color.white : .ink)
            .padding(.horizontal, small ? ui(9, 11) : ui(11, 14))
            .frame(height: small ? ui(23, 27) : primary ? ui(28, 34) : ui(28, 32))
            .contentShape(Capsule())
        Group {
            if primary { label.background(Color.button, in: Capsule()) } else { label.capsuleGlass() }
        }
        .opacity(!enabled ? 0.5 : configuration.isPressed ? 0.75 : 1)
    }
}

/// A row of choices in a capsule, with the chosen one raised.
struct Segments<Value: Hashable>: View {
    var label: String
    var id: String // for automation, with the option's own value after it
    @Binding var value: Value
    var options: [(Value, String, symbol: String)]
    var iconsOnly = false

    var body: some View {
        HStack(spacing: 2) {
            ForEach(options, id: \.0) { option, title, symbol in
                let picked = option == value
                Button { withAnimation(Motion.popup) { value = option } } label: {
                    HStack(spacing: 5) {
                        if !symbol.isEmpty { Image(systemName: symbol).font(.system(size: ui(11, 13))) }
                        if !iconsOnly { Text(title).font(.system(size: ui(12, 13), weight: .medium)).lineLimit(1).fixedSize() }
                    }
                    .foregroundStyle(picked ? Color.ink : .dim)
                    .padding(.horizontal, ui(10, 12)).frame(height: ui(23, 28))
                    .background {
                        if picked { Capsule().fill(Color(light: 0xFFFFFF, dark: 0x3B3D45)).shadow(color: .black.opacity(0.12), radius: 2, y: 1) }
                    }
                    .contentShape(Capsule())
                }
                .buttonStyle(.plain).tip(iconsOnly ? title : "").accessibilityLabel(title)
                .accessibilityAddTraits(picked ? .isSelected : []).accessibilityIdentifier("\(id)-\(option)")
            }
        }
        .padding(ui(2, 3))
        .background(Color.wash, in: Capsule())
        .overlay { Capsule().strokeBorder(Color.line) }
        .accessibilityElement(children: .contain).accessibilityLabel(label).accessibilityIdentifier(id)
    }
}

struct Badge: View {
    var text: String
    var color: Color = .dim
    var body: some View {
        Text(text)
            .font(.system(size: 10, weight: .medium))
            .foregroundStyle(color)
            .padding(.horizontal, 5).padding(.vertical, 2)
            .background(color.opacity(0.13), in: RoundedRectangle(cornerRadius: 5, style: .continuous))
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
