import SwiftUI

extension View {
    /// Explains an icon-only button soon after the pointer rests on it. The system decides when `help` shows, which is late
    /// or not at all, and the help of an outer view replaces that of a button inside it. So don't put `help` around this.
    func tip(_ title: String, _ about: String = "") -> some View { modifier(Tip(title: title, about: about)) }
}

private struct Tip: ViewModifier {
    var title, about: String
    @State private var anchor = TipAnchor()

    func body(content: Content) -> some View {
        content
            .background { Holder(anchor: anchor) }
            .onHover { inside in
                if inside && !title.isEmpty { TipPanel.shared.rest(on: anchor, title, about) } else { TipPanel.shared.leave(anchor) }
            }
            .accessibilityHint(about)
    }

    private struct Holder: NSViewRepresentable {
        var anchor: TipAnchor
        func makeNSView(context: Context) -> TipAnchor { anchor }
        func updateNSView(_: TipAnchor, context: Context) {}
    }
}

/// Knows where a button is on the screen.
private final class TipAnchor: NSView {
    override func hitTest(_: NSPoint) -> NSView? { nil }
    override func viewDidMoveToWindow() { if window == nil { TipPanel.shared.leave(self) } }

    var place: NSRect? { window.map { $0.convertToScreen(convert(bounds, to: nil)) } }
}

/// The one explanation on screen. It has a window of its own, so that no edge of the app's window cuts it off.
@MainActor private final class TipPanel {
    static let shared = TipPanel()
    private static let delay = 0.45

    private weak var anchor: TipAnchor?
    private var waiting: Task<Void, Never>?
    private var closed = Date.distantPast
    private let panel = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: true)

    private init() {
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.ignoresMouseEvents = true
        panel.hidesOnDeactivate = false
        panel.isReleasedWhenClosed = false
        panel.animationBehavior = .none
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .transient, .ignoresCycle]
        panel.setAccessibilityElement(false)
        NSEvent.addLocalMonitorForEvents(matching: [.leftMouseDown, .rightMouseDown, .scrollWheel, .keyDown]) { event in
            MainActor.assumeIsolated { TipPanel.shared.hide() }
            return event
        }
        for name in [NSApplication.didResignActiveNotification, NSMenu.didBeginTrackingNotification] {
            NotificationCenter.default.addObserver(forName: name, object: nil, queue: .main) { _ in
                MainActor.assumeIsolated { TipPanel.shared.hide() }
            }
        }
    }

    func rest(on anchor: TipAnchor, _ title: String, _ about: String) {
        // Moving on to the next button shows its explanation at once.
        let wait = panel.isVisible || Date.now.timeIntervalSince(closed) < 0.3 ? 0.05 : Self.delay
        hide()
        self.anchor = anchor
        waiting = Task {
            try? await Task.sleep(for: .seconds(wait))
            if !Task.isCancelled { show(title, about) }
        }
    }

    func leave(_ anchor: TipAnchor) { if self.anchor === anchor { hide() } }

    private func hide() {
        waiting?.cancel()
        anchor = nil
        if panel.isVisible { panel.orderOut(nil); closed = .now }
    }

    private func show(_ title: String, _ about: String) {
        guard let window = anchor?.window, let place = anchor?.place, place.insetBy(dx: -2, dy: -2).contains(NSEvent.mouseLocation),
              NSApp.isActive || window is NSPanel, let screen = window.screen?.visibleFrame else { return }
        let content = NSHostingView(rootView: TipLabel(title: title, about: about))
        content.setAccessibilityHidden(true)
        let size = content.fittingSize
        var origin = NSPoint(x: place.midX - size.width / 2, y: place.minY - 5 - size.height)
        if origin.y < screen.minY + 4 { origin.y = place.maxY + 5 }
        origin.x = max(screen.minX + 4, min(origin.x, screen.maxX - size.width - 4))
        panel.contentView = content
        panel.appearance = window.effectiveAppearance
        panel.level = NSWindow.Level(window.level.rawValue + 1)
        panel.setFrame(NSRect(origin: origin, size: size), display: true)
        panel.alphaValue = 0
        panel.orderFront(nil)
        panel.invalidateShadow()
        NSAnimationContext.runAnimationGroup { $0.duration = Motion.reduced ? 0.09 : 0.14; panel.animator().alphaValue = 1 }
    }
}

private struct TipLabel: View {
    var title, about: String

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title).fontWeight(.medium).foregroundStyle(Color.ink).fixedSize()
            if !about.isEmpty { Text(about).foregroundStyle(Color.dim).frame(width: ui(190, 210), alignment: .leading).fixedSize(horizontal: false, vertical: true) }
        }
        .font(.system(size: ui(11, 12)))
        .padding(.horizontal, 9).padding(.vertical, 6)
        .background(Color(light: 0xF9FBFF, dark: 0x2D3038), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay { RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(Color.line) }
    }
}
