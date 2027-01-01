import Observation
import SwiftUI

/// How large the interface is drawn. Views read it through `text` and `ui`, so a change shows at once.
enum DisplaySize: String, CaseIterable, Identifiable {
    case compact, standard, large
    var id: String { rawValue }
    var name: String { rawValue.capitalized }

    /// Text shrinks less than the space around it, so that compact stays readable.
    fileprivate var textScale: CGFloat { self == .compact ? 0.92 : self == .standard ? 1 : 1.15 }
    fileprivate var spaceScale: CGFloat { self == .compact ? 0.82 : self == .standard ? 1 : 1.15 }

    var controls: ControlSize { self == .compact ? .small : self == .standard ? .regular : .large }
}

@MainActor @Observable
final class Display {
    static let shared = Display()
    var size = DisplaySize(rawValue: UserDefaults.standard.string(forKey: "displaySize") ?? "") ?? .compact {
        didSet { UserDefaults.standard.set(size.rawValue, forKey: "displaySize") }
    }
}

/// A font size, given for the standard display size.
@MainActor func text(_ points: CGFloat) -> CGFloat {
    max(10, (points * Display.shared.size.textScale * 2).rounded() / 2)
}

/// A height, width or gap, given for the standard display size.
@MainActor func ui(_ points: CGFloat) -> CGFloat {
    (points * Display.shared.size.spaceScale).rounded()
}

struct DisplaySizePicker: View {
    var body: some View {
        @Bindable var display = Display.shared
        Picker("Display size", selection: $display.size) {
            ForEach(DisplaySize.allCases) { Text($0.name).tag($0) }
        }
    }
}
