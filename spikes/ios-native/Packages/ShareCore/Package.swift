// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "ShareCore",
    platforms: [
        .iOS(.v16),
        .macOS(.v13)
    ],
    products: [
        .library(name: "ShareCore", targets: ["ShareCore"])
    ],
    targets: [
        .target(name: "ShareCore"),
        .testTarget(name: "ShareCoreTests", dependencies: ["ShareCore"])
    ]
)
