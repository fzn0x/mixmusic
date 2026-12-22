#if canImport(DiscordShim)
import DiscordShim
import Foundation

// The SDK's work on iOS (#1151): one client, of the build's application,
// made by the first call that needs it, which links the account (Link),
// connects to Discord's gateway as it with its token, refreshed as it
// nears its end, and shows its status (Set). Every call of the SDK's is
// made on one queue, the actor's, which runs the SDK's callbacks too: while
// an answer is awaited, and while the client is connected.

/// Answer is what the SDK answered a call with, copied out of the shim's.
struct Answer {
    var ok: Bool
    var texts: [String]
    var numbers: [Int64]
    /// The error a failure is of, a DSHIM_ error, and its HTTP status.
    var error: Int
    var http: Int
    /// The SDK's words of a failure.
    var words: String { texts[0] }
}

/// SdkError is a failure, in English, which Go words for the windows.
struct SdkError: LocalizedError {
    let text: String
    var errorDescription: String? { text }
}

/// sdkLog writes what the SDK logs to the app's standard error, which
/// Xcode's console shows.
private let sdkLog: dshim_log = { line, n, _ in
    guard let line else { return }
    let text = String(decoding: UnsafeRawBufferPointer(start: line, count: n), as: UTF8.self)
    FileHandle.standardError.write(Data("mixmusic: Discord's Social SDK: \(text)\n".utf8))
}

actor Sdk {
    static let shared = Sdk()

    /// The build's Discord application: the number of its URL scheme
    /// discord-<ID>, which mygo.config.ts writes from DISCORD_APP_ID, and
    /// which Discord's page sends the user back through; nil for none.
    static let app: UInt64? = {
        let types = Bundle.main.object(forInfoDictionaryKey: "CFBundleURLTypes") as? [[String: Any]] ?? []
        for t in types {
            for scheme in t["CFBundleURLSchemes"] as? [String] ?? [] {
                if scheme.hasPrefix("discord-"), let id = UInt64(scheme.dropFirst("discord-".count)), id != 0 {
                    return id
                }
            }
        }
        return nil
    }()

    /// The severity of what the SDK logs, from which on: its warnings and
    /// errors.
    private static let severity: Int32 = 3

    /// How long before its end the account's token is refreshed: Discord's
    /// last a week.
    private static let refreshAhead: TimeInterval = 24 * 60 * 60

    private let queue = DispatchSerialQueue(label: "discord-sdk")
    nonisolated var unownedExecutor: UnownedSerialExecutor { queue.asUnownedSerialExecutor() }

    private var client: OpaquePointer?
    /// The access token the client was given, which it connects with.
    private var given: String?
    /// The Presences that set a status, and those whose status shows.
    private var setters = Set<ObjectIdentifier>()
    private var showing = Set<ObjectIdentifier>()
    /// How many calls await an answer.
    private var awaiting = 0
    private var pump: Task<Void, Never>?

    private func newClient(_ app: UInt64) throws -> OpaquePointer {
        if let c = client {
            return c
        }
        guard let c = dshim_client_new(app, sdkLog, Sdk.severity) else {
            throw SdkError(text: "Discord's Social SDK: out of memory")
        }
        client = c
        return c
    }

    /// answer waits for the SDK's answer a, running its callbacks, until
    /// the task is canceled, as Go's context ends: the SDK, which holds a
    /// too, writes it later, if ever.
    private func answer(_ a: OpaquePointer?) async throws -> Answer {
        guard let a else {
            throw SdkError(text: "Discord's Social SDK: out of memory")
        }
        defer { dshim_answer_release(a) }
        awaiting += 1
        defer { awaiting -= 1 }
        while Int(dshim_answer_state(a)) == Int(DSHIM_PENDING) {
            dshim_run_callbacks()
            if Int(dshim_answer_state(a)) != Int(DSHIM_PENDING) {
                break
            }
            try await Task.sleep(for: .milliseconds(20))
        }
        return Answer(
            ok: Int(dshim_answer_state(a)) == Int(DSHIM_DONE),
            texts: (0..<3).map { String(cString: dshim_answer_text(a, Int32($0))) },
            numbers: (0..<2).map { dshim_answer_number(a, Int32($0)) },
            error: Int(dshim_answer_error(a)),
            http: Int(dshim_answer_http(a)))
    }

    /// failure is the error of r, which failed doing what.
    private func failure(_ what: String, _ r: Answer) -> SdkError {
        SdkError(text: "\(what): \(reason(r).text)")
    }

    /// reason is the error of r in the SDK's words alone, which Go puts
    /// after its own: what Settings say of a link that failed.
    private func reason(_ r: Answer) -> SdkError {
        SdkError(text: r.words.isEmpty ? "error \(r.error)" : r.words)
    }

    /// refused tells whether Discord refused the account's token: revoked,
    /// as once the user removed the application from their account's
    /// authorized apps, or no longer the application's, as once it stopped
    /// being a public client.
    private func refused(_ r: Answer) -> Bool {
        r.error == Int(DSHIM_AUTHORIZATION_FAILED) || (r.error == Int(DSHIM_HTTP_ERROR) && [400, 401, 403].contains(r.http))
    }

    /// keepPumping runs the SDK's callbacks while the client is connected,
    /// or an answer is awaited: the SDK answers through them.
    private func keepPumping() {
        guard pump == nil else {
            return
        }
        pump = Task {
            while let c = client, Int(dshim_status(c)) != Int(DSHIM_DISCONNECTED) || awaiting > 0 {
                dshim_run_callbacks()
                try? await Task.sleep(for: .milliseconds(awaiting > 0 ? 100 : 250))
            }
            pump = nil
        }
    }

    /// disconnect ends the client's connection, which ends its status, and
    /// waits two seconds at most for its end.
    private func disconnect(_ c: OpaquePointer) async {
        if Int(dshim_status(c)) == Int(DSHIM_DISCONNECTED) {
            return
        }
        dshim_disconnect(c)
        for _ in 0..<40 where Int(dshim_status(c)) != Int(DSHIM_DISCONNECTED) {
            dshim_run_callbacks()
            try? await Task.sleep(for: .milliseconds(50))
        }
        showing.removeAll()
    }

    /// forget deletes the account's tokens, and ends the connection made
    /// with them.
    private func forget(_ app: UInt64) async throws {
        if let c = client {
            await disconnect(c)
        }
        given = nil
        showing.removeAll()
        try Tokens.delete(app: app)
    }

    /// tokens returns the linked account's tokens, refreshed first once
    /// they end within refreshAhead: nil while none is linked, or once
    /// Discord refused to refresh them, which forgets them.
    private func tokens(_ app: UInt64, _ c: OpaquePointer) async throws -> Tokens? {
        guard var t = try Tokens.load(app: app) else {
            return nil
        }
        if t.expires.timeIntervalSinceNow > Sdk.refreshAhead {
            return t
        }
        let r = try await answer(dshim_refresh_token(c, t.refresh))
        guard r.ok else {
            if refused(r) {
                try await forget(app)
                return nil
            }
            if t.expires > Date() {
                return t // until the next try
            }
            throw failure("Refreshing the Discord account's token", r)
        }
        t.access = r.texts[0]
        t.refresh = r.texts[1]
        t.expires = Date(timeIntervalSinceNow: TimeInterval(r.numbers[0]))
        try t.save(app: app)
        return t
    }

    /// connected returns the client, connected to Discord's gateway as the
    /// linked account, once it's ready: it waits until it is, or until the
    /// task is canceled, which leaves it connecting, for the next call.
    private func connected(_ app: UInt64) async throws -> OpaquePointer {
        let c = try newClient(app)
        guard var t = try await tokens(app, c) else {
            throw DiscordphoneError.notLinked
        }
        if given != t.access {
            await disconnect(c)
            let r = try await answer(dshim_update_token(c, t.access))
            guard r.ok else {
                throw failure("Discord's Social SDK took no token", r)
            }
            given = t.access
        }
        var connecting = false
        while true {
            switch Int(dshim_status(c)) {
            case Int(DSHIM_READY):
                return c
            case Int(DSHIM_DISCONNECTED):
                let error = Int(dshim_status_error(c)), detail = Int(dshim_status_detail(c))
                if connecting, error != 0 {
                    if detail == 4004 {
                        // The gateway refused the token: the next call
                        // refreshes it, and forgets it once Discord refuses
                        // that too.
                        t.expires = .distantPast
                        try t.save(app: app)
                        given = nil
                        throw SdkError(text: "Discord's gateway refused the account's token")
                    }
                    throw SdkError(text: "Discord's gateway: no connection (error \(error), \(detail))")
                }
                if !connecting {
                    dshim_connect(c)
                    connecting = true
                    keepPumping()
                }
            default:
                keepPumping()
            }
            try await Task.sleep(for: .milliseconds(50))
        }
    }

    func set(_ p: ObjectIdentifier, appID: String, _ a: Activity) async throws {
        guard let app = Sdk.app else {
            throw NativeError.unsupported
        }
        guard appID == String(app) else {
            throw SdkError(text: "this build shows the status as its Discord application, \(app), not \(appID)")
        }
        setters.insert(p)
        let c = try await connected(app)
        func unset(_ s: String) -> String? { s.isEmpty ? nil : s }
        let b = a.buttons
        let r = try await answer(dshim_update(
            c, Int32(a.type.rawValue), a.name, Int32(a.statusDisplay.rawValue), unset(a.details), unset(a.state),
            a.start, a.end, unset(a.largeImage), unset(a.largeText), unset(a.smallImage), unset(a.smallText),
            b.count > 0 ? b[0].label : nil, b.count > 0 ? b[0].url : nil,
            b.count > 1 ? b[1].label : nil, b.count > 1 ? b[1].url : nil))
        guard r.ok else {
            showing.remove(p)
            throw failure("Discord's Social SDK", r)
        }
        showing.insert(p)
    }

    func clear(_ p: ObjectIdentifier) {
        showing.remove(p)
        guard let c = client, Int(dshim_status(c)) == Int(DSHIM_READY) else {
            return // no connection, no status
        }
        dshim_clear(c)
        keepPumping()
    }

    /// close ends the status of the Presence p, and the connection with it
    /// once no other Presence shows one: a status lasts as long as the
    /// connection.
    func close(_ p: ObjectIdentifier) async {
        showing.remove(p)
        guard setters.remove(p) != nil, showing.isEmpty, let c = client else {
            return
        }
        if Int(dshim_status(c)) == Int(DSHIM_READY) {
            dshim_clear(c)
            dshim_run_callbacks()
        }
        await disconnect(c)
    }

    func link() async throws -> String {
        guard let app = Sdk.app else {
            throw NativeError.unsupported
        }
        let c = try newClient(app)
        let auth: Answer
        do {
            auth = try await answer(dshim_authorize(c))
        } catch {
            dshim_abort_authorize(c)
            throw error
        }
        guard auth.ok else {
            if auth.error == Int(DSHIM_ABORTED) || auth.words.lowercased().contains("cancel") {
                throw DiscordphoneError.canceled
            }
            throw reason(auth)
        }
        let r = try await answer(dshim_get_token(c, auth.texts[0], auth.texts[2], auth.texts[1]))
        guard r.ok else {
            throw reason(r)
        }
        let u = try await answer(dshim_fetch_user(c, r.texts[0]))
        guard u.ok, !u.texts[0].isEmpty else {
            throw u.ok ? SdkError(text: "Discord told no name of the account") : reason(u)
        }
        let t = Tokens(access: r.texts[0], refresh: r.texts[1],
                       expires: Date(timeIntervalSinceNow: TimeInterval(r.numbers[0])), name: u.texts[0])
        try t.save(app: app)
        if given != nil {
            // The account linked before goes: the next Set connects as
            // this one.
            await disconnect(c)
            given = nil
        }
        return t.name
    }

    func unlink() async throws {
        guard let app = Sdk.app else {
            throw NativeError.unsupported
        }
        let t = try Tokens.load(app: app)
        try await forget(app)
        guard let t else {
            return
        }
        let c = try newClient(app)
        // Discord revokes every token of the account and the application;
        // the device forgot them already, which a Discord out of reach, 10
        // seconds at most, doesn't change.
        let revoke = Task { try await self.answer(dshim_revoke_token(c, t.refresh)) }
        let timer = Task {
            try await Task.sleep(for: .seconds(10))
            revoke.cancel()
        }
        defer { timer.cancel() }
        do {
            let r = try await revoke.value
            if !r.ok {
                FileHandle.standardError.write(Data("mixmusic: Discord kept the unlinked account's token: \(r.words)\n".utf8))
            }
        } catch {
            FileHandle.standardError.write(Data("mixmusic: Discord kept the unlinked account's token: \(error)\n".utf8))
        }
    }
}
#endif
