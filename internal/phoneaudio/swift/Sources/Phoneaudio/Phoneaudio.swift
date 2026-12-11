import AVFoundation
import Foundation

// The audio output of iPhones and iPads: an AVAudioEngine whose player node
// plays the periods Go writes, of 10 ms, as MyGo's own sound does, in the
// audio session of music. Write waits on room, a semaphore of as many
// periods as Open's ahead holds, which each period frees as it ends.
//
// A phone call, or another app's audio, stops the engine: Write then
// throws interrupted, and the Session pauses the player, and plays again
// after, on an output opened again. A change of the engine's configuration,
// as of the route to headphones, stops it too: Write starts it again, as
// at Open, as what it held is gone.

func makeOutput() throws -> any Output { EngineOutput() }

final class EngineOutput: Output, @unchecked Sendable {
    private let lock = NSLock()
    private var engine: AVAudioEngine?
    private var player: AVAudioPlayerNode?
    private var format: AVAudioFormat?
    private var room: DispatchSemaphore?
    private var slots = 2
    private var rate = 48000.0
    // interrupted is set from an interruption's start until Close.
    private var interrupted = false
    private var observer: NSObjectProtocol?
    // written counts the frames scheduled since Open, and rendered those
    // the engine took from the player node, which a period's completion
    // adds: the node's own sample time goes on through an underrun. A
    // completion counts only for the Open of its generation.
    private var written: Int64 = 0
    private var rendered: Int64 = 0
    private var generation = 0

    func `open`(rate: Int, ahead: Int) throws {
        try close()
        let session = AVAudioSession.sharedInstance()
        // Music: it plays with the side switch on silent and, as the app's
        // UIBackgroundModes has audio, in the background, and other apps'
        // audio stops for it.
        try session.setCategory(.playback, mode: .default)
        try session.setActive(true)
        guard let f = AVAudioFormat(commonFormat: .pcmFormatFloat32, sampleRate: Double(rate), channels: 2, interleaved: false) else {
            throw PhoneaudioError.closed
        }
        let e = AVAudioEngine()
        let p = AVAudioPlayerNode()
        e.attach(p)
        e.connect(p, to: e.mainMixerNode, format: f)
        try e.start()
        p.play()
        let period = max(1, rate / 100)
        let o = NotificationCenter.default.addObserver(
            forName: AVAudioSession.interruptionNotification, object: nil, queue: nil
        ) { [weak self] n in
            guard let raw = n.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt,
                  AVAudioSession.InterruptionType(rawValue: raw) == .began, let self else { return }
            self.lock.lock()
            self.interrupted = true
            self.lock.unlock()
        }
        lock.lock()
        engine = e
        player = p
        format = f
        slots = max(2, ahead / period)
        room = DispatchSemaphore(value: slots)
        self.rate = Double(rate)
        written = 0
        rendered = 0
        generation += 1
        interrupted = false
        observer = o
        lock.unlock()
    }

    // restart starts the engine again once a change of its configuration
    // stopped it, with room for as much as at Open: what the player node
    // held is gone, and its periods' completions count no more.
    private func restart(_ e: AVAudioEngine, _ p: AVAudioPlayerNode) -> Bool {
        do {
            try e.start()
        } catch {
            return false
        }
        p.play()
        lock.lock()
        room = DispatchSemaphore(value: slots)
        written = 0
        rendered = 0
        generation += 1
        lock.unlock()
        return e.isRunning
    }

    func write(samples: Data) throws { try put(samples, again: true) }

    private func put(_ samples: Data, again: Bool) throws {
        lock.lock()
        let e = engine, p = player, f = format, room = room, gen = generation
        lock.unlock()
        guard let e, let p, let f, let room else { throw PhoneaudioError.closed }
        let frames = samples.count / 8
        guard frames > 0 else { return }
        guard let b = AVAudioPCMBuffer(pcmFormat: f, frameCapacity: AVAudioFrameCount(frames)),
              let left = b.floatChannelData?[0], let right = b.floatChannelData?[1] else {
            throw PhoneaudioError.closed
        }
        b.frameLength = AVAudioFrameCount(frames)
        samples.withUnsafeBytes { raw in
            let s = raw.bindMemory(to: Float32.self)
            for i in 0..<frames {
                left[i] = s[2 * i]
                right[i] = s[2 * i + 1]
            }
        }
        // An engine that stopped plays nothing more and frees no room: for
        // a phone call the stream ends, and opens the output again after;
        // for a change of its route the engine starts again, once. One that
        // can't start is taken for interrupted, which the system may tell
        // only after it stopped the engine: the player pauses quietly.
        if !e.isRunning {
            if isInterrupted() { throw PhoneaudioError.interrupted }
            guard again, restart(e, p) else { throw PhoneaudioError.interrupted }
            return try put(samples, again: false)
        }
        if room.wait(timeout: .now() + 1) == .timedOut {
            throw isInterrupted() ? PhoneaudioError.interrupted : PhoneaudioError.stopped
        }
        lock.lock()
        written += Int64(frames)
        lock.unlock()
        p.scheduleBuffer(b, completionCallbackType: .dataRendered) { [weak self] _ in
            room.signal()
            self?.took(Int64(frames), of: gen)
        }
    }

    private func isInterrupted() -> Bool {
        lock.lock()
        defer { lock.unlock() }
        return interrupted
    }

    // took counts frames of a period the engine rendered.
    private func took(_ frames: Int64, of gen: Int) {
        lock.lock()
        if gen == generation { rendered += frames }
        lock.unlock()
    }

    func delay() -> Int {
        lock.lock()
        defer { lock.unlock() }
        guard player != nil else { return 0 }
        // The frames waiting in the player node, then the engine's buffer
        // and the route's own latency, as of Bluetooth headphones.
        let session = AVAudioSession.sharedInstance()
        let after = (session.ioBufferDuration + session.outputLatency) * rate
        return Int(max(0, written - rendered)) + Int(after)
    }

    // An iPhone plays to a USB DAC through the audio session's route, as
    // to headphones: it lists no device of its own, and opens none
    // (Android's are in Phoneaudio.kt).
    func devices() -> [Device] { [] }

    func openDevice(id: String, f: Format, ahead: Int) throws -> Route {
        throw NativeError.unsupported
    }

    func watchDevices(changed: @escaping @Sendable () -> Void) -> any Closer {
        NativeCloser {}
    }

    func close() throws {
        lock.lock()
        let e = engine, p = player, o = observer
        engine = nil
        player = nil
        format = nil
        room = nil
        observer = nil
        generation += 1
        lock.unlock()
        if let o { NotificationCenter.default.removeObserver(o) }
        guard let e, let p else { return }
        p.stop()
        e.stop()
        // Other apps may play again.
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
    }
}
