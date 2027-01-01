import CoreImage.CIFilterBuiltins
import SwiftUI
import WebKit

/// The right column: the page itself, or what is known about it.
struct DetailView: View {
    @Environment(Store.self) private var store
    var page: Page
    @AppStorage("detailTab") private var tab = "preview"
    @AppStorage("previewWidth") private var width = 0
    @State private var showQR = false
    @State private var barStep = 0 // how far the bar is shortened
    @State private var deviceNames = true

    var body: some View {
        VStack(spacing: 0) {
            if store.reading { readingBar } else { bar; heading }
            ZStack {
                // The preview stays loaded behind Info, so coming back doesn't restart the page.
                PreviewPanel(page: page, width: store.reading ? 0 : width)
                    .opacity(showsInfo ? 0 : 1).allowsHitTesting(!showsInfo).accessibilityHidden(showsInfo)
                if showsInfo { InfoPanel(page: page).transition(.opacity) }
            }
            .padding(.horizontal, store.reading ? 10 : ui(16, 21)).padding(.bottom, store.reading ? 10 : ui(16, 21))
        }
        .foregroundStyle(Color.ink)
        .background(Color.canvas)
        .animation(Motion.fade, value: tab)
        .animation(Motion.popup, value: width)
        .accessibilityElement(children: .contain).accessibilityLabel("Page").accessibilityIdentifier("detail")
        .id(page.id)
        .onChange(of: store.showsSettings) { showQR = false }
    }

    private var showsInfo: Bool { tab == "info" && !store.reading }

    private var bar: some View {
        let widths = [Natural.width("bar") { bar(narrow: false).environment(store) }, Natural.width("narrow bar") { bar(narrow: true).environment(store) }]
        return bar(narrow: barStep > 0, symbols: barStep > 1)
            .frame(minWidth: 0, maxWidth: .infinity)
            .onGeometryChange(for: Int.self) { space in widths.firstIndex { $0 <= space.size.width } ?? 2 } action: { barStep = $0 }
            .padding(.horizontal, ui(17, 22)).frame(height: ui(52, 64))
    }

    private func bar(narrow: Bool, symbols: Bool = false) -> some View {
        HStack(spacing: ui(5, 7)) {
            tabButton("preview", "Preview", "eye", symbols)
            tabButton("info", "Info", "info.circle", symbols)
            Spacer(minLength: 8)
            tools
            if narrow {
                IconButton("arrow.up.forward.square", "Open in Browser (⌘O)", glass: true) { store.open(page) }.accessibilityIdentifier("page-open")
            } else {
                Button { store.open(page) } label: { Label("Open in browser", systemImage: "arrow.up.forward.square") }
                    .buttonStyle(Pill()).tip("Open in browser (⌘O)").accessibilityIdentifier("page-open")
            }
            IconButton("arrow.up.left.and.arrow.down.right", "Read (Return)", about: "Shows the page without the library.", glass: true) { withAnimation(Motion.layout) { store.reading = true } }
                .accessibilityIdentifier("page-read")
            IconButton("xmark", "Close Page (Esc)", color: .dim) { store.pageID = nil }.accessibilityIdentifier("page-close")
        }
    }

    private var readingBar: some View {
        HStack(spacing: ui(5, 7)) {
            Button { withAnimation(Motion.layout) { store.reading = false } } label: { Label("Library", systemImage: "chevron.left") }
                .buttonStyle(Pill()).keyboardShortcut(.cancelAction)
                .accessibilityLabel("Back to Library").accessibilityIdentifier("page-read-done")
            Spacer()
            tools
            Button { store.open(page) } label: { Label("Open in browser", systemImage: "arrow.up.forward.square") }.buttonStyle(Pill())
                .accessibilityIdentifier("page-open")
        }
        .overlay { Text(page.name).font(.system(size: ui(13, 14), weight: .semibold)).lineLimit(1).padding(.horizontal, 290).accessibilityAddTraits(.isHeader) }
        .padding(.leading, WindowButtons.width).padding(.trailing, ui(17, 22)).frame(height: ui(52, 64))
    }

    @ViewBuilder private var tools: some View {
        IconButton(page.favorite ? "star.fill" : "star", page.favorite ? "Remove from Favorites" : "Add to Favorites", color: page.favorite ? .gold : .ink) {
            store.patch(page, ["favorite": !page.favorite])
        }
        .accessibilityIdentifier("page-favorite")
        IconButton("doc.on.doc", "Copy Link (⇧⌘C)") { store.copyLink(page) }.accessibilityIdentifier("page-copy-link")
        IconButton("wand.and.stars", "Copy for Agent (⌥⌘C)", about: "Copies the link and file path, so that an AI tool can edit this page.") { store.copyForAgent(page) }
            .accessibilityIdentifier("page-copy-for-agent")
        IconButton("qrcode", "Open on Your Phone", about: "Shows a QR code to scan.") { showQR = true }
            .accessibilityIdentifier("page-phone")
            .popover(isPresented: $showQR, arrowEdge: .bottom) { PhonePopover(page: page) }
    }

    private func tabButton(_ id: String, _ title: String, _ symbol: String, _ symbolOnly: Bool) -> some View {
        let on = tab == id
        return Button { tab = id } label: {
            let label = HStack(spacing: 6) {
                Image(systemName: symbol).font(.system(size: ui(12, 14)))
                if !symbolOnly { Text(title).font(.system(size: ui(12, 13), weight: on ? .semibold : .medium)).fixedSize() }
            }
            .foregroundStyle(on ? Color.ink : .dim)
            .padding(.horizontal, ui(11, 15)).frame(height: ui(28, 32)).contentShape(Capsule())
            if on { label.capsuleGlass() } else { label }
        }
        .buttonStyle(.plain).tip(symbolOnly ? title : "").accessibilityLabel(title).accessibilityAddTraits(on ? .isSelected : []).accessibilityIdentifier("page-tab-\(id)")
    }

    private var heading: some View {
        let names = Natural.width("devices") { devices(iconsOnly: false) }
        return HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                Text(page.name).font(.system(size: ui(20, 24), weight: .semibold)).tracking(-0.4).lineLimit(1).accessibilityAddTraits(.isHeader)
                HStack(spacing: 5) {
                    Image(systemName: "link").font(.system(size: ui(10, 11))).accessibilityHidden(true)
                    Text(verbatim: page.url).font(.system(size: ui(11, 12))).lineLimit(1).truncationMode(.middle).textSelection(.enabled)
                        .accessibilityIdentifier("page-address")
                }
                .foregroundStyle(Color.dim)
            }
            Spacer(minLength: 8)
            if !showsInfo {
                devices(iconsOnly: !deviceNames).fixedSize()
            }
        }
        .frame(minWidth: 0, maxWidth: .infinity)
        .onGeometryChange(for: Bool.self) { $0.size.width >= names + 220 } action: { deviceNames = $0 }
        .padding(.horizontal, ui(21, 28)).padding(.bottom, 6).frame(height: ui(72, 90))
    }

    private func devices(iconsOnly: Bool) -> some View {
        Segments(label: "Preview width", id: "preview-width", value: $width,
                 options: [(0, "Desktop", "desktopcomputer"), (768, "Tablet", "ipad"), (390, "Phone", "iphone")], iconsOnly: iconsOnly)
    }
}

/// How wide a view wants to be, measured once for each interface size. `ViewThatFits` lays every candidate out again at each
/// step of a resize, which halves the frame rate.
@MainActor private enum Natural {
    private static var widths: [String: CGFloat] = [:]

    static func width(_ name: String, @ViewBuilder _ view: () -> some View) -> CGFloat {
        let size = Display.shared.size, key = "\(name) \(size.rawValue)"
        if let width = widths[key] { return width }
        let width = NSHostingView(rootView: view().fixedSize().controlSize(size.controls).font(.system(size: ui(13, 14)))).fittingSize.width.rounded(.up)
        widths[key] = width
        return width
    }
}

private struct PreviewPanel: View {
    @Environment(Store.self) private var store
    var page: Page
    var width: Int
    @State private var reload = 0
    @State private var waiting = false // a newer version is held back while the person types

    var body: some View {
        VStack(spacing: 8) {
            if !page.online.isEmpty && !store.reading { OfflineNotice(page: page) }
            if !page.missingFiles.isEmpty && !store.reading {
                let n = page.missingFiles.count
                Notice(symbol: "exclamationmark.triangle", color: .bad,
                       text: "\(n == 1 ? "A file is" : "\(n) files are") missing." + (page.sourceUrl.hasPrefix("https://claude.ai/") ? " Import it with an agent to get everything." : "")) {
                    if page.sourceUrl.hasPrefix("https://claude.ai/") { Button("Import…") { store.setupOpen = true }.buttonStyle(Pill()).accessibilityIdentifier("notice-import") }
                }
                .help(page.missingFiles.joined(separator: "\n"))
            }
            if page.notInVault && !store.reading {
                Notice(symbol: "folder.badge.questionmark", color: .bad, text: "Its file was deleted from the Vault.") {
                    Button("Put Back") { store.send("POST", "pages/\(page.id)/vault") }.buttonStyle(Pill()).accessibilityIdentifier("notice-put-back")
                    Button("Delete…") { store.delete(page) }.buttonStyle(Pill()).accessibilityIdentifier("notice-delete")
                }
                .help("PageDock still has this page and its versions.")
            }
            if waiting {
                Notice(symbol: "arrow.triangle.2.circlepath", color: .accent, text: "A new version is ready. Your typing was left alone.") {
                    Button("Show it") { reload += 1 }.buttonStyle(Pill()).accessibilityIdentifier("notice-show-version")
                }
            }
            content.frame(maxWidth: width == 0 ? .infinity : CGFloat(width), maxHeight: .infinity).paper()
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .onReceive(NotificationCenter.default.publisher(for: .reloadPreview)) { _ in reload += 1 }
    }

    @ViewBuilder private var content: some View {
        let status = store.state.map(ServerStatus.init) ?? .stopped
        if page.missing {
            problem("questionmark.folder", "Files are missing", page.root) {}
        } else if status != .running {
            problem("server.rack", status == .failed ? "Server failed to start" : "Server is stopped", "Start the server to preview pages. Your files are still on this Mac.") {
                Button("Show server") { store.serverOpen = true }.buttonStyle(Pill(primary: true)).accessibilityIdentifier("preview-show-server")
            }
        } else if !page.enabled {
            problem("eye.slash", "This page is off", "PageDock isn't hosting it.") {
                Button("Host this page") { store.patch(page, ["enabled": true]) }.buttonStyle(Pill(primary: true)).accessibilityIdentifier("preview-host")
            }
        } else if let url = URL(string: page.url) {
            WebPreview(url: url, name: page.name, version: "\(page.current) \(page.version?.updatedAt.timeIntervalSince1970 ?? 0) \(page.externals.count)", reload: reload, covered: store.showsSettings, waiting: $waiting)
        }
    }

    private func problem(_ symbol: String, _ title: String, _ detail: String, @ViewBuilder action: () -> some View) -> some View {
        VStack(spacing: 10) {
            Image(systemName: symbol).font(.system(size: 26)).padding(.bottom, 4).accessibilityHidden(true)
            Text(title).font(.system(size: ui(18, 20), weight: .semibold)).accessibilityAddTraits(.isHeader)
            Text(detail).font(.system(size: ui(12, 13))).foregroundStyle(Color.dim).multilineTextAlignment(.center).textSelection(.enabled)
            action().padding(.top, 4)
        }
        .padding(24).frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// A single line above the page.
private struct Notice<Action: View>: View {
    var symbol: String
    var color: Color
    var text: String
    @ViewBuilder var action: Action

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: symbol).foregroundStyle(color).accessibilityHidden(true)
            Text(text).lineLimit(1)
            Spacer(minLength: 8)
            action
        }
        .font(.system(size: ui(12, 13)))
        .padding(.leading, 12).padding(.trailing, 6).frame(height: ui(38, 42))
        .background(color.opacity(0.1), in: RoundedRectangle(cornerRadius: ui(10, 12), style: .continuous))
        .transition(.opacity)
    }
}

private struct OfflineNotice: View {
    @Environment(Store.self) private var store
    var page: Page
    @State private var working = false

    var body: some View {
        Notice(symbol: "wifi", color: page.externals.isEmpty ? .dim : .bad, text: page.needsInternet ?? "") {
            if !page.externals.isEmpty && !page.isLinked { save }
        }
        .help(([page.needsInternet ?? ""] + page.externals).joined(separator: "\n"))
    }

    @ViewBuilder private var save: some View {
        if working { ProgressView().controlSize(.small).accessibilityLabel("Saving for offline") }
        Button("Save for offline") {
            working = true
            Task {
                let ok = await store.change("POST", "pages/\(page.id)/offline")
                working = false
                if ok, let left = store.page(page.id)?.externals, !left.isEmpty {
                    store.message = "\(left.count == 1 ? "One file" : "\(left.count) files") couldn't be saved, so this page still needs internet for:\n\n" + left.prefix(5).joined(separator: "\n")
                }
            }
        }
        .buttonStyle(Pill()).disabled(working).accessibilityIdentifier("notice-save-offline")
    }
}

private struct PhonePopover: View {
    @Environment(Store.self) private var store
    var page: Page

    var body: some View {
        VStack(spacing: 10) {
            if page.lanUrl.isEmpty {
                Text("Share on your local network?").font(.headline).accessibilityAddTraits(.isHeader)
                Text("Phones and computers on the same Wi-Fi will be able to open every page that PageDock hosts.")
                    .font(.system(size: 12)).foregroundStyle(Color.dim).multilineTextAlignment(.center)
                if store.state?.settings.lan == true {
                    Text("This Mac isn't on a local network right now.").font(.system(size: 12))
                } else {
                    Button("Share on local network") { store.send("PATCH", "settings", ["lan": true]) }.buttonStyle(Pill(primary: true)).accessibilityIdentifier("phone-share")
                }
            } else {
                if let code = Self.code(page.lanUrl) {
                    Image(nsImage: code).interpolation(.none).resizable().frame(width: 170, height: 170)
                        .padding(8).background(.white, in: RoundedRectangle(cornerRadius: 8))
                        .accessibilityLabel("QR code for \(page.lanUrl)")
                }
                Text(verbatim: page.lanUrl).font(.system(size: 11)).textSelection(.enabled).multilineTextAlignment(.center)
                Button("Copy address") { store.copy(page.lanUrl, said: "Address copied") }.buttonStyle(Pill()).accessibilityIdentifier("phone-copy")
            }
        }
        .padding(16).frame(width: 250)
    }

    static func code(_ text: String) -> NSImage? {
        let filter = CIFilter.qrCodeGenerator()
        filter.message = Data(text.utf8)
        guard let image = filter.outputImage, let cg = CIContext().createCGImage(image, from: image.extent) else { return nil }
        return NSImage(cgImage: cg, size: image.extent.size)
    }
}

private struct WebPreview: NSViewRepresentable {
    var url: URL
    var name: String
    var version: String
    var reload: Int
    var covered: Bool // by Settings. The page keeps its place, but gets no keys and sets no cursor.
    @Binding var waiting: Bool

    final class Coordinator: NSObject, WKUIDelegate, WKNavigationDelegate {
        var scroll: Double? // where to return to once the new version has loaded
        var url: URL?
        var version = ""
        var reload = 0
        // Links that open a new window go to the browser.
        func webView(_: WKWebView, createWebViewWith _: WKWebViewConfiguration, for action: WKNavigationAction, windowFeatures _: WKWindowFeatures) -> WKWebView? {
            if let url = action.request.url, ["http", "https"].contains(url.scheme) { NSWorkspace.shared.open(url) }
            return nil
        }

        func webView(_ view: WKWebView, didFinish _: WKNavigation!) {
            if let scroll { view.evaluateJavaScript("scrollTo(0, \(scroll))") }
            scroll = nil
        }
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeNSView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.applicationNameForUserAgent = "PageDock-Preview" // keeps previews out of the view counts
        let view = WKWebView(frame: .zero, configuration: config)
        view.uiDelegate = context.coordinator
        view.navigationDelegate = context.coordinator
        view.allowsMagnification = true
        view.setAccessibilityIdentifier("preview")
        return view
    }

    func updateNSView(_ view: WKWebView, context: Context) {
        view.isHidden = covered
        view.setAccessibilityLabel("Preview of \(name)")
        let c = context.coordinator
        let forced = c.url != url || c.reload != reload
        guard forced || c.version != version else { return }
        (c.url, c.version, c.reload) = (url, version, reload)
        let request = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData)
        if forced {
            view.load(request)
            if waiting { DispatchQueue.main.async { waiting = false } }
            return
        }
        // A new version arrived by itself: don't wipe out something that is being typed.
        // Otherwise show it at the same scroll position. The script answers -1 while someone types.
        let script = "(e => e && (e.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT', 'IFRAME'].includes(e.tagName)) ? -1 : scrollY)(document.activeElement)"
        view.evaluateJavaScript(script) { result, _ in
            let y = result as? Double ?? 0
            if y == -1 { waiting = true } else { c.scroll = y; view.load(request) }
        }
    }
}

private struct InfoPanel: View {
    @Environment(Store.self) private var store
    var page: Page
    @State private var tags = ""
    @State private var notes = ""
    @FocusState private var focus: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                HStack(spacing: 16) {
                    Thumb(page: page, width: ui(104, 124), height: ui(75, 89), radius: ui(9, 11))
                    VStack(alignment: .leading, spacing: 8) {
                        field("Tags", "Add tags, separated by commas", $tags, "tags").onSubmit(saveTags)
                        field("Notes", "Add a note", $notes, "notes", lines: 4)
                    }
                }
                .padding(.bottom, ui(16, 22))

                row("Folder") {
                    Menu(store.location(of: page)) { PlaceItems { store.file(page, to: $0) } }.menuStyle(.borderlessButton).fixedSize()
                        .accessibilityLabel("Folder").accessibilityValue(store.location(of: page)).accessibilityIdentifier("info-folder")
                }
                row("Made with") {
                    Menu(page.source.isEmpty ? "Not set" : Source.of(page.source).name) {
                        Button("Not Set") { store.patch(page, ["source": ""]) }
                        ForEach(Source.known) { s in Button(s.name) { store.patch(page, ["source": s.id]) } }
                    }
                    .menuStyle(.borderlessButton).fixedSize()
                    .accessibilityLabel("Made with").accessibilityValue(page.source.isEmpty ? "Not set" : Source.of(page.source).name).accessibilityIdentifier("info-source")
                }
                if let url = URL(string: page.sourceUrl), ["http", "https"].contains(url.scheme) {
                    row("From") { Link(page.sourceUrl, destination: url).lineLimit(1).truncationMode(.middle).accessibilityIdentifier("info-from") }
                }
                row("Last updated") { Text(date(page.updatedAt)) }
                row("Added") { Text(date(page.createdAt)) }
                row("Opened in a browser") {
                    Text(page.lastOpenedAt.map { "\(page.views == 1 ? "Once" : "\(page.views) times"), last \($0.formatted(.relative(presentation: .named)))" } ?? "Never")
                }
                row("File") {
                    if page.file.isEmpty {
                        Text("Not in the Vault").foregroundStyle(Color.dim).accessibilityIdentifier("info-file")
                    } else {
                        Button(page.file.replacingOccurrences(of: NSHomeDirectory(), with: "~")) { store.showInFinder(page) }
                            .buttonStyle(.plain).foregroundStyle(Color.accent).lineLimit(1).truncationMode(.middle).help("Show in Finder")
                            .accessibilityLabel("Show File in Finder").accessibilityValue(page.file).accessibilityIdentifier("info-file")
                    }
                }
                row("Size") { Text((page.version?.bytes ?? 0).formatted(.byteCount(style: .file))) }
                row("Offline") {
                    Text(page.needsInternet ?? "Works without internet").lineLimit(1).truncationMode(.tail).help(page.needsInternet ?? "")
                }
                row("Local link") {
                    Text(verbatim: page.link).foregroundStyle(Color.accent).textSelection(.enabled).lineLimit(1).truncationMode(.middle)
                        .help("This link keeps working when the page moves or is renamed.").accessibilityIdentifier("info-link")
                    IconButton("doc.on.doc", "Copy Link", color: .accent) { store.copyLink(page) }.accessibilityIdentifier("info-copy-link")
                }

                title("Hosting")
                option("Host this page", "", page.enabled, "enabled")
                option("Single-page app", "Unknown addresses open the main page", page.spa, "spa")
                option("List folder contents", "Folders without a main page show their files", page.browse, "browse")

                title("Versions")
                if page.isLinked {
                    Text("This page is served from its own folder, so PageDock doesn't keep versions of it.").foregroundStyle(Color.dim).padding(.vertical, 10)
                } else {
                    ForEach(page.versions.sorted { $0.number > $1.number }) { VersionRow(page: page, version: $0) }
                    Button("Add new version…") { store.chooseFiles(version: page) }.buttonStyle(Pill()).accessibilityIdentifier("info-add-version").padding(.top, 12)
                }
            }
            .font(.system(size: ui(12, 13)))
            .padding(ui(24, 32))
            .frame(maxWidth: 820).frame(maxWidth: .infinity)
        }
        .paper()
        .onAppear { tags = page.tags.joined(separator: ", "); notes = page.notes }
        .onChange(of: page.tags) { _, new in if focus != "tags" { tags = new.joined(separator: ", ") } }
        .onChange(of: page.notes) { _, new in if focus != "notes" { notes = new } }
        .onChange(of: focus) { old, _ in
            if old == "tags" { saveTags() }
            if old == "notes" { saveNotes() }
        }
        .onDisappear { saveTags(); saveNotes() }
    }

    private func date(_ d: Date) -> String { d.formatted(date: .abbreviated, time: .shortened) }

    private func saveTags() {
        let list = tags.split(whereSeparator: { ",，".contains($0) }).map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        if list != page.tags, store.page(page.id) != nil { store.patch(page, ["tags": list]) }
    }

    private func saveNotes() {
        if notes != page.notes, store.page(page.id) != nil { store.patch(page, ["notes": notes]) }
    }

    private func field(_ label: String, _ prompt: String, _ text: Binding<String>, _ id: String, lines: Int = 1) -> some View {
        TextField(prompt, text: text, axis: lines > 1 ? .vertical : .horizontal)
            .textFieldStyle(.plain).lineLimit(1...lines).focused($focus, equals: id).accessibilityLabel(label).accessibilityIdentifier("info-\(id)")
            .padding(.horizontal, 10).padding(.vertical, ui(6, 8))
            .background(Color.wash, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay { RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(focus == id ? Color.accent : .line, lineWidth: focus == id ? 2 : 1) }
    }

    private func title(_ text: String) -> some View {
        Text(text).font(.system(size: ui(13, 15), weight: .semibold)).padding(.top, ui(22, 28)).padding(.bottom, 8).accessibilityAddTraits(.isHeader)
    }

    private func row(_ label: String, @ViewBuilder value: () -> some View) -> some View {
        HStack(spacing: 4) {
            Text(label).foregroundStyle(Color.dim).fixedSize()
            Spacer(minLength: 24)
            value().fontWeight(.medium)
        }
        .frame(height: ui(39, 47))
        .overlay(alignment: .top) { Color.line.frame(height: 1) }
        .accessibilityElement(children: .contain).accessibilityLabel(label)
    }

    private func option(_ title: String, _ detail: String, _ on: Bool, _ key: String) -> some View {
        HStack(spacing: 8) {
            Text(title).fontWeight(.medium).fixedSize()
            Text(detail).foregroundStyle(Color.dim).lineLimit(1)
            Spacer()
            Toggle(title, isOn: Binding(get: { on }, set: { store.patch(page, [key: $0]) }))
                .rowSwitch().accessibilityHint(detail).accessibilityIdentifier("info-\(key)")
        }
        .frame(height: ui(39, 47))
        .overlay(alignment: .top) { Color.line.frame(height: 1) }
    }
}

private struct VersionRow: View {
    @Environment(Store.self) private var store
    var page: Page
    var version: PageVersion
    @State private var hover = false
    @FocusState private var focused: Bool

    var body: some View {
        HStack(spacing: 12) {
            Text("v\(version.number)").fontWeight(.semibold).monospacedDigit().frame(width: 34, alignment: .leading)
            Text(version.updatedAt.formatted(date: .abbreviated, time: .shortened))
            Text((version.source.isEmpty ? "" : Source.of(version.source).name + " · ") + version.bytes.formatted(.byteCount(style: .file))).foregroundStyle(Color.dim)
            Spacer()
            if version.number == page.current {
                Badge(text: "Current", color: .good)
            } else {
                Button("Restore") { store.patch(page, ["version": version.number]) }.buttonStyle(Pill())
                    .focused($focused).opacity(hover || focused ? 1 : 0.001) // at 0 it would leave the accessibility tree
                    .accessibilityLabel("Restore Version \(version.number)").accessibilityIdentifier("info-restore-\(version.number)")
            }
        }
        .frame(height: ui(39, 47)).contentShape(Rectangle())
        .overlay(alignment: .top) { Color.line.frame(height: 1) }
        .onHover { hover = $0 }
        .accessibilityElement(children: .contain).accessibilityLabel("Version \(version.number)")
    }
}
