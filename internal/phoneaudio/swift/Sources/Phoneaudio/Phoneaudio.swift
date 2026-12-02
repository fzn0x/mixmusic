import AVFoundation
import Foundation

// The audio output of iPhones and iPads: an AVAudioEngine whose player node
// plays the periods Go writes, of 10 ms, as MyGo's own sound does, in the
// audio session of music. Write waits on room, a semaphore of as many
// periods as Open's ahead holds, which each period frees as it ends.

func makeOutput() throws -> any Output { EngineOutput() }

final class EngineOutput: Output, @unchecked Sendable {
    private let lock = NSLock()
    private var engine: AVAudioEngine?
    private var player: AVAudioPlayerNode?
    private var format: AVAudioFormat?
    private var room: DispatchSemaphore?
    private var rate = 48000.0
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
        lock.lock()
        engine = e
        player = p
        format = f
        room = DispatchSemaphore(value: max(2, ahead / period))
        self.rate = Double(rate)
        written = 0
        rendered = 0
        generation += 1
        lock.unlock()
    }

    func write(samples: Data) throws {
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
        // An engine that stopped, as for a phone call, plays nothing more
        // and frees no room: the stream ends, and opens the output again.
        if !e.isRunning || room.wait(timeout: .now() + 1) == .timedOut {
            throw PhoneaudioError.stopped
        }
        lock.lock()
        written += Int64(frames)
        lock.unlock()
        p.scheduleBuffer(b, completionCallbackType: .dataRendered) { [weak self] _ in
            room.signal()
            self?.took(Int64(frames), of: gen)
        }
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

    func close() throws {
        lock.lock()
        let e = engine, p = player
        engine = nil
        player = nil
        format = nil
        room = nil
        generation += 1
        lock.unlock()
        guard let e, let p else { return }
        p.stop()
        e.stop()
        // Other apps may play again.
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
    }
}
