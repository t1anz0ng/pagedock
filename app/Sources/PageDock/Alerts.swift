import AppKit
import Observation
import SwiftUI

/// Short notices about new pages and server failures. They show in the library window,
/// below the camera notch when that is turned on, or under the menu bar of other displays.
@MainActor @Observable
final class Alerts {
    static let shared = Alerts()

    enum Kind: Equatable { case pages([String]), server(title: String, detail: String) }
    enum Spot { case window, notch, menuBar }
    struct Notice: Equatable {
        var kind: Kind
        var spot: Spot
        var expanded = false // only below the notch
    }

    /// Says that something the person just did worked. It always shows in the window, where they did it.
    struct Done {
        var text: String
        var undo: (@MainActor () async -> Void)?
    }

    private(set) var notice: Notice?
    private(set) var done: Done?
    @ObservationIgnored private var doneTimer: Task<Void, Never>?
    /// Opens the library window. The menu bar icon sets it, because that view always exists.
    @ObservationIgnored private var openWindow: (() -> Void)?
    @ObservationIgnored private var timer: Task<Void, Never>?
    @ObservationIgnored private let panel = AlertPanel()

    private init() {
        UserDefaults.standard.register(defaults: ["notchAlerts": false, "pageAlerts": true, "serverAlerts": true])
    }

    private func wants(_ key: String) -> Bool { UserDefaults.standard.bool(forKey: key) }

    // MARK: What happened

    /// The store reports news while it changes the library. If the notice changed in the same moment,
    /// SwiftUI could draw the window with the old value and miss the new one, so the notice comes just after.
    private func soon(_ act: @escaping @MainActor () -> Void) {
        Task {
            try? await Task.sleep(for: .milliseconds(50))
            act()
        }
    }

    func happened(_ a: ActivityRecord) { soon { self.arrived(a) } }

    private func arrived(_ a: ActivityRecord) {
        guard a.result == "added", Store.shared.page(a.pageId) != nil, wants("pageAlerts") else { return }
        if let now = notice {
            // Pages that arrive together share one notice. A failure, or a page being looked at, stays.
            guard case .pages(let ids) = now.kind, !now.expanded else { return }
            show(.pages(ids.filter { $0 != a.pageId } + [a.pageId]), in: now.spot)
        } else if let spot = chooseSpot(urgent: false) {
            show(.pages([a.pageId]), in: spot)
        }
    }

    /// Compares the server with how it was, to notice a failure or the end of one.
    func server(was: String, now: String) {
        guard now != was else { return }
        if now.isEmpty {
            soon { if case .server = self.notice?.kind { self.dismiss() } }
        } else {
            failed("Server failed to start", now)
        }
    }

    func failed(_ title: String, _ detail: String) { soon { self.showFailure(title, detail) } }

    private func showFailure(_ title: String, _ detail: String) {
        guard wants("serverAlerts"), let spot = chooseSpot(urgent: true) else { return }
        // The window already says what is wrong.
        if spot == .window, Store.shared.serverOpen || Store.shared.failure != nil { return }
        show(.server(title: title, detail: detail), in: spot)
    }

    /// Where a notice goes, or nil when nobody would see it and it can wait.
    private func chooseSpot(urgent: Bool) -> Spot? {
        if wants("notchAlerts") { return Notch.current == nil ? .menuBar : .notch }
        if let w = libraryWindow, w.isVisible, !w.isMiniaturized, NSApp.isActive || w.occlusionState.contains(.visible) { return .window }
        return urgent ? .menuBar : nil
    }

    private var libraryWindow: NSWindow? { NSApp.windows.first { $0.identifier?.rawValue.hasPrefix("main") == true } }

    // MARK: Showing it

    private func show(_ kind: Kind, in spot: Spot) {
        let isNew = notice == nil
        if spot != .window, isNew || notice?.spot != spot { panel.place(spot) }
        withAnimation(spot == .notch ? Motion.arrive : Motion.notice) { notice = Notice(kind: kind, spot: spot) }
        if spot != .window { panel.appear() }
        startTimer()
        if isNew { AccessibilityNotification.Announcement(summary(kind)).post() }
    }

    private func startTimer() {
        timer?.cancel()
        timer = Task {
            try? await Task.sleep(for: .seconds(4))
            if !Task.isCancelled { dismiss() }
        }
    }

    /// Pointing at a notice keeps it on screen.
    func hold(_ on: Bool) {
        guard notice?.expanded == false else { return }
        if on { timer?.cancel() } else { startTimer() }
    }

    func expand() {
        timer?.cancel()
        withAnimation(Motion.arrive) { notice?.expanded = true }
        panel.appear()
        panel.makeKey() // for Esc, and to close when something else is clicked
    }

    func dismiss() {
        timer?.cancel()
        guard let old = notice else { return }
        withAnimation(Motion.leave) { notice = nil }
        if old.spot != .window { panel.disappear() }
    }

    // MARK: What the person did

    func confirm(_ text: String, undo: (@MainActor () async -> Void)? = nil) {
        soon {
            withAnimation(Motion.notice) { self.done = Done(text: text, undo: undo) }
            AccessibilityNotification.Announcement(undo == nil ? text : text + ". Undo is available.").post()
            self.holdDone(false)
        }
    }

    /// Pointing at it keeps it on screen. There is more time to take something back.
    func holdDone(_ on: Bool) {
        doneTimer?.cancel()
        guard !on, let done else { return }
        doneTimer = Task {
            try? await Task.sleep(for: .seconds(done.undo == nil ? 4 : 8))
            if !Task.isCancelled { withAnimation(Motion.leave) { self.done = nil } }
        }
    }

    func undo() {
        guard let undo = done?.undo else { return }
        doneTimer?.cancel()
        withAnimation(Motion.leave) { done = nil }
        Task { await undo() }
    }

    // MARK: Acting on it

    func remember(_ action: OpenWindowAction) { openWindow = { action(id: "main") } }

    func showLibrary() {
        openWindow?()
        NSApp.activate(ignoringOtherApps: true)
    }

    func pages(_ ids: [String]) -> [Page] { ids.compactMap(Store.shared.page) }

    func summary(_ kind: Kind) -> String {
        switch kind {
        case .server(let title, let detail): return "\(title). \(detail)"
        case .pages(let ids):
            let pages = pages(ids)
            return pages.count == 1 ? "Added \(pages[0].name)" : "Added \(pages.count) pages"
        }
    }

    func open(_ kind: Kind) {
        dismiss()
        let store = Store.shared, wasOpen = libraryWindow?.isVisible == true
        showLibrary()
        switch kind {
        case .pages(let ids):
            let pages = pages(ids)
            guard let last = pages.last else { return }
            store.leaveSettings()
            if !store.pages(in: store.place).contains(where: { $0.id == last.id }) { store.place = .all }
            if pages.count > 1 { store.place = .all }
            store.pageID = last.id
            withAnimation(Motion.layout) { store.reading = pages.count == 1 }
        case .server:
            guard store.failure == nil else { return }
            // The server's popover hangs on a row of the sidebar.
            store.reading = false
            Task {
                try? await Task.sleep(for: .milliseconds(wasOpen ? 300 : 700))
                store.serverOpen = true
            }
        }
    }
}

// MARK: Notch and panel

/// The camera housing of the display that is in use.
struct Notch {
    var screen: NSScreen
    var width: CGFloat
    var height: CGFloat
    var midX: CGFloat

    @MainActor static var current: Notch? {
        guard let screen = NSScreen.main else { return nil }
        // For trying the design on a display without a notch, such as "180x32".
        if let size = ProcessInfo.processInfo.environment["PAGEDOCK_NOTCH"]?.split(separator: "x").compactMap({ Double($0) }), size.count == 2 {
            return Notch(screen: screen, width: size[0], height: size[1], midX: screen.frame.midX)
        }
        guard screen.safeAreaInsets.top > 0, let left = screen.auxiliaryTopLeftArea, let right = screen.auxiliaryTopRightArea,
              right.minX > left.maxX, !coveredByFullScreen(screen) else { return nil }
        return Notch(screen: screen, width: right.minX - left.maxX, height: screen.safeAreaInsets.top, midX: (left.maxX + right.minX) / 2)
    }

    /// Whether an app fills the display: there is no menu bar, and a window reaches from below the notch to the bottom.
    private static func coveredByFullScreen(_ screen: NSScreen) -> Bool {
        let windows = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID) as? [[String: Any]] ?? []
        guard let primary = NSScreen.screens.first else { return false }
        // Window bounds count down from the top of the primary display.
        let area = CGRect(x: screen.frame.minX, y: primary.frame.maxY - screen.frame.maxY, width: screen.frame.width, height: screen.frame.height)
        var menuBar = false, filled = false
        for w in windows {
            guard let layer = w[kCGWindowLayer as String] as? Int, let dict = w[kCGWindowBounds as String] as? NSDictionary,
                  let b = CGRect(dictionaryRepresentation: dict as CFDictionary), abs(b.minX - area.minX) < 1, abs(b.width - area.width) < 1 else { continue }
            if layer == Int(CGWindowLevelForKey(.mainMenuWindow)), abs(b.minY - area.minY) < 1 { menuBar = true }
            if layer == 0, b.minY <= area.minY + screen.safeAreaInsets.top + 1, b.maxY >= area.maxY - 1 { filled = true }
        }
        return filled && !menuBar
    }
}

/// A clear panel that floats above other apps without taking the keyboard from them.
/// Clicks on its empty parts reach whatever is behind it.
private final class AlertPanel: NSPanel {
    private var turn = 0

    init() {
        super.init(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: true)
        isOpaque = false
        backgroundColor = .clear
        hasShadow = false
        level = .statusBar
        collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary, .ignoresCycle]
        hidesOnDeactivate = false
        isReleasedWhenClosed = false
        animationBehavior = .none
    }

    override var canBecomeKey: Bool { true }
    override func constrainFrameRect(_ rect: NSRect, to _: NSScreen?) -> NSRect { rect } // it may cover the menu bar

    override func cancelOperation(_: Any?) { Alerts.shared.dismiss() }

    override func resignKey() {
        super.resignKey()
        if Alerts.shared.notice?.expanded == true { Alerts.shared.dismiss() }
    }

    func place(_ spot: Alerts.Spot) {
        let size = NSSize(width: 440, height: 220)
        if spot == .notch, let notch = Notch.current {
            contentView = NSHostingView(rootView: AnyView(NotchAlert(notch: notch).environment(Store.shared)))
            setFrame(NSRect(x: (notch.midX - size.width / 2).rounded(), y: notch.screen.frame.maxY - size.height, width: size.width, height: size.height), display: false)
        } else if let area = NSScreen.main?.visibleFrame {
            contentView = NSHostingView(rootView: AnyView(MenuBarToast().environment(Store.shared)))
            setFrame(NSRect(x: area.maxX - size.width, y: area.maxY - size.height, width: size.width, height: size.height), display: false)
        }
        contentView?.layoutSubtreeIfNeeded() // the empty panel has to exist first for the notice to animate in
    }

    func appear() {
        orderFrontRegardless()
        castShadow(after: 260)
    }

    /// macOS draws the shadow from the panel's shape, so it has to wait until the shape is at rest.
    private func castShadow(after delay: Int) {
        turn += 1
        let mine = turn
        hasShadow = false
        Task {
            try? await Task.sleep(for: .milliseconds(delay))
            guard turn == mine else { return }
            hasShadow = true
            invalidateShadow()
        }
    }

    func disappear() {
        turn += 1
        let mine = turn
        hasShadow = false
        Task {
            try? await Task.sleep(for: .milliseconds(180))
            if turn == mine { orderOut(nil) }
        }
    }
}

// MARK: Views

/// The notice at the bottom right of the library window.
struct WindowToast: View {
    var body: some View {
        VStack(alignment: .trailing, spacing: 10) {
            if let done = Alerts.shared.done { DoneToast(done: done).floatingGlass(16).transition(Motion.fromBelow) }
            if let notice = Alerts.shared.notice, notice.spot == .window {
                Toast(kind: notice.kind).floatingGlass(18).transition(Motion.fromBelow)
            }
        }
        .padding(ui(24, 28))
    }
}

private struct DoneToast: View {
    var done: Alerts.Done

    var body: some View {
        HStack(spacing: 9) {
            Image(systemName: "checkmark").font(.system(size: ui(11, 12), weight: .semibold)).foregroundStyle(Color.good).accessibilityHidden(true)
            AtMost(width: 260) { Text(done.text).lineLimit(1).truncationMode(.middle) }
                .accessibilityIdentifier("done-text")
            if done.undo != nil {
                Button { Alerts.shared.undo() } label: {
                    Text("Undo").fontWeight(.medium).foregroundStyle(Color.accent).padding(.horizontal, 8).padding(.vertical, 6).contentShape(Rectangle())
                }
                .buttonStyle(.plain).padding(.horizontal, -8).padding(.vertical, -6).padding(.leading, 5).accessibilityIdentifier("done-undo")
            }
        }
        .font(.system(size: ui(12, 13)))
        .foregroundStyle(Color.ink)
        .padding(.horizontal, 14).padding(.vertical, 9)
        .onHover { Alerts.shared.holdDone($0) }
        .accessibilityElement(children: .contain).accessibilityLabel("Confirmation").accessibilityIdentifier("done")
    }
}

/// The same notice under the menu bar, for displays without a notch.
private struct MenuBarToast: View {
    var body: some View {
        ZStack(alignment: .topTrailing) {
            Color.clear
            if let notice = Alerts.shared.notice, notice.spot == .menuBar {
                Toast(kind: notice.kind).floatingGlass(18, shadow: false).padding(.top, 8).padding(.trailing, 12).transition(Motion.fromTop)
            }
        }
        .tint(.accent)
    }
}

private struct Toast: View {
    @Environment(Store.self) private var store
    var kind: Alerts.Kind

    var body: some View {
        HStack(spacing: 13) {
            switch kind {
            case .server(let title, let detail):
                Image(systemName: "exclamationmark.triangle").font(.system(size: ui(18, 20))).foregroundStyle(Color.bad).accessibilityHidden(true)
                text(title, detail)
                action("View")
            case .pages(let ids):
                let pages = Alerts.shared.pages(ids)
                if let page = pages.last {
                    Thumb(page: page, width: 54, height: 42)
                    text(Alerts.shared.summary(kind), pages.count == 1 ? origin(page, store) : pages.map(\.name).joined(separator: ", "))
                    action("Open")
                }
            }
            IconButton("xmark", "Close", color: .dim) { Alerts.shared.dismiss() }.accessibilityIdentifier("alert-close")
        }
        .foregroundStyle(Color.ink)
        .padding(.horizontal, ui(14, 17)).padding(.vertical, ui(11, 14))
        .onHover { Alerts.shared.hold($0) }
        .accessibilityElement(children: .contain).accessibilityLabel("Alert").accessibilityIdentifier("alert")
    }

    private func text(_ title: String, _ detail: String) -> some View {
        AtMost(width: 230) {
            VStack(alignment: .leading, spacing: 3) {
                Text(title).font(.system(size: ui(13, 14), weight: .semibold)).lineLimit(1)
                Text(detail).font(.system(size: ui(11, 12))).foregroundStyle(Color.dim).lineLimit(1)
            }
        }
    }

    private func action(_ title: String) -> some View {
        Button(title) { Alerts.shared.open(kind) }
            .buttonStyle(.plain).font(.system(size: ui(12, 13), weight: .medium)).foregroundStyle(Color.accent).accessibilityIdentifier("alert-open")
    }
}

/// As wide as its content, up to a limit.
private struct AtMost: Layout {
    var width: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache _: inout ()) -> CGSize {
        subviews.first?.sizeThatFits(.init(width: min(proposal.width ?? width, width), height: proposal.height)) ?? .zero
    }

    func placeSubviews(in bounds: CGRect, proposal _: ProposedViewSize, subviews: Subviews, cache _: inout ()) {
        subviews.first?.place(at: bounds.origin, proposal: .init(bounds.size))
    }
}

/// Where a page came from and where it went, such as "Codex · Travel".
@MainActor private func origin(_ page: Page, _ store: Store) -> String {
    (page.source.isEmpty ? "" : Source.of(page.source).name + " · ") + store.shelf(of: page)
}

/// The black shape that hangs from the camera notch.
private struct NotchAlert: View {
    @Environment(Store.self) private var store
    var notch: Notch
    @State private var copied = false

    private static let black = Color(light: 0x060607, dark: 0x060607)
    private static let text = Color(light: 0xFAFBFD, dark: 0xFAFBFD)
    private static let faint = Color(light: 0xB2B6C2, dark: 0xB2B6C2)

    var body: some View {
        ZStack(alignment: .top) {
            Color.clear
            if let notice = Alerts.shared.notice, notice.spot == .notch {
                VStack(spacing: 0) {
                    Self.black.frame(width: notch.width, height: notch.height) // fills the notch's round corners
                    isle(notice)
                        .frame(minWidth: notch.width)
                        .background(Self.black, in: UnevenRoundedRectangle(topLeadingRadius: 4, bottomLeadingRadius: 23, bottomTrailingRadius: 23, topTrailingRadius: 4, style: .continuous))
                }
                .onHover { Alerts.shared.hold($0) }
                .transition(Motion.fromNotch)
            }
        }
        .foregroundStyle(Self.text)
        .environment(\.colorScheme, .dark)
        .ignoresSafeArea()
    }

    @ViewBuilder private func isle(_ notice: Alerts.Notice) -> some View {
        switch notice.kind {
        case .server(_, let detail):
            head("chevron.right", "Show the server") { Alerts.shared.open(notice.kind) } content: {
                Image(systemName: "exclamationmark.triangle").font(.system(size: 16)).foregroundStyle(Color(light: 0xFFB16A, dark: 0xFFB16A)).accessibilityHidden(true)
                Text(detail.contains("already in use") ? "Server error · Port in use" : "Server error").fixedSize()
            }
            .frame(minWidth: 236)
        case .pages(let ids):
            let pages = Alerts.shared.pages(ids)
            if let page = pages.last {
                if notice.expanded {
                    details(page, pages, notice.kind)
                } else {
                    head("chevron.down", "Show details") { Alerts.shared.expand() } content: {
                        Image(nsImage: NSApp.applicationIconImage).resizable().frame(width: 24, height: 24).accessibilityHidden(true)
                        AtMost(width: 250) { Text(pages.count == 1 ? "New page · \(page.name)" : "\(pages.count) new pages").lineLimit(1) }
                    }
                }
            }
        }
    }

    private func head(_ symbol: String, _ hint: String, action: @escaping () -> Void, @ViewBuilder content: () -> some View) -> some View {
        Button(action: action) {
            HStack(spacing: 12) {
                content()
                Image(systemName: symbol).font(.system(size: 11, weight: .semibold)).foregroundStyle(Self.faint).accessibilityHidden(true)
            }
            .font(.system(size: ui(12, 13), weight: .medium))
            .padding(.horizontal, 16).frame(height: ui(44, 50)).contentShape(Rectangle())
        }
        .buttonStyle(.plain).accessibilityHint(hint).accessibilityIdentifier("alert-details")
    }

    private func details(_ page: Page, _ pages: [Page], _ kind: Alerts.Kind) -> some View {
        VStack(spacing: 9) {
            HStack(spacing: 12) {
                Thumb(page: page, width: 59, height: 43)
                VStack(alignment: .leading, spacing: 3) {
                    Text(pages.count == 1 ? page.name : "\(pages.count) new pages").font(.system(size: ui(13, 15), weight: .medium)).lineLimit(1)
                    Text(pages.count == 1 ? origin(page, store) + " · Just now" : pages.map(\.name).joined(separator: ", "))
                        .font(.system(size: ui(11, 12))).foregroundStyle(Self.faint).lineLimit(1)
                }
                Spacer(minLength: 0)
                IconButton("xmark", "Close", color: Self.faint) { Alerts.shared.dismiss() }.accessibilityIdentifier("alert-close")
            }
            .frame(height: ui(56, 64))
            HStack(spacing: 10) {
                if pages.count == 1 {
                    button(copied ? "Copied" : "Copy link", copied ? "checkmark" : "doc.on.doc", Self.text, 0x2D2E32) {
                        store.copy(page.link)
                        copied = true
                        Task {
                            try? await Task.sleep(for: .seconds(0.9))
                            if copied { Alerts.shared.dismiss() }
                        }
                    }
                    .onDisappear { copied = false }
                    .accessibilityIdentifier("alert-copy-link")
                }
                button(pages.count == 1 ? "Open page" : "Show pages", "arrow.up.right.square", Color(light: 0x17181C, dark: 0x17181C), 0xF3F5F8) { Alerts.shared.open(kind) }
                    .accessibilityIdentifier("alert-open")
            }
        }
        .padding(.horizontal, 18).padding(.top, 6).padding(.bottom, 17)
        .frame(width: ui(320, 350))
    }

    private func button(_ title: String, _ symbol: String, _ color: Color, _ fill: UInt32, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Label(title, systemImage: symbol).font(.system(size: ui(12, 13), weight: .medium)).foregroundStyle(color)
                .frame(maxWidth: .infinity).frame(height: ui(28, 32))
                .background(Color(light: fill, dark: fill), in: Capsule()).contentShape(Capsule())
        }
        .buttonStyle(.plain)
    }
}

/// The menu bar icon. It carries a mark while the server has failed.
struct MenuBarIcon: View {
    @Environment(\.openWindow) private var openWindow
    var store: Store

    var body: some View {
        let _ = Alerts.shared.remember(openWindow)
        let failed = store.failure != nil || store.state.map { ServerStatus($0) == .failed } == true
        Image(nsImage: failed ? Self.failed : Self.normal).accessibilityLabel(failed ? "PageDock, server failed" : "PageDock")
    }

    private static let normal = NSImage(systemSymbolName: "square.stack.3d.up", accessibilityDescription: nil)!
    private static let failed: NSImage = {
        let size = normal.size
        let image = NSImage(size: size, flipped: false) { rect in
            normal.draw(in: rect)
            let dot = NSRect(x: size.width - 7, y: size.height - 7, width: 7, height: 7)
            NSGraphicsContext.current?.compositingOperation = .clear
            NSBezierPath(ovalIn: dot.insetBy(dx: -1.5, dy: -1.5)).fill()
            NSGraphicsContext.current?.compositingOperation = .sourceOver
            NSColor.black.setFill()
            NSBezierPath(ovalIn: dot).fill()
            return true
        }
        image.isTemplate = true
        return image
    }()
}

/// The rows in Settings.
struct AlertSettings: View {
    @AppStorage("notchAlerts") private var notch = false
    @AppStorage("pageAlerts") private var pages = true
    @AppStorage("serverAlerts") private var server = true

    var body: some View {
        SettingsGroup(title: "Notifications", note: "On other displays, alerts appear under the menu bar.") {
            SettingsSwitch(id: "notch-alerts", title: "Show alerts below the notch", on: $notch)
            SettingsSwitch(id: "page-alerts", title: "New pages", on: $pages)
            SettingsSwitch(id: "server-alerts", title: "Server error", on: $server)
        }
    }
}
