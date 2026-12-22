// swift-tools-version:5.9
// The part of the app that is plain Swift, so that its tests run on any system: `swift test`.
// The app itself is made by build.sh.
import PackageDescription

let package = Package(
    name: "AgentRules",
    platforms: [.iOS(.v17), .macOS(.v13)],
    targets: [
        .target(name: "AgentRules", path: "Rules"),
        .testTarget(name: "AgentRulesTests", dependencies: ["AgentRules"], path: "RulesTests"),
    ]
)
