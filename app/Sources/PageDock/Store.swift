import AppKit
import Observation
import SwiftUI
import UniformTypeIdentifiers

@MainActor @Observable
final class Store {
    static let shared = Store()

    private(set) var state: LibraryState? { didSet { lists = [:] } }
    private(set) var requests: [RequestRecord] = []
    private(set) var activity: [ActivityRecord] = []
    private(set) var failure: String? { // the server could not start, or stopped
        didSet { if let failure { Alerts.shared.failed("Server stopped", failure) } }
    }
    private(set) var busy = 0
    var message: String? // shown as an alert

    var place = Place(saved: UserDefaults.standard.string(forKey: "lastPlace") ?? "") {
        didSet {
            UserDefaults.standard.set(place.saved, forKey: "lastPlace")
        }
    }
    /// The open page. None is at the start, unless an argument names one to take a picture of it.
    var pageID = UserDefaults.standard.volatileDomain(forName: UserDefaults.argumentDomain)["lastPage"] as? String {
        didSet {
            if pageID == nil { reading = false }
            markOpened()
        }
    }
    var findOpen = false
    var foundPage: Page? // the page highlighted in Quick Open
    var serverOpen = false // the popover with the server's address and switch
    var reading = false // the page fills the window
    var settings = false // Settings is open, over the library
    var showsActivity = false // Settings should scroll to Activity
    var activityFilter = "all"
    let cacheImport = CacheImport()
    var setupOpen = false
    var naming: Naming?
    var filing: Page? // the page whose new place is being picked

    private let plane = ControlPlane()
    private var api: API?
    private var opened = UserDefaults.standard.dictionary(forKey: "opened") as? [String: Double] ?? [:] { didSet { lists = [:] } }
    @ObservationIgnored private var lists: [Place: [Page]] = [:]
    private let badgesSince: Double = {
        if UserDefaults.standard.object(forKey: "badgesSince") == nil {
            UserDefaults.standard.set(Date.now.timeIntervalSince1970, forKey: "badgesSince")
        }
        return UserDefaults.standard.double(forKey: "badgesSince")
    }()
    private var refreshing = false
    private var marked: String?

    /// Whether Settings is on screen. A stopped server hides it, because its message matters more.
    var showsSettings: Bool { settings && failure == nil && state != nil }

    /// Goes from Settings to the library, not back to reading.
    func leaveSettings() {
        guard settings else { return }
        settings = false
        reading = false
    }

    func go(_ place: Place) {
        leaveSettings()
        self.place = place
    }

    /// A name being typed for a new or existing item.
    struct Naming: Identifiable {
        enum Target { case newCategory, newFolder(category: String, parent: String), category(String), folder(String), page(String) }
        let id = UUID()
        var target: Target
        var text = ""
        var title: String {
            switch target {
            case .newCategory: "New Category"
            case .newFolder: "New Folder"
            case .category: "Rename Category"
            case .folder: "Rename Folder"
            case .page: "Rename Page"
            }
        }
    }

    // MARK: Connection

    func start() async {
        failure = nil
        do {
            let api = try await plane.start { [weak self] reason in
                Task { @MainActor in
                    self?.api = nil
                    self?.failure = "The PageDock server stopped. \(reason)"
                }
            }
            self.api = api
            apply(try await api.send("GET", "state"))
            requests = try await api.send("GET", "requests")
            activity = try await api.send("GET", "activity")
            Task { await listen(api) }
            focusChanged()
            if !UserDefaults.standard.bool(forKey: "setupSeen") {
                UserDefaults.standard.set(true, forKey: "setupSeen")
                setupOpen = true
            }
        } catch let other as OpenElsewhere {
            plane.stop()
            guard let app = NSRunningApplication(processIdentifier: other.openIn) else {
                failure = "PageDock is already open with this library."
                return
            }
            // macOS lets an app come to the front only when the active one gives way to it.
            NSApp.yieldActivation(to: app)
            DistributedNotificationCenter.default().postNotificationName(.showPageDock, object: String(other.openIn), userInfo: nil, deliverImmediately: true)
            app.activate(from: .current)
            try? await Task.sleep(for: .milliseconds(500))
            NSApp.terminate(nil)
        } catch {
            plane.stop()
            failure = error.localizedDescription
        }
    }

    func stop() { plane.stop() }

    private func listen(_ api: API) async {
        while self.api?.token == api.token {
            do {
                var request = api.request("GET", "events")
                request.timeoutInterval = 3600
                let (bytes, _) = try await URLSession.shared.bytes(for: request)
                await refresh() // catch up on anything missed while disconnected
                for try await line in bytes.lines where line.hasPrefix("data: ") {
                    guard let event = try? API.decoder.decode(LiveEvent.self, from: Data(line.dropFirst(6).utf8)) else { continue }
                    if let r = event.request {
                        requests.append(r)
                        if requests.count > 500 { requests.removeFirst(requests.count - 500) }
                        if r.pageView { scheduleRefresh() }
                    } else if let a = event.activity {
                        activity.append(a)
                        Alerts.shared.happened(a)
                        if activity.count > 500 { activity.removeFirst(activity.count - 500) }
                    } else {
                        await refresh()
                    }
                }
            } catch {}
            try? await Task.sleep(for: .seconds(1))
        }
    }

    private func scheduleRefresh() {
        guard !refreshing else { return }
        refreshing = true
        Task {
            try? await Task.sleep(for: .seconds(NSApp.isActive ? 1 : 15)) // only view counts changed
            refreshing = false
            await refresh()
        }
    }

    /// Tells the server whether PageDock is the active app. If so, it shows changes at once; otherwise it looks less often.
    func focusChanged() {
        guard let api else { return }
        let active = NSApp.isActive
        Task {
            guard let s: LibraryState = try? await api.send("PUT", "focus", body: ["active": active]) else { return }
            if active { apply(s) }
            if active != NSApp.isActive { focusChanged() } // quick switches may have reached the server out of order
        }
    }

    private func refresh() async {
        if let api, let s: LibraryState = try? await api.send("GET", "state") { apply(s) }
    }

    private func apply(_ s: LibraryState) {
        let before = state?.error ?? ""
        let arrived = state.map { old in Set(s.pages.map(\.id)).subtracting(old.pages.map(\.id)) } ?? []
        withAnimation(arrived.isEmpty ? nil : Motion.arrive) { state = s }
        Alerts.shared.server(was: before, now: s.error)
        // Said once for each port, because the other app may hold it every day.
        if !s.portNote.isEmpty, UserDefaults.standard.string(forKey: "portNote") != s.portNote {
            UserDefaults.standard.set(s.portNote, forKey: "portNote")
            message = s.portNote + " Until then, pages have another address and start without the data they saved in a browser. That comes back with the port."
        }
        markOpened()
        Thumbs.shared.keep(s)
        if let id = pageID, page(id) == nil { pageID = nil }
        switch place {
        case .category(let id) where category(id) == nil: place = .all
        case .folder(let id) where folder(id) == nil: place = .all
        case .online where s.pages.allSatisfy(\.online.isEmpty): place = .all
        case .source(let id) where !s.pages.contains(where: { $0.source == id }): place = .all
        default: break
        }
        emptyRemoved(s.dataDir)
    }

    /// The server sets deleted pages aside; the app moves them to the Trash so they can be put back.
    private func emptyRemoved(_ dataDir: String) {
        let dir = URL(filePath: dataDir).appending(path: "Removed")
        let items = (try? FileManager.default.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil)) ?? []
        for item in items { try? FileManager.default.trashItem(at: item, resultingItemURL: nil) }
    }

    // MARK: Changes

    func send(_ method: String, _ path: String, _ body: [String: Any]? = nil) {
        Task { await change(method, path, body) }
    }

    @discardableResult
    func change(_ method: String, _ path: String, _ body: [String: Any]? = nil) async -> Bool {
        guard let api else { return false }
        busy += 1
        defer { busy -= 1 }
        do {
            apply(try await api.send(method, path, body: body))
            return true
        } catch {
            message = error.localizedDescription
            return false
        }
    }

    func patch(_ page: Page, _ body: [String: Any]) { send("PATCH", "pages/\(page.id)", body) }

    func publish(_ body: [String: Any]) async {
        guard let api else { return }
        busy += 1
        defer { busy -= 1 }
        do {
            let result: PublishResult = try await api.send("POST", "pages", body: body)
            apply(result.state)
            if !pages(in: place).contains(where: { $0.id == result.pageId }) { place = .all }
            leaveSettings()
            pageID = result.pageId
        } catch {
            message = error.localizedDescription
        }
    }

    /// The category and folder that new pages go into, based on what is open.
    private var destination: [String: Any] {
        switch place {
        case .category(let id): ["categoryId": id]
        case .folder(let id): ["categoryId": folder(id)?.categoryId ?? "", "folderId": id]
        default: [:]
        }
    }

    func add(_ urls: [URL], link: Bool = false, to target: Place? = nil) {
        if let target { place = target }
        let base = destination
        Task {
            for url in urls {
                var body = base
                body["path"] = url.path(percentEncoded: false)
                body["link"] = link
                if let from = Self.whereFrom(url) { body["sourceUrl"] = from }
                await publish(body)
            }
        }
    }

    func addVersion(_ url: URL, to page: Page) {
        Task { await publish(["pageId": page.id, "path": url.path(percentEncoded: false)]) }
    }

    /// The web address a file was downloaded from, which macOS keeps with the file.
    private static func whereFrom(_ url: URL) -> String? {
        let name = "com.apple.metadata:kMDItemWhereFroms", path = url.path(percentEncoded: false)
        let size = getxattr(path, name, nil, 0, 0, 0)
        guard size > 0 else { return nil }
        var data = Data(count: size)
        let read = data.withUnsafeMutableBytes { getxattr(path, name, $0.baseAddress, size, 0, 0) }
        guard read == size, let list = try? PropertyListSerialization.propertyList(from: data, format: nil) as? [String] else { return nil }
        // The last entry is the page that held the link, which names the AI service.
        return list.last { $0.hasPrefix("http") }
    }

    func addFromClipboard() {
        let board = NSPasteboard.general
        if let urls = board.readObjects(forClasses: [NSURL.self], options: [.urlReadingFileURLsOnly: true]) as? [URL], !urls.isEmpty {
            add(urls)
            return
        }
        let text = board.string(forType: .string) ?? ""
        let looksLikeHTML = text.range(of: #"<(!doctype|html|head|body|div|main|section|script|style|svg|h1|p)\b"#, options: [.regularExpression, .caseInsensitive]) != nil
        // The helper turns React code into a page.
        let looksLikeReact = text.contains("<") && text.range(of: #"(?m)^(import\b.*["']|export\s+(default|const|function)\b|(const|let|var)\b.*=|(async\s+)?function\s+[A-Z])"#, options: .regularExpression) != nil
        guard let html = looksLikeHTML || looksLikeReact ? text : board.string(forType: .html) else {
            message = "There is no page on the clipboard. Copy its HTML or React code first, then try again."
            return
        }
        var body = destination
        body["html"] = html
        Task { await publish(body) }
    }

    func chooseFiles(link: Bool = false, version page: Page? = nil) {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = !link
        panel.allowsMultipleSelection = !link && page == nil
        if !link {
            let react = ["jsx", "tsx"].compactMap { UTType(filenameExtension: $0) }
            panel.allowedContentTypes = [.html, .svg, .zip, .folder] + react
        }
        panel.message = link ? "Choose a folder to serve in place" : "Choose HTML or React files, folders or zips"
        panel.prompt = page == nil ? "Add" : "Add Version"
        guard panel.runModal() == .OK else { return }
        if let page, let url = panel.url { addVersion(url, to: page) } else { add(panel.urls, link: link) }
    }

    /// Files a page and says so, with a way back. `undone` runs after the person took it back.
    func move(_ id: String, to target: Place, undone: @escaping () -> Void = {}) {
        guard let page = page(id) else { return }
        let to: (category: String, folder: String)
        switch target {
        case .inbox: to = ("", "")
        case .category(let id): to = (id, "")
        case .folder(let id): to = (folder(id)?.categoryId ?? "", id)
        case .favorites: patch(page, ["favorite": true]); return
        default: return
        }
        guard to != (page.categoryId, page.folderId) else { return }
        Task {
            guard await change("PATCH", "pages/\(id)", ["categoryId": to.category, "folderId": to.folder]), let moved = self.page(id) else { return }
            Alerts.shared.confirm("Moved to \(shelf(of: moved))") {
                // The folder may have moved to another category in the meantime.
                let category = self.folder(page.folderId)?.categoryId ?? page.categoryId
                guard await self.change("PATCH", "pages/\(id)", ["categoryId": category, "folderId": page.folderId]), let back = self.page(id) else { return }
                undone()
                Alerts.shared.confirm("Moved back to \(self.shelf(of: back))")
            }
        }
    }

    func commit(_ naming: Naming) {
        switch naming.target {
        case .newCategory: send("POST", "categories", ["name": naming.text])
        case .newFolder(let category, let parent): send("POST", "folders", ["name": naming.text, "categoryId": category, "parentId": parent])
        case .category(let id): send("PATCH", "categories/\(id)", ["name": naming.text])
        case .folder(let id): send("PATCH", "folders/\(id)", ["name": naming.text])
        case .page(let id): send("PATCH", "pages/\(id)", ["name": naming.text])
        }
    }

    func newFolder() {
        switch place {
        case .category(let id): naming = Naming(target: .newFolder(category: id, parent: ""))
        case .folder(let id): naming = Naming(target: .newFolder(category: folder(id)?.categoryId ?? "", parent: id))
        default:
            if let first = state?.categories.first {
                naming = Naming(target: .newFolder(category: first.id, parent: ""))
            } else {
                naming = Naming(target: .newCategory)
            }
        }
    }

    func skill(_ method: String = "GET", _ id: String = "") async -> SkillInfo? {
        guard let api else { return nil }
        do {
            return try await api.send(method, id.isEmpty ? "skill" : "skill/" + id)
        } catch {
            message = error.localizedDescription
            return nil
        }
    }

    /// Lists the artifacts that were opened in the Claude desktop app, as they are found. Cancelling the task stops the search.
    func cachedArtifacts(_ each: (CachedArtifacts) -> Void) async throws {
        guard let api else { throw APIError(message: "The server isn't running.") }
        var request = api.request("GET", "claude-cache")
        request.timeoutInterval = 3600 // macOS may be waiting for the person to allow it
        let (bytes, response) = try await URLSession.shared.bytes(for: request)
        guard (response as? HTTPURLResponse)?.statusCode == 200 else {
            throw APIError(message: "PageDock's server gave an unexpected answer.")
        }
        for try await line in bytes.lines {
            each(try API.decoder.decode(CachedArtifacts.self, from: Data(line.utf8)))
        }
    }

    /// Shows the welcome page once, after the first setup.
    func finishSetup() async {
        guard let api, !UserDefaults.standard.bool(forKey: "welcomed") else { return }
        UserDefaults.standard.set(true, forKey: "welcomed")
        guard let result: PublishResult = try? await api.send("POST", "welcome") else { return }
        apply(result.state)
        place = .all
        pageID = result.pageId
    }

    /// Files a page. In the Inbox, the next page is selected so that several can be filed in a row.
    func file(_ page: Page, to target: Place) {
        let list = pages(in: .inbox)
        var wentOn = false
        if place == .inbox, target != .inbox, let i = list.firstIndex(where: { $0.id == page.id }) {
            pageID = list.count > 1 ? list[i + 1 < list.count ? i + 1 : i - 1].id : nil
            wentOn = true
        }
        move(page.id, to: target) { if wentOn, self.place == .inbox { self.pageID = page.id } }
    }

    func find(_ text: String) async -> [SearchHit] {
        guard let api else { return [] }
        return (try? await api.send("GET", "search", query: [.init(name: "q", value: text)])) ?? []
    }

    // MARK: Reading

    func page(_ id: String) -> Page? { state?.pages.first { $0.id == id } }
    func category(_ id: String) -> Category? { state?.categories.first { $0.id == id } }
    func folder(_ id: String) -> Folder? { state?.folders.first { $0.id == id } }
    func folders(in category: String, parent: String = "") -> [Folder] {
        state?.folders.filter { $0.categoryId == category && $0.parentId == parent } ?? []
    }

    /// The pages in a place, newest first. Views ask for the same lists again and again, so they are kept until something changes.
    func pages(in place: Place) -> [Page] {
        _ = (state, opened) // so that a view that gets a kept list still hears of changes
        if let kept = lists[place] { return kept }
        let pages = list(place)
        lists[place] = pages
        return pages
    }

    private func list(_ place: Place) -> [Page] {
        let all = place == .all ? (state?.pages ?? []).sorted { $0.updatedAt > $1.updatedAt } : pages(in: .all)
        switch place {
        case .all: return all
        case .recent:
            return Array(all.filter { lastOpened($0) != nil }.sorted { lastOpened($0)! > lastOpened($1)! }.prefix(30))
        case .inbox: return all.filter { $0.categoryId.isEmpty }
        case .favorites: return all.filter(\.favorite)
        case .online: return all.filter { !$0.online.isEmpty }
        case .category(let id): return all.filter { $0.categoryId == id }
        case .source(let id): return all.filter { $0.source == id }
        case .folder(let id):
            var ids: Set<String> = [id], grew = true
            while grew {
                let more = state?.folders.filter { ids.contains($0.parentId) && !ids.contains($0.id) }.map(\.id) ?? []
                ids.formUnion(more)
                grew = !more.isEmpty
            }
            return all.filter { ids.contains($0.folderId) }
        }
    }

    /// When the page was last opened, here or in a browser.
    func lastOpened(_ page: Page) -> Date? {
        [opened[page.id].map(Date.init(timeIntervalSince1970:)), page.lastOpenedAt].compactMap { $0 }.max()
    }

    private func markOpened() {
        guard let id = pageID, let page = page(id) else { return }
        let last = opened[id] ?? 0
        // The page on screen counts as opened again only when it changes.
        guard id != marked || last < page.version?.updatedAt.timeIntervalSince1970 ?? 0 else { return }
        marked = id
        opened[id] = Date.now.timeIntervalSince1970
        opened = opened.filter { self.page($0.key) != nil }
        UserDefaults.standard.set(opened, forKey: "opened")
    }

    enum News: String { case new = "New", updated = "Updated" }

    /// Whether the page arrived or changed since it was last opened.
    func news(_ page: Page) -> News? {
        guard let changed = page.version?.updatedAt, changed.timeIntervalSince1970 > badgesSince else { return nil }
        guard let last = lastOpened(page) else { return .new }
        return last < changed ? .updated : nil
    }

    /// The name of the folder or category that holds the page.
    func shelf(of page: Page) -> String { folder(page.folderId)?.name ?? category(page.categoryId)?.name ?? "Inbox" }

    func location(of page: Page) -> String {
        var names: [String] = []
        var id = page.folderId
        while let f = folder(id) { names.insert(f.name, at: 0); id = f.parentId }
        names.insert(category(page.categoryId)?.name ?? "Inbox", at: 0)
        return names.joined(separator: " / ")
    }

    func open(_ page: Page) {
        if let url = URL(string: page.url) { NSWorkspace.shared.open(url) }
    }

    /// Copies a text and says so in the window. Without `said`, the button that was pressed shows it.
    func copy(_ text: String, said: String? = nil) {
        NSPasteboard.general.clearContents()
        guard NSPasteboard.general.setString(text, forType: .string) else {
            message = "PageDock couldn't copy that. Try again."
            return
        }
        if let said { Alerts.shared.confirm(said) } else { AccessibilityNotification.Announcement("Copied").post() }
    }

    func copyLink(_ page: Page) { copy(page.link, said: "Local link copied") }

    /// Selects the page's file in Finder, which is the one to edit.
    func showInFinder(_ page: Page) {
        guard FileManager.default.fileExists(atPath: page.file) else {
            message = "PageDock can't find the file of “\(page.name)”. It may have been moved or deleted just now."
            return
        }
        NSWorkspace.shared.activateFileViewerSelecting([URL(filePath: page.file)])
    }

    /// Copies what an agent needs to edit the page. The server may first put a file for it in the Vault.
    func copyForAgent(_ page: Page) {
        guard let api else { return }
        Task {
            do {
                let note: [String: String] = try await api.send("POST", "pages/\(page.id)/agent-note")
                copy(note["text"] ?? "", said: "Copied for agent")
            } catch {
                message = error.localizedDescription
            }
        }
    }

    func confirmDelete(_ title: String, _ detail: String, path: String) {
        let alert = NSAlert()
        alert.messageText = title
        alert.informativeText = detail
        alert.addButton(withTitle: "Move to Trash").hasDestructiveAction = true
        alert.addButton(withTitle: "Cancel")
        if alert.runModal() == .alertFirstButtonReturn { send("DELETE", path) }
    }

    func delete(_ page: Page) {
        confirmDelete("Delete “\(page.name)”?",
                      page.isLinked ? "It is removed from PageDock. Its folder stays where it is."
                          : page.dropPath.isEmpty ? "All its versions go to the Trash."
                          : "All its versions and its file in the Vault go to the Trash.",
                      path: "pages/\(page.id)")
    }
}
