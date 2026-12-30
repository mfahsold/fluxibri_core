// Audio I/O for the full-duplex client: Core Audio HAL output units with small
// device buffers, the playback schedule, and the reply-latency measurement.

import AudioToolbox
import CoreAudio
import Darwin
import Foundation

// MARK: - Clock

let timebase: mach_timebase_info_data_t = {
    var info = mach_timebase_info_data_t()
    mach_timebase_info(&info)
    return info
}()

func hostSeconds(_ host: UInt64) -> Double {
    Double(host) * Double(timebase.numer) / Double(timebase.denom) / 1e9
}

func now() -> Double { hostSeconds(mach_absolute_time()) }

// MARK: - Devices

struct AudioError: Error, CustomStringConvertible {
    let description: String
}

func ok(_ status: OSStatus, _ what: String) throws {
    if status != noErr { throw AudioError(description: "\(what) failed (\(status))") }
}

func property<T>(_ id: AudioObjectID, _ selector: AudioObjectPropertySelector,
                 _ scope: AudioObjectPropertyScope, _ value: T) -> T {
    var address = AudioObjectPropertyAddress(
        mSelector: selector, mScope: scope, mElement: kAudioObjectPropertyElementMain)
    var result = value
    var size = UInt32(MemoryLayout<T>.size)
    withUnsafeMutableBytes(of: &result) { raw in
        _ = AudioObjectGetPropertyData(id, &address, 0, nil, &size,
                                       raw.baseAddress!)
    }
    return result
}

struct Device: Hashable {
    let id: AudioDeviceID
    let name: String
    let inputs: Int
    let outputs: Int
    let rate: Double
}

private func channels(_ id: AudioDeviceID, _ scope: AudioObjectPropertyScope) -> Int {
    var address = AudioObjectPropertyAddress(
        mSelector: kAudioDevicePropertyStreamConfiguration, mScope: scope,
        mElement: kAudioObjectPropertyElementMain)
    var size: UInt32 = 0
    AudioObjectGetPropertyDataSize(id, &address, 0, nil, &size)
    let list = UnsafeMutableRawPointer.allocate(byteCount: Int(max(size, 16)), alignment: 16)
    defer { list.deallocate() }
    AudioObjectGetPropertyData(id, &address, 0, nil, &size, list)
    let buffers = UnsafeMutableAudioBufferListPointer(
        list.assumingMemoryBound(to: AudioBufferList.self))
    return buffers.reduce(0) { $0 + Int($1.mNumberChannels) }
}

private func deviceName(_ id: AudioDeviceID) -> String {
    var address = AudioObjectPropertyAddress(
        mSelector: kAudioObjectPropertyName, mScope: kAudioObjectPropertyScopeGlobal,
        mElement: kAudioObjectPropertyElementMain)
    var name: Unmanaged<CFString>?
    var size = UInt32(MemoryLayout<Unmanaged<CFString>?>.size)
    AudioObjectGetPropertyData(id, &address, 0, nil, &size, &name)
    return name?.takeRetainedValue() as String? ?? "?"
}

func audioDevices() -> [Device] {
    var address = AudioObjectPropertyAddress(
        mSelector: kAudioHardwarePropertyDevices, mScope: kAudioObjectPropertyScopeGlobal,
        mElement: kAudioObjectPropertyElementMain)
    let system = AudioObjectID(kAudioObjectSystemObject)
    var size: UInt32 = 0
    AudioObjectGetPropertyDataSize(system, &address, 0, nil, &size)
    var ids = [AudioDeviceID](repeating: 0, count: Int(size) / MemoryLayout<AudioDeviceID>.size)
    AudioObjectGetPropertyData(system, &address, 0, nil, &size, &ids)
    return ids.map { id in
        Device(id: id, name: deviceName(id),
               inputs: channels(id, kAudioObjectPropertyScopeInput),
               outputs: channels(id, kAudioObjectPropertyScopeOutput),
               rate: property(id, kAudioDevicePropertyNominalSampleRate,
                              kAudioObjectPropertyScopeGlobal, Float64(0)))
    }
}

func defaultDevice(input: Bool) -> AudioDeviceID {
    property(AudioObjectID(kAudioObjectSystemObject),
             input ? kAudioHardwarePropertyDefaultInputDevice : kAudioHardwarePropertyDefaultOutputDevice,
             kAudioObjectPropertyScopeGlobal, AudioDeviceID(0))
}

/// The named device (or the system default) that has inputs / outputs.
func findDevice(_ name: String?, input: Bool) -> Device? {
    let id = defaultDevice(input: input)
    return audioDevices().first { d in
        (name == nil || name!.isEmpty ? d.id == id : d.name == name)
            && (input ? d.inputs > 0 : d.outputs > 0)
    }
}

/// Device latency + safety offset + stream latency, in frames, as the driver states them.
private func deviceLatencyFrames(_ id: AudioDeviceID, input: Bool) -> UInt32 {
    let scope = input ? kAudioObjectPropertyScopeInput : kAudioObjectPropertyScopeOutput
    let latency: UInt32 = property(id, kAudioDevicePropertyLatency, scope, UInt32(0))
    let safety: UInt32 = property(id, kAudioDevicePropertySafetyOffset, scope, UInt32(0))
    var address = AudioObjectPropertyAddress(
        mSelector: kAudioDevicePropertyStreams, mScope: scope,
        mElement: kAudioObjectPropertyElementMain)
    var size: UInt32 = 0
    AudioObjectGetPropertyDataSize(id, &address, 0, nil, &size)
    var streams = [AudioStreamID](repeating: 0, count: Int(size) / MemoryLayout<AudioStreamID>.size)
    AudioObjectGetPropertyData(id, &address, 0, nil, &size, &streams)
    let stream: UInt32 = streams.first.map {
        property($0, kAudioStreamPropertyLatency, kAudioObjectPropertyScopeGlobal, UInt32(0))
    } ?? 0
    return latency + safety + stream
}

/// Ask for `frames` per IO cycle and return what the device actually uses
/// (Bluetooth devices, for one, keep larger buffers).
private func setBufferFrames(_ id: AudioDeviceID, _ frames: UInt32) -> UInt32 {
    var address = AudioObjectPropertyAddress(
        mSelector: kAudioDevicePropertyBufferFrameSize, mScope: kAudioObjectPropertyScopeGlobal,
        mElement: kAudioObjectPropertyElementMain)
    var value = frames
    AudioObjectSetPropertyData(id, &address, 0, nil, UInt32(MemoryLayout<UInt32>.size), &value)
    return property(id, kAudioDevicePropertyBufferFrameSize, kAudioObjectPropertyScopeGlobal, frames)
}

// MARK: - Playback

/// Each TTS sentence arrives as a burst of PCM frames. Their queue depth is
/// the decoded speech still to play, so preserve every sample at the audio
/// clock. Wait until `startAt` for the first output and add `margin` of
/// silence when audio resumes after the queue runs dry.
final class Player {
    var lock = os_unfair_lock()
    var chunks: [(Int, [Float])] = []
    var offset = 0
    var pad = 0
    var margin: Int
    let rate: Double
    var startAt: Double? = nil  // DAC time of model frame 0
    var started = false
    var dry = false
    var underruns = 0
    var playedFrames = 0
    var dacStart: [Int: Double] = [:]
    var writtenAt: [Int: Double] = [:]
    var recent: [(Int, Double)] = []  // last frames' (index, DAC start), for live display

    init(margin: Int, rate: Double) {
        self.margin = margin
        self.rate = rate
    }

    func push(_ index: Int, _ pcm: [Float]) {
        os_unfair_lock_lock(&lock)
        chunks.append((index, pcm))
        os_unfair_lock_unlock(&lock)
    }

    /// Immediately drop all queued TTS playback buffers so barge-in stops audio
    /// instantaneously without hangs, leaks, or spurious underrun counts.
    @discardableResult
    func clear() -> Int {
        os_unfair_lock_lock(&lock)
        defer { os_unfair_lock_unlock(&lock) }
        let dropped = chunks.count
        chunks.removeAll(keepingCapacity: false)
        offset = 0
        pad = 0
        dry = true
        return dropped
    }

    /// True while model audio is still queued for playback. Half-duplex keeps
    /// the model's floor until this drains - a pause between two TTS sentences
    /// is not the end of the answer, and the microphone must not open there.
    func hasQueuedAudio() -> Bool {
        os_unfair_lock_lock(&lock)
        defer { os_unfair_lock_unlock(&lock) }
        return !chunks.isEmpty || pad > 0
    }

    func pull(_ out: UnsafeMutableBufferPointer<Float>, dac: Double) {
        let t = now()
        os_unfair_lock_lock(&lock)
        defer { os_unfair_lock_unlock(&lock) }
        if !started {
            let wait = startAt.map { ($0 - dac) * rate } ?? .infinity
            if wait >= Double(out.count) {
                for i in 0..<out.count { out[i] = 0 }
                return
            }
            started = true
            pad = max(0, Int(wait))
        }
        if dry && !chunks.isEmpty {
            dry = false
            pad = margin
        }
        var written = 0
        while written < out.count {
            if pad > 0 {
                let take = min(pad, out.count - written)
                for i in 0..<take { out[written + i] = 0 }
                written += take
                pad -= take
                continue
            }
            guard !chunks.isEmpty else { break }
            let (index, pcm) = chunks[0]
            if offset == 0 {
                playedFrames += 1
                dacStart[index] = dac + Double(written) / rate
                writtenAt[index] = t
                recent.append((index, dacStart[index]!))
                if recent.count > 64 { recent.removeFirst() }
            }
            let take = min(pcm.count - offset, out.count - written)
            for i in 0..<take { out[written + i] = pcm[offset + i] }
            written += take
            offset += take
            if offset == pcm.count {
                chunks.removeFirst()
                offset = 0
            }
        }
        if written < out.count {
            for i in written..<out.count { out[i] = 0 }
            if !dry {
                dry = true
                underruns += 1
            }
        }
    }
}

// MARK: - Input resampling (device rate -> 48 kHz)

/// Streaming linear interpolation; identity when the rates match.
struct Resampler {
    let ratio: Double  // input samples per output sample
    var position = 0.0  // next output position, in input samples from `last`
    var last: Float = 0

    init(from input: Double, to output: Double) { ratio = input / output }

    mutating func process(_ x: UnsafeBufferPointer<Float>, into out: inout [Float]) {
        guard !x.isEmpty else { return }
        if ratio == 1 {
            out.append(contentsOf: x)
            return
        }
        while position <= Double(x.count - 1) {  // samples indexed from -1 (`last`)
            let i = Int(position.rounded(.down))
            let frac = Float(position - Double(i))
            let a = i < 0 ? last : x[i]
            // An exact output position can land on the final input sample.
            let b = x[min(i + 1, x.count - 1)]
            out.append(a + (b - a) * frac)
            position += ratio
        }
        position -= Double(x.count)
        if let tail = x.last { last = tail }
    }
}

// MARK: - Opt-in Turn Detection & 320 ms Chunking

enum TurnDetectorMode: String, Equatable {
    case dsp = "dsp"
    case smartTurnV3 = "smart_turn_v3"
    case atdNano = "atd_nano"

    static func parse(_ raw: String?) -> TurnDetectorMode? {
        guard let raw else { return .dsp }
        let normalized = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if normalized.isEmpty { return .dsp }
        return TurnDetectorMode(rawValue: normalized)
    }

    var streamsTurnChunks: Bool { self != .dsp }
}

func parseEnvBool(_ raw: String) -> Bool? {
    switch raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
    case "1", "true", "yes", "on": return true
    case "0", "false", "no", "off", "": return false
    default: return nil
    }
}

struct TurnAudioConfig: Equatable {
    var turnDetector: TurnDetectorMode = .dsp
    var useAEC: Bool = false

    /// Resolve turn-detector and AEC configuration from session profile dictionaries
    /// with `FLUXIBRI_TURN_DETECTOR` and `FLUXIBRI_AUDIO_AEC` environment fallbacks.
    static func resolve(voiceProfile: [String: Any]? = nil,
                        audioProfile: [String: Any]? = nil,
                        environment: [String: String] = ProcessInfo.processInfo.environment) throws -> TurnAudioConfig {
        let rawDetector: String?
        if let profileValue = voiceProfile?["turn_detector"] {
            guard let text = profileValue as? String else {
                throw AudioError(description: "Invalid turn_detector value (expected dsp, smart_turn_v3, or atd_nano)")
            }
            rawDetector = text
        } else {
            rawDetector = environment["FLUXIBRI_TURN_DETECTOR"]
        }
        guard let detector = TurnDetectorMode.parse(rawDetector) else {
            throw AudioError(description: "Invalid turn_detector value: \(rawDetector ?? "") (expected dsp, smart_turn_v3, or atd_nano)")
        }
        let useAEC: Bool
        if let profileAEC = audioProfile?["aec"] {
            if let flag = profileAEC as? Bool {
                useAEC = flag
            } else if let text = profileAEC as? String, let flag = parseEnvBool(text) {
                useAEC = flag
            } else {
                throw AudioError(description: "Invalid audio.aec value (expected true or false)")
            }
        } else if let envAEC = environment["FLUXIBRI_AUDIO_AEC"], !envAEC.isEmpty {
            guard let parsed = parseEnvBool(envAEC) else {
                throw AudioError(description: "Invalid FLUXIBRI_AUDIO_AEC value: \(envAEC)")
            }
            useAEC = parsed
        } else {
            useAEC = false
        }
        return TurnAudioConfig(turnDetector: detector, useAEC: useAEC)
    }
}

/// Exact 5,120-sample (320 ms @ 16 kHz mono Int16 LE = 10,240 bytes) chunk
/// accumulator for opt-in neural turn detectors (`smart_turn_v3`, `atd_nano`).
struct TurnChunker {
    static let inputRate = 48_000
    static let sampleRate = 16_000
    static let decimationFactor = 3
    static let chunkSamples = 5_120
    static let chunkBytes = chunkSamples * MemoryLayout<Int16>.size  // 10,240 bytes

    private var decimatorSum: Float = 0
    private var decimatorCount = 0
    private var bytes: [UInt8] = []

    init() {
        bytes.reserveCapacity(Self.chunkBytes)
    }

    var bufferedBytes: Int { bytes.count }
    var bufferedSamples: Int { bytes.count / MemoryLayout<Int16>.size }

    mutating func reset() {
        decimatorSum = 0
        decimatorCount = 0
        bytes.removeAll(keepingCapacity: true)
    }

    /// Downsample 48 kHz mono Float32 samples (3:1 boxcar) to 16 kHz Int16 LE
    /// and emit each completed 5,120-sample (10,240-byte) chunk.
    mutating func append48k(_ samples: UnsafeBufferPointer<Float>, emit: ([UInt8]) -> Void) {
        for raw in samples {
            let clamped: Float
            if !raw.isFinite {
                clamped = 0
            } else if raw > 1.0 {
                clamped = 1.0
            } else if raw < -1.0 {
                clamped = -1.0
            } else {
                clamped = raw
            }
            decimatorSum += clamped
            decimatorCount += 1
            if decimatorCount == Self.decimationFactor {
                let average = decimatorSum / Float(Self.decimationFactor)
                decimatorSum = 0
                decimatorCount = 0
                let scaled = (average * 32_767.0).rounded()
                let sample = Int16(clamping: Int(max(-32_768.0, min(32_767.0, scaled))))
                let bits = UInt16(bitPattern: sample)
                bytes.append(UInt8(bits & 0xff))
                bytes.append(UInt8((bits >> 8) & 0xff))
                if bytes.count == Self.chunkBytes {
                    let completed = bytes
                    bytes.removeAll(keepingCapacity: true)
                    emit(completed)
                }
            }
        }
    }

    mutating func append48k(_ samples: [Float], emit: ([UInt8]) -> Void) {
        samples.withUnsafeBufferPointer { append48k($0, emit: emit) }
    }

    mutating func append48k(_ samples: [Float]) -> [[UInt8]] {
        var emitted: [[UInt8]] = []
        append48k(samples) { emitted.append($0) }
        return emitted
    }

    /// Append 16 kHz mono Int16 samples directly and emit exact 10,240-byte chunks.
    mutating func appendPCM16(_ samples: [Int16], emit: ([UInt8]) -> Void) {
        for sample in samples {
            let bits = UInt16(bitPattern: sample)
            bytes.append(UInt8(bits & 0xff))
            bytes.append(UInt8((bits >> 8) & 0xff))
            if bytes.count == Self.chunkBytes {
                let completed = bytes
                bytes.removeAll(keepingCapacity: true)
                emit(completed)
            }
        }
    }
}

// MARK: - Duplex audio

struct LatencyReport {
    var frames = 0
    var receivedFrames = 0
    var playedFrames = 0
    var p50 = 0.0, p95 = 0.0, minimum = 0.0, maximum = 0.0
    var underruns = 0
    var parts: [(String, Double)] = []
}

func median(_ v: [Double]) -> Double {
    let s = v.sorted()
    return s.isEmpty ? 0 : s[s.count / 2]
}

/// Microphone in and model audio out at 48 kHz, plus the reply latency on the
/// audio clock: from the last sample of each user frame at the ADC to the
/// first sample of the model frame answering it at the DAC.
struct MicrophoneFrame {
    let channel: Int
    let samples: UnsafeBufferPointer<Float>
    let level: Float

    static func select(from buffers: UnsafeMutableAudioBufferListPointer,
                       frames: Int, lockedChannel: Int?) -> Self? {
        func frame(_ index: Int) -> Self? {
            let buffer = buffers[index]
            guard frames > 0, Int(buffer.mDataByteSize) >= frames * MemoryLayout<Float>.size,
                  let data = buffer.mData else { return nil }
            let samples = UnsafeBufferPointer(start: data.assumingMemoryBound(to: Float.self), count: frames)
            var energy: Float = 0
            for sample in samples { energy += sample * sample }
            let level = sqrt(energy / Float(frames))
            return level.isFinite ? Self(channel: index, samples: samples, level: level) : nil
        }
        if let lockedChannel, buffers.indices.contains(lockedChannel) {
            return frame(lockedChannel)
        }
        var best: Self?
        for channel in buffers.indices {
            if let candidate = frame(channel), best.map({ candidate.level > $0.level }) ?? true {
                best = candidate
            }
        }
        return best
    }
}

final class DuplexAudio {
    let input: Device
    let output: Device
    let rate = 48_000.0
    let frameSamples: Int
    let bufferMs: Double
    private(set) var lead: Double
    private(set) var inputBufferMs = 0.0
    private(set) var outputBufferMs = 0.0
    private(set) var marginMs: Double
    let player: Player
    let inLatency: Double
    let outLatency: Double
    private let onAudio: (UnsafeBufferPointer<Float>) -> Void
    /// Called on the Core Audio real-time input callback with exact 10,240-byte
    /// (5,120-sample @ 16 kHz mono Int16 LE) chunks when `turnDetector` is
    /// `.smartTurnV3` or `.atdNano`. Callbacks MUST be non-blocking (e.g.
    /// `Connection.sendAudioChunk`, which enqueues into a bounded ring buffer).
    var onTurnChunk: (([UInt8]) -> Void)?
    /// Opt-in Core Audio VoiceProcessingIO AEC. Default `false` preserves `HALOutput`
    /// and multi-channel USB microphone selection.
    var useAEC = false
    private(set) var aecActive = false
    private(set) var aecFallbackTriggered = false
    var effectiveAEC: Bool { useAEC && !aecFallbackTriggered }
    /// Opt-in local neural turn detector (`dsp` default keeps legacy half-duplex unchanged).
    var turnDetector: TurnDetectorMode = .dsp
    private var inUnit: AudioUnit?
    private var outUnit: AudioUnit?
    private var unitLock = os_unfair_lock()
    private let buffers: UnsafeMutableAudioBufferListPointer
    private let aecBuffers: UnsafeMutableAudioBufferListPointer
    private let capacity = 8192
    private var resampler: Resampler
    private var resampled: [Float] = []
    private var turnChunker = TurnChunker()
    private var sent = 0  // 48 kHz samples sent so far

    // Measurements (audio and socket threads write, others read under the lock).
    private var statsLock = os_unfair_lock()
    private var adcEnd: [Int: Double] = [:]      // user frame k: ADC time of its last sample
    private var seen: [Int: Double] = [:]        // user frame k: when the input callback had it
    private var received: [Int: Double] = [:]    // model frame j: when it arrived from the server
    private var receivedFrames = 0
    private var serverStep: [Int: Double] = [:]  // model frame j: step time the server sent
    struct InputStatus {
        var frames: UInt64 = 0
        var level: Float = 0
        var turn: TurnState = .listening
        var error: OSStatus?
    }

    private var inputStatusLock = os_unfair_lock()
    private var publishedInput = InputStatus()
    private var inputEnvelope: Float = 0
    private var speechChannel: Int?
    var inputStatus: InputStatus {
        os_unfair_lock_lock(&inputStatusLock)
        defer { os_unfair_lock_unlock(&inputStatusLock) }
        return publishedInput
    }
    var inputLevel: Float { inputStatus.level }
    private(set) var outputLevel: Float = 0
    /// Called on the audio threads with the 48 kHz input sent to the server
    /// (and the ADC time of its first sample), and with what is played (and the
    /// DAC time of its first sample). Set before start().
    var inputTap: ((UnsafeBufferPointer<Float>, Double) -> Void)?
    var outputTap: ((UnsafeBufferPointer<Float>, Double) -> Void)?
    /// Half-duplex turn taking: send nothing while the user is silent, so the
    /// model cannot talk to itself; while it speaks, the microphone is muted so
    /// the speakers cannot feed back (this client has no AEC).
    var halfDuplex = false
    /// Mic transmit waits for the server's first model frame: while the
    /// prompt runs, everything the mic sends piles up in the server's input
    /// queue and turns into seconds of latency for the whole session
    /// (measured p50 3.7 s live, 2026-12-01). The meter keeps working; the
    /// wire stays quiet.
    var gated = true
    // MARK: - Tuning
    // Every number that decides *when something counts as a person speaking*
    // lives between here and `userVoicedMinSeconds` — nowhere else. Change
    // one, rebuild (`make client-build`), and say why in its comment.
    /// Speech, not the model's noise floor (about 0.001 RMS in the 8-bit build).
    private let halfDuplexThreshold: Float = 0.005
    /// Quiet USB inputs can carry clear speech below the old 0.015 RMS
    /// floor. Keep the ambient margin and crest test for automatic turns.
    private let userSpeechThreshold: Float = 0.004
    enum TurnState { case listening, user, waiting, recording, model }
    private var turnLock = os_unfair_lock()
    private var _turn: TurnState = .listening
    private(set) var turn: TurnState {
        get {
            os_unfair_lock_lock(&turnLock)
            defer { os_unfair_lock_unlock(&turnLock) }
            return _turn
        }
        set {
            os_unfair_lock_lock(&turnLock)
            _turn = newValue
            os_unfair_lock_unlock(&turnLock)
        }
    }
    /// The player start time is latched exactly once. The old `if sent == 0`
    /// test never went false in half-duplex (sent stays 0 because nothing is
    /// transmitted), so startAt slid forward on every input callback and
    /// Player.pull waited for a future that never arrived — the client
    /// showed the model's words and played silence (live, 2026-12-01).
    private var startScheduled = false
    private var lastUserVoice: Double = 0
    private var lastModelVoice: Double = 0
    // Measure the onset in audio time rather than callback count. Pauses
    // between voiced windows must not reset a quiet syllable immediately.
    private var onsetVoice: Double = 0
    private var lastVoicedWindow: Double = 0
    private let onsetVoiceSeconds = 0.016
    private let onsetSilenceSeconds = 0.03
    private let onsetDecay = 0.25
    /// Both endpoint checks use the last voiced window. A pause of one
    /// second changes the display, and two seconds commit the capture.
    private let userTail: Double = 1.0
    private let waitForModel: Double = 2.0
    /// Bound an automatic turn even when background audio passes the VAD.
    private let automaticCaptureLimit: Double = 20.0
    private var automaticCaptureStarted: Double = 0
    /// Pauses inside model speech no longer drop the turn back to listening
    /// (0.8 s let room noise open a new turn mid-answer, live 2026-12-01:
    /// "er unterbricht seine Generierung").
    private let modelSilence: Double = 1.5
    /// Below this the user didn't actually speak: drop the buffer and don't
    /// ask the server to transcribe a chunk of noise.
    private let userUtteranceMinSeconds: Double = 0.3
    /// Adaptive noise floor (the classic noise-gate track, e.g. Opus VAD's
    /// asymmetric floor): the room's own energy, learned in unambiguous
    /// listening time only, and held off right after the model so its tail
    /// and the room's reverb cannot train it. The trigger threshold is
    /// `max(base, floor * margin)` with a capped contribution from the room.
    private var noiseFloor: Float = 0.0005
    private let floorRiseSeconds = 0.8
    private let floorFallSeconds = 0.25
    private let floorMargin: Float = 4.0    // ~12 dB above the room
    /// ...but never past this: a measured quiet voice sits at 0.01-0.03 RMS,
    /// and a floor-driven threshold above ~0.018 made turns fail to open at
    /// all in a room with a running fan (live, 2026-12-01: "schleppend bis
    /// gar nicht"). The floor may trim soft noise, never silence the user.
    private var floorHoldUntil: Double = 0
    private let floorHold: Double = 0.5      // post-model hold (output tail bleeds into the mic)
    private let floorThresholdCap: Float = 0.018
    /// The last window's verdict, printed by the client on every turn open.
    private(set) var lastLevel: Float = 0
    private(set) var lastCrest: Float = 0
    private(set) var lastThreshold: Float = 0
    var triggerSnapshot: String {
        String(format: "level %.3f crest %.1f floor %.4f thr %.3f onset %.0f ms",
               lastLevel, lastCrest, noiseFloor, lastThreshold, onsetVoice * 1000)
    }
    /// Transient rejection by crest factor (peak / RMS over the window).
    /// A voiced syllable sits near 1.4–2, fricatives under ~5, a single
    /// click or key strike explodes past 10 because one sample carries the
    /// energy. Energy alone cannot tell a knock from a word (Deepgram on
    /// client-side VAD: "sensitive to any audio energy — background noise,
    /// TV speech, door slams"); the shape does.
    private let voiceCrestMax: Float = 6.0
    /// A commit needs speech REGISTERED, not just elapsed duration: "Ja"
    /// passes, 0.4 s of cushion thud does not.
    private let userVoicedMinSeconds: Double = 0.25

    /// User-turn audio for ASR. The audio thread writes ``userCaptureBuffer``
    /// (capturing = true), resets it on ``.listening → .user``, flushes it on
    /// ``.waiting → .listening`` into ``userUtteranceQueue``. A separate thread
    /// pulls each completed turn from the queue and sends it to the server.
    private let userCaptureLock = NSLock()
    private var microphoneMuted = false
    private var inputResetPending = false
    private var turnCommitResetPending = false
    private var interruptResetPending = false
    private var replyPending = false
    private var userCapturing = false
    private var userCaptureBuffer: [Float] = []
    private var userCaptureStarted: Double = 0
    private var manualToggleRequested = false
    private var capturedSignalPeak: Float = 0
    /// Seconds of voice-QUALITY windows inside the current capture — the
    /// commit gate measures embedded speech, not elapsed time.
    private var voicedInCapture: Double = 0
    private var userUtteranceQueue: [(Int, [Float])] = []
    /// Rolling window of the last two seconds of true microphone audio. Speech
    /// detection fires mid-word, so without this the first syllables vanish
    /// (the 3-second clipped capture that ASR read as empty, 2026-11-30).
    private var preRoll: [Float] = []
    private let preRollSamples = Int(2.0 * 48_000)
    /// Half-duplex: the base model greets itself out of the initial silence.
    /// Until the user has had one turn, those opening frames are dropped so
    /// The chain really waits to be spoken to.
    private var userTurnHappened = false
    var suppressesModel: Bool {
        userCaptureLock.lock()
        defer { userCaptureLock.unlock() }
        return halfDuplex && !userTurnHappened
    }

    var isMicrophoneMuted: Bool {
        userCaptureLock.lock()
        defer { userCaptureLock.unlock() }
        return microphoneMuted
    }

    func setMicrophoneMuted(_ muted: Bool) {
        userCaptureLock.lock()
        defer { userCaptureLock.unlock() }
        guard microphoneMuted != muted else { return }
        microphoneMuted = muted
        inputResetPending = true
        if muted {
            userCapturing = false
            userCaptureBuffer.removeAll(keepingCapacity: true)
            manualToggleRequested = false
            if !userUtteranceQueue.isEmpty {
                userUtteranceQueue.removeAll(keepingCapacity: true)
                replyPending = false
            }
        }
    }

    /// An utterance holds the floor through research, spoken progress and the
    /// final answer. The server ends the turn, and the player drains its audio.
    var awaitingReply: Bool {
        guard halfDuplex else { return false }
        userCaptureLock.lock()
        defer { userCaptureLock.unlock() }
        return replyPending
    }

    func finishReply() {
        guard halfDuplex else { return }
        userCaptureLock.lock()
        replyPending = false
        userCaptureLock.unlock()
    }

    /// Server accepted the streamed utterance via `STATUS {"state":"turn_commit"}`:
    /// drop the local capture immediately so the 2.0 s fallback does not double-send
    /// `UTTERANCE (0x04)`, and hold the floor until the server finishes its reply.
    func handleTurnCommit() {
        userCaptureLock.lock()
        userCapturing = false
        userCaptureBuffer.removeAll(keepingCapacity: true)
        userUtteranceQueue.removeAll(keepingCapacity: true)
        if halfDuplex { replyPending = true }
        userTurnHappened = true
        turnCommitResetPending = true
        userCaptureLock.unlock()
        os_unfair_lock_lock(&turnLock)
        if _turn == .user || _turn == .waiting || _turn == .recording {
            _turn = .listening
        }
        let currentTurn = _turn
        os_unfair_lock_unlock(&turnLock)
        os_unfair_lock_lock(&inputStatusLock)
        publishedInput.turn = currentTurn
        os_unfair_lock_unlock(&inputStatusLock)
    }

    /// Server or client barge-in (`INTERRUPT 0x05`): flush queued playback audio
    /// immediately and return cleanly to the listening state.
    func handleInterrupt(reason: String? = nil) {
        let dropped = player.clear()
        userCaptureLock.lock()
        replyPending = false
        interruptResetPending = true
        userCaptureLock.unlock()
        os_unfair_lock_lock(&turnLock)
        if _turn == .model { _turn = .listening }
        let currentTurn = _turn
        os_unfair_lock_unlock(&turnLock)
        os_unfair_lock_lock(&inputStatusLock)
        publishedInput.turn = currentTurn
        os_unfair_lock_unlock(&inputStatusLock)
        diagnostics.event("audio.interrupt_handled", [
            "reason": reason ?? "interrupt",
            "dropped_frames": dropped,
        ])
    }

    /// Pull the next completed user utterance (48 kHz mono PCM, plus a host
    /// timestamp in ms), or nil if none are pending. Called from a polling
    /// thread, not the audio callback.
    func takePendingUserUtterance() -> (Int, [Float])? {
        var result: (Int, [Float])?
        userCaptureLock.lock()
        if !userUtteranceQueue.isEmpty {
            result = userUtteranceQueue.removeFirst()
            userTurnHappened = true
        }
        userCaptureLock.unlock()
        guard let (time, pcm) = result else { return nil }
        // Bring a low-gain capture into the recognizer's working range.
        // Do this on the sending thread, with bounded gain and headroom.
        let peak = pcm.reduce(Float.zero) { max($0, abs($1)) }
        let gain: Float = peak > 0 ? min(8, 0.3 / peak) : 1
        return (time, gain > 1 ? pcm.map { $0 * gain } : pcm)
    }

    func toggleManualCapture() {
        guard halfDuplex else { return }
        userCaptureLock.lock()
        if !microphoneMuted { manualToggleRequested = true }
        userCaptureLock.unlock()
    }

    private func takeManualToggle() -> Bool {
        userCaptureLock.lock()
        defer { userCaptureLock.unlock() }
        let requested = manualToggleRequested
        manualToggleRequested = false
        return requested
    }

    private func userCaptureReset(at t: Double) {
        userCaptureLock.lock()
        defer { userCaptureLock.unlock() }
        guard !microphoneMuted && !inputResetPending else { return }
        userCaptureBuffer = preRoll
        userCaptureStarted = t - Double(preRoll.count) / rate
        voicedInCapture = 0
        capturedSignalPeak = 0
        userCapturing = true
    }

    private func userCaptureCommit(manual: Bool = false) {
        userCaptureLock.lock()
        defer { userCaptureLock.unlock() }
        guard userCapturing else { return }
        let started = Int(1000 * userCaptureStarted)
        let pcm = userCaptureBuffer
        let seconds = Double(pcm.count) / rate
        let voiced = voicedInCapture
        userCaptureBuffer.removeAll(keepingCapacity: true)
        userCapturing = false
        let heard = manual ? capturedSignalPeak > 0 : voiced >= userVoicedMinSeconds
        if seconds >= userUtteranceMinSeconds && heard {
            replyPending = halfDuplex
            userUtteranceQueue.append((started, pcm))
        }
    }

    /// Latch the player's start time once (see `startScheduled`).
    private func schedulePlayerStart(adc: Double) {
        guard !startScheduled else { return }
        startScheduled = true
        os_unfair_lock_lock(&player.lock)
        player.startAt = adc + lead
        os_unfair_lock_unlock(&player.lock)
    }

    init(input: Device, output: Device, bufferMs: Double, marginMs: Double, frameSamples: Int,
         stepMs: Double, onAudio: @escaping (UnsafeBufferPointer<Float>) -> Void) {
        self.input = input
        self.output = output
        self.frameSamples = frameSamples
        self.bufferMs = bufferMs
        self.marginMs = marginMs
        self.stepMs = stepMs
        self.onAudio = onAudio
        player = Player(margin: Int(marginMs / 1000 * 48_000), rate: 48_000)
        inLatency = Double(deviceLatencyFrames(input.id, input: true)) / input.rate
        outLatency = Double(deviceLatencyFrames(output.id, input: false)) / output.rate
        // From a user frame's last sample at the ADC to the answering model frame
        // at the DAC: input buffer, step, ~5 ms for the socket and encoding the
        // frame's last chunk, output buffer and device, and the margin.
        lead = bufferMs / 1000 + stepMs / 1000 + 0.005 + bufferMs / 1000 + outLatency + marginMs / 1000
        buffers = AudioBufferList.allocate(maximumBuffers: max(1, input.inputs))
        for i in 0..<max(1, input.inputs) {
            buffers[i] = AudioBuffer(mNumberChannels: 1, mDataByteSize: UInt32(capacity * 4),
                                     mData: UnsafeMutableRawPointer.allocate(byteCount: capacity * 4,
                                                                             alignment: 16))
        }
        aecBuffers = AudioBufferList.allocate(maximumBuffers: 1)
        aecBuffers[0] = AudioBuffer(mNumberChannels: 1, mDataByteSize: UInt32(capacity * 4),
                                    mData: UnsafeMutableRawPointer.allocate(byteCount: capacity * 4,
                                                                            alignment: 16))
        resampler = Resampler(from: input.rate, to: 48_000)
        resampled.reserveCapacity(capacity * 2)
    }

    deinit {
        for b in buffers { b.mData?.deallocate() }
        free(buffers.unsafeMutablePointer)
        for b in aecBuffers { b.mData?.deallocate() }
        free(aecBuffers.unsafeMutablePointer)
    }

    static func preferredCaptureSubType(useAEC: Bool) -> OSType {
        useAEC ? kAudioUnitSubType_VoiceProcessingIO : kAudioUnitSubType_HALOutput
    }

    private static func makeUnit(device: AudioDeviceID, input: Bool) throws -> AudioUnit {
        var desc = AudioComponentDescription(
            componentType: kAudioUnitType_Output, componentSubType: kAudioUnitSubType_HALOutput,
            componentManufacturer: kAudioUnitManufacturer_Apple, componentFlags: 0, componentFlagsMask: 0)
        guard let component = AudioComponentFindNext(nil, &desc) else {
            throw AudioError(description: "HALOutput audio component unavailable")
        }
        var unit: AudioUnit?
        try ok(AudioComponentInstanceNew(component, &unit), "AudioComponentInstanceNew")
        let u = unit!
        var configured = false
        defer { if !configured { AudioComponentInstanceDispose(u) } }
        var on: UInt32 = input ? 1 : 0, off: UInt32 = input ? 0 : 1
        try ok(AudioUnitSetProperty(u, kAudioOutputUnitProperty_EnableIO, kAudioUnitScope_Input, 1, &on, 4),
               "EnableIO input")
        try ok(AudioUnitSetProperty(u, kAudioOutputUnitProperty_EnableIO, kAudioUnitScope_Output, 0, &off, 4),
               "EnableIO output")
        var id = device
        try ok(AudioUnitSetProperty(u, kAudioOutputUnitProperty_CurrentDevice, kAudioUnitScope_Global, 0,
                                    &id, UInt32(MemoryLayout<AudioDeviceID>.size)), "CurrentDevice")
        configured = true
        return u
    }

    /// Own the VoiceProcessingIO unit lifecycle safely: assign `publish` ONLY
    /// after `start` succeeds, and stop+dispose+clear in `defer` when setup fails
    /// so a subsequent `stop()` can never double-dispose freed memory.
    static func startUnitLifecycle<Unit>(
        create: () throws -> Unit,
        configure: (Unit) throws -> Void,
        start: (Unit) throws -> Void,
        publish: (Unit?) -> Void,
        cleanup: (Unit) -> Void
    ) throws {
        let u = try create()
        var configured = false
        defer {
            if !configured {
                publish(nil)
                cleanup(u)
            }
        }
        try configure(u)
        try start(u)
        publish(u)
        configured = true
    }

    private func setInputUnit(_ unit: AudioUnit?) {
        os_unfair_lock_lock(&unitLock)
        inUnit = unit
        os_unfair_lock_unlock(&unitLock)
    }

    private func startVoiceProcessingUnit(refCon: UnsafeMutableRawPointer) throws {
        try Self.startUnitLifecycle(
            create: {
                var desc = AudioComponentDescription(
                    componentType: kAudioUnitType_Output, componentSubType: kAudioUnitSubType_VoiceProcessingIO,
                    componentManufacturer: kAudioUnitManufacturer_Apple, componentFlags: 0, componentFlagsMask: 0)
                guard let component = AudioComponentFindNext(nil, &desc) else {
                    throw AudioError(description: "VoiceProcessingIO audio component unavailable")
                }
                var unit: AudioUnit?
                try ok(AudioComponentInstanceNew(component, &unit), "VoiceProcessingIO new")
                return unit!
            },
            configure: { u in
                var on: UInt32 = 1
                try ok(AudioUnitSetProperty(u, kAudioOutputUnitProperty_EnableIO, kAudioUnitScope_Input, 1, &on, 4),
                       "VoiceProcessingIO EnableIO input")
                try ok(AudioUnitSetProperty(u, kAudioOutputUnitProperty_EnableIO, kAudioUnitScope_Output, 0, &on, 4),
                       "VoiceProcessingIO EnableIO output")
                var bypass: UInt32 = 0
                try ok(AudioUnitSetProperty(u, kAUVoiceIOProperty_BypassVoiceProcessing, kAudioUnitScope_Global, 0,
                                            &bypass, UInt32(MemoryLayout<UInt32>.size)),
                       "VoiceProcessingIO enable AEC")
                if input.id == output.id {
                    var id = input.id
                    try ok(AudioUnitSetProperty(u, kAudioOutputUnitProperty_CurrentDevice, kAudioUnitScope_Global, 0,
                                                &id, UInt32(MemoryLayout<AudioDeviceID>.size)),
                           "VoiceProcessingIO CurrentDevice")
                } else if input.id != defaultDevice(input: true) || output.id != defaultDevice(input: false) {
                    throw AudioError(description: "VoiceProcessingIO requires matching or default input/output devices")
                }
                let size = UInt32(MemoryLayout<AudioStreamBasicDescription>.size)
                var monoFormat = Self.floatFormat(rate: rate, channels: 1)
                try ok(AudioUnitSetProperty(u, kAudioUnitProperty_StreamFormat, kAudioUnitScope_Output, 1,
                                            &monoFormat, size), "VoiceProcessingIO input format")
                try ok(AudioUnitSetProperty(u, kAudioUnitProperty_StreamFormat, kAudioUnitScope_Input, 0,
                                            &monoFormat, size), "VoiceProcessingIO output format")
                var inCallback = AURenderCallbackStruct(inputProc: { refCon, flags, ts, bus, frames, _ in
                    Unmanaged<DuplexAudio>.fromOpaque(refCon).takeUnretainedValue()
                        .handleInput(flags, ts, bus, frames)
                }, inputProcRefCon: refCon)
                try ok(AudioUnitSetProperty(u, kAudioOutputUnitProperty_SetInputCallback, kAudioUnitScope_Global, 0,
                                            &inCallback, UInt32(MemoryLayout<AURenderCallbackStruct>.size)),
                       "VoiceProcessingIO input callback")
                var outCallback = AURenderCallbackStruct(inputProc: { refCon, _, ts, _, frames, data in
                    Unmanaged<DuplexAudio>.fromOpaque(refCon).takeUnretainedValue()
                        .handleOutput(ts, frames, data!)
                }, inputProcRefCon: refCon)
                try ok(AudioUnitSetProperty(u, kAudioUnitProperty_SetRenderCallback, kAudioUnitScope_Input, 0,
                                            &outCallback, UInt32(MemoryLayout<AURenderCallbackStruct>.size)),
                       "VoiceProcessingIO render callback")
                try ok(AudioUnitInitialize(u), "VoiceProcessingIO initialize")
                resampler = Resampler(from: rate, to: rate)
                outUnit = nil
                aecActive = true
            },
            start: { u in
                try ok(AudioOutputUnitStart(u), "VoiceProcessingIO start")
            },
            publish: { u in
                self.setInputUnit(u)
                if u == nil {
                    self.aecActive = false
                }
            },
            cleanup: { u in
                AudioOutputUnitStop(u)
                AudioComponentInstanceDispose(u)
            }
        )
    }

    private func startHALUnits(refCon: UnsafeMutableRawPointer) throws {
        let size = UInt32(MemoryLayout<AudioStreamBasicDescription>.size)
        let inU = try Self.makeUnit(device: input.id, input: true)
        setInputUnit(inU)
        var inFormat = Self.floatFormat(rate: input.rate, channels: max(1, input.inputs))
        try ok(AudioUnitSetProperty(inU, kAudioUnitProperty_StreamFormat, kAudioUnitScope_Output, 1,
                                    &inFormat, size), "input format")
        var inCallback = AURenderCallbackStruct(inputProc: { refCon, flags, ts, bus, frames, _ in
            Unmanaged<DuplexAudio>.fromOpaque(refCon).takeUnretainedValue()
                .handleInput(flags, ts, bus, frames)
        }, inputProcRefCon: refCon)
        try ok(AudioUnitSetProperty(inU, kAudioOutputUnitProperty_SetInputCallback, kAudioUnitScope_Global, 0,
                                    &inCallback, UInt32(MemoryLayout<AURenderCallbackStruct>.size)),
               "input callback")

        let outU = try Self.makeUnit(device: output.id, input: false)
        outUnit = outU
        var outFormat = Self.floatFormat(rate: rate, channels: 1)  // the unit converts to the device
        try ok(AudioUnitSetProperty(outU, kAudioUnitProperty_StreamFormat, kAudioUnitScope_Input, 0,
                                    &outFormat, size), "output format")
        var outCallback = AURenderCallbackStruct(inputProc: { refCon, _, ts, _, frames, data in
            Unmanaged<DuplexAudio>.fromOpaque(refCon).takeUnretainedValue()
                .handleOutput(ts, frames, data!)
        }, inputProcRefCon: refCon)
        try ok(AudioUnitSetProperty(outU, kAudioUnitProperty_SetRenderCallback, kAudioUnitScope_Input, 0,
                                    &outCallback, UInt32(MemoryLayout<AURenderCallbackStruct>.size)),
               "render callback")

        resampler = Resampler(from: input.rate, to: rate)
        aecActive = false
        try ok(AudioUnitInitialize(inU), "initialize input")
        try ok(AudioUnitInitialize(outU), "initialize output")
        try ok(AudioOutputUnitStart(outU), "start output")
        try ok(AudioOutputUnitStart(inU), "start input")
    }

    private static func floatFormat(rate: Double, channels: Int) -> AudioStreamBasicDescription {
        AudioStreamBasicDescription(
            mSampleRate: rate, mFormatID: kAudioFormatLinearPCM,
            mFormatFlags: kAudioFormatFlagIsFloat | kAudioFormatFlagIsPacked | kAudioFormatFlagIsNonInterleaved,
            mBytesPerPacket: 4, mFramesPerPacket: 1, mBytesPerFrame: 4,
            mChannelsPerFrame: UInt32(channels), mBitsPerChannel: 32, mReserved: 0)
    }

    private let stepMs: Double

    func start() throws {
        let inFrames = setBufferFrames(input.id, UInt32(input.rate * bufferMs / 1000))
        let outFrames = setBufferFrames(output.id, UInt32(output.rate * bufferMs / 1000))
        inputBufferMs = Double(inFrames) / input.rate * 1000
        outputBufferMs = Double(outFrames) / output.rate * 1000
        // A frame can land just after an output cycle began: keep at least one
        // output cycle (plus 5 ms) of slack, and plan with the real buffers.
        marginMs = max(marginMs, outputBufferMs + 5)
        os_unfair_lock_lock(&player.lock)
        player.margin = Int(marginMs / 1000 * rate)
        os_unfair_lock_unlock(&player.lock)
        lead = inputBufferMs / 1000 + stepMs / 1000 + 0.005 + outputBufferMs / 1000 + outLatency
            + marginMs / 1000
        let refCon = Unmanaged.passUnretained(self).toOpaque()

        var started = false
        defer { if !started { stop() } }
        aecActive = false
        aecFallbackTriggered = false
        if useAEC {
            do {
                try startVoiceProcessingUnit(refCon: refCon)
                started = true
                return
            } catch {
                stop()
                aecFallbackTriggered = true
                let detail = String(describing: error)
                diagnostics.warn("audio.aec_fallback", [
                    "reason": detail,
                    "input": input.name,
                    "output": output.name,
                ])
                let notice = "Fluxibri Voice: Core Audio AEC unavailable (\(detail)); falling back to HALOutput.\n"
                FileHandle.standardError.write(Data(notice.utf8))
            }
        }
        try startHALUnits(refCon: refCon)
        started = true
    }

    func stop() {
        let outU = outUnit
        outUnit = nil
        os_unfair_lock_lock(&unitLock)
        let inU = inUnit
        inUnit = nil
        os_unfair_lock_unlock(&unitLock)
        if let u = outU { AudioOutputUnitStop(u); AudioComponentInstanceDispose(u) }
        if let u = inU { AudioOutputUnitStop(u); AudioComponentInstanceDispose(u) }
        aecActive = false
    }

    private func publishInput(frames: UInt32 = 0, error: OSStatus? = nil) {
        // A UI read must never hold up the Core Audio callback.
        guard os_unfair_lock_trylock(&inputStatusLock) else { return }
        publishedInput.frames &+= UInt64(frames)
        publishedInput.level = inputEnvelope
        publishedInput.turn = turn
        publishedInput.error = error
        os_unfair_lock_unlock(&inputStatusLock)
    }

    private func handleInput(_ flags: UnsafeMutablePointer<AudioUnitRenderActionFlags>,
                             _ ts: UnsafePointer<AudioTimeStamp>, _ bus: UInt32, _ frames: UInt32) -> OSStatus {
        let adc = hostSeconds(ts.pointee.mHostTime) - inLatency
        guard prepareInput(adc: adc) else { return noErr }
        guard frames <= UInt32(capacity) else {
            publishInput(error: kAudioUnitErr_TooManyFramesToProcess)
            return kAudioUnitErr_TooManyFramesToProcess
        }
        let activeBuffers = aecActive ? aecBuffers : buffers
        for i in 0..<activeBuffers.count { activeBuffers[i].mDataByteSize = frames * 4 }
        guard os_unfair_lock_trylock(&unitLock) else { return noErr }
        let renderUnit = inUnit
        os_unfair_lock_unlock(&unitLock)
        guard let renderUnit else { return noErr }
        let status = AudioUnitRender(renderUnit, flags, ts, bus, frames, activeBuffers.unsafeMutablePointer)
        if status != noErr {
            publishInput(error: status)
            return status
        }
        analyzeInput(activeBuffers, frames: frames, adc: adc, seenAt: now(),
                     sampleRate: aecActive ? rate : input.rate)
        return noErr
    }

    private func prepareInput(adc: Double) -> Bool {
        userCaptureLock.lock()
        let muted = microphoneMuted
        let reset = inputResetPending
        let commitReset = turnCommitResetPending
        let interruptReset = interruptResetPending
        inputResetPending = false
        turnCommitResetPending = false
        interruptResetPending = false
        userCaptureLock.unlock()
        if reset {
            // These buffers belong to the input callback. Clear them on its
            // next pass even if the microphone was toggled twice in between.
            preRoll.removeAll(keepingCapacity: true)
            resampled.removeAll(keepingCapacity: true)
            resampler = Resampler(from: aecActive ? rate : input.rate, to: rate)
            turnChunker.reset()
            inputEnvelope = 0
            speechChannel = nil
            onsetVoice = 0
            lastVoicedWindow = 0
            if turn != .model { turn = .listening }
        }
        if commitReset {
            preRoll.removeAll(keepingCapacity: true)
            turnChunker.reset()
            onsetVoice = 0
            lastVoicedWindow = 0
            if turn == .user || turn == .waiting || turn == .recording {
                turn = .listening
            }
        }
        if interruptReset {
            floorHoldUntil = 0
            lastModelVoice = 0
            onsetVoice = 0
            if turn == .model { turn = .listening }
        }
        if muted {
            schedulePlayerStart(adc: adc)
            publishInput()
        }
        return !muted
    }

    private var allowsCurrentInput: Bool {
        userCaptureLock.lock()
        defer { userCaptureLock.unlock() }
        return !microphoneMuted && !inputResetPending
    }

    /// Analyse one planar HAL input block. Kept apart from the hardware call
    /// so the same channel, capture and turn path can be fed a test recording.
    func processInput(_ buffers: UnsafeMutableAudioBufferListPointer,
                      frames: UInt32, adc: Double, seenAt: Double) {
        guard prepareInput(adc: adc) else { return }
        analyzeInput(buffers, frames: frames, adc: adc, seenAt: seenAt, sampleRate: input.rate)
    }

    private func analyzeInput(_ buffers: UnsafeMutableAudioBufferListPointer,
                              frames: UInt32, adc: Double, seenAt: Double,
                              sampleRate: Double) {
        // USB interfaces often have a single microphone on input 2. Compare
        // the channels while listening, then keep the selected channel for
        // the entire utterance to avoid switching or mixing unrelated inputs.
        let currentTurn = turn
        let locked = currentTurn == .user || currentTurn == .waiting || currentTurn == .recording ? speechChannel : nil
        guard let mic = MicrophoneFrame.select(from: buffers, frames: Int(frames), lockedChannel: locked) else {
            publishInput(error: kAudioUnitErr_InvalidPropertyValue)
            return
        }
        schedulePlayerStart(adc: adc)
        let mono = mic.samples
        let level = mic.level
        let duration = Double(frames) / sampleRate
        inputEnvelope = max(level, inputEnvelope * levelDecay(frames))
        resampled.removeAll(keepingCapacity: true)
        resampler.process(mono, into: &resampled)
        let t = seenAt
        let canListen = !halfDuplex || (!awaitingReply && turn != .model
                        && t >= floorHoldUntil && !player.hasQueuedAudio())
        if canListen {
            preRoll.append(contentsOf: resampled)
            if preRoll.count > preRollSamples {
                preRoll.removeFirst(preRoll.count - preRollSamples)
            }
        } else {
            preRoll.removeAll(keepingCapacity: true)
        }
        // The turn machine still drives meter, capture and commit. What it
        // no longer does in half-duplex is put anything on the wire: that is
        // a walkie-talkie — a turn is buffered, transcribed by the server,
        // and only reaches the model's ears if the transcription has words.
        // Noise can never hallucinate a conversation again. Full-duplex
        // streams live as before.
        // Voice decision: shape + adaptive level, never energy alone.
        let crest = peak(mono) / max(level, 1e-6)
        let threshold = max(userSpeechThreshold,
                            min(noiseFloor * floorMargin, floorThresholdCap))
        let isVoice = canListen && level > threshold && crest < voiceCrestMax
        if turn == .listening && canListen && !isVoice {
            // Learn from non-speech windows. Adapting to the leading
            // syllables can otherwise suppress the very turn they start.
            let smoothingTime = level < noiseFloor ? floorFallSeconds : floorRiseSeconds
            let alpha = Float(duration / (duration + smoothingTime))
            noiseFloor += (min(level, threshold) - noiseFloor) * alpha
        }
        if isVoice {
            lastVoicedWindow = t
            onsetVoice = min(onsetVoiceSeconds, onsetVoice + duration)
        } else if t - lastVoicedWindow > onsetSilenceSeconds {
            onsetVoice = 0
        } else {
            onsetVoice = max(0, onsetVoice - duration * onsetDecay)
        }
        let sustainedVoice = onsetVoice >= onsetVoiceSeconds
        // Diagnostics for the client's `trigger:` line — why a turn opened
        // or did not, with numbers instead of guesses.
        lastLevel = level
        lastCrest = crest
        lastThreshold = threshold
        let canOpen = t >= floorHoldUntil  // not while the room still rings
        let manualToggle = halfDuplex && takeManualToggle() && canListen
        var openedSmartTurn = false
        switch turn {
        case .listening:
            // Do not open a turn while the model still has audio queued: the
            // user's "Mhm" over a sentence pause used to split the answer.
            if manualToggle || (sustainedVoice && canOpen && (halfDuplex || !player.hasQueuedAudio())) {
                speechChannel = mic.channel
                turn = manualToggle ? .recording : .user
                automaticCaptureStarted = t
                lastUserVoice = t
                userCaptureReset(at: t)
                openedSmartTurn = (turnDetector == .smartTurnV3)
            }
        case .user:
            if isVoice { lastUserVoice = t }
            if manualToggle { finishManualCapture() }
            else if halfDuplex && t - automaticCaptureStarted >= automaticCaptureLimit {
                finishAutomaticCapture()
            }
            else if t - lastUserVoice > userTail { turn = .waiting }
        case .waiting:
            if manualToggle {
                finishManualCapture()
            } else if halfDuplex && t - automaticCaptureStarted >= automaticCaptureLimit {
                finishAutomaticCapture()
            } else if sustainedVoice && canOpen {
                turn = .user
                lastUserVoice = t
            } else if t - lastUserVoice > waitForModel {
                finishAutomaticCapture()
            }
        case .recording:
            if manualToggle {
                finishManualCapture()
            }
        case .model:
            // Keep the mic muted during model playback unless opt-in ATD-Nano
            // is running with active Core Audio AEC to cancel speaker bleed.
            if !(turnDetector == .atdNano && effectiveAEC) {
                for i in resampled.indices { resampled[i] = 0 }
                inputEnvelope = 0
                if turnDetector == .atdNano { turnChunker.reset() }
            }
        }
        if turnDetector.streamsTurnChunks && allowsCurrentInput, let emitChunk = onTurnChunk {
            switch turnDetector {
            case .dsp:
                break
            case .smartTurnV3:
                let activeTurn = turn
                if activeTurn == .user || activeTurn == .waiting || activeTurn == .recording {
                    if openedSmartTurn {
                        turnChunker.reset()
                        let leadCount = max(0, preRoll.count - resampled.count)
                        let keepLead = min(leadCount, TurnChunker.inputRate / 3)
                        if keepLead > 0 {
                            let startIdx = leadCount - keepLead
                            preRoll[startIdx..<leadCount].withUnsafeBufferPointer {
                                turnChunker.append48k($0, emit: emitChunk)
                            }
                        }
                    }
                    resampled.withUnsafeBufferPointer {
                        turnChunker.append48k($0, emit: emitChunk)
                    }
                }
            case .atdNano:
                if turn != .model || effectiveAEC {
                    resampled.withUnsafeBufferPointer {
                        turnChunker.append48k($0, emit: emitChunk)
                    }
                }
            }
        }
        if !gated && !halfDuplex && !turnDetector.streamsTurnChunks && allowsCurrentInput {
            let start = sent
            sent += resampled.count
            var k = start / frameSamples
            while (k + 1) * frameSamples <= sent {
                let last = (k + 1) * frameSamples - 1 - start
                if os_unfair_lock_trylock(&statsLock) {
                    adcEnd[k] = adc + Double(last) / rate
                    seen[k] = seenAt
                    os_unfair_lock_unlock(&statsLock)
                }
                k += 1
            }
            resampled.withUnsafeBufferPointer {
                onAudio($0)
                inputTap?($0, adc)
            }
        }
        // Keep 48 kHz mono samples until the user turn is ready for ASR.
        userCaptureLock.lock()
        if userCapturing {
            userCaptureBuffer.append(contentsOf: resampled)
            capturedSignalPeak = max(capturedSignalPeak, level)
            // While the model has the floor the mic is muted below — its
            // echo through the speakers must not count as registered speech.
            if turn != .model && isVoice {
                voicedInCapture += duration
            }
        }
        userCaptureLock.unlock()
        publishInput(frames: frames)
    }

    private func finishManualCapture() {
        turn = .listening
        userCaptureCommit(manual: true)
        onsetVoice = 0
        preRoll.removeAll(keepingCapacity: true)
        if turnDetector == .smartTurnV3 { turnChunker.reset() }
    }

    private func finishAutomaticCapture() {
        turn = .listening
        userCaptureCommit()
        onsetVoice = 0
        if halfDuplex { preRoll.removeAll(keepingCapacity: true) }
        if turnDetector == .smartTurnV3 { turnChunker.reset() }
    }

    private func handleOutput(_ ts: UnsafePointer<AudioTimeStamp>, _ frames: UInt32,
                              _ data: UnsafeMutablePointer<AudioBufferList>) -> OSStatus {
        let list = UnsafeMutableAudioBufferListPointer(data)
        let out = UnsafeMutableBufferPointer(start: list[0].mData!.assumingMemoryBound(to: Float.self),
                                             count: Int(frames))
        let dac = hostSeconds(ts.pointee.mHostTime) + outLatency
        processOutput(out, dac: dac)
        return noErr
    }

    /// Pull one playback block from `player` and drive the `.model` turn state.
    /// Separated from the Core Audio callback so playback and barge-in tests can
    /// exercise the same path without opening hardware devices.
    func processOutput(_ out: UnsafeMutableBufferPointer<Float>, dac: Double, at timestamp: Double? = nil) {
        player.pull(out, dac: dac)
        outputTap?(UnsafeBufferPointer(out), dac)
        if halfDuplex {
            let t = timestamp ?? now()
            let loud = rms(UnsafeBufferPointer(out)) > halfDuplexThreshold
            if loud {
                if turn != .model {
                    // The model has the floor: stop capturing, or the muted
                    // (zeroed) microphone would pad the utterance with silence.
                    userCaptureCommit()
                    onsetVoice = 0
                }
                turn = .model
                lastModelVoice = t
            } else if turn == .model && t - lastModelVoice > modelSilence
                        && !player.hasQueuedAudio() {
                // Silence between sentences is still the model's turn while
                // its audio is queued; only a drained player ends it.
                turn = .listening
                onsetVoice = 0
                floorHoldUntil = t + floorHold  // room still carries the last words
            }
        }
        outputLevel = max(rms(UnsafeBufferPointer(out)), outputLevel * levelDecay(UInt32(out.count)))
    }

    /// Peak-hold with a ~80 ms release, so readers sampling at screen rate see
    /// speech rather than whichever 2 ms block came last.
    private func levelDecay(_ frames: UInt32) -> Float {
        Float(exp(-Double(frames) / rate / 0.08))
    }

    private func rms(_ x: UnsafeBufferPointer<Float>) -> Float {
        guard !x.isEmpty else { return 0 }
        var sum: Float = 0
        for v in x { sum += v * v }
        return (sum / Float(x.count)).squareRoot()
    }

    /// Peak magnitude, for the crest factor of the same window.
    private func peak(_ x: UnsafeBufferPointer<Float>) -> Float {
        var m: Float = 0
        for v in x { let a = v >= 0 ? v : -v; if a > m { m = a } }
        return m
    }

    /// A model frame from the server (`step` is the server's step time).
    func receive(index: Int, pcm: [Float], step: Double) {
        if suppressesModel { return }
        os_unfair_lock_lock(&statsLock)
        receivedFrames += 1
        received[index] = now()
        serverStep[index] = step
        os_unfair_lock_unlock(&statsLock)
        player.push(index, pcm)
    }

    private func latencies() -> [Int] {
        os_unfair_lock_lock(&player.lock)
        let dac = player.dacStart, written = player.writtenAt
        os_unfair_lock_unlock(&player.lock)
        os_unfair_lock_lock(&statsLock)
        defer { os_unfair_lock_unlock(&statsLock) }
        return dac.keys.sorted().filter { j in
            j >= 1 && adcEnd[j - 1] != nil && received[j] != nil && written[j] != nil
        }
    }

    /// Median reply latency over the last frames played, in seconds. Copies only
    /// the player's short `recent` list, so the audio thread is not held up.
    func recentLatency() -> Double? {
        os_unfair_lock_lock(&player.lock)
        let recent = player.recent
        os_unfair_lock_unlock(&player.lock)
        os_unfair_lock_lock(&statsLock)
        let values = recent.compactMap { j, dac in j >= 1 ? adcEnd[j - 1].map { dac - $0 } : nil }
        os_unfair_lock_unlock(&statsLock)
        return values.isEmpty ? nil : median(values)
    }

    func report() -> LatencyReport {
        let frames = latencies()
        os_unfair_lock_lock(&player.lock)
        let dac = player.dacStart, written = player.writtenAt
        var r = LatencyReport()
        r.underruns = player.underruns
        r.playedFrames = player.playedFrames
        os_unfair_lock_unlock(&player.lock)
        os_unfair_lock_lock(&statsLock)
        defer { os_unfair_lock_unlock(&statsLock) }
        r.receivedFrames = receivedFrames
        let total = frames.map { dac[$0]! - adcEnd[$0 - 1]! }.sorted()
        guard !total.isEmpty else { return r }
        r.frames = total.count
        r.p50 = total[total.count / 2]
        r.p95 = total[min(total.count - 1, Int(Double(total.count) * 0.95))]
        r.minimum = total[0]
        r.maximum = total[total.count - 1]
        r.parts = [
            ("input (ADC -> callback)", median(frames.map { seen[$0 - 1]! - adcEnd[$0 - 1]! })),
            ("server (callback -> frame received)", median(frames.map { received[$0]! - seen[$0 - 1]! })),
            ("  of which step (server)", median(frames.map { serverStep[$0]! })),
            ("output queue (lead/margin)", median(frames.map { written[$0]! - received[$0]! })),
            ("output (render -> DAC)", median(frames.map { dac[$0]! - written[$0]! })),
        ]
        return r
    }
}
