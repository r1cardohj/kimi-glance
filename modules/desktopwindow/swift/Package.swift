// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Desktopwindow",
    platforms: [.macOS(.v13)],
    products: [.library(name: "Desktopwindow", type: .dynamic, targets: ["Desktopwindow"])],
    dependencies: [],
    targets: [
        .target(name: "Desktopwindow"),
    ],
    swiftLanguageModes: [.v5]
)
