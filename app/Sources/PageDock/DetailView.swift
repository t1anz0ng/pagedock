import CoreImage.CIFilterBuiltins
import SwiftUI
import WebKit

/// The right column: a live preview above the page's details.
struct DetailView: View {
    var page: Page

    var body: some View {
        VStack(spacing: 8) {
            PreviewPanel(page: page)
            InfoPanel(page: page).frame(height: ui(264))
        }
        .id(page.id)
    }
}

private struct PreviewPanel: View {
    @Environment(Store.self) private var store
    var page: Page
    @AppStorage("previewWidth") private var width = 0
    @State private var reload = 0
    @State private var showQR = false
    @State private var waiting = false // a newer version is held back while the person types

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 2) {
                Source.of(page.source).tile.padding(.trailing, ui(6))
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 6) {
                        name
                        Text(verbatim: page.path).font(.system(size: text(12))).foregroundStyle(.secondary).lineLimit(1)
                    }
                    name
                }
                Spacer(minLength: 8)
                IconButton("desktopcomputer", "Full Width", active: width == 0) { width = 0 }
                IconButton("ipad", "Tablet Width", active: width == 820) { width = 820 }
                IconButton("iphone", "Phone Width", active: width == 390) { width = 390 }
                Divider().frame(height: ui(14)).padding(.horizontal, ui(4))
                IconButton(page.favorite ? "star.fill" : "star", page.favorite ? "Remove from Favorites" : "Add to Favorites", active: page.favorite) {
                    store.patch(page, ["favorite": !page.favorite])
                }
                IconButton("qrcode", "Open on Your Phone") { showQR = true }
                    .popover(isPresented: $showQR, arrowEdge: .bottom) { PhonePopover(page: page) }
                IconButton("arrow.clockwise", "Reload (⌘R)") { reload += 1 }
                IconButton("safari", "Open in Browser (⌘O)") { store.open(page) }
                IconButton("xmark", "Close") { store.pageID = nil }
            }
            .padding(.leading, ui(12)).padding(.trailing, ui(8)).frame(height: ui(40))
            Divider().opacity(0.6)

            if !page.externals.isEmpty && !page.isLinked { OfflineNotice(page: page) }

            if waiting {
                HStack {
                    Image(systemName: "arrow.triangle.2.circlepath").foregroundStyle(Color.accentColor)
                    Text("A new version is ready. Your typing was left alone.")
                    Spacer()
                    Button("Show It") { reload += 1 }.controlSize(.small)
                }
                .font(.system(size: text(12))).padding(.horizontal, ui(12)).padding(.vertical, ui(6)).background(Color.accentColor.opacity(0.08))
            }
            if let problem {
                VStack(spacing: 10) {
                    Text(problem).foregroundStyle(.secondary).multilineTextAlignment(.center)
                    if store.state?.running == true, !page.enabled, !page.missing { Button("Host This Page") { store.patch(page, ["enabled": true]) } }
                }
                .padding().frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let url = URL(string: page.url) {
                WebPreview(url: url, version: "\(page.current) \(page.version?.updatedAt.timeIntervalSince1970 ?? 0) \(page.externals.count)", reload: reload, waiting: $waiting)
                    .frame(maxWidth: width == 0 ? .infinity : CGFloat(width))
                    .clipShape(RoundedRectangle(cornerRadius: width == 0 ? 0 : 10))
                    .padding(width == 0 ? 0 : 12)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(width == 0 ? Color.clear : Color.canvas)
            }
        }
        .panel()
        .onReceive(NotificationCenter.default.publisher(for: .reloadPreview)) { _ in reload += 1 }
    }

    private var name: some View { Text(page.name).font(.system(size: text(13), weight: .semibold)).lineLimit(1) }

    private var problem: String? {
        if page.missing { return "The files for this page are missing.\n\(page.root)" }
        if store.state?.running != true { return "Hosting is paused." }
        if !page.enabled { return "This page isn't being hosted." }
        return nil
    }
}

private struct OfflineNotice: View {
    @Environment(Store.self) private var store
    var page: Page
    @State private var working = false

    var body: some View {
        let hosts = Array(Set(page.externals.compactMap { URL(string: $0.hasPrefix("//") ? "https:" + $0 : $0)?.host() })).sorted()
        HStack(spacing: 8) {
            Image(systemName: "wifi.exclamationmark").foregroundStyle(.orange)
            Text("Needs internet for \(hosts.prefix(3).joined(separator: ", "))\(hosts.count > 3 ? " and \(hosts.count - 3) more" : "")")
                .lineLimit(1).help(page.externals.joined(separator: "\n"))
            Spacer()
            if working { ProgressView().controlSize(.small) }
            Button("Save for Offline") {
                working = true
                Task {
                    let ok = await store.change("POST", "pages/\(page.id)/offline")
                    working = false
                    if ok, let left = store.page(page.id)?.externals, !left.isEmpty {
                        store.message = "\(left.count == 1 ? "One file" : "\(left.count) files") couldn't be saved, so this page still needs internet for:\n\n" + left.prefix(5).joined(separator: "\n")
                    }
                }
            }
            .controlSize(.small).disabled(working)
        }
        .font(.system(size: text(12)))
        .padding(.horizontal, ui(12)).padding(.vertical, ui(6))
        .background(Color.orange.opacity(0.08))
    }
}

private struct PhonePopover: View {
    @Environment(Store.self) private var store
    var page: Page

    var body: some View {
        VStack(spacing: 10) {
            if page.lanUrl.isEmpty {
                Text("Share on your local network?").font(.headline)
                Text("Phones and computers on the same Wi-Fi will be able to open every page that PageDock hosts.")
                    .font(.system(size: text(12))).foregroundStyle(.secondary).multilineTextAlignment(.center)
                if store.state?.settings.lan == true {
                    Text("This Mac isn't on a local network right now.").font(.system(size: text(12)))
                } else {
                    Button("Share on Local Network") { store.send("PATCH", "settings", ["lan": true]) }
                }
            } else {
                if let code = Self.code(page.lanUrl) {
                    Image(nsImage: code).interpolation(.none).resizable().frame(width: 170, height: 170)
                        .padding(8).background(.white, in: RoundedRectangle(cornerRadius: 8))
                        .accessibilityLabel("QR code for \(page.lanUrl)")
                }
                Text(verbatim: page.lanUrl).font(.system(size: text(11))).textSelection(.enabled).multilineTextAlignment(.center)
                Button("Copy Address") { store.copy(page.lanUrl) }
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
    var version: String
    var reload: Int
    @Binding var waiting: Bool

    final class Coordinator: NSObject, WKUIDelegate {
        var url: URL?
        var version = ""
        var reload = 0
        // Links that open a new window go to the browser.
        func webView(_: WKWebView, createWebViewWith _: WKWebViewConfiguration, for action: WKNavigationAction, windowFeatures _: WKWindowFeatures) -> WKWebView? {
            if let url = action.request.url, ["http", "https"].contains(url.scheme) { NSWorkspace.shared.open(url) }
            return nil
        }
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeNSView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.applicationNameForUserAgent = "PageDock-Preview" // keeps previews out of the view counts
        let view = WKWebView(frame: .zero, configuration: config)
        view.uiDelegate = context.coordinator
        view.allowsMagnification = true
        return view
    }

    func updateNSView(_ view: WKWebView, context: Context) {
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
        let typing = "(e => !!e && (e.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT', 'IFRAME'].includes(e.tagName)))(document.activeElement)"
        view.evaluateJavaScript(typing) { result, _ in
            if result as? Bool == true { waiting = true } else { view.load(request) }
        }
    }
}

private struct InfoPanel: View {
    @Environment(Store.self) private var store
    var page: Page
    @AppStorage("infoTab") private var tab = "info"
    @State private var tags = ""
    @State private var notes = ""
    @FocusState private var focus: String?

    var body: some View {
        VStack(spacing: 0) {
            Picker("Section", selection: $tab) {
                Text("Details").tag("info")
                Text("Versions").tag("versions")
                Text("Hosting").tag("hosting")
            }
            .pickerStyle(.segmented).labelsHidden().fixedSize().padding(.vertical, ui(10))
            ScrollView {
                Grid(alignment: .leadingFirstTextBaseline, horizontalSpacing: 14, verticalSpacing: 10) {
                    switch tab {
                    case "versions": versions
                    case "hosting": hosting
                    default: details
                    }
                }
                .font(.system(size: text(12.5)))
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, ui(18)).padding(.bottom, ui(14))
            }
        }
        .panel()
        .onAppear { tags = page.tags.joined(separator: ", "); notes = page.notes }
        .onChange(of: page.tags) { _, new in if focus != "tags" { tags = new.joined(separator: ", ") } }
        .onChange(of: page.notes) { _, new in if focus != "notes" { notes = new } }
        .onChange(of: focus) { old, _ in
            if old == "tags" { saveTags() }
            if old == "notes" { saveNotes() }
        }
        .onDisappear { saveTags(); saveNotes() }
    }

    private func saveTags() {
        let list = tags.split(whereSeparator: { ",，".contains($0) }).map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        if list != page.tags, store.page(page.id) != nil { store.patch(page, ["tags": list]) }
    }

    private func saveNotes() {
        if notes != page.notes, store.page(page.id) != nil { store.patch(page, ["notes": notes]) }
    }

    private func label(_ text: String) -> some View {
        Text(text).foregroundStyle(.secondary).gridColumnAlignment(.trailing)
    }

    @ViewBuilder private var details: some View {
        GridRow {
            label("Link")
            HStack(spacing: 4) {
                Text(verbatim: page.link).textSelection(.enabled).lineLimit(1).truncationMode(.middle)
                IconButton("doc.on.doc", "Copy Link") { store.copy(page.link) }
            }
        }
        GridRow {
            label("In")
            Menu(store.location(of: page)) { PlaceItems { store.file(page, to: $0) } }.fixedSize()
        }
        GridRow {
            label("Made with")
            Menu(page.source.isEmpty ? "Not set" : Source.of(page.source).name) {
                Button("Not Set") { store.patch(page, ["source": ""]) }
                ForEach(Source.known) { s in Button(s.name) { store.patch(page, ["source": s.id]) } }
            }
            .fixedSize()
        }
        if let url = URL(string: page.sourceUrl), ["http", "https"].contains(url.scheme) {
            GridRow { label("From"); Link(page.sourceUrl, destination: url).lineLimit(1).truncationMode(.middle) }
        }
        GridRow {
            label("Tags")
            TextField("Separate with commas", text: $tags).textFieldStyle(.roundedBorder).focused($focus, equals: "tags").onSubmit(saveTags)
        }
        GridRow {
            label("Notes")
            TextField("Add a note", text: $notes, axis: .vertical).textFieldStyle(.roundedBorder).lineLimit(1...4).focused($focus, equals: "notes")
        }
        GridRow {
            label("Opened")
            Text(page.lastOpenedAt.map { "\(page.views == 1 ? "Once" : "\(page.views) times"), last \($0.formatted(.relative(presentation: .named)))" } ?? "Never in a browser")
        }
        GridRow { label("Added"); Text(page.createdAt.formatted(date: .abbreviated, time: .shortened)) }
    }

    @ViewBuilder private var versions: some View {
        ForEach(page.versions.sorted { $0.number > $1.number }) { v in
            GridRow {
                Text("v\(v.number)").fontWeight(.semibold).monospacedDigit()
                HStack {
                    Text(v.updatedAt.formatted(date: .abbreviated, time: .shortened))
                    Text("\(v.files == 1 ? "1 file" : "\(v.files) files"), \(v.bytes.formatted(.byteCount(style: .file)))").foregroundStyle(.secondary)
                    if !v.source.isEmpty { Text(Source.of(v.source).name).foregroundStyle(.secondary) }
                    Spacer()
                    if v.number == page.current {
                        Badge(text: "Current", color: .green)
                    } else {
                        Button("Restore") { store.patch(page, ["version": v.number]) }.controlSize(.small)
                    }
                }
            }
        }
        if page.isLinked {
            GridRow { Text("This page is served from its own folder, so PageDock doesn't keep versions of it.").foregroundStyle(.secondary).gridCellColumns(2) }
        } else {
            GridRow { Button("Add New Version…") { store.chooseFiles(version: page) }.gridCellColumns(2) }
        }
    }

    @ViewBuilder private var hosting: some View {
        option("Host this page", page.enabled, "enabled", "")
        GridRow {
            label("Address")
            Text(verbatim: page.url).textSelection(.enabled).help("Each page has its own port, so other pages can't read its data.")
        }
        option("Single-page app", page.spa, "spa", "Unknown addresses open the main page")
        option("List folder contents", page.browse, "browse", "Folders without a main page show their files")
        GridRow {
            label("Files")
            Button(page.root.replacingOccurrences(of: NSHomeDirectory(), with: "~")) {
                NSWorkspace.shared.activateFileViewerSelecting([URL(filePath: page.root)])
            }
            .buttonStyle(.link).lineLimit(1).truncationMode(.middle)
        }
    }

    private func option(_ title: String, _ on: Bool, _ key: String, _ detail: String) -> some View {
        GridRow {
            Toggle(title, isOn: Binding(get: { on }, set: { store.patch(page, [key: $0]) }))
                .toggleStyle(.switch).controlSize(.mini).labelsHidden().gridColumnAlignment(.trailing)
            HStack(spacing: 8) {
                Text(title)
                Text(detail).foregroundStyle(.secondary).lineLimit(1)
            }
        }
    }
}
