import Foundation

struct APIError: LocalizedError {
    var message: String
    var errorDescription: String? { message }
}

/// Talks to the control plane over its private local API.
struct API: Decodable {
    var url: URL
    var token: String

    static let decoder: JSONDecoder = {
        let d = JSONDecoder()
        let whole = ISO8601DateFormatter()
        d.dateDecodingStrategy = .custom { decoder in
            // Go writes up to nine fraction digits, which ISO8601DateFormatter does not accept.
            let text = try decoder.singleValueContainer().decode(String.self)
            var seconds = text, fraction = 0.0
            if let dot = text.firstIndex(of: ".") {
                let digits = text[text.index(after: dot)...].prefix { $0.isNumber }
                fraction = Double("0." + digits) ?? 0
                seconds = String(text[..<dot]) + text[dot...].dropFirst(digits.count + 1)
            }
            guard let date = whole.date(from: seconds) else {
                throw DecodingError.dataCorrupted(.init(codingPath: decoder.codingPath, debugDescription: "Bad date \(text)"))
            }
            return date.addingTimeInterval(fraction)
        }
        return d
    }()

    func request(_ method: String, _ path: String, query: [URLQueryItem] = [], body: [String: Any]? = nil) -> URLRequest {
        var parts = URLComponents(url: url.appending(path: "v1/" + path), resolvingAgainstBaseURL: false)!
        if !query.isEmpty { parts.queryItems = query }
        var r = URLRequest(url: parts.url!)
        r.httpMethod = method
        r.timeoutInterval = body?["dropDir"] == nil ? 120 : 3600 // copying the Vault to another disk can take long
        r.setValue("Bearer " + token, forHTTPHeaderField: "Authorization")
        if let body {
            r.httpBody = try? JSONSerialization.data(withJSONObject: body)
            r.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        return r
    }

    func send<T: Decodable>(_ method: String, _ path: String, query: [URLQueryItem] = [], body: [String: Any]? = nil) async throws -> T {
        let (data, response) = try await URLSession.shared.data(for: request(method, path, query: query, body: body))
        guard (response as? HTTPURLResponse)?.statusCode == 200 else {
            let message = (try? JSONDecoder().decode([String: String].self, from: data))?["error"]
            throw APIError(message: message ?? "PageDock's server gave an unexpected answer.")
        }
        return try Self.decoder.decode(T.self, from: data)
    }
}

/// Another copy of the app, with this process id, is already running with the same library.
struct OpenElsewhere: Error, Decodable {
    var openIn: Int32
}

/// Starts the bundled control plane and keeps it tied to the app's lifetime.
final class ControlPlane {
    private var process: Process?
    private var input: Pipe?

    static var helper: URL? {
        if let path = ProcessInfo.processInfo.environment["PAGEDOCK_HELPER"] { return URL(filePath: path) }
        let bundled = Bundle.main.bundleURL.appending(path: "Contents/Helpers/pagedock")
        return FileManager.default.isExecutableFile(atPath: bundled.path) ? bundled : nil
    }

    func start(onExit: @escaping @Sendable (String) -> Void) async throws -> API {
        guard let helper = Self.helper else {
            throw APIError(message: "The PageDock server is missing from the app. Build it with scripts/build-app.sh.")
        }
        let env = ProcessInfo.processInfo.environment
        let process = Process(), input = Pipe(), output = Pipe(), errors = Pipe()
        process.executableURL = helper
        process.arguments = ["-attached"]
        if let data = env["PAGEDOCK_DATA"] { process.arguments! += ["-data", data] }
        if let home = env["PAGEDOCK_HOME"] { process.arguments! += ["-home", home] }
        process.standardInput = input
        process.standardOutput = output
        process.standardError = errors
        let tail = LogTail()
        errors.fileHandleForReading.readabilityHandler = { handle in
            let data = handle.availableData
            if data.isEmpty { handle.readabilityHandler = nil } else { tail.append(data) }
        }
        process.terminationHandler = { _ in onExit(tail.lastLine) }
        try process.run()
        self.process = process
        self.input = input
        for try await line in output.fileHandleForReading.bytes.lines {
            if let other = try? JSONDecoder().decode(OpenElsewhere.self, from: Data(line.utf8)) { throw other }
            return try API.decoder.decode(API.self, from: Data(line.utf8))
        }
        throw APIError(message: "The PageDock server didn't start. \(tail.lastLine)")
    }

    /// The server also stops by itself when its input closes, so a crash never leaves it running.
    func stop() {
        process?.terminationHandler = nil
        try? input?.fileHandleForWriting.close()
        process?.waitUntilExit()
        process = nil
    }
}

private final class LogTail: @unchecked Sendable {
    private let lock = NSLock()
    private var text = ""

    func append(_ data: Data) {
        lock.withLock { text = String((text + String(decoding: data, as: UTF8.self)).suffix(4000)) }
    }

    var lastLine: String {
        lock.withLock { text.split(separator: "\n").last.map(String.init) ?? "" }
    }
}
