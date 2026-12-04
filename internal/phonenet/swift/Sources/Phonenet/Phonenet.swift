import Foundation
import Network

// The implementation of package phonenet on iPhone and iPad: Bonjour's
// browsing by Network's NWBrowser, which iOS lets an app use for the
// services its NSBonjourServices names (mygo.config.ts), once the user lets
// it use the local network (#982). Raw multicast, as Go's own mDNS sends,
// needs Apple's multicast entitlement there.
//
// Wi-Fi's multicast lock is Android's: iOS has none.

func makeMulticast() throws -> any Multicast { NoMulticastLock() }

final class NoMulticastLock: Multicast {
    func acquire() throws { throw NativeError.unsupported }
    func release() throws { throw NativeError.unsupported }
}

func makeBonjour() throws -> any Bonjour { NetworkBonjour() }

final class NetworkBonjour: Bonjour {
    // browse finds the instances of service that answer within wait, then
    // their addresses: each its own, at once, for up to resolveWait.
    func browse(service: String, wait: Duration) async throws -> [Instance] {
        let results = try await Self.results(of: service, within: wait)
        return await withTaskGroup(of: Instance?.self) { group in
            for result in results {
                group.addTask { await Self.resolve(result) }
            }
            var found: [Instance] = []
            for await instance in group {
                if let instance { found.append(instance) }
            }
            return found
        }
    }

    static let resolveWait: Duration = .seconds(3)

    // results are the browser's results once wait is over. A browser that
    // waits, as while the user hasn't let MixMusic use the local network,
    // has none; one that fails throws.
    static func results(of service: String, within wait: Duration) async throws -> Set<NWBrowser.Result> {
        let browser = NWBrowser(for: .bonjourWithTXTRecord(type: service, domain: "local."), using: .tcp)
        let queue = DispatchQueue(label: "mixmusic.bonjour")
        let state = BrowseState()
        browser.browseResultsChangedHandler = { results, _ in state.set(results) }
        browser.stateUpdateHandler = { s in
            if case let .failed(error) = s { state.fail(error) }
        }
        browser.start(queue: queue)
        defer { browser.cancel() }
        try await Task.sleep(for: wait)
        return try queue.sync { try state.get() }
    }

    // resolve is the instance of result, with the address it answers at:
    // the remote end of a connection to it, over IPv4 where it has one, as
    // Go dials it. nil when it has no address in time.
    static func resolve(_ result: NWBrowser.Result) async -> Instance? {
        guard case let .service(name, _, _, _) = result.endpoint else { return nil }
        var text: [String: String] = [:]
        if case let .bonjour(record) = result.metadata {
            text = record.dictionary
        }
        let params = NWParameters.tcp
        if let ip = params.defaultProtocolStack.internetProtocol as? NWProtocolIP.Options {
            ip.version = .v4
        }
        let connection = NWConnection(to: result.endpoint, using: params)
        let address: (String, Int)? = await withCheckedContinuation { done in
            let once = Once()
            let queue = DispatchQueue(label: "mixmusic.bonjour.resolve")
            connection.stateUpdateHandler = { s in
                switch s {
                case .ready:
                    if case let .hostPort(host, port) = connection.currentPath?.remoteEndpoint {
                        once.run { done.resume(returning: (Self.text(of: host), Int(port.rawValue))) }
                    } else {
                        once.run { done.resume(returning: nil) }
                    }
                case .failed, .cancelled:
                    once.run { done.resume(returning: nil) }
                default:
                    break
                }
            }
            connection.start(queue: queue)
            queue.asyncAfter(deadline: .now() + Self.seconds(Self.resolveWait)) {
                once.run { done.resume(returning: nil) }
            }
        }
        connection.cancel()
        guard let address else { return nil }
        return Instance(name: name, host: address.0, port: address.1, text: text)
    }

    // text is host as Go's net.ParseIP reads it: an IPv6 address without
    // the interface iOS names after a %.
    static func text(of host: NWEndpoint.Host) -> String {
        switch host {
        case let .ipv4(address):
            return "\(address)"
        case let .ipv6(address):
            return "\(address)".split(separator: "%").first.map(String.init) ?? "\(address)"
        case let .name(name, _):
            return name
        @unknown default:
            return "\(host)"
        }
    }

    static func seconds(_ d: Duration) -> Double {
        Double(d.components.seconds) + Double(d.components.attoseconds) / 1e18
    }
}

// BrowseState holds a browser's results, or its failure, for the queue it
// runs on.
private final class BrowseState: @unchecked Sendable {
    private var results: Set<NWBrowser.Result> = []
    private var error: NWError?

    func set(_ r: Set<NWBrowser.Result>) { results = r }
    func fail(_ e: NWError) { error = e }
    func get() throws -> Set<NWBrowser.Result> {
        if let error { throw error }
        return results
    }
}

// Once runs the first of the blocks given it alone, from any thread.
private final class Once: @unchecked Sendable {
    private let lock = NSLock()
    private var done = false

    func run(_ block: () -> Void) {
        lock.lock()
        let first = !done
        done = true
        lock.unlock()
        if first { block() }
    }
}
