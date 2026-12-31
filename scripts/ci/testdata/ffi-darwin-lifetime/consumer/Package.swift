// swift-tools-version: 6.0
import PackageDescription

// Harness package for the real generated DispatchProbe package.
// scripts/ci/test-ffi-darwin-lifetime.sh copies this tree to
// <work>/fixture/consumer and generates the package into
// <work>/generated/DispatchProbe, so the relative path below resolves there.
let package = Package(
    name: "DarwinLifetimeProbe",
    platforms: [.macOS(.v13)],
    dependencies: [.package(path: "../../generated/DispatchProbe")],
    targets: [
        .executableTarget(
            name: "DarwinLifetimeProbe",
            dependencies: ["DispatchProbe"],
            swiftSettings: [.swiftLanguageMode(.v5)]
        )
    ]
)
