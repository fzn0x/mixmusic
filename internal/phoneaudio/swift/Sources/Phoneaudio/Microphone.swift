import AVFoundation
import Foundation

// The microphone of iPhones and iPads, as song recognition hears the room
// through it (#1305): the input node of an AVAudioEngine, tapped in pieces
// of about 10 ms, converted to float mono at the rate Go asks for, which
// Go's callback gets as they come. It hears only between Open and Close:
// Open takes the audio session for play and record, which ends other apps'
// music, and Close gives the session back, to the music category of the
// output, with other apps told they may play again. The permission is asked
// before, by Go (NSMicrophoneUsageDescription is in mygo.config.ts); a
// refusal here is microphoneRefused.

func makeMicrophone() throws -> any Microphone { EngineMicrophone() }

final class EngineMicrophone: Microphone, @unchecked Sendable {
    private let lock = NSLock()
    private var engine: AVAudioEngine?

    func `open`(rate: Int, heard: @escaping @Sendable (Data) -> Void) throws {
        try close()
        let session = AVAudioSession.sharedInstance()
        guard AVAudioApplication.shared.recordPermission == .granted else { throw PhoneaudioError.microphoneRefused }
        guard session.isInputAvailable else { throw PhoneaudioError.noMicrophone }
        do {
            try session.setCategory(.playAndRecord, mode: .measurement, options: [.defaultToSpeaker, .allowBluetooth])
            try session.setActive(true)
        } catch {
            throw PhoneaudioError.microphoneBusy
        }
        let e = AVAudioEngine()
        let input = e.inputNode
        let from = input.outputFormat(forBus: 0)
        guard from.sampleRate > 0, from.channelCount > 0,
              let to = AVAudioFormat(commonFormat: .pcmFormatFloat32, sampleRate: Double(rate), channels: 1, interleaved: false),
              let converter = AVAudioConverter(from: from, to: to) else {
            restoreSession()
            throw PhoneaudioError.noMicrophone
        }
        let tapFrames = AVAudioFrameCount(max(1, Int(from.sampleRate) / 100))
        input.installTap(onBus: 0, bufferSize: tapFrames, format: from) { buffer, _ in
            let capacity = AVAudioFrameCount(Double(buffer.frameLength) * to.sampleRate / from.sampleRate) + 16
            guard let out = AVAudioPCMBuffer(pcmFormat: to, frameCapacity: capacity) else { return }
            var given = false
            var failure: NSError?
            converter.convert(to: out, error: &failure) { _, status in
                if given {
                    status.pointee = .noDataNow
                    return nil
                }
                given = true
                status.pointee = .haveData
                return buffer
            }
            guard failure == nil, out.frameLength > 0, let data = out.floatChannelData else { return }
            heard(Data(bytes: data[0], count: Int(out.frameLength) * MemoryLayout<Float>.size))
        }
        do {
            try e.start()
        } catch {
            input.removeTap(onBus: 0)
            restoreSession()
            throw PhoneaudioError.microphoneBusy
        }
        lock.lock()
        engine = e
        lock.unlock()
    }

    func close() throws {
        lock.lock()
        let e = engine
        engine = nil
        lock.unlock()
        guard let e else { return }
        e.inputNode.removeTap(onBus: 0)
        e.stop()
        restoreSession()
    }

    // restoreSession gives the audio session back: music plays again, in
    // the category the output opens it in, and other apps may play.
    private func restoreSession() {
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playback, mode: .default)
        try? session.setActive(false, options: .notifyOthersOnDeactivation)
    }
}
