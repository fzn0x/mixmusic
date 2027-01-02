import AVFoundation
import Foundation
import MediaPlayer
import UIKit

// The media session of iPhones and iPads: what plays in Now Playing, which
// the lock screen, Control Center and AirPlay show, and the remote commands
// they, headphones, Bluetooth and CarPlay send; and what the audio session
// tells, which pauses for a phone call, and plays after it, and pauses
// when the headphones that played are unplugged. The system's calls of
// these come on the main thread, where Show and Clear set Now Playing too.

func makeSession() throws -> any Session { MediaSession() }

final class MediaSession: Session, @unchecked Sendable {
    private let lock = NSLock()
    private var asks: [Int: @Sendable (Command, Duration) -> Void] = [:]
    private var nextAsk = 0
    // playing is what Show told last; resume is set while a phone call, or
    // another app's audio, interrupts music that played.
    private var playing = false
    private var resume = false
    private var targets: [(MPRemoteCommand, Any)] = []
    private var observers: [NSObjectProtocol] = []
    // The cover Now Playing shows, made once per image.
    private var coverData = Data()
    private var artwork: MPMediaItemArtwork?

    init() {
        DispatchQueue.main.async { [self] in
            let center = MPRemoteCommandCenter.shared()
            for (command, ask) in [
                (center.playCommand, Command.commandPlay),
                (center.pauseCommand, .commandPause),
                (center.togglePlayPauseCommand, .commandToggle),
                (center.nextTrackCommand, .commandNext),
                (center.previousTrackCommand, .commandPrevious),
            ] {
                command.isEnabled = true
                let target = command.addTarget { [weak self] _ in
                    self?.tell(ask, .zero)
                    return .success
                }
                targets.append((command, target))
            }
            let seek = center.changePlaybackPositionCommand
            seek.isEnabled = true
            targets.append((seek, seek.addTarget { [weak self] event in
                guard let e = event as? MPChangePlaybackPositionCommandEvent else { return .commandFailed }
                self?.tell(.commandSeek, .seconds(e.positionTime))
                return .success
            }))
            let nc = NotificationCenter.default
            observers.append(nc.addObserver(forName: AVAudioSession.interruptionNotification, object: nil, queue: .main) { [weak self] n in
                self?.interrupted(n)
            })
            observers.append(nc.addObserver(forName: AVAudioSession.routeChangeNotification, object: nil, queue: .main) { [weak self] n in
                self?.routeChanged(n)
            })
        }
    }

    func listen(ask: @escaping @Sendable (Command, Duration) -> Void) -> any Closer {
        lock.lock()
        let id = nextAsk
        nextAsk += 1
        asks[id] = ask
        lock.unlock()
        return NativeCloser { [weak self] in
            guard let self else { return }
            self.lock.lock()
            self.asks[id] = nil
            self.lock.unlock()
        }
    }

    private func tell(_ command: Command, _ position: Duration) {
        lock.lock()
        let fns = Array(asks.values)
        lock.unlock()
        for f in fns { f(command, position) }
    }

    // A phone call, Siri or another app's audio takes the audio session:
    // the engine stops, and music that played pauses, and plays again once
    // the system says it may. An interruption told as the app comes back
    // from suspension happened while nothing played.
    private func interrupted(_ n: Notification) {
        guard let info = n.userInfo, let raw = info[AVAudioSessionInterruptionTypeKey] as? UInt,
              let type = AVAudioSession.InterruptionType(rawValue: raw) else { return }
        switch type {
        case .began:
            if let r = info[AVAudioSessionInterruptionReasonKey] as? UInt,
               AVAudioSession.InterruptionReason(rawValue: r) == .appWasSuspended {
                return
            }
            lock.lock()
            resume = playing
            lock.unlock()
            tell(.commandPause, .zero)
        case .ended:
            let raw = info[AVAudioSessionInterruptionOptionKey] as? UInt ?? 0
            lock.lock()
            let again = resume && AVAudioSession.InterruptionOptions(rawValue: raw).contains(.shouldResume)
            resume = false
            lock.unlock()
            if again { tell(.commandPlay, .zero) }
        @unknown default:
            break
        }
    }

    // The headphones that played went: music pauses rather than play on the
    // speaker.
    private func routeChanged(_ n: Notification) {
        guard let raw = n.userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt,
              AVAudioSession.RouteChangeReason(rawValue: raw) == .oldDeviceUnavailable else { return }
        lock.lock()
        let was = playing
        lock.unlock()
        if was { tell(.commandPause, .zero) }
    }

    // iOS names the controls itself, in the phone's language.
    func setWords(words: Words) {}

    func show(info: NowPlaying) throws {
        lock.lock()
        playing = info.playing
        lock.unlock()
        DispatchQueue.main.async { [self] in
            var np: [String: Any] = [
                MPMediaItemPropertyTitle: info.title,
                MPMediaItemPropertyArtist: info.artists.joined(separator: ", "),
                MPMediaItemPropertyAlbumTitle: info.album,
                MPMediaItemPropertyPlaybackDuration: seconds(info.duration),
                MPNowPlayingInfoPropertyElapsedPlaybackTime: seconds(info.position),
                MPNowPlayingInfoPropertyPlaybackRate: info.playing ? (info.rate > 0 ? info.rate : 1) : 0,
                MPNowPlayingInfoPropertyDefaultPlaybackRate: 1.0,
                MPNowPlayingInfoPropertyMediaType: MPNowPlayingInfoMediaType.audio.rawValue,
            ]
            if info.cover != coverData {
                coverData = info.cover
                artwork = UIImage(data: info.cover).map { image in
                    MPMediaItemArtwork(boundsSize: image.size) { _ in image }
                }
            }
            if let artwork { np[MPMediaItemPropertyArtwork] = artwork }
            MPNowPlayingInfoCenter.default().nowPlayingInfo = np
        }
    }

    func clear() {
        lock.lock()
        playing = false
        resume = false
        lock.unlock()
        DispatchQueue.main.async { [self] in
            MPNowPlayingInfoCenter.default().nowPlayingInfo = nil
            coverData = Data()
            artwork = nil
        }
    }

    // A car's screen lists nothing of MixMusic on iOS: CarPlay's audio apps
    // need an entitlement Apple grants to the accounts it approves (#1919).
    func showBrowse(b: Browse) throws {}

    func listenItems(play: @escaping @Sendable (String) -> Void) -> any Closer {
        NativeCloser {}
    }

    func close() throws {
        lock.lock()
        asks = [:]
        lock.unlock()
        clear()
        DispatchQueue.main.async { [self] in
            for (command, target) in targets { command.removeTarget(target) }
            targets = []
            for o in observers { NotificationCenter.default.removeObserver(o) }
            observers = []
        }
    }
}

private func seconds(_ d: Duration) -> Double {
    let c = d.components
    return Double(c.seconds) + Double(c.attoseconds) / 1e18
}
