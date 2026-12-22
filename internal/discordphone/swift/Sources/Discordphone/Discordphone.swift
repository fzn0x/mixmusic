import Foundation

// The implementation of package discordphone on iPhones and iPads (#1151):
// Discord's Social SDK shows the status of the Discord account the user
// linked, over Discord's gateway, as the application of the build's URL
// scheme. Only builds that have the SDK carry it (Package.swift), where
// the shim over its C API, DiscordShim, comes in: without it, both
// factories say they can't, and Go shows no Discord rows. The work is
// Sdk.swift's, and the account's tokens Tokens.swift's.

func makePresence() throws -> any Presence {
    #if canImport(DiscordShim)
    return SdkPresence()
    #else
    throw NativeError.unsupported
    #endif
}

func makeAccount() throws -> any Account {
    #if canImport(DiscordShim)
    return SdkAccount()
    #else
    throw NativeError.unsupported
    #endif
}

#if canImport(DiscordShim)
import DiscordShim

/// A Presence of the SDK's: the status of the one client every Presence and
/// Account shares, which Close ends once this Presence showed the last.
final class SdkPresence: Presence, @unchecked Sendable {
    private var id: ObjectIdentifier { ObjectIdentifier(self) }

    func set(appID: String, a: Activity) async throws {
        try await Sdk.shared.set(id, appID: appID, a)
    }

    func clear() async throws {
        await Sdk.shared.clear(id)
    }

    func notices() throws -> String { String(cString: dshim_notices()) }

    /// Ends the status this Presence showed, and the client's connection
    /// with it once no other shows one, and returns once they ended: four
    /// seconds at most, within Go's five, which the next call waits for.
    func close() throws {
        let done = DispatchSemaphore(value: 0)
        let id = self.id
        Task {
            await Sdk.shared.close(id)
            done.signal()
        }
        _ = done.wait(timeout: .now() + .seconds(4))
    }
}

/// An Account of the SDK's, which reads and writes the account the device
/// links: the Keychain's, which outlives it.
final class SdkAccount: Account, @unchecked Sendable {
    func app() throws -> String { Sdk.app.map(String.init) ?? "" }

    func linked() throws -> String {
        guard let app = Sdk.app else { return "" }
        return try Tokens.load(app: app)?.name ?? ""
    }

    func link() async throws -> String { try await Sdk.shared.link() }

    func unlink() async throws { try await Sdk.shared.unlink() }

    func close() throws {}
}
#endif
