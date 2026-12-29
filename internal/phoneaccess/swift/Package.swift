// swift-tools-version: 6.0
import PackageDescription

// The Swift of the native module phoneaccess, for iPhones and iPads alone
// (#1666): MyGo's lists scroll for a Mac's VoiceOver themselves. iOS 17 is the
// oldest MyGo builds apps for.
let package = Package(
    name: "Phoneaccess",
    platforms: [.iOS(.v17)],
    products: [.library(name: "Phoneaccess", type: .dynamic, targets: ["Phoneaccess"])],
    dependencies: [],
    targets: [
        .target(name: "Phoneaccess"),
    ],
    swiftLanguageModes: [.v5]
)
