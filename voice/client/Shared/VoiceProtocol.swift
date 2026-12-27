// Shared voice-chain protocol handling for the terminal client and the
// menu-bar app's audio bridge. Both native surfaces speak the same wire
// contract; keeping handshake, status and error parsing here prevents the
// two clients from drifting apart while their UI mapping stays local.

import Foundation

struct VoiceServerFailure: LocalizedError {
    let body: [String: Any]
    let message: String

    var errorDescription: String? { message }
}

enum VoiceClientError: LocalizedError {
    case noAssets
    case closedDuringStartup
    case server(VoiceServerFailure)

    var errorDescription: String? {
        switch self {
        case .noAssets:
            return "The voice server did not start a valid session."
        case .closedDuringStartup:
            return "The voice server closed the connection during startup."
        case .server(let failure):
            return failure.message
        }
    }
}

struct VoiceInterrupt {
    let body: [String: Any]
    let rawJSON: String
    let reason: String?
}

struct VoiceStatusUpdate {
    let body: [String: Any]
    let rawJSON: String
    let stage: String?
    let state: String?
    let tool: String?
    let sourceText: String?
    let interrupted: Bool

    var effectiveStage: String? { stage ?? state }
    var done: Bool { effectiveStage == "done" }
    var turnCommit: Bool { stage == "turn_commit" || state == "turn_commit" }
    var isInterrupted: Bool {
        interrupted || stage == "interrupted" || state == "interrupted"
    }
}

enum VoiceStreamIncoming {
    case frame(index: Int, stepSeconds: Double, pcm: [Float])
    case transcript(String)
    case text(String)
    case status(VoiceStatusUpdate)
    case interrupt(VoiceInterrupt)
    case activity(body: [String: Any], rawJSON: String)
    case grant([String: Any])
    case error(body: [String: Any], message: String)
    case ignored(UInt8)
}

func decodeInterrupt(_ payload: [UInt8]) throws -> VoiceInterrupt {
    if payload.isEmpty {
        return VoiceInterrupt(body: [:], rawJSON: "", reason: nil)
    }
    let body = try decodeJSON(payload)
    return VoiceInterrupt(
        body: body,
        rawJSON: String(decoding: payload, as: UTF8.self),
        reason: body["reason"] as? String
    )
}

func voiceSessionMessage(_ body: [String: Any]) -> String {
    [body["message"] as? String ?? "Could not start a voice conversation.",
     body["hint"] as? String].compactMap { $0 }.joined(separator: "\n")
}

func voiceStartPreferences(halfDuplex: Bool, answerPreviews: Bool,
                           turnDetector: TurnDetectorMode = .dsp,
                           useAEC: Bool = false) -> [String: Any] {
    var preferences: [String: Any] = [
        "answer_sources": true,
        "answer_previews": answerPreviews,
    ]
    if halfDuplex { preferences["speak_first"] = false }
    if turnDetector != .dsp { preferences["turn_detector"] = turnDetector.rawValue }
    if useAEC { preferences["aec"] = true }
    return preferences
}

/// Resolve the active turn detector from the server's `HELLO` payload.
/// Honors server-side fallback to `"dsp"` when present, preserves `requested`
/// if an older server omits the key, and fails closed to `.dsp` on unknown values.
func effectiveTurnDetector(hello: [String: Any], requested: TurnDetectorMode) -> TurnDetectorMode {
    guard let raw = hello["turn_detector"] else { return requested }
    guard let text = raw as? String, let parsed = TurnDetectorMode.parse(text) else {
        return .dsp
    }
    return parsed
}

/// Wait for the initial ASSETS frame, send START, and return the HELLO card.
/// Grants announced before HELLO are passed to `onGrant` so both surfaces
/// expose the same power verdicts.
func voiceBegin(_ conn: Connection, preferences: [String: Any],
                onGrant: (([String: Any]) -> Void)? = nil) throws -> [String: Any] {
    guard let (kind, _) = conn.readMessage(), kind == Message.assets.rawValue else {
        throw VoiceClientError.noAssets
    }
    try conn.sendJSON(.start, preferences)
    while let (kind, payload) = conn.readMessage() {
        switch kind {
        case Message.hello.rawValue:
            return try decodeJSON(payload)
        case Message.grant.rawValue:
            onGrant?(try decodeJSON(payload))
        case Message.error.rawValue:
            let body = try decodeJSON(payload)
            throw VoiceClientError.server(VoiceServerFailure(body: body,
                                                             message: voiceSessionMessage(body)))
        default:
            continue
        }
    }
    throw VoiceClientError.closedDuringStartup
}

/// Decode one protocol message body by opcode and raw payload bytes.
func decodeVoiceIncoming(kind: UInt8, payload: [UInt8]) throws -> VoiceStreamIncoming {
    switch Message(rawValue: kind) {
    case .frame:
        let frame = try decodeFrame(payload)
        return .frame(index: frame.index, stepSeconds: frame.stepSeconds, pcm: frame.pcm)
    case .transcript:
        return .transcript(String(decoding: payload, as: UTF8.self))
    case .text:
        return .text(String(decoding: payload, as: UTF8.self))
    case .interrupt:
        return .interrupt(try decodeInterrupt(payload))
    case .status:
        let body = try decodeJSON(payload)
        let stage = body["stage"] as? String
        let state = body["state"] as? String
        return .status(VoiceStatusUpdate(
            body: body,
            rawJSON: String(decoding: payload, as: UTF8.self),
            stage: stage ?? state,
            state: state,
            tool: body["tool"] as? String,
            sourceText: body["source_text"] as? String,
            interrupted: (body["interrupted"] as? Bool) == true
        ))
    case .activity:
        let body = try decodeJSON(payload)
        return .activity(body: body, rawJSON: String(decoding: payload, as: UTF8.self))
    case .grant:
        return .grant(try decodeJSON(payload))
    case .error:
        let body = try decodeJSON(payload)
        return .error(body: body, message: voiceSessionMessage(body))
    default:
        return .ignored(kind)
    }
}

/// Read and decode one protocol frame. `nil` means the server closed the socket.
func voiceNext(_ conn: Connection) throws -> VoiceStreamIncoming? {
    guard let (kind, payload) = conn.readMessage() else { return nil }
    let incoming = try decodeVoiceIncoming(kind: kind, payload: payload)
    conn.dispatch(incoming)
    return incoming
}
