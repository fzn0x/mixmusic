// swift-tools-version: 6.0
import PackageDescription

// The Swift of the native module phoneaudio, for iPhones and iPads alone:
// macOS plays through internal/audio/output's Audio Queue, and never
// imports this package. iOS 17 is the oldest MyGo builds apps for.
let package = Package(
    name: "Phoneaudio",
    platforms: [.iOS(.v17)],
    products: [.library(name: "Phoneaudio", type: .dynamic, targets: ["Phoneaudio"])],
    dependencies: [],
    targets: [
        .target(name: "Phoneaudio"),
    ],
    swiftLanguageModes: [.v5]
)
