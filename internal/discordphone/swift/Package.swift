// swift-tools-version: 6.0
import PackageDescription

// The Swift of the native module discordphone, for iPhones and iPads alone:
// a computer's status goes over the Discord app's IPC (package discord).
// iOS 17 is the oldest MyGo builds apps for. Its implementation over
// Discord's Social SDK comes next: until then, it answers that it can't.
let package = Package(
    name: "Discordphone",
    platforms: [.iOS(.v17)],
    products: [.library(name: "Discordphone", type: .dynamic, targets: ["Discordphone"])],
    dependencies: [],
    targets: [
        .target(name: "Discordphone"),
    ],
    swiftLanguageModes: [.v5]
)
