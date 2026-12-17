import AudioToolbox
import CoreAudio
import Darwin

@main
struct MicrophoneTest {
    static func main() throws {
        try exerciseVoiceProtocol()
        exerciseInputResampling()
        exerciseBufferedPlayback()
        let rate = 48_000.0
        let frames: UInt32 = 96
        let device = Device(id: 0, name: "Fixture", inputs: 2, outputs: 2, rate: rate)
        let audio = DuplexAudio(input: device, output: device, bufferMs: 2,
                                marginMs: 15, frameSamples: 4_800, stepMs: 100,
                                onAudio: { _ in })
        audio.halfDuplex = true
        let buffers = AudioBufferList.allocate(maximumBuffers: 2)
        for channel in buffers.indices {
            let buffer = UnsafeMutablePointer<Float>.allocate(capacity: Int(frames))
            buffer.initialize(repeating: 0, count: Int(frames))
            buffers[channel] = AudioBuffer(
                mNumberChannels: 1, mDataByteSize: frames * UInt32(MemoryLayout<Float>.size),
                mData: UnsafeMutableRawPointer(buffer))
        }
        defer {
            for buffer in buffers { buffer.mData?.deallocate() }
            free(buffers.unsafeMutablePointer)
        }

        let left = buffers[0].mData!.assumingMemoryBound(to: Float.self)
        let right = buffers[1].mData!.assumingMemoryBound(to: Float.self)
        let start = now()
        var sample = 0
        func feed(seconds: Double, level: Float, leftLevel: Float = 0, impulses: Bool = false,
                  to target: DuplexAudio? = nil) {
            for _ in 0..<Int(seconds * rate / Double(frames)) {
                for index in 0..<Int(frames) {
                    let wave = Float(sin(2 * Double.pi * 250 * Double(sample + index) / rate))
                    left[index] = leftLevel * wave
                    right[index] = impulses ? (index == 0 ? level : 0) : level * wave
                }
                let timestamp = start + Double(sample) / rate
                (target ?? audio).processInput(buffers, frames: frames, adc: timestamp, seenAt: timestamp)
                sample += Int(frames)
            }
        }

        feed(seconds: 0.1, level: 0.003)
        precondition(audio.inputStatus.frames > 0 && audio.inputStatus.level > 0,
                     "Quiet speech on input 2 must register on the meter")
        precondition(audio.inputStatus.turn == .listening)
        for _ in 0..<14 {
            feed(seconds: 0.002, level: 0.012)
            feed(seconds: 0.002, level: 0)
        }
        precondition(audio.inputStatus.turn == .user, "Short quiet syllables on input 2 must open a turn")
        feed(seconds: 0.6, level: 0.012)
        feed(seconds: 0.05, level: 0.012, leftLevel: 0.15)
        precondition(audio.inputStatus.level < 0.012, "Keep input 2 once a turn has started")
        // The channel remains loud but the high-crest spikes are not speech.
        feed(seconds: 1.15, level: 0.3, impulses: true)
        precondition(audio.inputStatus.turn == .waiting)
        feed(seconds: 1.1, level: 0.3, impulses: true)
        guard let (_, pcm) = audio.takePendingUserUtterance() else {
            preconditionFailure("A capture from input 2 must reach the ASR queue")
        }
        precondition(!pcm.isEmpty && pcm.contains { abs($0) > 0.05 })
        precondition(audio.awaitingReply && audio.inputStatus.turn == .listening)
        audio.finishReply()
        precondition(!audio.awaitingReply)

        audio.toggleManualCapture()
        feed(seconds: 0.7, level: 0.003)
        precondition(audio.inputStatus.turn == .recording)
        precondition(audio.takePendingUserUtterance() == nil, "Wait for explicit submission")
        audio.toggleManualCapture()
        feed(seconds: 0.002, level: 0)
        guard let (_, manual) = audio.takePendingUserUtterance() else {
            preconditionFailure("An explicit turn below the automatic speech threshold must reach ASR.")
        }
        precondition(manual.contains { abs($0) > 0.02 })
        precondition(audio.awaitingReply)
        audio.finishReply()
        feed(seconds: 20.2, level: 0.02)
        precondition(audio.takePendingUserUtterance() != nil, "Sustained sound must not hold an automatic turn indefinitely.")
        precondition(audio.awaitingReply && audio.inputStatus.turn == .listening)
        precondition(audio.takePendingUserUtterance() == nil, "The same capture must only be sent once.")
        audio.finishReply()

        feed(seconds: 0.4, level: 0.2)
        precondition(audio.inputStatus.turn == .user)
        audio.setMicrophoneMuted(true)
        audio.toggleManualCapture()
        feed(seconds: 2.5, level: 0.2)
        precondition(audio.isMicrophoneMuted && audio.inputStatus.level == 0)
        precondition(audio.inputStatus.turn == .listening && !audio.awaitingReply)
        precondition(audio.takePendingUserUtterance() == nil, "Muting must drop a partial recording")
        audio.setMicrophoneMuted(false)
        feed(seconds: 0.4, level: 0.2)
        feed(seconds: 2.1, level: 0)
        precondition(audio.awaitingReply, "The completed turn must wait for the sender")
        audio.setMicrophoneMuted(true)
        audio.setMicrophoneMuted(false)
        precondition(!audio.awaitingReply && audio.takePendingUserUtterance() == nil,
                     "A quick mute and unmute must drop a completed but unsent turn")
        feed(seconds: 0.1, level: 0.003)
        precondition(audio.inputStatus.turn == .listening, "A manual toggle while muted must be ignored")
        audio.toggleManualCapture()
        feed(seconds: 0.4, level: 0.003)
        audio.toggleManualCapture()
        feed(seconds: 0.002, level: 0)
        guard let (_, resumed) = audio.takePendingUserUtterance() else {
            preconditionFailure("An unmuted microphone must accept a new turn")
        }
        let resumedPeak = resumed.reduce(Float.zero) { max($0, abs($1)) }
        precondition(resumedPeak > 0.02 && resumedPeak < 0.04, "No audio from before or during mute may leak into the new turn")
        audio.setMicrophoneMuted(true)
        feed(seconds: 0.1, level: 0.2)
        precondition(audio.awaitingReply, "Muting must keep an in-flight reply")
        audio.receive(index: 0, pcm: [0.25, 0.25], step: 0)
        precondition(audio.player.hasQueuedAudio(), "Muting must keep reply audio")

        var sentSamples = 0
        let streaming = DuplexAudio(input: device, output: device, bufferMs: 2,
                                    marginMs: 15, frameSamples: 4_800, stepMs: 100,
                                    onAudio: { sentSamples += $0.count })
        streaming.gated = false
        feed(seconds: 0.002, level: 0.2, to: streaming)
        precondition(sentSamples == Int(frames))
        streaming.setMicrophoneMuted(true)
        feed(seconds: 0.2, level: 0.2, to: streaming)
        precondition(sentSamples == Int(frames), "Full duplex must send no samples while muted")
        streaming.setMicrophoneMuted(false)
        feed(seconds: 0.002, level: 0.2, to: streaming)
        precondition(sentSamples == 2 * Int(frames), "Full duplex must resume after unmuting")
        print("microphone ok: quiet second-channel speech, noisy endpoint, recording limit, manual submission, gain, mute and resume")
    }

    static func exerciseVoiceProtocol() throws {
        let hello = try decodeJSON(Array(#"{"frame_samples":4800,"step_ms":100}"#.utf8))
        let timing = try audioTiming(hello)
        precondition(timing.frameSamples == 4800 && timing.stepMs == 100)
        precondition((try? decodeJSON(Array(#"[1,2]"#.utf8))) == nil)
        precondition((try? decodeJSON(Array(#"{"stage": "done""#.utf8))) == nil)
        precondition((try? audioTiming(["frame_samples": 0, "step_ms": 100])) == nil)
        precondition((try? audioTiming(["frame_samples": 4800, "step_ms": Double.infinity])) == nil)

        let frame: [UInt8] = [3, 0, 0, 0, 0, 0, 200, 66, 0, 0, 0, 63]
        let decoded = try decodeFrame(frame)
        precondition(decoded.index == 3 && decoded.stepSeconds == 0.1 && decoded.pcm == [0.5])
        let empty = try decodeFrame(Array(frame.prefix(8)))
        precondition(empty.pcm.isEmpty)
        precondition((try? decodeFrame(Array(frame.prefix(7)))) == nil)
        precondition((try? decodeFrame(Array(frame.dropLast()))) == nil)
        precondition((try? decodeFrame([0, 0, 0, 0, 0, 0, 192, 127])) == nil)
        print("voice protocol ok: readiness, signed PCM, invalid JSON and truncated frames")
    }

    private static func exerciseInputResampling() {
        var converter = Resampler(from: 96_000, to: 48_000)
        var output: [Float] = []
        let input = (0..<137).map(Float.init)
        // The first and third chunks end at an exact output position.
        // Include a tiny middle callback to exercise phase across buffers.
        for bounds in [0..<97, 97..<98, 98..<137] {
            input[bounds].withUnsafeBufferPointer { converter.process($0, into: &output) }
        }
        let expected = stride(from: 0, to: input.count, by: 2).map { input[$0] }
        precondition(output == expected, "Non-48 kHz input must retain the final exact sample and phase")
    }

    private static func exerciseBufferedPlayback() {
        let rate = 48_000.0
        let margin = 720
        let frameSizes = Array(repeating: 4_800, count: 7) + [311]
        let player = Player(margin: margin, rate: rate)
        player.startAt = 0
        var cursor = 0
        func pull(_ count: Int) -> [Float] {
            var output = Array(repeating: Float.zero, count: count)
            output.withUnsafeMutableBufferPointer {
                player.pull($0, dac: Double(cursor) / rate)
            }
            cursor += count
            return output
        }

        let expected = (0..<frameSizes.reduce(0, +)).map {
            Float(sin(2 * Double.pi * 440 * Double($0) / rate))
        }
        player.push(0, Array(expected[..<frameSizes[0]]))
        // Delivery continues in a burst while the DAC is already playing.
        var played = pull(96)
        var offset = frameSizes[0]
        for (index, size) in frameSizes.enumerated().dropFirst() {
            player.push(index, Array(expected[offset..<(offset + size)]))
            offset += size
        }
        while played.count < expected.count {
            played.append(contentsOf: pull(min(137, expected.count - played.count)))
        }
        precondition(played == expected, "Bursty speech must keep its samples, order and short final frame")
        precondition(player.playedFrames == frameSizes.count && !player.hasQueuedAudio())
        precondition(pull(96).allSatisfy { $0 == 0 }, "A drained reply must output silence")

        let next = [Float](repeating: -0.5, count: 100)
        player.push(frameSizes.count, next)
        precondition(pull(margin).allSatisfy { $0 == 0 }, "Resume after silence with the configured margin")
        precondition(pull(next.count) == next && !player.hasQueuedAudio(), "The next reply must play without overlap")
        print("audio ok: 96 kHz input phase, \(played.count) buffered samples, separate reply tails")
    }
}
