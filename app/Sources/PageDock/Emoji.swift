import CoreText
import SwiftUI

struct Emoji: Identifiable {
    var id: String // the emoji itself
    var name: String
    var words = "" // what else people may search for

    static let common: [Emoji] = [
        .init(id: "🚀", name: "Rocket", words: "launch startup"), .init(id: "💼", name: "Work", words: "briefcase business"),
        .init(id: "🏠", name: "Home", words: "house"), .init(id: "📊", name: "Charts", words: "bar chart data report"),
        .init(id: "📈", name: "Growth", words: "chart trend stocks"), .init(id: "💰", name: "Money", words: "bag finance budget"),
        .init(id: "📚", name: "Books", words: "reading library"), .init(id: "🎓", name: "Study", words: "graduation school"),
        .init(id: "📝", name: "Notes", words: "memo writing"), .init(id: "📅", name: "Calendar", words: "date plan"),
        .init(id: "🎮", name: "Games", words: "video controller"), .init(id: "🎨", name: "Design", words: "art palette paint"),
        .init(id: "🎵", name: "Music", words: "note song"), .init(id: "📷", name: "Photos", words: "camera pictures"),
        .init(id: "🎬", name: "Movies", words: "film clapper video"), .init(id: "💻", name: "Code", words: "laptop computer"),
        .init(id: "🤖", name: "Robot", words: "ai bot agent"), .init(id: "🔧", name: "Tools", words: "wrench fix"),
        .init(id: "🧪", name: "Experiments", words: "test tube lab science"), .init(id: "💡", name: "Ideas", words: "light bulb"),
        .init(id: "🎯", name: "Goals", words: "target direct hit"), .init(id: "⭐", name: "Star", words: "favorite"),
        .init(id: "🔥", name: "Fire", words: "hot"), .init(id: "❤️", name: "Heart", words: "love health red"),
        .init(id: "💪", name: "Fitness", words: "muscle sport health"), .init(id: "🍳", name: "Cooking", words: "food recipe"),
        .init(id: "🌱", name: "Plants", words: "seedling garden nature"), .init(id: "✈️", name: "Travel", words: "airplane plane trip"),
    ]

    /// Every emoji this Mac can draw, without the variants in skin tone and the combined ones, which can be typed.
    /// The common ones come first, then the pictures, the flags, and the older signs.
    static let all: [Emoji] = {
        let font = CTFontCreateWithName("Apple Color Emoji" as CFString, 13, nil)
        func single(_ range: ClosedRange<UInt32>) -> [Emoji] {
            range.compactMap(Unicode.Scalar.init).compactMap { scalar in
                let about = scalar.properties
                guard about.isEmoji, !about.isEmojiModifier, !(0x1F1E6...0x1F1FF).contains(scalar.value), let name = about.name else { return nil }
                var units = Array(String(scalar).utf16)
                var glyphs = [CGGlyph](repeating: 0, count: units.count)
                guard CTFontGetGlyphsForCharacters(font, &units, &glyphs, units.count) else { return nil }
                let plain = name.lowercased()
                return Emoji(id: String(scalar) + (about.isEmojiPresentation ? "" : "\u{FE0F}"), name: plain.prefix(1).uppercased() + plain.dropFirst())
            }
        }
        let english = Locale(identifier: "en_US")
        let flags = Locale.Region.isoRegions.filter { $0.identifier.count == 2 && $0.subRegions.isEmpty }.compactMap { region -> Emoji? in
            guard let name = english.localizedString(forRegionCode: region.identifier) else { return nil }
            let flag = String(String.UnicodeScalarView(region.identifier.unicodeScalars.compactMap { Unicode.Scalar(0x1F1E6 + $0.value - 65) }))
            return Emoji(id: flag, name: name, words: "flag")
        }
        let first = Set(common.map(\.id))
        let rest = single(0x1F600...0x1F64F) + single(0x1F900...0x1FAFF) + single(0x1F300...0x1F5FF) + single(0x1F680...0x1F6FF)
            + single(0x1F7E0...0x1F7FF) + flags.sorted { $0.name < $1.name } + single(0x203C...0x3299) + single(0x1F000...0x1F2FF)
        return common + rest.filter { !first.contains($0.id) }
    }()

    /// Matches the start of every word. An emoji typed or pasted into the search finds itself, whatever it is.
    static func matching(_ query: String) -> [Emoji] {
        let query = query.trimmingCharacters(in: .whitespacesAndNewlines)
        if query.isEmpty { return all }
        if let one = single(query) { return [all.first { $0.id == one } ?? Emoji(id: one, name: one)] }
        let wanted = query.lowercased().split(separator: " ")
        return all.filter { emoji in
            let words = (emoji.name + " " + emoji.words).lowercased().split { !$0.isLetter && !$0.isNumber }
            return wanted.allSatisfy { part in words.contains { $0.hasPrefix(part) } }
        }
    }

    private static func single(_ text: String) -> String? {
        guard text.count == 1, let first = text.unicodeScalars.first, first.properties.isEmoji else { return nil }
        if text.unicodeScalars.count > 1 { return text }
        if first.properties.isEmojiPresentation { return text }
        return first.value >= 0x203C ? text + "\u{FE0F}" : nil // a digit is text
    }
}

/// The icon of a category where it stands by itself. Lists with larger icons use a `Tile`.
struct CategoryIcon: View {
    var category: Category
    var size: CGFloat

    init(_ category: Category, size: CGFloat) {
        self.category = category
        self.size = size
    }

    var body: some View {
        if category.emoji.isEmpty {
            Image(systemName: category.symbol).font(.system(size: size)).foregroundStyle(Color.named(category.color))
        } else {
            Text(category.emoji).font(.system(size: size)).fixedSize()
        }
    }
}

/// The symbols, then every emoji. One list of a fixed height, because a popover doesn't grow while it is open.
struct IconPicker: View {
    var category: Category
    var patch: ([String: Any]) -> Void
    @State private var query = ""

    var body: some View {
        let words = query.lowercased().split(separator: " ")
        let symbols = categorySymbols.filter { symbol in words.allSatisfy { symbol.1.lowercased().hasPrefix($0) } }
        let emoji = Emoji.matching(query)
        VStack(alignment: .leading, spacing: 6) {
            TextField("Search or type an emoji", text: $query)
                .textFieldStyle(.roundedBorder).controlSize(.regular)
                .onSubmit {
                    if query.isEmpty { return }
                    if let first = symbols.first { patch(["symbol": first.0]) } else if let first = emoji.first { patch(["emoji": first.id]) }
                }
                .accessibilityLabel("Search icons").accessibilityIdentifier("edit-icon-search")
            ScrollView {
                VStack(alignment: .leading, spacing: 6) {
                    if !symbols.isEmpty {
                        grid {
                            ForEach(symbols, id: \.0) { symbol, title in
                                let on = category.emoji.isEmpty && category.symbol == symbol
                                cell(title, id: symbol, on: on) { patch(["symbol": symbol]) } label: {
                                    Image(systemName: symbol).font(.system(size: 13)).foregroundStyle(on ? Color.named(category.color) : .dim)
                                }
                            }
                        }
                    }
                    grid {
                        ForEach(emoji) { emoji in
                            cell(emoji.name, id: emoji.id, on: emoji.id == category.emoji) { patch(["emoji": emoji.id]) } label: {
                                Text(emoji.id).font(.system(size: 16)).fixedSize()
                            }
                        }
                    }
                }
            }
            .scrollIndicators(.never)
            .frame(height: 190) // half a row shows that there are more
            .overlay { if symbols.isEmpty && emoji.isEmpty { Text("No icons found").font(.system(size: 12)).foregroundStyle(Color.dim) } }
        }
    }

    private func grid(@ViewBuilder _ content: () -> some View) -> some View {
        LazyVGrid(columns: Array(repeating: GridItem(.fixed(28), spacing: 0), count: 7), alignment: .leading, spacing: 2, content: content)
    }

    private func cell(_ title: String, id: String, on: Bool, action: @escaping () -> Void, @ViewBuilder label: () -> some View) -> some View {
        Button(action: action) {
            label()
                .frame(width: 28, height: 26)
                .background(on ? Color.chosen : .clear, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain).tip(title)
        .accessibilityLabel(title).accessibilityAddTraits(on ? .isSelected : []).accessibilityIdentifier("edit-icon-\(id)")
    }
}
