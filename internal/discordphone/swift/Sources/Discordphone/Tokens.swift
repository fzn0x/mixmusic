#if canImport(DiscordShim)
import Foundation
import Security

/// Tokens are the linked account's, as Discord gave them: the access token,
/// which the SDK connects with and which lasts about 7 days, the refresh
/// token, which gets the next, and the account's name, which Settings
/// show. They stay in the Keychain, one item per application, readable
/// once the device was first unlocked, as music plays with it locked, and
/// on this device alone: a backup restored on another links nothing.
struct Tokens: Codable, Equatable {
    var access: String
    var refresh: String
    /// When the access token ends.
    var expires: Date
    var name: String

    private static let service = (Bundle.main.bundleIdentifier ?? "mixmusic") + ".discord"

    private static func query(_ app: UInt64) -> [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: service,
         kSecAttrAccount as String: String(app)]
    }

    /// The tokens of the account linked to app, or nil for none.
    static func load(app: UInt64) throws -> Tokens? {
        var q = query(app)
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        var out: CFTypeRef?
        let status = SecItemCopyMatching(q as CFDictionary, &out)
        switch status {
        case errSecSuccess:
            guard let data = out as? Data else { return nil }
            // An item this build can't read links nothing: Link replaces it.
            return try? JSONDecoder().decode(Tokens.self, from: data)
        case errSecItemNotFound:
            return nil
        default:
            throw KeychainError(status: status)
        }
    }

    /// Keeps the tokens as those of the account linked to app.
    func save(app: UInt64) throws {
        let data = try JSONEncoder().encode(self)
        let q = Tokens.query(app)
        let attrs: [String: Any] = [kSecValueData as String: data,
                                    kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly]
        var status = SecItemUpdate(q as CFDictionary, attrs as CFDictionary)
        if status == errSecItemNotFound {
            status = SecItemAdd(q.merging(attrs) { $1 } as CFDictionary, nil)
        }
        if status != errSecSuccess {
            throw KeychainError(status: status)
        }
    }

    /// Forgets the account linked to app.
    static func delete(app: UInt64) throws {
        let status = SecItemDelete(query(app) as CFDictionary)
        if status != errSecSuccess, status != errSecItemNotFound {
            throw KeychainError(status: status)
        }
    }
}

/// KeychainError is a failure of the Keychain's, by its OSStatus.
struct KeychainError: LocalizedError {
    let status: OSStatus
    var errorDescription: String? {
        let words = SecCopyErrorMessageString(status, nil) as String? ?? "error \(status)"
        return "the Keychain: \(words)"
    }
}
#endif
