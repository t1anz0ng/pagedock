import Observation
import SwiftUI

/// How wide the sidebar and the page list are. People drag their edges.
@MainActor @Observable
final class Columns {
    static let shared = Columns()

    enum Column: String {
        case sidebar, library

        @MainActor var normal: CGFloat { self == .sidebar ? ui(196, 224) : ui(296, 344) }
        @MainActor var least: CGFloat { self == .sidebar ? ui(160, 184) : ui(240, 280) }
        @MainActor var most: CGFloat { self == .sidebar ? ui(320, 366) : ui(480, 560) }
        fileprivate var key: String { rawValue + "Width" }
    }

    /// What the page keeps at least.
    private static var page: CGFloat { ui(400, 440) }
    /// The strip is only as wide as the window's buttons above the icons, which move together for it.
    static let strip: CGFloat = 64

    /// The window's width. In a narrow one the columns give way, and come back when it is wide again.
    var window: CGFloat = 1280
    /// Relative to the normal width, so that a choice holds in both interface sizes. 0 is no choice.
    private var chosen: [Column: Double] = [
        .sidebar: UserDefaults.standard.double(forKey: Column.sidebar.key), .library: UserDefaults.standard.double(forKey: Column.library.key),
    ]

    func width(_ column: Column, strip: Bool) -> CGFloat {
        let sidebar = wanted(.sidebar), beside = strip ? Self.strip : sidebar
        let library = max(Column.library.least, min(wanted(.library), window - Self.page - beside))
        if column == .library { return library }
        return max(Column.sidebar.least, min(sidebar, window - Self.page - library))
    }

    private func wanted(_ column: Column) -> CGFloat {
        guard let factor = chosen[column], factor > 0 else { return column.normal }
        return max(column.least, min((column.normal * factor).rounded(), column.most))
    }

    /// The edge stops where the page would get too narrow. It doesn't push the other column.
    func set(_ column: Column, to width: CGFloat, strip: Bool) {
        let other = column == .library && strip ? Self.strip : self.width(column == .library ? .sidebar : .library, strip: strip)
        let room = max(column.least, min(column.most, window - Self.page - other))
        chosen[column] = max(column.least, min(width, room)) / column.normal
    }

    func reset(_ column: Column, strip: Bool) {
        let now = shown(column, strip: strip)
        chosen[column] = 0
        save(column)
        move(column, from: now, strip: strip)
    }

    // MARK: Moving by itself

    /// A column on its way to another width.
    private var moving: (column: Column, width: CGFloat)?
    /// False on the way, for work that can wait until the column is there.
    private(set) var settled = true
    @ObservationIgnored private var link: CADisplayLink?
    @ObservationIgnored private var start: (width: CGFloat, time: CFTimeInterval, strip: Bool) = (0, 0, false)

    /// The width on screen now. In the strip the sidebar is narrower than `width` says.
    func shown(_ column: Column, strip: Bool) -> CGFloat {
        if let moving, moving.column == column { return moving.width }
        return column == .sidebar && strip ? Self.strip : width(column, strip: strip)
    }

    func collapse(_ strip: Bool) { move(.sidebar, from: shown(.sidebar, strip: !strip), strip: strip) }

    /// Moves the edge at every refresh of the display, as a drag does. SwiftUI's own animation of so large a part of the window
    /// reaches about half of them.
    private func move(_ column: Column, from width: CGFloat, strip: Bool) {
        stop()
        guard !Motion.reduced, let screen = NSApp.keyWindow?.screen ?? NSScreen.main else { return }
        start = (width, CACurrentMediaTime(), strip)
        moving = (column, width)
        settled = false
        link = screen.displayLink(target: self, selector: #selector(step))
        link?.add(to: .main, forMode: .common)
    }

    @objc private func step(_ link: CADisplayLink) {
        let part = (link.targetTimestamp - start.time) / Motion.layoutSeconds
        guard let column = moving?.column, part < 1 else { return stop() }
        let to = column == .sidebar && start.strip ? Self.strip : width(column, strip: start.strip)
        moving = (column, start.width + (to - start.width) * Motion.curve.value(at: max(0, part)))
    }

    private func stop() {
        link?.invalidate()
        link = nil
        if moving != nil { moving = nil }
        if !settled { settled = true }
    }

    /// Counts the finished changes, for those who needn't follow every step.
    private(set) var saves = 0

    func save(_ column: Column) {
        UserDefaults.standard.set(chosen[column] ?? 0, forKey: column.key)
        saves += 1
    }
}

/// Gives a column its width. Only this reads the width and whether the sidebar is collapsed, so that a change lays the columns
/// out again and builds nothing anew.
struct ColumnWidth: ViewModifier {
    @AppStorage("sidebarHidden") private var strip = false
    var column: Columns.Column
    var fills = false // all the space there is, instead

    func body(content: Content) -> some View {
        let width = Columns.shared.shown(column, strip: strip)
        content.frame(minWidth: fills ? 0 : width, maxWidth: fills ? .infinity : width)
            .clipped()
            .onChange(of: strip) { if column == .sidebar { Columns.shared.collapse(strip) } }
    }
}

/// Lays the sidebar's list out as wide as the whole sidebar, also while only the strip shows. So nothing in it wraps on the way.
struct WholeSidebar: ViewModifier {
    func body(content: Content) -> some View { Cut(inner: Columns.shared.width(.sidebar, strip: false)) { content } }
}

/// A row that only the strip has. It closes as the sidebar gets wider, so that what is below moves along.
struct StripOnly: ViewModifier {
    @AppStorage("sidebarHidden") private var strip = false
    var height: CGFloat

    func body(content: Content) -> some View {
        let full = Columns.shared.width(.sidebar, strip: false)
        let part = max(0, min(1, (full - Columns.shared.shown(.sidebar, strip: strip)) / (full - Columns.strip)))
        content.opacity(part).frame(height: height * part, alignment: .top).clipped()
    }
}

/// Shows the leading part of a view that is laid out wider than the space it takes. Nil is the width that is offered.
struct Cut: Layout {
    var inner: CGFloat?
    var outer: CGFloat?

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache _: inout ()) -> CGSize {
        let size = subviews[0].sizeThatFits(ProposedViewSize(width: inner ?? proposal.width, height: proposal.height))
        return CGSize(width: outer ?? proposal.width ?? size.width, height: size.height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache _: inout ()) {
        subviews[0].place(at: bounds.origin, proposal: ProposedViewSize(width: inner ?? proposal.width, height: bounds.height))
    }
}

/// The trailing edge of a column, to drag. A double click brings the normal width back. It lies above all columns, because
/// half of it is over the next one.
struct ColumnEdge: View {
    @AppStorage("sidebarHidden") private var strip = false
    var column: Columns.Column

    var body: some View {
        if column == .library || !strip {
            let columns = Columns.shared
            Handle(column: column, strip: strip)
                .accessibilityRepresentation { ColumnSlider(column: column, strip: strip) }
                .frame(width: 9)
                .offset(x: (column == .sidebar ? 0 : columns.shown(.sidebar, strip: strip)) + columns.shown(column, strip: strip) - 5)
        }
    }

    /// The edge, for VoiceOver and for agents. It says the new width when a drag ends.
    private struct ColumnSlider: View {
        var column: Columns.Column
        var strip: Bool
        @State private var width: CGFloat = 0

        var body: some View {
            let columns = Columns.shared
            Slider(value: Binding(get: { width }, set: { columns.set(column, to: $0, strip: strip); columns.save(column) }), in: column.least...column.most, step: 20) {
                Text(column == .sidebar ? "Sidebar width" : "Page list width")
            }
            .accessibilityValue("\(Int(width)) points").accessibilityIdentifier("\(column.rawValue)-width")
            .onChange(of: [columns.saves, Int(columns.window), Int(column.normal), strip ? 1 : 0], initial: true) { width = columns.width(column, strip: strip) }
        }
    }

    private struct Handle: NSViewRepresentable {
        var column: Columns.Column
        var strip: Bool
        func makeNSView(context: Context) -> Edge { Edge() }
        func updateNSView(_ view: Edge, context: Context) { (view.column, view.strip) = (column, strip) }
    }

    /// In AppKit, because the pointer and the title bar above need it.
    private final class Edge: NSView {
        var column = Columns.Column.sidebar
        var strip = false
        private var start: (x: CGFloat, width: CGFloat)?

        override var mouseDownCanMoveWindow: Bool { false }
        override func acceptsFirstMouse(for _: NSEvent?) -> Bool { true }

        override func updateTrackingAreas() {
            super.updateTrackingAreas()
            trackingAreas.forEach(removeTrackingArea)
            addTrackingArea(NSTrackingArea(rect: .zero, options: [.cursorUpdate, .mouseMoved, .activeInKeyWindow, .inVisibleRect], owner: self))
        }

        override func cursorUpdate(with _: NSEvent) { NSCursor.resizeLeftRight.set() }
        override func mouseMoved(with _: NSEvent) { NSCursor.resizeLeftRight.set() }

        override func mouseDown(with event: NSEvent) {
            if event.clickCount == 2 { start = nil; return Columns.shared.reset(column, strip: strip) }
            start = (event.locationInWindow.x, Columns.shared.width(column, strip: strip))
        }

        override func mouseDragged(with event: NSEvent) {
            guard let start else { return }
            NSCursor.resizeLeftRight.set()
            Columns.shared.set(column, to: start.width + event.locationInWindow.x - start.x, strip: strip)
        }

        override func mouseUp(with event: NSEvent) {
            if let start, event.locationInWindow.x != start.x { Columns.shared.save(column) }
            start = nil
        }
    }
}
