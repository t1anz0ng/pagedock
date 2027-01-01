import Charts
import SwiftUI

/// A pane of Settings: what agents, files, browsers and the server have been doing.
struct ActivityView: View {
    @Environment(Store.self) private var store
    @State private var filter = UserDefaults.standard.string(forKey: "activityFilter") ?? "all"

    private struct Row: Identifiable {
        var id: UUID
        var time: Date
        var kind, source, detail, result: String
        var failed: Bool
    }

    private var rows: [Row] {
        let requests = filter == "all" || filter == "request" || filter == "errors" ? store.requests.map { r in
            Row(id: r.id, time: r.time, kind: "Request", source: ["127.0.0.1", "::1"].contains(r.client) ? "This Mac" : r.client,
                detail: "\(r.method) \(r.path)", result: String(r.status), failed: r.status >= 400)
        } : []
        let others = filter == "request" ? [] : store.activity.filter { filter == "all" || filter == "errors" || $0.kind == filter }.map { a in
            Row(id: a.id, time: a.time, kind: a.kind.capitalized,
                source: a.kind == "server" ? "PageDock" : a.source.isEmpty ? (a.kind == "agent" ? "Unknown" : "Watcher") : Source.of(a.source).name,
                detail: store.page(a.pageId)?.name ?? a.detail, result: a.result.capitalized, failed: a.result == "failed")
        }
        return Array((requests + others).filter { filter != "errors" || $0.failed }.sorted { $0.time > $1.time }.prefix(300))
    }

    var body: some View {
        TimelineView(.periodic(from: .now, by: 30)) { context in content(now: context.date) }
            .padding(.horizontal, 20).padding(.vertical, 18).frame(height: ui(460, 510))
            .foregroundStyle(Color.ink)
    }

    private func content(now: Date) -> some View {
        let hour = now.addingTimeInterval(-3600)
        let requests = store.requests.filter { $0.time > hour }
        // Only the latest 500 requests are kept, so a busy hour can hold more than are counted.
        let more = requests.count >= 500 ? "+" : ""
        let average = requests.isEmpty ? 0 : requests.reduce(0) { $0 + $1.millis } / Double(requests.count)
        return VStack(alignment: .leading, spacing: 0) {
            if let s = store.state {
                server(s, now).frame(height: 32)
                let folder = s.settings.dropDir.replacingOccurrences(of: NSHomeDirectory(), with: "~")
                HStack(spacing: 16) {
                    heading("Last hour")
                    Spacer()
                    Text("Watching \(folder)").foregroundStyle(Color.dim).lineLimit(1).truncationMode(.middle).help(folder)
                }
                .font(.system(size: ui(12, 13))).padding(.top, 8).padding(.bottom, 8)
            }
            HStack(spacing: 16) {
                Metric(title: "Agent notifications", value: String(store.activity.filter { $0.kind == "agent" && $0.time > hour }.count),
                       times: store.activity.filter { $0.kind == "agent" }.map { ($0.time, 1) }, now: now, color: Color(light: 0x327DEE, dark: 0x5B9DF5))
                Metric(title: "File events", value: String(store.activity.filter { $0.kind == "file" && $0.time > hour }.count),
                       times: store.activity.filter { $0.kind == "file" }.map { ($0.time, 1) }, now: now, color: Color(light: 0x21A382, dark: 0x3DBB8E))
                Metric(title: "Requests", value: "\(requests.count)\(more)", times: requests.map { ($0.time, 1) }, now: now, color: Color(light: 0x8E70CE, dark: 0xA685E6))
                Metric(title: "Avg. response", value: requests.isEmpty ? "–" : "\(average.formatted(.number.precision(.fractionLength(average < 10 ? 1 : 0)))) ms",
                       times: requests.map { ($0.time, $0.millis) }, now: now, color: Color(light: 0x758AA5, dark: 0x93A1B5), average: true)
            }
            .padding(.horizontal, 14).padding(.vertical, 12).background(.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 11, style: .continuous))
            HStack {
                heading("Recent events")
                Spacer()
                Segments(label: "Show", value: $filter, options: [
                    ("all", "All", ""), ("agent", "Agent", ""), ("file", "File", ""), ("request", "Request", ""), ("server", "Server", ""), ("errors", "Errors", ""),
                ])
            }
            .padding(.top, 12).padding(.bottom, 8)
            table
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

    private func heading(_ text: String) -> some View {
        Text(text).font(.system(size: ui(13, 14), weight: .semibold)).accessibilityAddTraits(.isHeader)
    }

    private func server(_ s: LibraryState, _ now: Date) -> some View {
        let status = ServerStatus(s)
        var parts = ["Server \(status.name.lowercased())"]
        if status == .failed {
            parts.append(s.error)
        } else {
            parts += [s.settings.lan ? "Local network" : "This Mac", "localhost:\(s.settings.port)"]
        }
        if status == .running, let start = s.startedAt {
            let seconds = max(now.timeIntervalSince(start), 60)
            parts.append("Up for " + Duration.seconds(seconds).formatted(.units(allowed: [.days, .hours, .minutes], width: .abbreviated, maximumUnitCount: 2)))
        }
        let text = parts.joined(separator: "  ·  ")
        return HStack(spacing: 7) {
            status.dot
            Text(text).lineLimit(1).help(text)
            Spacer()
            if status == .stopped {
                Button("Start") { store.send("PATCH", "settings", ["hosting": true]) }
            } else if status == .failed {
                Button("Use another port") { store.send("PATCH", "settings", ["nextPort": true]) }
                Button("Retry") { store.send("POST", "retry") }
            }
        }
        .font(.system(size: ui(12, 13))).buttonStyle(Pill(small: true))
    }

    private var table: some View {
        let rows = rows
        return VStack(spacing: 0) {
            line("Time", "Type", "Source", "Details", "Result").foregroundStyle(Color.dim)
            if rows.isEmpty {
                Text(store.requests.isEmpty && store.activity.isEmpty ? "No events yet" : "No matching events").foregroundStyle(Color.dim).frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ScrollView {
                    LazyVStack(spacing: 0) {
                        ForEach(rows) { r in
                            line(r.time.formatted(date: .omitted, time: .standard), r.kind, r.source, r.detail, r.result,
                                 tint: r.failed ? .bad : r.result == "Stopped" || r.result == "Unchanged" ? .dim : .good)
                                .overlay(alignment: .top) { Color.line.frame(height: 1) }
                                .accessibilityElement(children: .combine)
                        }
                    }
                }
            }
        }
        .font(.system(size: ui(12, 13)))
        .padding(.horizontal, 14)
        .background(.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 11, style: .continuous))
    }

    private func line(_ time: String, _ kind: String, _ source: String, _ detail: String, _ result: String, tint: Color? = nil) -> some View {
        HStack(spacing: 8) {
            Text(time).monospacedDigit().frame(width: ui(76, 84), alignment: .leading)
            Text(kind).frame(width: 72, alignment: .leading)
            Text(source).frame(width: 100, alignment: .leading)
            Text(verbatim: detail).truncationMode(.middle).frame(maxWidth: .infinity, alignment: .leading).help(tint == nil ? "" : detail)
            Text(result).monospacedDigit().foregroundStyle(tint ?? .dim).frame(width: 76, alignment: .trailing)
        }
        .lineLimit(1).frame(height: tint == nil ? 30 : ui(40, 46))
    }
}

/// Opens Settings on the Activity pane.
struct ActivityButton: View {
    @Environment(\.openSettings) private var openSettings
    var title: String

    var body: some View {
        Button(title) {
            Store.shared.serverOpen = false
            UserDefaults.standard.set("activity", forKey: "settingsTab")
            openSettings()
        }
    }
}

/// One number for the last hour, with thirty two-minute bars. Pointing at a bar shows its own value.
private struct Metric: View {
    var title, value: String
    var times: [(Date, Double)]
    var now: Date
    var color: Color
    var average = false
    @State private var hovered: Int?

    private var bars: [Double] {
        var sums = [Double](repeating: 0, count: 30), counts = sums
        for (time, amount) in times {
            let i = 29 - Int(now.timeIntervalSince(time) / 120)
            if sums.indices.contains(i) { sums[i] += amount; counts[i] += 1 }
        }
        return average ? zip(sums, counts).map { $1 == 0 ? 0 : $0 / $1 } : sums
    }

    var body: some View {
        let bars = bars
        let pick = hovered.flatMap { bars.indices.contains($0) ? $0 : nil }
        VStack(alignment: .leading, spacing: 2) {
            Text(pick.map { now.addingTimeInterval(Double($0 - 29) * 120).formatted(date: .omitted, time: .shortened) } ?? title)
                .font(.system(size: ui(12, 13))).foregroundStyle(Color.dim).lineLimit(1)
            Text(pick.map { average ? "\(bars[$0].formatted(.number.precision(.fractionLength(1)))) ms" : String(Int(bars[$0])) } ?? value)
                .font(.system(size: ui(20, 24), weight: .semibold)).monospacedDigit().lineLimit(1)
            Chart(Array(bars.enumerated()), id: \.offset) { i, v in
                BarMark(x: .value("Time", i), y: .value(title, max(v, 0)), width: .fixed(3))
                    .foregroundStyle(color.opacity(pick == nil || pick == i ? 1 : 0.4))
                    .clipShape(Capsule())
            }
            .chartXAxis(.hidden).chartYAxis(.hidden).chartLegend(.hidden)
            .chartXScale(domain: -0.5...29.5)
            .chartYScale(domain: 0...max(bars.max() ?? 0, average ? 1 : 3))
            .chartXSelection(value: $hovered)
            .frame(height: 32)
            .overlay(alignment: .bottom) { Color.line.frame(height: 1) }
            .accessibilityHidden(true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }
}
