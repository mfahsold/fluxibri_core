import Foundation

/// One managed conversation using the native client's audio engine and wire protocol.
final class MenuVoiceSession {
    enum Event {
        case listening
        case status(String)
        case transcript(String)
        case reply(String)
        case notice(String)
        case farewell(String)
    }

    private let control: SessionRequest
    private let lock = NSLock()
    private var connection: Connection?
    private var cancelled = false

    init(socketPath: String) {
        control = SessionRequest(path: socketPath, readTimeout: 45)
    }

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

    /// Run off the main thread. The attachment lives until the audio engine stops.
    func run(emit: @escaping (Event) -> Void) throws {
        if isCancelled { return }
        let created = try control.call("session.create", parameters: ["kind": "voice"])
        guard let id = created["id"] as? String else {
            throw VoiceError("The session service did not return a voice session.")
        }
        defer { _ = try? control.call("session.end", parameters: ["session_id": id]) }
        if isCancelled { return }
        let session = try control.call("session.start", parameters: ["session_id": id])
        guard session["lifecycle"] as? String == "active" else {
            throw VoiceError(sessionMessage(session["failure"] as? [String: Any] ?? [:]))
        }
        if isCancelled { return }
        try control.withAttachment(to: id) {
            try runAudio(session, emit: emit)
        }
        if !isCancelled {
            let final = try control.call("session.get", parameters: ["session_id": id])
            if let failure = final["failure"] as? [String: Any] {
                throw VoiceError(sessionMessage(failure))
            }
        }
    }

    private func runAudio(_ session: [String: Any], emit: @escaping (Event) -> Void) throws {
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
            lock.unlock()
            sender.wait()
            engine?.stop()
        }

        let halfDuplex = voice["mode"] as? String != "full_duplex"
        let hello = try handshake(conn, halfDuplex: halfDuplex)
        guard let frameSamples = hello["frame_samples"] as? Int, (1...48_000).contains(frameSamples),
              let step = hello["step_ms"] as? Double, step.isFinite, step > 0 else {
            throw VoiceError("The voice server returned an invalid readiness message.")
        }
        if isCancelled { return }
        conn.setReadTimeout(seconds: 0)
        let audio = DuplexAudio(input: input, output: output, bufferMs: buffer, marginMs: margin,
                                frameSamples: frameSamples, stepMs: step,
                                onAudio: { conn.sendAudio($0) })
        engine = audio
        audio.halfDuplex = halfDuplex
        try audio.start()
        emit(.listening)
        DispatchQueue.global(qos: .userInitiated).async(group: sender) {
            while self.hasAudioConnection {
                if let (_, pcm) = audio.takePendingUserUtterance() {
                    emit(.status("Transcribing speech"))
                    pcm.withUnsafeBufferPointer { conn.sendUtterance($0) }
                    if !conn.lastError.isEmpty {
                        conn.close()
                        return
                    }
                } else {
                    Thread.sleep(forTimeInterval: 0.05)
                }
            }
        }
        try receive(conn, audio: audio, emit: emit)
    }

    private var hasAudioConnection: Bool {
        lock.lock()
        defer { lock.unlock() }
        return connection != nil && !cancelled
    }

    private func handshake(_ conn: Connection, halfDuplex: Bool) throws -> [String: Any] {
        guard let (kind, _) = conn.readMessage(), kind == Message.assets.rawValue else {
            throw VoiceError("The voice server did not start a valid session.")
        }
        conn.sendJSON(.start, halfDuplex ? ["speak_first": false] : [:])
        while let (kind, payload) = conn.readMessage() {
            if kind == Message.hello.rawValue { return decodeJSON(payload) }
            if kind == Message.error.rawValue { throw VoiceError(sessionMessage(decodeJSON(payload))) }
        }
        throw VoiceError("The voice server did not become ready.")
    }

    private func receive(_ conn: Connection, audio: DuplexAudio, emit: (Event) -> Void) throws {
        while !isCancelled, let (kind, payload) = conn.readMessage() {
            switch Message(rawValue: kind) {
            case .frame:
                guard payload.count >= 8, payload.count.isMultiple(of: 4) else {
                    throw VoiceError("The voice server returned an invalid audio frame.")
                }
                let frame = decodeFrame(payload)
                audio.gated = false
                audio.receive(index: frame.index, pcm: frame.pcm, step: frame.stepSeconds)
            case .transcript:
                emit(.transcript(String(decoding: payload, as: UTF8.self)))
            case .text where !audio.suppressesModel:
                emit(.reply(String(decoding: payload, as: UTF8.self)))
            case .status:
                let status = decodeJSON(payload)
                if status["stage"] as? String == "done" {
                    audio.finishReply()
                    emit(.listening)
                } else {
                    let label = stageLine(status)
                    if !label.isEmpty { emit(.status(label)) }
                }
            case .error:
                let error = decodeJSON(payload)
                let message = sessionMessage(error)
                if error["reason"] as? String == "power" {
                    if let farewell = error["spoken_message"] as? String { emit(.farewell(farewell)) }
                    throw VoiceError(message)
                }
                emit(.notice(message))
            default:
                break
            }
        }
        if !conn.lastError.isEmpty && !isCancelled {
            throw VoiceError("The voice server connection was interrupted.")
        }
    }

    private func sessionMessage(_ body: [String: Any]) -> String {
        [body["message"] as? String ?? "Could not start a voice conversation.",
         body["hint"] as? String].compactMap { $0 }.joined(separator: "\n")
    }
}

private struct VoiceError: LocalizedError {
    let errorDescription: String?

    init(_ message: String) {
        errorDescription = message
    }
}
