// swift-tools-version: 6.0
import PackageDescription

// The Swift of the native module phonefiles, for iPhones and iPads alone:
// a Mac's downloads keep to its own backups. iOS 17 is the oldest MyGo
// builds apps for.
let package = Package(
    name: "Phonefiles",
    platforms: [.iOS(.v17)],
    products: [.library(name: "Phonefiles", type: .dynamic, targets: ["Phonefiles"])],
    dependencies: [],
    targets: [
        .target(name: "Phonefiles"),
    ],
    swiftLanguageModes: [.v5]
)
