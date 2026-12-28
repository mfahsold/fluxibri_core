import AVFoundation
import Foundation
import os

private let captureLog = Logger(subsystem: "org.fluxibri.ask", category: "microphone")

/// Core Audio transport for a session admitted and owned by the Rust client.
private final class VoiceAudio {
    enum Event {
        case local(String)
        case input(String)
        case manualCapture(Bool)
        case stage(String)
        case level(Float)
        case transcript(String)
        case reply(String)
        case sources(String)
        case speechVoice(String)
        case activity(String)
        case notice(String)
        case farewell(String)
    }

    private let lock = NSLock()
    private var connection: Connection?
    private var capture: DuplexAudio?
    private var cancelled = false
    private var lastLocalPhase = "quiet"

    var isCancelled: Bool {
        lock.lock()
        defer { lock.unlock() }
        return cancelled
    }

    func stop() {
        lock.lock()
        cancelled = true
        let current = connection
        lock.unlock()
        current?.close()
    }

    func toggleCapture() {
        lock.lock()
        let current = cancelled ? nil : capture
        lock.unlock()
        current?.toggleManualCapture()
    }

    func setMuted(_ muted: Bool) -> Bool {
        lock.lock()
        defer { lock.unlock() }
        guard !cancelled, let capture else { return false }
        capture.setMicrophoneMuted(muted)
        return true
    }

    func run(_ session: [String: Any], emit: @escaping (Event) -> Void) throws {
        let profile = session["profile"] as? [String: Any] ?? [:]
        let voice = profile["voice"] as? [String: Any] ?? [:]
        guard let config = profile["audio"] as? [String: Any],
              let buffer = config["buffer_ms"] as? Double,
              let margin = config["margin_ms"] as? Double else {
            throw VoiceError("The session service did not return the audio settings.")
        }
        guard let input = findDevice(config["input"] as? String, input: true) else {
            throw VoiceError("The selected microphone is unavailable.")
        }
        guard let output = findDevice(config["output"] as? String, input: false) else {
            throw VoiceError("The selected speaker is unavailable.")
        }
        let metadata = session["metadata"] as? [String: Any]
        guard let path = metadata?["audio_socket"] as? String, let conn = Connection(path: path) else {
            throw VoiceError("The voice server is unreachable.")
        }
        lock.lock()
        let stopped = cancelled
        if !stopped { connection = conn }
        lock.unlock()
        if stopped { return }
        conn.setReadTimeout(seconds: 45)
        let sender = DispatchGroup()
        var engine: DuplexAudio?
        defer {
            conn.close()
            lock.lock()
            connection = nil
            capture = nil
            lock.unlock()
            sender.wait()
            engine?.stop()
        }

        let halfDuplex = voice["mode"] as? String != "full_duplex"
        let turnConfig = try TurnAudioConfig.resolve(voiceProfile: voice, audioProfile: config)
        let hello = try voiceBegin(
            conn, preferences: voiceStartPreferences(
                halfDuplex: halfDuplex, answerPreviews: true,
                turnDetector: turnConfig.turnDetector, useAEC: turnConfig.useAEC),
            onGrant: { note in
                self.emitGrantActivity(note, emit: emit)
            })
        let timing = try audioTiming(hello)
        let activeTurnDetector = effectiveTurnDetector(hello: hello, requested: turnConfig.turnDetector)
        if activeTurnDetector != turnConfig.turnDetector {
            captureLog.notice("Turn detector adjusted by server: requested \(turnConfig.turnDetector.rawValue, privacy: .public), active \(activeTurnDetector.rawValue, privacy: .public)")
        }
        if isCancelled { return }
        conn.setReadTimeout(seconds: 0)
        let audio = DuplexAudio(input: input, output: output, bufferMs: buffer, marginMs: margin,
                                frameSamples: timing.frameSamples, stepMs: timing.stepMs,
                                onAudio: { conn.sendAudio($0) })
        engine = audio
        audio.halfDuplex = halfDuplex
        audio.turnDetector = activeTurnDetector
        audio.useAEC = turnConfig.useAEC
        audio.onTurnChunk = activeTurnDetector.streamsTurnChunks ? { conn.sendAudioChunk($0) } : nil
        try audio.start()
        lock.lock()
        if !cancelled { capture = audio }
        lock.unlock()
        captureLog.info("Opened input \(input.name, privacy: .private), channels: \(input.inputs, privacy: .public), turn_detector: \(activeTurnDetector.rawValue, privacy: .public), aec_active: \(audio.aecActive, privacy: .public)")
        emit(.input(input.name))
        emit(.manualCapture(halfDuplex))
        lock.lock()
        lastLocalPhase = "ready"
        lock.unlock()
        emit(.local("ready"))
        DispatchQueue.global(qos: .userInitiated).async(group: sender) {
            var monitor = MicrophoneMonitor(started: now())
            var previousLevel = 0
            var peakReading: Float = 0
            defer {
                captureLog.info("Input monitor ended: peak RMS \(peakReading, privacy: .public), frames \(audio.inputStatus.frames, privacy: .public)")
            }
            while self.hasAudioConnection {
                if let (_, pcm) = audio.takePendingUserUtterance() {
                    captureLog.info("Submitting utterance, samples: \(pcm.count, privacy: .public)")
                    emit(.stage("transcribing"))
                    pcm.withUnsafeBufferPointer { conn.sendUtterance($0) }
                    if !conn.lastError.isEmpty {
                        conn.close()
                        return
                    }
                }
                let input = audio.inputStatus
                peakReading = max(peakReading, input.level)
                let queuedPlayback = !audio.suppressesModel && audio.player.hasQueuedAudio()
                let reading = monitor.read(input, at: now(), awaitingReply: audio.awaitingReply,
                                           muted: audio.isMicrophoneMuted,
                                           hasQueuedAudio: queuedPlayback)
                if self.emitLocalPhase(reading.phase, emit: emit) {
                    if reading.phase == "input_silent" || reading.phase == "input_unavailable" {
                        captureLog.notice("Input status: \(reading.phase, privacy: .public), frames: \(input.frames, privacy: .public), HAL error: \(input.error ?? 0, privacy: .public)")
                    } else if reading.phase == "capture" || reading.phase == "pause" || reading.phase == "recording" {
                        captureLog.info("Capture phase: \(reading.phase, privacy: .public), frames: \(input.frames, privacy: .public)")
                    }
                }
                if reading.level != previousLevel {
                    previousLevel = reading.level
                    emit(.level(Float(reading.level) / Float(MicrophoneMonitor.meterSteps)))
                }
                Thread.sleep(forTimeInterval: 0.05)
            }
        }
        conn.onInterrupt = { interrupt in
            audio.handleInterrupt(reason: interrupt.reason)
            captureLog.info("Turn interrupted: \(interrupt.reason ?? "interrupt", privacy: .public)")
            emit(.stage("done"))
        }
        conn.onTurnCommit = { _ in
            audio.handleTurnCommit()
            captureLog.info("Turn committed by server detector")
            emit(.stage("transcribing"))
        }
        conn.onInterrupted = { status in
            audio.handleInterrupt(reason: status.body["reason"] as? String ?? "interrupted")
        }
        defer {
            conn.onInterrupt = nil
            conn.onTurnCommit = nil
            conn.onInterrupted = nil
        }
        try receive(conn, audio: audio, emit: emit)
    }

    private var hasAudioConnection: Bool {
        lock.lock()
        defer { lock.unlock() }
        return connection != nil && !cancelled
    }

    private func receive(_ conn: Connection, audio: DuplexAudio, emit: (Event) -> Void) throws {
        while !isCancelled {
            guard let incoming = try voiceNext(conn) else { break }
            switch incoming {
            case .frame(let index, let stepSeconds, let pcm):
                audio.gated = false
                audio.receive(index: index, pcm: pcm, step: stepSeconds)
            case .transcript(let text):
                emit(.transcript(text))
            case .text(let text):
                if !audio.suppressesModel { emit(.reply(text)) }
            case .activity(_, let rawJSON):
                emit(.activity(rawJSON))
            case .interrupt:
                break  // handled via conn.onInterrupt
            case .status(let status):
                if status.body["tts_voice"] is [String: Any] {
                    emit(.speechVoice(status.rawJSON))
                }
                if status.body["sections_done"] != nil {
                    emit(.activity(status.rawJSON))
                }
                if status.turnCommit {
                    break  // handled via conn.onTurnCommit
                }
                if let stage = status.stage {
                    if status.done {
                        if !audio.suppressesModel,
                           let sources = status.body["sources"] as? [[String: Any]],
                           !sources.isEmpty {
                            emit(.sources(status.rawJSON))
                        }
                        if !audio.suppressesModel
                            && (audio.inputStatus.turn == .model || audio.player.hasQueuedAudio()) {
                            _ = emitLocalPhase("playback", emit: emit)
                        }
                        audio.finishReply()
                    }
                    let tool = status.tool
                    emit(.stage(stage == "tool" ? "tool:" + (tool ?? "") : stage))
                }
            case .error(let body, let message):
                if body["reason"] as? String == "power" {
                    if let farewell = body["spoken_message"] as? String { emit(.farewell(farewell)) }
                    throw VoiceError(message)
                }
                emit(.notice(message))
            case .grant(let note):
                emitGrantActivity(note, emit: emit)
            case .ignored:
                break
            }
        }
        if !isCancelled {
            throw VoiceError("The voice server connection was interrupted.")
        }
    }

    @discardableResult
    private func emitLocalPhase(_ phase: String, emit: (Event) -> Void) -> Bool {
        lock.lock()
        let changed = lastLocalPhase != phase
        if changed { lastLocalPhase = phase }
        lock.unlock()
        if changed {
            emit(.local(phase))
        }
        return changed
    }

    private func emitGrantActivity(_ note: [String: Any], emit: (Event) -> Void) {
        let state = note["state"] as? String ?? ""
        guard state.isEmpty || state == "granted" else { return }
        let seconds = (note["seconds_left"] as? Int)
            ?? (note["seconds"] as? Int)
            ?? (note["seconds_left"] as? Double).map { Int($0) }
            ?? 0
        let ttsTier = note["tts_tier"] as? String ?? ""
        let payload: [String: Any] = [
            "kind": "grant",
            "seconds": max(0, seconds),
            "tts_tier": ttsTier,
        ]
        if let data = try? JSONSerialization.data(withJSONObject: payload),
           let raw = String(data: data, encoding: .utf8) {
            emit(.activity(raw))
        }
    }
}

struct MicrophoneMonitor {
    static let meterSteps = 24
    // Display range in dBFS. This is independent of speech detection so
    // quiet input still moves the meter even if speech never triggers.
    private static let floor: Float = -72
    private static let top: Float = -15
    private let signalGraceSeconds = 3.0
    private var frames: UInt64 = 0
    private var lastFramesAt: Double
    private var lastSignalAt: Double

    init(started: Double) {
        lastFramesAt = started
        lastSignalAt = started
    }

    mutating func read(_ status: DuplexAudio.InputStatus, at time: Double,
                       awaitingReply: Bool, muted: Bool = false,
                       hasQueuedAudio: Bool = false) -> (phase: String, level: Int) {
        let playing = status.turn == .model || hasQueuedAudio
        if muted {
            lastFramesAt = time
            lastSignalAt = time
            return (playing ? "playback" : "mic_muted", 0)
        }
        if status.frames != frames {
            frames = status.frames
            lastFramesAt = time
        }
        let fresh = time - lastFramesAt < signalGraceSeconds && status.error == nil
        let level = fresh ? Self.meter(status.level) : 0
        if (fresh && status.level > 0) || status.turn != .listening || awaitingReply || playing {
            lastSignalAt = time
        }
        if time - lastFramesAt >= signalGraceSeconds && !awaitingReply && !playing {
            return ("input_unavailable", 0)
        }
        if playing {
            return ("playback", 0)
        }
        switch status.turn {
        case .listening:
            if awaitingReply { return ("quiet", level) }
            if time - lastSignalAt >= signalGraceSeconds { return ("input_silent", level) }
            return ("quiet", level)
        case .user: return ("capture", level)
        case .waiting: return ("pause", level)
        case .recording: return ("recording", level)
        case .model: return ("playback", 0)
        }
    }

    private static func meter(_ rms: Float) -> Int {
        guard rms.isFinite, rms > 0 else { return 0 }
        let db = 20 * log10(rms)
        let fraction = (db - floor) / (top - floor)
        return Int((min(1, max(0, fraction)) * Float(meterSteps)).rounded())
    }
}

private struct VoiceError: LocalizedError {
    let errorDescription: String?

    init(_ message: String) {
        errorDescription = message
    }
}

// The bridge sends UTF-8 bytes that are valid only for the callback. The Rust
// owner holds the opaque handle until run has returned and all senders drained.
public typealias VoiceEventSink = @convention(c) (UnsafeMutableRawPointer?, Int32, UnsafePointer<UInt8>?, Int) -> Void

@_cdecl("fluxibri_microphone_allowed")
public func microphoneAllowed() -> Bool {
    switch AVCaptureDevice.authorizationStatus(for: .audio) {
    case .authorized: return true
    case .notDetermined:
        let done = DispatchSemaphore(value: 0)
        AVCaptureDevice.requestAccess(for: .audio) { _ in done.signal() }
        done.wait()
        return AVCaptureDevice.authorizationStatus(for: .audio) == .authorized
    default: return false
    }
}

@_cdecl("fluxibri_audio_create")
public func audioCreate() -> UnsafeMutableRawPointer {
    Unmanaged.passRetained(VoiceAudio()).toOpaque()
}

@_cdecl("fluxibri_audio_stop")
public func audioStop(_ handle: UnsafeMutableRawPointer) {
    Unmanaged<VoiceAudio>.fromOpaque(handle).takeUnretainedValue().stop()
}

@_cdecl("fluxibri_audio_toggle_capture")
public func audioToggleCapture(_ handle: UnsafeMutableRawPointer) {
    Unmanaged<VoiceAudio>.fromOpaque(handle).takeUnretainedValue().toggleCapture()
}

@_cdecl("fluxibri_audio_set_muted")
public func audioSetMuted(_ handle: UnsafeMutableRawPointer, _ muted: Bool) -> Bool {
    Unmanaged<VoiceAudio>.fromOpaque(handle).takeUnretainedValue().setMuted(muted)
}

@_cdecl("fluxibri_audio_inputs")
public func audioInputs(_ context: UnsafeMutableRawPointer?, _ callback: VoiceEventSink) {
    for device in audioDevices() where device.inputs > 0 {
        Array(device.name.utf8).withUnsafeBufferPointer {
            callback(context, 0, $0.baseAddress, $0.count)
        }
    }
}

@_cdecl("fluxibri_audio_release")
public func audioRelease(_ handle: UnsafeMutableRawPointer) {
    Unmanaged<VoiceAudio>.fromOpaque(handle).release()
}

private let farewellSpeaker = AVSpeechSynthesizer()

@_cdecl("fluxibri_audio_run")
public func audioRun(_ handle: UnsafeMutableRawPointer, _ json: UnsafePointer<UInt8>, _ size: Int,
              _ context: UnsafeMutableRawPointer?, _ callback: VoiceEventSink) {
    func send(_ kind: Int32, _ text: String) {
        Array(text.utf8).withUnsafeBufferPointer { callback(context, kind, $0.baseAddress, $0.count) }
    }
    let audio = Unmanaged<VoiceAudio>.fromOpaque(handle).takeUnretainedValue()
    do {
        let session = try decodeJSON(Array(UnsafeBufferPointer(start: json, count: size)))
        try audio.run(session) { event in
            switch event {
            case .local(let code): send(0, code)
            case .input(let name): send(7, name)
            case .manualCapture(let enabled): send(8, enabled ? "1" : "0")
            case .stage(let code): send(1, code)
            case .level(let level): send(2, String(level))
            case .transcript(let text): send(3, text)
            case .reply(let text): send(4, text)
            case .sources(let json): send(9, json)
            case .speechVoice(let json): send(10, json)
            case .activity(let json): send(11, json)
            case .notice(let text): send(5, text)
            case .farewell(let text):
                DispatchQueue.main.async {
                    let utterance = AVSpeechUtterance(string: text)
                    utterance.voice = AVSpeechSynthesisVoice(language: "de-DE")
                    farewellSpeaker.speak(utterance)
                }
            }
        }
    } catch {
        if !audio.isCancelled { send(6, error.localizedDescription) }
    }
}
