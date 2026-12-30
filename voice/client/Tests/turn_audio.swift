import AudioToolbox
import CoreAudio
import Darwin
import Foundation

@main
struct AudioTest {
    static func main() throws {
        exercisePlayerClear()
        exercisePlayerClearThreadSafety()
        exerciseTurnChunkerFramingAndReset()
        try exerciseAECConfigAndSubTypeSelection()
        exerciseVoiceProcessingLifecycleNoDoubleDispose()
        exerciseSmartTurnCommitAndFallback()
        exerciseATDNanoStreamingAndInterrupt()
        exerciseDSPDefaultUnchanged()
        print("audio turn-detection ok: Player.clear(), TurnChunker 5120-sample/10240-byte framing & reset(), AEC config, smart_turn_v3 commit suppression & fallback, atd_nano AEC gate & INTERRUPT flush")
    }

    private static func exercisePlayerClear() {
        let rate = 48_000.0
        let margin = 480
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

        // Queue several TTS frames and consume half of the first frame.
        player.push(0, Array(repeating: 0.4, count: 4_800))
        player.push(1, Array(repeating: -0.4, count: 4_800))
        player.push(2, Array(repeating: 0.25, count: 4_800))
        precondition(player.hasQueuedAudio())
        let first = pull(256)
        precondition(first.allSatisfy { $0 == 0.4 })
        let underrunsBefore = player.underruns

        // Immediate barge-in flush drops every queued frame cleanly.
        let dropped = player.clear()
        precondition(dropped == 3, "Expected all 3 active/queued frames dropped, got \(dropped)")
        precondition(!player.hasQueuedAudio(), "Queue must report empty immediately after clear()")

        // Subsequent pull must yield instantaneous silence without counting an underrun.
        let silenced = pull(512)
        precondition(silenced.allSatisfy { $0 == 0 }, "Player.clear() must stop playback immediately")
        precondition(player.underruns == underrunsBefore, "Intentional clear() must not count as an underrun")

        // Next TTS reply resumes cleanly after configured margin with zero leftover samples.
        let nextReply = Array(repeating: Float(-0.3), count: 128)
        player.push(3, nextReply)
        precondition(player.hasQueuedAudio())
        precondition(pull(margin).allSatisfy { $0 == 0 }, "New reply after clear() must apply resume margin")
        precondition(pull(nextReply.count) == nextReply, "New reply must play cleanly without stale samples")
        precondition(!player.hasQueuedAudio())
    }

    private static func exercisePlayerClearThreadSafety() {
        let player = Player(margin: 240, rate: 48_000)
        player.startAt = 0
        let group = DispatchGroup()

        group.enter()
        DispatchQueue.global().async {
            for i in 0..<400 {
                player.push(i, Array(repeating: 0.2, count: 960))
                if i % 13 == 0 { player.clear() }
            }
            group.leave()
        }

        group.enter()
        DispatchQueue.global().async {
            var buf = Array(repeating: Float.zero, count: 128)
            for i in 0..<400 {
                buf.withUnsafeMutableBufferPointer {
                    player.pull($0, dac: Double(i * 128) / 48_000.0)
                }
            }
            group.leave()
        }

        group.wait()
        player.clear()
        precondition(!player.hasQueuedAudio())
    }

    private static func exerciseTurnChunkerFramingAndReset() {
        precondition(TurnChunker.sampleRate == 16_000)
        precondition(TurnChunker.chunkSamples == 5_120)
        precondition(TurnChunker.chunkBytes == 10_240)

        var chunker = TurnChunker()
        var emitted: [[UInt8]] = []

        // Feed exact 15,360 samples @ 48 kHz (= 5,120 samples @ 16 kHz = 320 ms)
        // across irregular callback sizes that are not multiples of 3.
        let total48k = TurnChunker.chunkSamples * TurnChunker.decimationFactor  // 15,360
        let signal = Array(repeating: Float(0.5), count: total48k)
        let splits = [1, 2, 96, 137, 480, 1_000, 3_333, total48k - (1 + 2 + 96 + 137 + 480 + 1_000 + 3_333)]
        var offset = 0
        for count in splits {
            let slice = Array(signal[offset..<(offset + count)])
            offset += count
            chunker.append48k(slice) { emitted.append($0) }
            if offset < total48k {
                precondition(emitted.isEmpty, "Must not emit partial chunk before 5,120 samples")
            }
        }
        precondition(offset == total48k)
        precondition(emitted.count == 1, "Expected exactly 1 chunk at 15,360 48 kHz samples")
        precondition(emitted[0].count == 10_240, "Chunk must be exactly 10,240 bytes")
        precondition(chunker.bufferedSamples == 0 && chunker.bufferedBytes == 0)

        // Verify Int16 little-endian decoding for +0.5 -> +16384.
        let firstSample = Int16(bitPattern: UInt16(emitted[0][0]) | (UInt16(emitted[0][1]) << 8))
        precondition(abs(Int(firstSample) - 16_384) <= 1, "Expected ~16384 for 0.5 float, got \(firstSample)")

        // Verify clamping (+2.0, -2.0) and non-finite (NaN) handling.
        var clampChunker = TurnChunker()
        var clampInput: [Float] = [2.0, 2.0, 2.0, -2.0, -2.0, -2.0, Float.nan, Float.nan, Float.nan]
        clampInput += Array(repeating: Float(0), count: total48k - clampInput.count)
        let clampChunks = clampChunker.append48k(clampInput)
        precondition(clampChunks.count == 1 && clampChunks[0].count == 10_240)
        func sampleAt(_ chunk: [UInt8], _ index: Int) -> Int16 {
            let lo = UInt16(chunk[index * 2])
            let hi = UInt16(chunk[index * 2 + 1]) << 8
            return Int16(bitPattern: lo | hi)
        }
        precondition(sampleAt(clampChunks[0], 0) == 32_767)
        precondition(sampleAt(clampChunks[0], 1) == -32_767)
        precondition(sampleAt(clampChunks[0], 2) == 0)

        // Verify reset() discards partial decimation state and buffered samples cleanly.
        chunker.append48k(Array(repeating: Float(0.75), count: 10_001)) { _ in
            preconditionFailure("10,001 48 kHz samples must not complete a chunk")
        }
        precondition(chunker.bufferedSamples > 0)
        chunker.reset()
        precondition(chunker.bufferedSamples == 0 && chunker.bufferedBytes == 0)

        let postReset = chunker.append48k(Array(repeating: Float(-0.25), count: total48k))
        precondition(postReset.count == 1 && postReset[0].count == 10_240)
        let resetSample = sampleAt(postReset[0], 0)
        precondition(abs(Int(resetSample) - (-8_192)) <= 1, "Pre-reset audio leaked after reset(): \(resetSample)")
    }

    private static func exerciseAECConfigAndSubTypeSelection() throws {
        precondition(DuplexAudio.preferredCaptureSubType(useAEC: false) == kAudioUnitSubType_HALOutput,
                     "Default useAEC=false must preserve kAudioUnitSubType_HALOutput")
        precondition(DuplexAudio.preferredCaptureSubType(useAEC: true) == kAudioUnitSubType_VoiceProcessingIO,
                     "Opt-in useAEC=true must select kAudioUnitSubType_VoiceProcessingIO")

        let defaults = try TurnAudioConfig.resolve(voiceProfile: nil, audioProfile: nil, environment: [:])
        precondition(defaults.turnDetector == .dsp && defaults.useAEC == false)

        let fromEnv = try TurnAudioConfig.resolve(
            voiceProfile: nil, audioProfile: nil,
            environment: ["FLUXIBRI_TURN_DETECTOR": "smart_turn_v3", "FLUXIBRI_AUDIO_AEC": "1"]
        )
        precondition(fromEnv.turnDetector == .smartTurnV3 && fromEnv.useAEC == true)

        let fromProfile = try TurnAudioConfig.resolve(
            voiceProfile: ["turn_detector": "atd_nano"],
            audioProfile: ["aec": true],
            environment: ["FLUXIBRI_TURN_DETECTOR": "dsp", "FLUXIBRI_AUDIO_AEC": "0"]
        )
        precondition(fromProfile.turnDetector == .atdNano && fromProfile.useAEC == true)

        // Fail closed on invalid values.
        precondition((try? TurnAudioConfig.resolve(
            voiceProfile: ["turn_detector": "unknown_model"], audioProfile: nil, environment: [:])
        ) == nil)
        precondition((try? TurnAudioConfig.resolve(
            voiceProfile: nil, audioProfile: nil, environment: ["FLUXIBRI_AUDIO_AEC": "maybe"])
        ) == nil)
    }

    private static func exerciseVoiceProcessingLifecycleNoDoubleDispose() {
        // Simulate AudioOutputUnitStart throwing: unit must be disposed ONCE by defer,
        // published reference must stay nil, and a subsequent stop() must NOT double-dispose.
        var publishedUnit: Int? = 999  // stale value must be cleared on failure
        var disposed: [Int] = []
        var didThrow = false
        do {
            try DuplexAudio.startUnitLifecycle(
                create: { 42 },
                configure: { _ in
                    // Must NOT have published the unit before start() succeeds.
                    precondition(publishedUnit == 999)
                },
                start: { _ in
                    throw AudioError(description: "simulated AudioOutputUnitStart failure")
                },
                publish: { publishedUnit = $0 },
                cleanup: { disposed.append($0) }
            )
        } catch {
            didThrow = true
        }
        precondition(didThrow, "Start failure must propagate to trigger HAL fallback")
        precondition(publishedUnit == nil, "inUnit must remain nil after failed start")
        precondition(disposed == [42], "Unit must be disposed exactly once on start failure")
        // Simulate start()'s catch calling stop() after cleanup.
        if let u = publishedUnit {
            disposed.append(u)
            publishedUnit = nil
        }
        precondition(disposed == [42], "Subsequent stop() must not double-dispose")

        // Success path publishes the unit ONLY after start() succeeds and does not dispose.
        var liveUnit: Int? = nil
        var startRan = false
        var liveDisposed: [Int] = []
        try! DuplexAudio.startUnitLifecycle(
            create: { 7 },
            configure: { _ in precondition(liveUnit == nil) },
            start: { _ in
                precondition(liveUnit == nil, "Unit must only be published after start succeeds")
                startRan = true
            },
            publish: { liveUnit = $0 },
            cleanup: { liveDisposed.append($0) }
        )
        precondition(startRan && liveUnit == 7 && liveDisposed.isEmpty)
    }

    private static func makeFixtureBuffers(frames: UInt32) -> UnsafeMutableAudioBufferListPointer {
        let buffers = AudioBufferList.allocate(maximumBuffers: 2)
        for channel in buffers.indices {
            let ptr = UnsafeMutablePointer<Float>.allocate(capacity: Int(frames))
            ptr.initialize(repeating: 0, count: Int(frames))
            buffers[channel] = AudioBuffer(
                mNumberChannels: 1,
                mDataByteSize: frames * UInt32(MemoryLayout<Float>.size),
                mData: UnsafeMutableRawPointer(ptr)
            )
        }
        return buffers
    }

    private static func freeFixtureBuffers(_ buffers: UnsafeMutableAudioBufferListPointer) {
        for buffer in buffers { buffer.mData?.deallocate() }
        free(buffers.unsafeMutablePointer)
    }

    private static func exerciseSmartTurnCommitAndFallback() {
        let rate = 48_000.0
        let frames: UInt32 = 96
        let device = Device(id: 0, name: "Fixture", inputs: 2, outputs: 2, rate: rate)
        let audio = DuplexAudio(input: device, output: device, bufferMs: 2,
                                marginMs: 15, frameSamples: 4_800, stepMs: 100,
                                onAudio: { _ in })
        audio.halfDuplex = true
        audio.turnDetector = .smartTurnV3
        audio.useAEC = false

        var streamedChunks: [[UInt8]] = []
        audio.onTurnChunk = { streamedChunks.append($0) }

        let buffers = makeFixtureBuffers(frames: frames)
        defer { freeFixtureBuffers(buffers) }
        let right = buffers[1].mData!.assumingMemoryBound(to: Float.self)
        let start = now()
        var sample = 0

        func feed(seconds: Double, level: Float) {
            for _ in 0..<Int(seconds * rate / Double(frames)) {
                for i in 0..<Int(frames) {
                    right[i] = level * Float(sin(2 * Double.pi * 260 * Double(sample + i) / rate))
                }
                let ts = start + Double(sample) / rate
                audio.processInput(buffers, frames: frames, adc: ts, seenAt: ts)
                sample += Int(frames)
            }
        }

        // Idle listening must not stream chunks in smart_turn_v3.
        feed(seconds: 0.4, level: 0)
        precondition(streamedChunks.isEmpty, "smart_turn_v3 must not stream during idle silence")

        // User speaks -> streams exact 10,240-byte chunks while speaking & pausing.
        feed(seconds: 0.5, level: 0.05)
        precondition(audio.turn == .user)
        precondition(!streamedChunks.isEmpty && streamedChunks.allSatisfy { $0.count == 10_240 },
                     "smart_turn_v3 must stream exact 10,240-byte AUDIO chunks during speech")

        // Short pause (0.4 s) -> server sends STATUS {"state": "turn_commit"}.
        feed(seconds: 0.4, level: 0)
        audio.handleTurnCommit()
        precondition(audio.turn == .listening, "turn_commit must return turn state to listening")
        precondition(audio.awaitingReply, "turn_commit must hold floor awaiting server reply")
        precondition(!audio.suppressesModel, "First turn committed by server must allow model reply")

        // Even after >2.0 s more silence, local fallback must NOT double-send UTTERANCE (0x04).
        let chunksAtCommit = streamedChunks.count
        feed(seconds: 2.5, level: 0)
        precondition(audio.takePendingUserUtterance() == nil,
                     "turn_commit must suppress duplicate local UTTERANCE (0x04)")
        precondition(streamedChunks.count == chunksAtCommit,
                     "No extra chunks should stream while awaiting reply after turn_commit")

        // Verify model playback stays muted in smart_turn_v3 (zero AEC required).
        audio.receive(index: 0, pcm: Array(repeating: 0.25, count: 4_800), step: 0.1)
        var outBuf = Array(repeating: Float.zero, count: 96)
        outBuf.withUnsafeMutableBufferPointer {
            audio.processOutput($0, dac: start + 10.0, at: start + 10.0)
        }
        precondition(audio.turn == .model)
        feed(seconds: 0.4, level: 0.2)
        precondition(streamedChunks.count == chunksAtCommit,
                     "smart_turn_v3 must stay muted during .model playback")
        audio.handleInterrupt(reason: "done_test")
        audio.finishReply()

        // Fallback test: if server NEVER sends turn_commit, local 2.0 s UTTERANCE (0x04) still fires!
        feed(seconds: 0.5, level: 0.05)
        precondition(audio.turn == .user)
        feed(seconds: 2.2, level: 0)
        guard let (_, fallbackPCM) = audio.takePendingUserUtterance() else {
            preconditionFailure("smart_turn_v3 must retain local 2.0 s UTTERANCE (0x04) fallback")
        }
        precondition(!fallbackPCM.isEmpty)
        audio.finishReply()
    }

    private static func exerciseATDNanoStreamingAndInterrupt() {
        let rate = 48_000.0
        let frames: UInt32 = 96
        let device = Device(id: 0, name: "Fixture", inputs: 2, outputs: 2, rate: rate)
        let buffers = makeFixtureBuffers(frames: frames)
        defer { freeFixtureBuffers(buffers) }
        let right = buffers[1].mData!.assumingMemoryBound(to: Float.self)

        func runPlaybackCase(useAEC: Bool) -> (chunksDuringPlayback: Int, audio: DuplexAudio) {
            let audio = DuplexAudio(input: device, output: device, bufferMs: 2,
                                    marginMs: 15, frameSamples: 4_800, stepMs: 100,
                                    onAudio: { _ in })
            audio.halfDuplex = true
            audio.turnDetector = .atdNano
            audio.useAEC = useAEC
            var chunks: [[UInt8]] = []
            audio.onTurnChunk = { chunks.append($0) }

            let start = now()
            var sample = 0
            func feed(seconds: Double, level: Float) {
                for _ in 0..<Int(seconds * rate / Double(frames)) {
                    for i in 0..<Int(frames) {
                        right[i] = level * Float(sin(2 * Double.pi * 300 * Double(sample + i) / rate))
                    }
                    let ts = start + Double(sample) / rate
                    audio.processInput(buffers, frames: frames, adc: ts, seenAt: ts)
                    sample += Int(frames)
                }
            }

            // Commit a first turn so suppressesModel is false, then play assistant TTS.
            audio.handleTurnCommit()
            audio.receive(index: 0, pcm: Array(repeating: 0.3, count: 4_800), step: 0.1)
            audio.receive(index: 1, pcm: Array(repeating: 0.3, count: 4_800), step: 0.1)
            audio.player.startAt = start
            var outBuf = Array(repeating: Float.zero, count: 96)
            outBuf.withUnsafeMutableBufferPointer {
                audio.processOutput($0, dac: start, at: start)
            }
            precondition(audio.turn == .model && audio.player.hasQueuedAudio())

            let beforePlayback = chunks.count
            feed(seconds: 0.4, level: 0.1)
            let duringPlayback = chunks.count - beforePlayback
            precondition(chunks.allSatisfy { $0.count == 10_240 })
            return (duringPlayback, audio)
        }

        // With AEC enabled, atd_nano streams 320 ms chunks continuously during playback,
        // and INTERRUPT (0x05) immediately flushes the player and returns to listening.
        let withAEC = runPlaybackCase(useAEC: true)
        precondition(withAEC.chunksDuringPlayback >= 1,
                     "atd_nano with useAEC=true must stream 320 ms chunks during .model playback")
        withAEC.audio.handleInterrupt(reason: "atd_barge_in")
        precondition(!withAEC.audio.player.hasQueuedAudio(),
                     "INTERRUPT must flush player immediately")
        precondition(withAEC.audio.turn == .listening && withAEC.audio.inputStatus.turn == .listening,
                     "INTERRUPT must return audio cleanly to .listening")
        precondition(!withAEC.audio.awaitingReply)

        // Without AEC, atd_nano MUST fall back to muted playback to avoid self-interruption.
        let withoutAEC = runPlaybackCase(useAEC: false)
        precondition(withoutAEC.chunksDuringPlayback == 0,
                     "atd_nano with useAEC=false must mute playback to prevent speaker self-interruption")
    }

    private static func exerciseDSPDefaultUnchanged() {
        let rate = 48_000.0
        let frames: UInt32 = 96
        let device = Device(id: 0, name: "Fixture", inputs: 2, outputs: 2, rate: rate)
        let audio = DuplexAudio(input: device, output: device, bufferMs: 2,
                                marginMs: 15, frameSamples: 4_800, stepMs: 100,
                                onAudio: { _ in })
        audio.halfDuplex = true
        precondition(audio.turnDetector == .dsp && audio.useAEC == false)
        var chunks = 0
        audio.onTurnChunk = { _ in chunks += 1 }

        let buffers = makeFixtureBuffers(frames: frames)
        defer { freeFixtureBuffers(buffers) }
        let right = buffers[1].mData!.assumingMemoryBound(to: Float.self)
        let start = now()
        var sample = 0
        for _ in 0..<Int(0.5 * rate / Double(frames)) {
            for i in 0..<Int(frames) {
                right[i] = 0.08 * Float(sin(2 * Double.pi * 240 * Double(sample + i) / rate))
            }
            let ts = start + Double(sample) / rate
            audio.processInput(buffers, frames: frames, adc: ts, seenAt: ts)
            sample += Int(frames)
        }
        precondition(chunks == 0, "Default dsp mode must never stream TurnChunker AUDIO frames")
    }
}
