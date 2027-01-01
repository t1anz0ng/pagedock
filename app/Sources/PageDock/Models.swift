import Foundation

// These mirror the control plane's JSON.

struct LibraryState: Decodable {
    var settings: HostSettings
    var running: Bool
    var error: String
    /// Why another port than the chosen one is in use, or empty.
    var portNote: String
    var baseUrl: String
    var lanUrl: String
    var dataDir: String
    var startedAt: Date?
    var categories: [Category]
    var folders: [Folder]
    var pages: [Page]
    var `import`: PageImport?
    var vault: VaultState
}

/// How the folder that holds the pages' files is doing.
struct VaultState: Decodable, Equatable {
    var pending: Int // pages that aren't in it yet
    var error: String
    var gone, create, news: Bool

    /// What the person should know, or nil when all is well.
    var problem: String? {
        if gone { return "PageDock can't find this folder. Your pages still work. " + (create ? "If you moved it, choose where it is now. Or create it again with all your pages." : "Connect its disk, or choose another folder.") }
        return error.isEmpty ? nil : "\(pending == 1 ? "One page isn't" : "\(pending) pages aren't") in the Vault yet. \(error)"
    }
}

/// Pages that arrived through the Vault around the same time.
struct PageImport: Decodable, Equatable {
    var time: Date
    var pageIds: [String]
}

/// One reason why a page isn't fully offline.
struct Need: Decodable, Hashable {
    var kind: String
    var hosts: [String]

    var text: String {
        let sites = hosts.prefix(3).joined(separator: ", ") + (hosts.count > 3 ? " and \(hosts.count - 3) more" : "")
        return switch kind {
        case "data": "live data from \(sites)"
        case "embed": "content shown from \(sites)"
        case "claude-data": "content kept on claude.ai"
        case "claude": "parts that only work on claude.ai"
        default: "files from \(sites)"
        }
    }
}

struct HostSettings: Decodable, Equatable {
    var port: Int
    var lan: Bool
    var hosting: Bool
    var offline: Bool
    var dropDir: String
    var keepVersions: Int
}

struct Category: Decodable, Identifiable, Hashable {
    var id, name, slug, symbol, color: String
    var emoji: String // shown instead of the symbol, unless it is empty
}

struct Folder: Decodable, Identifiable, Hashable {
    var id, categoryId, parentId, name, slug: String
}

struct PageVersion: Decodable, Identifiable, Hashable {
    var number: Int
    var createdAt: Date
    var updatedAt: Date
    var files: Int
    var bytes: Int64
    var source: String
    var externals: [String]
    var id: Int { number }
}

struct Page: Decodable, Identifiable, Hashable {
    var id, categoryId, folderId, name, source, sourceUrl, notes: String
    var tags: [String]
    var favorite, enabled, spa, browse, missing, notInVault: Bool
    var linkPath, dropPath: String
    var port, current, views: Int
    var versions: [PageVersion]
    var createdAt, updatedAt: Date
    var lastOpenedAt: Date?
    var path, url, lanUrl, link, root: String
    var file: String // what the person can edit, in the Vault or a linked folder, or empty. Never send them to `root`.
    var online: [Need]
    var missingFiles: [String] // the page's own files that aren't there

    var version: PageVersion? { versions.first { $0.number == current } }
    var externals: [String] { version?.externals ?? [] }
    /// Why the page isn't fully offline, or nil when nothing was found.
    var needsInternet: String? { online.isEmpty ? nil : "Needs internet: " + online.map(\.text).joined(separator: "; ") }
    var isLinked: Bool { !linkPath.isEmpty }
}

struct RequestRecord: Decodable, Identifiable, Hashable {
    let id = UUID()
    var time: Date
    var pageId, method, path: String
    var status, bytes: Int
    var millis: Double
    var client: String
    var pageView: Bool

    private enum CodingKeys: String, CodingKey {
        case time, pageId, method, path, status, bytes, millis, client, pageView
    }
}

/// Something that happened other than a request.
struct ActivityRecord: Decodable, Identifiable, Hashable {
    let id = UUID()
    var time: Date
    var kind, source, detail, result, pageId: String

    private enum CodingKeys: String, CodingKey { case time, kind, source, detail, result, pageId }
}

struct LiveEvent: Decodable {
    var type: String
    var request: RequestRecord?
    var activity: ActivityRecord?
}

struct SearchHit: Decodable, Hashable {
    var pageId, snippet: String
}

struct PublishResult: Decodable {
    var pageId: String
    var state: LibraryState
}

/// Artifacts found in the Claude desktop app's cache so far. The list is complete when `done` is true.
struct CachedArtifacts: Decodable {
    struct Item: Decodable, Identifiable {
        var id, title, design, state: String
        var updated: Date
    }
    /// A page, or the boards of one design.
    struct Row: Identifiable {
        var id: String
        var items: [Item]
        var boards: Bool { items.count > 1 }
        var title: String { !boards ? items[0].title : items[0].design.isEmpty ? "Untitled design" : items[0].design }
        /// What isn't in PageDock yet.
        var left: [Item] { items.filter { $0.state != "imported" } }
    }
    var items: [Item]
    var unread, checked, total: Int
    var done: Bool
    var error: String

    var rows: [Row] {
        var rows: [Row] = []
        for item in items {
            let artifact = String(item.id.prefix { $0 != "#" }) // the rest names the board
            if let i = rows.firstIndex(where: { $0.id == artifact }) { rows[i].items.append(item) } else { rows.append(Row(id: artifact, items: [item])) }
        }
        return rows
    }
}

struct SkillInfo: Decodable {
    struct Target: Decodable, Identifiable {
        var id, name, path: String
        var detected, installed, outdated, edited: Bool
    }
    var text: String
    var migratePrompt: String
    var targets: [Target]
}

/// Where the person is in the sidebar. The raw value is saved so the app reopens in the same place.
enum Place: Hashable {
    case all, inbox, recent, favorites, online
    case category(String), folder(String), source(String)

    init(saved: String) {
        let parts = saved.split(separator: ":", maxSplits: 1).map(String.init)
        switch (parts.first ?? "", parts.count > 1 ? parts[1] : "") {
        case ("inbox", _): self = .inbox
        case ("recent", _): self = .recent
        case ("favorites", _): self = .favorites
        case ("online", _): self = .online
        case ("category", let id): self = .category(id)
        case ("folder", let id): self = .folder(id)
        case ("source", let id): self = .source(id)
        default: self = .all
        }
    }

    var saved: String {
        switch self {
        case .all: "all"
        case .inbox: "inbox"
        case .recent: "recent"
        case .favorites: "favorites"
        case .online: "online"
        case .category(let id): "category:" + id
        case .folder(let id): "folder:" + id
        case .source(let id): "source:" + id
        }
    }
}
