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

    func reset(_ column: Column) {
        withAnimation(Motion.columns) { chosen[column] = 0 }
        save(column)
    }

    func save(_ column: Column) { UserDefaults.standard.set(chosen[column] ?? 0, forKey: column.key) }
}

/// The trailing edge of a column, to drag. A double click brings the normal width back. It lies above all columns, because
/// half of it is over the next one.
struct ColumnEdge: View {
    var column: Columns.Column
    var strip: Bool

    var body: some View {
        let columns = Columns.shared, width = columns.width(column, strip: strip)
        let before = column == .sidebar ? 0 : strip ? Columns.strip : columns.width(.sidebar, strip: false)
        Handle(column: column, strip: strip)
            .accessibilityRepresentation {
                Slider(value: Binding(get: { width }, set: { columns.set(column, to: $0, strip: strip); columns.save(column) }), in: column.least...column.most, step: 20) {
                    Text(column == .sidebar ? "Sidebar width" : "Page list width")
                }
                .accessibilityValue("\(Int(width)) points").accessibilityIdentifier("\(column.rawValue)-width")
            }
            .frame(width: 9).offset(x: before + width - 5)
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
            if event.clickCount == 2 { start = nil; return Columns.shared.reset(column) }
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
