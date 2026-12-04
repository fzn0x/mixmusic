// swift-tools-version: 6.0
import PackageDescription

// The Swift of the native module phonenet, for iPhones and iPads alone:
// macOS browses with Go's own mDNS (internal/dnssd), and never imports this
// package. iOS 17 is the oldest MyGo builds apps for.
let package = Package(
    name: "Phonenet",
    platforms: [.iOS(.v17)],
    products: [.library(name: "Phonenet", type: .dynamic, targets: ["Phonenet"])],
    dependencies: [],
    targets: [
        .target(name: "Phonenet"),
    ],
    swiftLanguageModes: [.v5]
)
