// Unix-socket protocol of Fluxibri Voice
// (python -m voice.fluxibri_voice): a type byte, a
// little-endian u32 payload length, then the payload.

import Darwin
import Foundation

/// The voice server's socket in this user's temporary directory ($TMPDIR), as
/// `python -m voice.fluxibri_voice` defaults to. Named for the function, not for
/// any model: the chain behind it (ASR/brain/TTS) has changed once already.
let defaultSocket = (NSTemporaryDirectory() as NSString).appendingPathComponent("voice.sock")

enum Message: UInt8 {
    case audio = 0x01, start = 0x02, prepare = 0x03, utterance = 0x04, interrupt = 0x05
    case hello = 0x10, frame = 0x11, text = 0x12, assets = 0x13, error = 0x14, ready = 0x15, transcript = 0x16, grant = 0x17, status = 0x18, activity = 0x19
}

enum VoiceProtocolError: LocalizedError {
    case invalidJSON, invalidReadiness, invalidAudioFrame, invalidFrame, sendFailed

    var errorDescription: String? {
        switch self {
        case .invalidJSON: return "The voice protocol requires a valid JSON object."
        case .invalidReadiness: return "The voice server returned an invalid readiness message."
        case .invalidAudioFrame: return "The voice server returned an invalid audio frame."
        case .invalidFrame: return "The voice server returned an invalid protocol frame."
        case .sendFailed: return "Could not send settings to the voice server."
        }
    }
}

/// Encode one binary protocol frame: u8 kind, u32 LE payload length, payload bytes.
func encodeMessage(_ kind: Message, payload: [UInt8] = []) -> [UInt8] {
    var frame = [UInt8](repeating: 0, count: 5 + payload.count)
    frame[0] = kind.rawValue
    let length = UInt32(payload.count)
    for i in 0..<4 { frame[1 + i] = UInt8((length >> (8 * UInt32(i))) & 0xff) }
    if !payload.isEmpty {
        frame.replaceSubrange(5..<(5 + payload.count), with: payload)
    }
    return frame
}

/// Decode one binary protocol frame from an exact byte buffer.
func decodeMessage(_ bytes: [UInt8]) throws -> (kind: UInt8, payload: [UInt8]) {
    guard bytes.count >= 5 else { throw VoiceProtocolError.invalidFrame }
    let length = bytes[1...4].enumerated().reduce(0) { $0 | Int($1.element) << (8 * $1.offset) }
    guard length <= 8 * 1024 * 1024, bytes.count == 5 + length else {
        throw VoiceProtocolError.invalidFrame
    }
    return (bytes[0], Array(bytes[5...]))
}

final class Connection {
    let fd: Int32
    private let writeLock = NSLock()
    private let stateLock = NSLock()
    private var _lastError = ""
    private var closing = false
    /// Optional callbacks dispatched when `voiceNext` reads barge-in or turn-commit signals.
    var onInterrupt: ((VoiceInterrupt) -> Void)?
    var onTurnCommit: ((VoiceStatusUpdate) -> Void)?
    var onInterrupted: ((VoiceStatusUpdate) -> Void)?
    /// Why the socket last failed, for a useful end-of-session message.
    var lastError: String {
        stateLock.lock(); defer { stateLock.unlock() }
        return _lastError
    }
    private func recordError(_ text: String) -> Bool {
        stateLock.lock(); defer { stateLock.unlock() }
        guard !closing, _lastError.isEmpty else { return false }
        _lastError = text
        return true
    }

    private static func configureSocket(_ fd: Int32) {
        var one: Int32 = 1
        setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &one, socklen_t(MemoryLayout<Int32>.size))
        // macOS AF_UNIX defaults to an 8 KiB send buffer; raise to 64 KiB so
        // 10,240-byte 320 ms turn chunks do not stall the audio callback.
        var bufferBytes: Int32 = 65_536
        let size = socklen_t(MemoryLayout<Int32>.size)
        setsockopt(fd, SOL_SOCKET, SO_SNDBUF, &bufferBytes, size)
        setsockopt(fd, SOL_SOCKET, SO_RCVBUF, &bufferBytes, size)
    }

    init(fd: Int32) {
        self.fd = fd
        Self.configureSocket(fd)
    }

    init?(path: String) {
        guard path.utf8CString.count <= MemoryLayout.size(ofValue: sockaddr_un().sun_path) else {
            return nil
        }
        fd = socket(AF_UNIX, SOCK_STREAM, 0)
        var addr = sockaddr_un()
        addr.sun_family = sa_family_t(AF_UNIX)
        withUnsafeMutableBytes(of: &addr.sun_path) { raw in
            _ = path.withCString {
                strncpy(raw.baseAddress!.assumingMemoryBound(to: CChar.self), $0, raw.count - 1)
            }
        }
        let status = withUnsafePointer(to: &addr) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                connect(fd, $0, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }
        if status != 0 { return nil }  // deinit closes the fd
        Self.configureSocket(fd)
    }

    func setReadTimeout(seconds: Int) {
        var timeout = timeval(tv_sec: seconds, tv_usec: 0)
        setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &timeout,
                   socklen_t(MemoryLayout<timeval>.size))
    }

    /// Wake any reader with EOF. The fd itself is closed in deinit, once no
    /// thread can still read it: closing it here would let the next connection
    /// reuse the number while a reader of this one is between reads.
    func close() {
        stateLock.lock()
        closing = true
        stateLock.unlock()
        shutdown(fd, SHUT_RDWR)
    }

    deinit {
        Darwin.close(fd)
    }

    private func readExactly(_ count: Int, allowEnd: Bool = false) -> [UInt8]? {
        var data = [UInt8](repeating: 0, count: count)
        var got = 0
        while got < count {
            let n = data.withUnsafeMutableBytes { read(fd, $0.baseAddress! + got, count - got) }
            if n < 0 {
                let code = errno
                if code == EINTR { continue }
                let detail = "read failed: \(code) " + String(cString: strerror(code))
                if recordError(detail) {
                    diagnostics.error("connection.read_failed",
                                      code: "socket_read_failed",
                                      message: "The voice server connection was interrupted.",
                                      detail: detail, stage: "connection",
                                      retryable: true)
                }
                return nil
            }
            if n == 0 {
                if (!allowEnd || got != 0) && recordError("incomplete frame: \(got) of \(count) bytes") {
                    diagnostics.error("protocol.incomplete_frame", code: "protocol_incomplete_frame",
                                      message: "The voice server closed during a frame.",
                                      detail: lastError, stage: "protocol", retryable: true)
                }
                return nil
            }
            got += n
        }
        return data
    }

    /// The next message, or nil when the connection closed.
    func readMessage() -> (UInt8, [UInt8])? {
        guard let header = readExactly(5, allowEnd: true) else { return nil }
        let length = header[1...4].enumerated().reduce(0) { $0 | Int($1.element) << (8 * $1.offset) }
        guard length <= 8 * 1024 * 1024 else {
            let detail = "frame too large: \(length) bytes"
            if recordError(detail) {
                diagnostics.error("protocol.oversized_frame",
                                  code: "protocol_oversized_frame",
                                  message: "The server sent an invalid frame.",
                                  detail: detail, stage: "protocol")
            }
            return nil
        }
        guard let payload = readExactly(length) else { return nil }
        return (header[0], payload)
    }

    private func send(_ kind: Message, _ bytes: UnsafeRawBufferPointer) {
        var header = [UInt8](repeating: 0, count: 5)
        header[0] = kind.rawValue
        let length = UInt32(bytes.count)
        for i in 0..<4 { header[1 + i] = UInt8((length >> (8 * UInt32(i))) & 0xff) }
        writeLock.lock()
        defer { writeLock.unlock() }
        if header.withUnsafeBytes(writeFully) { _ = writeFully(bytes) }
    }

    private func writeFully(_ bytes: UnsafeRawBufferPointer) -> Bool {
        var offset = 0
        while offset < bytes.count {
            let n = write(fd, bytes.baseAddress! + offset, bytes.count - offset)
            if n <= 0 {
                let code = n == 0 ? EIO : errno
                if code == EINTR { continue }
                let detail = "write failed: \(code) " + String(cString: strerror(code))
                if recordError(detail) {
                    diagnostics.error("connection.write_failed",
                                      code: "socket_write_failed",
                                      message: "Could not send audio to the voice server.",
                                      detail: detail, stage: "connection",
                                      retryable: true)
                }
                return false
            }
            offset += n
        }
        return true
    }

    func sendAudio(_ samples: UnsafeBufferPointer<Float>) {
        send(.audio, UnsafeRawBufferPointer(samples))
    }

    /// Send raw 16 kHz mono Int16 LE PCM audio bytes (e.g. 10,240-byte 320 ms turn chunks).
    func sendAudioBytes(_ bytes: UnsafeRawBufferPointer) {
        send(.audio, bytes)
    }

    func sendAudioChunk(_ bytes: [UInt8]) {
        bytes.withUnsafeBytes { send(.audio, $0) }
    }

    /// 48 kHz little-endian float32 PCM of the user's just-finished turn. The
    /// kind byte tells the server to transcribe it (with parakeet, on a side
    /// thread) instead of feeding the model.
    func sendUtterance(_ samples: UnsafeBufferPointer<Float>) {
        send(.utterance, UnsafeRawBufferPointer(samples))
    }

    /// Send a bidirectional INTERRUPT (0x05) frame with optional JSON reason or empty payload.
    func sendInterrupt(reason: String? = nil) throws {
        if let reason, !reason.isEmpty {
            try sendJSON(.interrupt, ["reason": reason])
            return
        }
        [UInt8]().withUnsafeBytes { send(.interrupt, $0) }
        if !lastError.isEmpty { throw VoiceProtocolError.sendFailed }
    }

    func sendJSON(_ kind: Message, _ object: [String: Any]) throws {
        guard JSONSerialization.isValidJSONObject(object),
              let data = try? JSONSerialization.data(withJSONObject: object) else {
            throw VoiceProtocolError.invalidJSON
        }
        data.withUnsafeBytes { send(kind, $0) }
        if !lastError.isEmpty { throw VoiceProtocolError.sendFailed }
    }

    /// Dispatch incoming turn-control and interrupt events to registered callbacks.
    func dispatch(_ incoming: VoiceStreamIncoming) {
        switch incoming {
        case .interrupt(let interrupt):
            onInterrupt?(interrupt)
        case .status(let status):
            if status.turnCommit {
                onTurnCommit?(status)
            }
            if status.isInterrupted {
                onInterrupted?(status)
            }
        default:
            break
        }
    }
}

func decodeJSON(_ payload: [UInt8]) throws -> [String: Any] {
    guard let object = (try? JSONSerialization.jsonObject(with: Data(payload))) as? [String: Any] else {
        throw VoiceProtocolError.invalidJSON
    }
    return object
}

func audioTiming(_ hello: [String: Any]) throws -> (frameSamples: Int, stepMs: Double) {
    guard let samples = hello["frame_samples"] as? Int, (1...48_000).contains(samples),
          let step = hello["step_ms"] as? Double, step.isFinite, step > 0 else {
        throw VoiceProtocolError.invalidReadiness
    }
    return (samples, step)
}

/// FRAME payload: u32 index, f32 step ms, float32 PCM.
func decodeFrame(_ payload: [UInt8]) throws -> (index: Int, stepSeconds: Double, pcm: [Float]) {
    guard payload.count >= 8, payload.count.isMultiple(of: 4) else {
        throw VoiceProtocolError.invalidAudioFrame
    }
    let index = payload[0..<4].enumerated().reduce(0) { $0 | Int($1.element) << (8 * $1.offset) }
    return try payload.withUnsafeBytes { raw in
        let step = raw.loadUnaligned(fromByteOffset: 4, as: Float.self)
        guard step.isFinite, step > 0 else { throw VoiceProtocolError.invalidAudioFrame }
        let samples = UnsafeRawBufferPointer(rebasing: raw[8...])
        let pcm = Array<Float>(unsafeUninitializedCapacity: samples.count / 4) { buffer, count in
            UnsafeMutableRawBufferPointer(buffer).copyMemory(from: samples)
            count = buffer.count
        }
        return (index, Double(step) / 1000, pcm)
    }
}
