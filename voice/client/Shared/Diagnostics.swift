// Diagnostics for the terminal audio surface.  The client used to fail in
// silence: a missing turn, a rejected socket and a dead model all looked like
// "Fluxibri Voice hört zu".  Every decision now leaves a record, and every server
// error has a stable code plus a human sentence in the terminal.

import Foundation

final class DiagnosticLog {
    let path: String
    let clientID = "c_" + UUID().uuidString.replacingOccurrences(of: "-", with: "").prefix(10)
    var serverSessionID: String? = nil
    var debugEnabled: Bool
    private let queue = DispatchQueue(label: "fluxibri.client.log")
    private var handle: FileHandle?

    init(path: String? = nil, debug: Bool? = nil) {
        let env = ProcessInfo.processInfo.environment
        self.path = path ?? env["FLUXIBRI_CLIENT_LOG"]
            ?? (NSTemporaryDirectory() as NSString).appendingPathComponent("fluxibri-voice-client.jsonl")
        self.debugEnabled = debug ?? (env["FLUXIBRI_DEBUG"] == "1")
        FileManager.default.createFile(atPath: self.path, contents: nil)
        self.handle = FileHandle(forWritingAtPath: self.path)
        self.handle?.seekToEndOfFile()
        event("client.start", ["pid": ProcessInfo.processInfo.processIdentifier,
                               "log": self.path])
    }

    deinit {
        try? handle?.close()
    }

    func event(_ name: String, _ fields: [String: Any] = [:], level: String = "INFO") {
        var row: [String: Any] = [
            "ts": ISO8601DateFormatter().string(from: Date()),
            "level": level,
            "event": name,
            "client_id": String(clientID),
        ]
        if let serverSessionID { row["session_id"] = serverSessionID }
        for (key, value) in fields { row[key] = value }
        queue.async {
            guard let handle = self.handle,
                  JSONSerialization.isValidJSONObject(row),
                  let data = try? JSONSerialization.data(withJSONObject: row,
                                                         options: [.sortedKeys]),
                  let line = String(data: data, encoding: .utf8) else {
                // Never let a diagnostic format failure kill the audio path.
                return
            }
            handle.write((line + "\n").data(using: .utf8)!)
            try? handle.synchronize()
        }
    }

    func flush() {
        queue.sync { try? handle?.synchronize() }
    }

    func debug(_ name: String, _ fields: [String: Any] = [:]) {
        guard debugEnabled else { return }
        event(name, fields, level: "DEBUG")
    }

    func warn(_ name: String, _ fields: [String: Any] = [:]) {
        event(name, fields, level: "WARN")
    }

    func error(_ name: String, code: String, message: String,
               detail: String = "", stage: String = "", retryable: Bool = false,
               hint: String = "") {
        event(name, ["code": code, "message": message, "detail": detail,
                     "stage": stage, "retryable": retryable, "hint": hint],
              level: "ERROR")
    }
}

func errorLine(_ body: [String: Any], fallback: String = "Unbekannter Serverfehler") -> String {
    let code = body["code"] as? String ?? body["reason"] as? String ?? "server_error"
    let message = body["message"] as? String ?? fallback
    return "⚠ FEHLER [\(code)]: \(message)"
}

func errorDetail(_ body: [String: Any]) -> String? {
    var parts: [String] = []
    if let detail = body["detail"] as? String, !detail.isEmpty {
        parts.append(detail)
    }
    if let hint = body["hint"] as? String, !hint.isEmpty {
        parts.append("Tip: " + hint)
    }
    return parts.isEmpty ? nil : parts.joined(separator: "\n  ")
}

let diagnostics = DiagnosticLog()

func fail(_ message: String, code: String = "client_start_failed",
         detail: String = "", hint: String = "") -> Never {
    var text = "⚠ FEHLER [\(code)]: \(message)\n"
    if !detail.isEmpty { text += "  " + detail + "\n" }
    if !hint.isEmpty { text += "  Tip: " + hint + "\n" }
    diagnostics.error("client.fatal", code: code, message: message,
                      detail: detail, stage: "client", hint: hint)
    diagnostics.event("client.end", ["exit_code": 1])
    diagnostics.flush()
    FileHandle.standardError.write(text.data(using: .utf8)!)
    exit(1)
}

/// The server sends stage codes, not sentences: clients render them in English.
func stageLine(_ body: [String: Any]) -> String {
    switch body["stage"] as? String {
    case "transcribing":
        return "Transcribing speech"
    case "thinking":
        return "Thinking"
    case "processing":
        return "Preparing an answer"
    case "writing":
        return "Writing the note"
    case "tool":
        let tool = body["tool"] as? String ?? ""
        switch tool {
        case "web_search": return "Searching the web"
        case "web_fetch": return "Reading a source"
        case "note_write": return "Saving the note"
        case "note_read": return "Reading the note"
        case "note_list": return "Listing notes"
        case "memory_save": return "Saving the memory"
        case "memory_search": return "Searching memory"
        case "current_time": return "Checking the time"
        case "power_status": return "Checking available solar power"
        case "system_status": return "Checking devices and solar power"
        case "": return "Using a tool"
        default: return "Using \(tool)"
        }
    case "speaking":
        return "Answering"
    default:
        return ""
    }
}
