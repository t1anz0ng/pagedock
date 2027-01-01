import Charts
import SwiftUI

/// Live requests, in the spirit of Surge's dashboard.
struct ActivityView: View {
    @Environment(Store.self) private var store
    @State private var hovered: Date?
    @State private var errorsOnly = false

    private struct Minute: Identifiable {
        var id: Date
        var count: Int
    }

    private static func minute(_ d: Date) -> Date {
        Date(timeIntervalSinceReferenceDate: (d.timeIntervalSinceReferenceDate / 60).rounded(.down) * 60)
    }

    var body: some View {
        TimelineView(.periodic(from: .now, by: 30)) { context in
            content(now: Self.minute(context.date))
        }
        .panel()
    }

    private func content(now: Date) -> some View {
        let counts = Dictionary(grouping: store.requests, by: { Self.minute($0.time) }).mapValues(\.count)
        let minutes = (0..<30).reversed().map { back in
            let t = now.addingTimeInterval(Double(-back) * 60)
            return Minute(id: t, count: counts[t] ?? 0)
        }
        let rows = store.requests.reversed().filter { !errorsOnly || $0.status >= 400 }
        let errors = store.requests.filter { $0.status >= 400 }.count
        return VStack(alignment: .leading, spacing: 16) {
            HStack(spacing: 10) {
                Tile(symbol: "waveform.path.ecg", color: .pink, size: 24)
                Text("Activity").font(.system(size: pt(21), weight: .bold)).accessibilityAddTraits(.isHeader)
                Spacer()
                Toggle("Errors only", isOn: $errorsOnly).toggleStyle(.checkbox)
            }
            HStack(spacing: 10) {
                stat("Requests", store.requests.count.formatted())
                stat("Pages opened", store.requests.filter(\.pageView).count.formatted())
                stat("Data sent", Int64(store.requests.reduce(0) { $0 + $1.bytes }).formatted(.byteCount(style: .file)))
                stat("Errors", errors.formatted(), alert: errors > 0)
            }
            VStack(alignment: .leading, spacing: 6) {
                Text("Requests per minute, last 30 minutes").font(.system(size: pt(12))).foregroundStyle(.secondary)
                chart(minutes)
            }
            Divider()
            if rows.isEmpty {
                Text(errorsOnly ? "No errors" : "Open a page in your browser and its requests appear here.")
                    .foregroundStyle(.secondary).frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                table(Array(rows))
            }
        }
        .padding(ui(18))
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

    private func stat(_ title: String, _ value: String, alert: Bool = false) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 4) {
                Text(title).font(.system(size: pt(12))).foregroundStyle(.secondary)
                if alert { Image(systemName: "exclamationmark.triangle.fill").font(.system(size: pt(10))).foregroundStyle(.red) }
            }
            Text(value).font(.system(size: pt(22), weight: .semibold, design: .rounded)).monospacedDigit().lineLimit(1).minimumScaleFactor(0.6)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(ui(12))
        .background(.primary.opacity(0.035), in: RoundedRectangle(cornerRadius: 9, style: .continuous))
        .accessibilityElement(children: .combine)
    }

    private func chart(_ minutes: [Minute]) -> some View {
        let pick = hovered.flatMap { h in minutes.first { $0.id == Self.minute(h) } }
        return Chart(minutes) { m in
            BarMark(x: .value("Time", m.id, unit: .minute), y: .value("Requests", m.count), width: .ratio(0.7))
                .foregroundStyle(Color.chartBlue.opacity(pick == nil || pick?.id == m.id ? 1 : 0.45))
                .clipShape(UnevenRoundedRectangle(topLeadingRadius: 4, topTrailingRadius: 4))
            if let pick, pick.id == m.id {
                RuleMark(x: .value("Time", m.id, unit: .minute)).foregroundStyle(.clear)
                    .annotation(position: .top, overflowResolution: .init(x: .fit(to: .chart), y: .fit(to: .chart))) {
                        Text("\(pick.count) at \(pick.id.formatted(date: .omitted, time: .shortened))")
                            .font(.system(size: pt(11))).padding(.horizontal, ui(8)).padding(.vertical, ui(4))
                            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 6))
                    }
            }
        }
        .chartXSelection(value: $hovered)
        .chartYScale(domain: 0...max(4, minutes.map(\.count).max() ?? 0))
        .chartYAxis {
            AxisMarks(values: .automatic(desiredCount: 3)) { _ in
                AxisGridLine().foregroundStyle(.primary.opacity(0.07))
                AxisValueLabel()
            }
        }
        .chartXAxis { AxisMarks(values: .stride(by: .minute, count: 10)) { _ in AxisValueLabel(format: .dateTime.hour().minute()) } }
        .frame(height: ui(110))
    }

    private func table(_ rows: [RequestRecord]) -> some View {
        Table(rows) {
            TableColumn("Time") { r in Text(r.time.formatted(date: .omitted, time: .standard)).monospacedDigit().foregroundStyle(.secondary) }.width(80)
            TableColumn("Status") { r in
                HStack(spacing: 5) {
                    Image(systemName: r.status >= 400 ? "xmark.circle.fill" : "checkmark.circle.fill")
                        .foregroundStyle(r.status >= 400 ? .red : .green).font(.system(size: pt(10)))
                    Text(String(r.status)).monospacedDigit()
                }
            }
            .width(60)
            TableColumn("Page") { r in Text(store.page(r.pageId)?.name ?? "Deleted page").lineLimit(1) }.width(min: 80, ideal: 140)
            TableColumn("Address") { r in Text(verbatim: r.path).lineLimit(1).truncationMode(.middle).help(r.path) }.width(min: 80, ideal: 240)
            TableColumn("Size") { r in Text(Int64(r.bytes).formatted(.byteCount(style: .file))).monospacedDigit() }.width(70)
            TableColumn("Took") { r in Text("\(r.millis.formatted(.number.precision(.fractionLength(1)))) ms").monospacedDigit() }.width(70)
            TableColumn("From") { r in Text(["127.0.0.1", "::1"].contains(r.client) ? "This Mac" : r.client) }.width(min: 70, ideal: 90)
        }
        .font(.system(size: pt(12.5)))
        .scrollContentBackground(.hidden)
        .padding(.horizontal, -10)
    }
}
