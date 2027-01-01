import AppKit
import Observation
import SwiftUI
import WebKit

/// Small pictures of pages, drawn one at a time in a hidden web view and kept in the Caches folder.
@MainActor @Observable
final class Thumbs: NSObject, WKNavigationDelegate {
    static let shared = Thumbs()

    private struct Job { var id, file: String, url: URL }

    private var images: [String: NSImage] = [:] // by file name
    @ObservationIgnored private var asked: Set<String> = []
    @ObservationIgnored private var queue: [Job] = []
    @ObservationIgnored private var working = false
    @ObservationIgnored private var view: WKWebView?
    @ObservationIgnored private var loaded: CheckedContinuation<Bool, Never>?
    @ObservationIgnored private var turn = 0
    @ObservationIgnored private let dir = URL.cachesDirectory.appending(path: "com.t1anz0ng.pagedock/Thumbnails")

    private func file(_ page: Page) -> String {
        "\(page.id)-\(page.current)-\(Int(page.version?.updatedAt.timeIntervalSince1970 ?? 0))-\(page.externals.count).jpg"
    }

    func image(_ page: Page) -> NSImage? { images[file(page)] }

    /// Asks for a page's picture. It shows up through `image` when it is ready.
    func want(_ page: Page, running: Bool) {
        let name = file(page)
        guard images[name] == nil, !asked.contains(name) else { return }
        if let saved = NSImage(contentsOf: dir.appending(path: name)) {
            images[name] = saved
            return
        }
        guard running, page.enabled, !page.missing, let url = URL(string: page.url) else { return }
        asked.insert(name)
        queue.append(Job(id: page.id, file: name, url: url))
        if !working { working = true; Task { await work() } }
    }

    /// Forgets pictures of pages and versions that are gone.
    func keep(_ state: LibraryState) {
        let current = Set(state.pages.map(file))
        for name in images.keys where !current.contains(name) {
            images[name] = nil
            try? FileManager.default.removeItem(at: dir.appending(path: name))
        }
    }

    private func work() async {
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        while let job = queue.popLast() { // the newest first, because that is what is on screen
            if let image = await draw(job.url) {
                images[job.file] = image
                if let tiff = image.tiffRepresentation,
                   let data = NSBitmapImageRep(data: tiff)?.representation(using: .jpeg, properties: [.compressionFactor: 0.8]) {
                    try? data.write(to: dir.appending(path: job.file))
                }
            }
        }
        view = nil
        working = false
    }

    private func draw(_ url: URL) async -> NSImage? {
        let view = self.view ?? make()
        self.view = view
        turn += 1
        let mine = turn
        let ok = await withCheckedContinuation { (c: CheckedContinuation<Bool, Never>) in
            loaded = c
            view.load(URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData))
            Task {
                try? await Task.sleep(for: .seconds(8))
                if turn == mine { finish(true) } // slow pages are drawn as far as they got
            }
        }
        guard ok else { return nil }
        try? await Task.sleep(for: .milliseconds(500)) // charts are often drawn just after loading
        let config = WKSnapshotConfiguration()
        config.snapshotWidth = 300
        return try? await view.takeSnapshot(configuration: config)
    }

    private func make() -> WKWebView {
        let config = WKWebViewConfiguration()
        config.applicationNameForUserAgent = "PageDock-Preview PageDock-Thumbnail"
        config.websiteDataStore = .nonPersistent() // drawing a picture must not change what a page has saved
        config.mediaTypesRequiringUserActionForPlayback = .all
        let view = WKWebView(frame: CGRect(x: 0, y: 0, width: 800, height: 580), configuration: config)
        view.navigationDelegate = self
        return view
    }

    private func finish(_ ok: Bool) {
        loaded?.resume(returning: ok)
        loaded = nil
    }

    func webView(_: WKWebView, didFinish _: WKNavigation!) { finish(true) }
    func webView(_: WKWebView, didFail _: WKNavigation!, withError _: Error) { finish(false) }
    func webView(_: WKWebView, didFailProvisionalNavigation _: WKNavigation!, withError _: Error) { finish(false) }
}

struct Thumb: View {
    @Environment(Store.self) private var store
    var page: Page
    var width: CGFloat? // nil is as wide as there is room, in the shape of a card
    var height: CGFloat?
    var radius: CGFloat = 7

    var body: some View {
        let source = Source.of(page.source)
        let shape = RoundedRectangle(cornerRadius: radius, style: .continuous)
        let running = store.state?.running == true
        Color.clear.aspectRatio(width == nil ? 1.56 : nil, contentMode: .fit)
            .frame(width: width, height: height)
            .overlay(alignment: .top) {
                ZStack {
                    source.color.opacity(0.16)
                    if let image = Thumbs.shared.image(page) {
                        Image(nsImage: image).resizable().aspectRatio(contentMode: .fill).transition(.opacity)
                    } else {
                        source.tile(size: min((height ?? 80) * 0.5, 40))
                    }
                }
            }
        .clipShape(shape)
        .overlay { shape.strokeBorder(Color.line) }
        .task(id: "\(page.current) \(page.version?.updatedAt.timeIntervalSince1970 ?? 0) \(page.externals.count) \(running)") {
            Thumbs.shared.want(page, running: running)
        }
        .accessibilityHidden(true)
    }
}
