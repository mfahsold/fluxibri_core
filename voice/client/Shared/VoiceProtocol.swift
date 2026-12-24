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

struct VoiceStatusUpdate {
    let body: [String: Any]
    let rawJSON: String
    let stage: String?
    let tool: String?
    let sourceText: String?

    var done: Bool { stage == "done" }
}

enum VoiceStreamIncoming {
    case frame(index: Int, stepSeconds: Double, pcm: [Float])
    case transcript(String)
    case text(String)
    case status(VoiceStatusUpdate)
    case activity(body: [String: Any], rawJSON: String)
    case grant([String: Any])
    case error(body: [String: Any], message: String)
    case ignored(UInt8)
}

func voiceSessionMessage(_ body: [String: Any]) -> String {
    [body["message"] as? String ?? "Could not start a voice conversation.",
     body["hint"] as? String].compactMap { $0 }.joined(separator: "\n")
}

func voiceStartPreferences(halfDuplex: Bool, answerPreviews: Bool) -> [String: Any] {
    var preferences: [String: Any] = [
        "answer_sources": true,
        "answer_previews": answerPreviews,
    ]
    if halfDuplex { preferences["speak_first"] = false }
    return preferences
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

/// Read and decode one protocol frame. `nil` means the server closed the socket.
func voiceNext(_ conn: Connection) throws -> VoiceStreamIncoming? {
    guard let (kind, payload) = conn.readMessage() else { return nil }
    switch Message(rawValue: kind) {
    case .frame:
        let frame = try decodeFrame(payload)
        return .frame(index: frame.index, stepSeconds: frame.stepSeconds, pcm: frame.pcm)
    case .transcript:
        return .transcript(String(decoding: payload, as: UTF8.self))
    case .text:
        return .text(String(decoding: payload, as: UTF8.self))
    case .status:
        let body = try decodeJSON(payload)
        return .status(VoiceStatusUpdate(
            body: body,
            rawJSON: String(decoding: payload, as: UTF8.self),
            stage: body["stage"] as? String,
            tool: body["tool"] as? String,
            sourceText: body["source_text"] as? String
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
