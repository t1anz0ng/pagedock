// swift-tools-version:5.9
import PackageDescription

let package = Package(
    name: "PageDock",
    platforms: [.macOS(.v14)],
    targets: [.executableTarget(name: "PageDock", path: "Sources/PageDock")]
)
