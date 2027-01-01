import Observation
import SwiftUI

/// How large the interface is drawn. Views read it through `ui`, so a change shows at once.
enum DisplaySize: String, CaseIterable, Identifiable {
    case compact, comfortable
    var id: String { rawValue }
    var name: String { rawValue.capitalized }
    var controls: ControlSize { self == .compact ? .small : .regular }

    /// Earlier versions called the larger sizes "standard" and "large".
    init(saved: String?) { self = saved == nil || saved == "compact" ? .compact : .comfortable }
}

@MainActor @Observable
final class Display {
    static let shared = Display()
    var size = DisplaySize(saved: UserDefaults.standard.string(forKey: "displaySize")) {
        didSet { UserDefaults.standard.set(size.rawValue, forKey: "displaySize") }
    }
}

/// A length or font size, given for both interface sizes.
@MainActor func ui(_ compact: CGFloat, _ comfortable: CGFloat) -> CGFloat {
    Display.shared.size == .compact ? compact : comfortable
}

struct DisplaySizePicker: View {
    var body: some View {
        @Bindable var display = Display.shared
        Picker("Interface size", selection: $display.size) {
            ForEach(DisplaySize.allCases) { Text($0.name).tag($0) }
        }
    }
}
