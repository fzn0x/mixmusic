// swift-tools-version: 6.0
import Foundation
import PackageDescription

// The Swift of the native module discordphone, for iPhones and iPads alone:
// a computer's status goes over the Discord app's IPC (package discord).
// iOS 17 is the oldest MyGo builds apps for.
//
// Discord's Social SDK comes in only where MIXMUSIC_DISCORD_SDK names the
// folder of the SDK, unzipped as Discord's developer portal gives it, and
// DISCORD_APP_ID the Discord application the build shows the status as,
// as the build runs (#1151): without an application, the app would carry
// the SDK and show nothing. It brings its xcframework,
// lib/release/discord_partner_sdk.xcframework, which the app embeds and
// signs; the C++ shim over its C API (Sources/DiscordShim); and its
// notices, License-Notices.txt, which the shim embeds for Settings ›
// About. Discord's terms let the SDK ship inside the app, never in this
// repository. Without it, the same Swift builds without the shim, and the
// module answers that it can't, as before.

var targets: [Target] = []
var shim: [Target.Dependency] = []
var linker: [LinkerSetting] = []
let env = ProcessInfo.processInfo.environment
let app = (env["DISCORD_APP_ID"] ?? "").filter { !$0.isWhitespace }
if let dir = env["MIXMUSIC_DISCORD_SDK"], !dir.isEmpty, !app.isEmpty {
    let sdk = URL(fileURLWithPath: dir).standardizedFileURL.resolvingSymlinksInPath()
    let framework = sdk.appendingPathComponent("lib/release/discord_partner_sdk.xcframework")
    for f in [framework, sdk.appendingPathComponent("License-Notices.txt")] where !FileManager.default.fileExists(atPath: f.path) {
        fatalError("MIXMUSIC_DISCORD_SDK names \(sdk.path), which has no \(f.path): unzip Discord's Social SDK there")
    }
    // A binary target's path is the package's own, relative to it.
    let here = URL(fileURLWithPath: Context.packageDirectory).standardizedFileURL.resolvingSymlinksInPath().pathComponents
    let there = framework.pathComponents
    var common = 0
    while common < here.count, common < there.count, here[common] == there[common] {
        common += 1
    }
    let path = (Array(repeating: "..", count: here.count - common) + there[common...]).joined(separator: "/")
    targets += [
        .binaryTarget(name: "discord_partner_sdk", path: path),
        .target(
            name: "DiscordShim",
            dependencies: ["discord_partner_sdk"],
            // #embed finds the notices beside the SDK's lib folder.
            cxxSettings: [.unsafeFlags(["--embed-dir=" + sdk.path])]
        ),
    ]
    shim = ["DiscordShim"]
    // The module's framework finds the SDK's beside it, in the app's
    // Frameworks: the package's own run path is its folder alone.
    linker = [.unsafeFlags(["-Xlinker", "-rpath", "-Xlinker", "@loader_path/.."])]
}

let package = Package(
    name: "Discordphone",
    platforms: [.iOS(.v17)],
    products: [.library(name: "Discordphone", type: .dynamic, targets: ["Discordphone"])],
    dependencies: [],
    targets: targets + [
        .target(name: "Discordphone", dependencies: shim, linkerSettings: linker),
    ],
    swiftLanguageModes: [.v5],
    cxxLanguageStandard: .cxx17
)
