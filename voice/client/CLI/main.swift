// Command-line client for Fluxibri Voice (python -m voice.fluxibri_voice).
// It is only the microphone, speaker and terminal surface; the server owns
// the ASR -> brain -> TTS chain and the power grant.

import AVFoundation
import Foundation

struct Options {
    var socket = defaultSocket
    var input: String? = nil
    var output: String? = nil
    var bufferMs = 2.0
    var marginMs = 15.0
    var seconds: Double? = nil
    var voice: String? = nil
    var listDevices = false
    var halfDuplex = true
    var guidance: Double? = nil
    var debug = ProcessInfo.processInfo.environment["FLUXIBRI_DEBUG"] == "1"
    var configError: String? = nil

    mutating func needValue(_ flag: String,
                            from args: inout IndexingIterator<ArraySlice<String>>) -> String? {
        guard let value = args.next() else {
            configError = "Dem Schalter \(flag) fehlt ein Wert."
            return nil
        }
        return value
    }

    mutating func needNumber(_ flag: String,
                             from args: inout IndexingIterator<ArraySlice<String>>) -> Double? {
        guard let raw = args.next(), let value = Double(raw) else {
            configError = "Der Wert für \(flag) muss eine Zahl sein."
            return nil
        }
        return value
    }

    static func parse() -> Options {
        var o = Options()
        var args = CommandLine.arguments.dropFirst().makeIterator()
        while let a = args.next() {
            switch a {
            case "--socket":
                if let value = o.needValue("--socket", from: &args) { o.socket = value }
            case "--input":
                if let value = o.needValue("--input", from: &args) { o.input = value }
            case "--output":
                if let value = o.needValue("--output", from: &args) { o.output = value }
            case "--buffer-ms":
                if let value = o.needNumber("--buffer-ms", from: &args) { o.bufferMs = value }
            case "--margin-ms":
                if let value = o.needNumber("--margin-ms", from: &args) { o.marginMs = value }
            case "--seconds":
                if let value = o.needNumber("--seconds", from: &args) { o.seconds = value }
            case "--voice":
                if let value = o.needValue("--voice", from: &args) { o.voice = value }
            case "--list-devices": o.listDevices = true
            case "--half-duplex": o.halfDuplex = true
            case "--full-duplex": o.halfDuplex = false
            case "--guidance":
                if let value = o.needNumber("--guidance", from: &args) { o.guidance = value }
            case "--debug": o.debug = true
            case "--help", "-h":
                print("fluxibri-voice-client [--socket PATH] [--input NAME] [--output NAME] "
                    + "[--buffer-ms 2] [--margin-ms 15] [--seconds N] [--list-devices] "
                    + "[--half-duplex|--full-duplex] [--guidance 1.5] [--debug]")
                exit(0)
            default:
                print("fluxibri-voice-client [--socket PATH] [--input NAME] [--output NAME] "
                    + "[--buffer-ms 2] [--margin-ms 15] [--seconds N] [--list-devices] "
                    + "[--half-duplex|--full-duplex] [--guidance 1.5] [--debug]")
                exit(2)
            }
        }
        return o
    }
}

/// The terminal view: what you just said (one wrapped line, prefixed ``du:``),
/// Günther's words of the current turn (wrapped, the last four lines), and one
/// status line with the microphone meter. Redrawn in place.
final class LiveView {
    private let lock = NSLock()
    private var userText = ""
    private var reply = ""
    private var audioLabel = ""
    private var meter = ""
    private var connectionError = false
    private var notice = ""
    private var stage = ""
    private var drawnLines = 0
    /// Turns already moved into the scrollback; separates them subtly.
    private var committedTurns = 0
    private var closed = false
    /// Set when the user starts a turn: the next ASR result and the next model
    /// reply replace whatever is on screen now.
    private var replaceOnNextUser = false
    private var replaceOnNextReply = false
    private let width = 76  // a fixed wrap width: no terminal size without C varargs
    /// Last lines shown for the Günther reply.
    private let replyMaxLines = 4
    /// Lines shown for ``du:``; longer transcripts are cut with ``...``.
    /// Four lines fit a normal kitchen question without hiding its ending.
    private let userMaxLines = 4
    private let userIndent = "    "
    private let replyIndent = "      "

    /// The audio thread's turn state and microphone meter.
    func setAudioStatus(label: String, meter: String, connectionError: Bool) {
        lock.lock(); defer { lock.unlock() }
        audioLabel = label
        self.meter = meter
        self.connectionError = connectionError
        draw()
    }

    /// A short-lived note such as the power grant; replaced by the next turn.
    func setNotice(_ text: String) {
        lock.lock(); defer { lock.unlock() }
        notice = text
        draw()
    }

    /// The server's progress stage, already localised by the caller.
    func setStage(_ text: String) {
        lock.lock(); defer { lock.unlock() }
        stage = text
        draw()
    }

    func append(_ text: String) {
        lock.lock(); defer { lock.unlock() }
        if replaceOnNextReply { reply = ""; replaceOnNextReply = false }
        reply += text
        if reply.count > 2000 { reply = String(reply.suffix(1000)) }
        draw()
    }

    func setUser(_ text: String) {
        lock.lock(); defer { lock.unlock() }
        if replaceOnNextUser { userText = ""; replaceOnNextUser = false }
        userText = text
        draw()
    }

    /// Write one diagnostic line without corrupting the redrawn block.
    /// A bare print() while the cursor sits inside that block makes the next
    /// redraw repeat the transcript (field log 2026-12-02: one sentence
    /// appeared three times and looked like three ASR turns).
    func log(_ text: String) {
        lock.lock(); defer { lock.unlock() }
        guard !closed else { return }
        let up = drawnLines > 0 ? "\u{1B}[\(drawnLines)A" : ""
        write(up + "\r\u{1B}[J" + text + "\n")
        drawnLines = 0
        draw()
    }

    /// A new user turn: the next ASR result and the next model reply replace
    /// what's on screen now - after the finished turn moved to scrollback.
    func expectNewTurn() {
        lock.lock(); defer { lock.unlock() }
        commit()
        replaceOnNextUser = true
        replaceOnNextReply = true
        stage = ""
        notice = ""
    }

    /// Makes the last turn permanent and puts the cursor below it.
    func finish() {
        lock.lock(); defer { lock.unlock() }
        commit()
        closed = true
        write("\n")
    }

    /// The live block is a preview; this writes the FULL question and answer
    /// into the scrollback once, then resets the block. Without it a dossier
    /// scrolls past as four redrawn lines and is gone.
    private func commit() {
        guard !closed, !userText.isEmpty || !reply.isEmpty else { return }
        var lines: [String] = []
        if !userText.isEmpty {
            let prefix = "du:" + userIndent
            let wrapped = wrap(userText, margin: prefix.count)
            lines.append(prefix + wrapped[0])
            for line in wrapped.dropFirst() { lines.append(userIndent + line) }
        }
        if reply.contains(where: { !$0.isWhitespace }) {
            let prefix = "günther:" + replyIndent
            let wrapped = wrap(reply, margin: prefix.count)
            lines.append(prefix + wrapped[0])
            for line in wrapped.dropFirst() { lines.append(replyIndent + line) }
        }
        if committedTurns > 0 {
            lines.insert("\u{1B}[2m···\u{1B}[0m", at: 0)
        }
        let up = drawnLines > 0 ? "\u{1B}[\(drawnLines)A" : ""
        write(up + "\r\u{1B}[J" + lines.joined(separator: "\n") + "\n")
        drawnLines = 0
        committedTurns += 1
        userText = ""
        reply = ""
    }

    private func draw() {
        guard !closed else { return }
        var lines: [String] = []
        if !userText.isEmpty {
            let prefix = "du:" + userIndent
            // The first line carries the prefix AND the truncation mark; wrap
            // for the longest of them or the terminal wraps it for us and the
            // redraw loses its line count (field log 2026-12-10: the first
            // reply line came back as "errolle glänzt ...").
            let wrapped = wrap(userText, margin: prefix.count + 2)
            let truncated = wrapped.count > userMaxLines
            // Long turns should show their END, not their first 72 chars:
            // that is where a clipped word or an unintended second question
            // becomes visible while Günther is still answering it.
            let shown = Array(wrapped.suffix(userMaxLines))
            lines.append(prefix + (truncated ? "… " : "") + shown[0])
            for line in shown.dropFirst() { lines.append(userIndent + line) }
        }
        if reply.contains(where: { !$0.isWhitespace }) {
            let prefix = "günther:" + replyIndent
            let wrapped = wrap(reply, margin: prefix.count)
            let shown = Array(wrapped.suffix(replyMaxLines))
            lines.append(prefix + shown[0])
            for line in shown.dropFirst() { lines.append(replyIndent + line) }
        }
        if !notice.isEmpty { lines.append(notice) }
        let headline = stage.isEmpty ? audioLabel : stage
        var statusLine = "● \(headline)"
        if !meter.isEmpty { statusLine += "   Mikrofon \(meter)" }
        if connectionError { statusLine += "   ⚠ Verbindung gestört" }
        if statusLine.count > width { statusLine = String(statusLine.prefix(width)) }
        lines.append(statusLine)
        let up = drawnLines > 0 ? "\u{1B}[\(drawnLines)A" : ""
        write(up + "\r\u{1B}[J" + lines.joined(separator: "\n"))
        drawnLines = lines.count - 1
    }

    /// Wraps `text` so each line plus its prefix stays within ``width``;
    /// ``margin`` is the longest prefix the caller prepends (first line or
    /// continuation), so no line can wrap in the terminal unseen.
    private func wrap(_ text: String, margin: Int) -> [String] {
        let limit = max(1, width - margin)
        var lines: [String] = []
        for paragraph in text.components(separatedBy: "\n") {
            var line = ""
            for ch in paragraph {
                if line.count >= limit { lines.append(line); line = "" }
                line.append(ch)
            }
            lines.append(line)
        }
        return lines
    }

    private func write(_ text: String) {
        FileHandle.standardOutput.write(text.data(using: .utf8)!)
    }
}

var options = Options.parse()
if let configError = options.configError {
    fail(configError, code: "client_bad_arguments",
         hint: "Mit --help wird die Verwendung angezeigt.")
}
diagnostics.debugEnabled = options.debug
diagnostics.event("client.options", [
    "socket": options.socket, "input": options.input ?? "default",
    "output": options.output ?? "default", "seconds": options.seconds ?? 0,
    "debug": options.debug, "half_duplex": options.halfDuplex,
])
if options.listDevices {
    for d in audioDevices() {
        print("\(d.name): \(d.inputs) in, \(d.outputs) out, \(Int(d.rate)) Hz")
    }
    exit(0)
}
guard let inDevice = findDevice(options.input, input: true) else {
    fail("Das Mikrofon ist nicht verfügbar: " + (options.input ?? "Systemeingang"),
         code: "audio_input_missing",
         hint: "Prüfe --input und die Mikrofonberechtigung in den Systemeinstellungen.")
}
guard let outDevice = findDevice(options.output, input: false) else {
    fail("Das Ausgabegerät ist nicht verfügbar: " + (options.output ?? "Systemausgang"),
         code: "audio_output_missing",
         hint: "Prüfe --output und die Lautsprecherauswahl.")
}
guard let conn = Connection(path: options.socket) else {
    fail("Der Sprachserver ist nicht erreichbar.",
         code: "server_unreachable",
         detail: "Socket: " + options.socket,
         hint: "Starte fluxibri voice neu; das Serverprotokoll zeigt den Startfehler.")
}
diagnostics.event("server.connected", ["socket": options.socket])

guard let (assetsKind, _) = conn.readMessage(), assetsKind == Message.assets.rawValue else {
    fail("Der Sprachserver hat keine gültige Sitzung eröffnet.",
         code: "protocol_no_assets",
         hint: "Client und Server gehören zum selben Checkout; starte beide neu.")
}
// The server's default card; the voice of --voice (a path the server reads).
var start: [String: Any] = [:]
if let voice = options.voice { start["reference_path"] = URL(fileURLWithPath: voice).path }
if let guidance = options.guidance { start["guidance_scale"] = guidance }
if options.halfDuplex { start["speak_first"] = false }
conn.sendJSON(.start, start)
// A wedged model worker leaves the handshake hanging with no output at all;
// say so after 45 s instead of looking dead.
let handshake = DispatchSemaphore(value: 0)
Thread.detachNewThread {
    if handshake.wait(timeout: .now() + 45) == .timedOut {
        diagnostics.error("server.handshake_timeout",
                          code: "server_handshake_timeout",
                          message: "Der Sprachserver antwortet seit 45 s nicht.",
                          stage: "server", retryable: true,
                          hint: "Prüfe das Serverprotokoll; starte fluxibri voice neu.")
        fail("Der Sprachserver antwortet seit 45 s nicht.",
             code: "server_handshake_timeout",
             hint: "Prüfe das Serverprotokoll und starte fluxibri voice neu.")
    }
}
guard var (kind, payload) = conn.readMessage() else {
    fail("Der Sprachserver hat die Verbindung während des Starts geschlossen.",
         code: "server_closed_handshake",
         hint: "Das Serverprotokoll enthält den auslösenden Fehler.")
}
handshake.signal()
// A gated server may announce the power verdict before HELLO.
while kind != Message.hello.rawValue {
    if kind == Message.grant.rawValue {
        let note = decodeJSON(payload)
        diagnostics.event("grant.received", note)
        FileHandle.standardError.write(("fluxibri: " + grantLine(note) + "\n").data(using: .utf8)!)
    } else if kind == Message.error.rawValue {
        let body = decodeJSON(payload)
        let code = body["code"] as? String ?? body["reason"] as? String ?? "server_error"
        diagnostics.error("server.error", code: code,
                          message: body["message"] as? String ?? "Serverfehler",
                          detail: body["detail"] as? String ?? "",
                          stage: body["stage"] as? String ?? "",
                          retryable: body["retryable"] as? Bool ?? false,
                          hint: body["hint"] as? String ?? "")
        var text = errorLine(body) + "\n"
        if let detail = errorDetail(body) { text += "  " + detail + "\n" }
        FileHandle.standardError.write(text.data(using: .utf8)!)
        diagnostics.event("client.end", ["exit_code": 1, "code": code])
        diagnostics.flush()
        exit(1)
    }
    guard let next = conn.readMessage() else {
        fail("Der Sprachserver hat die Verbindung während des Starts geschlossen.",
             code: "server_closed_handshake",
             hint: "Das Serverprotokoll enthält den auslösenden Fehler.")
    }
    (kind, payload) = next
}
let hello = decodeJSON(payload)
if let serverSession = hello["session_id"] as? String {
    diagnostics.serverSessionID = serverSession
}
diagnostics.event("session.ready", hello)
guard let frameSamples = hello["frame_samples"] as? Int,
      let stepMs = hello["step_ms"] as? Double else {
    fail("Der Sprachserver hat eine ungültige Bereitschaftsmeldung gesendet.",
         code: "protocol_bad_hello",
         detail: String(describing: hello),
         hint: "Client und Server gehören zum selben Checkout; starte beide neu.")
}

let audio = DuplexAudio(input: inDevice, output: outDevice, bufferMs: options.bufferMs,
                        marginMs: options.marginMs, frameSamples: frameSamples, stepMs: stepMs,
                        onAudio: { conn.sendAudio($0) })
audio.halfDuplex = options.halfDuplex

let done = DispatchSemaphore(value: 0)
let view = LiveView()
Thread.detachNewThread {
    while let (kind, payload) = conn.readMessage() {
        if kind == Message.frame.rawValue {
            let f = decodeFrame(payload)
            audio.gated = false   // the prompt is done: the model is listening
            audio.receive(index: f.index, pcm: f.pcm, step: f.stepSeconds)
        } else if kind == Message.text.rawValue, !audio.suppressesModel {
            view.append(String(decoding: payload, as: UTF8.self))
        } else if kind == Message.transcript.rawValue {
            let text = String(decoding: payload, as: UTF8.self)
            diagnostics.event("asr.transcript", ["chars": text.count, "text": text])
            view.setUser(text)
        } else if kind == Message.grant.rawValue {
            let note = decodeJSON(payload)
            diagnostics.event("grant.received", note)
            view.setNotice(grantLine(note))
        } else if kind == Message.status.rawValue {
            let body = decodeJSON(payload)
            diagnostics.event("turn.status", body)
            if body["stage"] as? String == "done" {
                view.expectNewTurn()
            } else {
                view.setStage(stageLine(body))
            }
        } else if kind == Message.error.rawValue {
            let body = decodeJSON(payload)
            let code = body["code"] as? String ?? body["reason"] as? String ?? "server_error"
            let message = body["message"] as? String ?? "Der Server meldet einen Fehler."
            diagnostics.error("server.error", code: code, message: message,
                              detail: body["detail"] as? String ?? "",
                              stage: body["stage"] as? String ?? "",
                              retryable: body["retryable"] as? Bool ?? false,
                              hint: body["hint"] as? String ?? "")
            view.setStage("")
            view.log(errorLine(body, fallback: message))
            if let detail = errorDetail(body) {
                view.log("  " + detail)
            }
            if body["reason"] as? String == "power" {
                view.setUser("Leistung: " + message)
                speakFarewell(message)
            }
            break
        } else {
            diagnostics.debug("protocol.unknown_message", ["kind": kind,
                                                            "bytes": payload.count])
        }
    }
    diagnostics.event("server.disconnected")
    done.signal()
}

/// One line for the power gate's voice verdict, shown as the status line.
func grantLine(_ note: [String: Any]) -> String {
    switch note["state"] as? String {
    case "granted":
        let minutes = max(1, ((note["seconds_left"] as? Int) ?? 0) / 60)
        return "\u{2600} fluxibri: " + String(minutes) + " min Gesprächszeit"
    case "refused", "revoked":
        return "\u{26a0} fluxibri: " + (note["reason"] as? String ?? "kein \"\u{00dc}berschuss\"")
    default:
        return "fluxibri: \(note["state"] ?? "?")"
    }
}

/// The server sends stage codes, not sentences: the client owns the German.
func stageLine(_ body: [String: Any]) -> String {
    switch body["stage"] as? String {
    case "transcribing":
        return "Günther erkennt die Sprache"
    case "thinking":
        return "Günther denkt nach"
    case "processing":
        return "Günther verarbeitet das Werkzeugergebnis"
    case "tool":
        let tool = body["tool"] as? String ?? ""
        switch tool {
        case "web_search": return "Günther sucht im Netz"
        case "web_fetch": return "Günther liest eine Quelle"
        case "note_write": return "Günther speichert die Notiz"
        case "note_read": return "Günther liest die Notiz"
        case "note_list": return "Günther schaut in die Notizen"
        case "memory_save": return "Günther merkt sich das"
        case "memory_search": return "Günther sucht im Gedächtnis"
        case "current_time": return "Günther schaut auf die Uhr"
        case "power_status": return "Günther prüft den Stromüberschuss"
        case "": return "Günther nutzt ein Werkzeug"
        default: return "Günther nutzt \(tool)"
        }
    case "speaking":
        return "Günther antwortet"
    default:
        return ""
    }
}

/// An audible end, whenever the power gate revokes the session mid
/// conversation: the client already displays the text; now it says it.
func speakFarewell(_ text: String) {
    let synthesizer = AVSpeechSynthesizer()
    let finished = DispatchSemaphore(value: 0)
    final class Delegate: NSObject, AVSpeechSynthesizerDelegate {
        let finished: DispatchSemaphore
        init(_ finished: DispatchSemaphore) { self.finished = finished }
        func speechSynthesizer(_ s: AVSpeechSynthesizer, didFinish u: AVSpeechUtterance) {
            finished.signal()
        }
        func speechSynthesizer(_ s: AVSpeechSynthesizer, didCancel u: AVSpeechUtterance) {
            finished.signal()
        }
    }
    let delegate = Delegate(finished)
    synthesizer.delegate = delegate
    let utterance = AVSpeechUtterance(string: text)
    utterance.voice = AVSpeechSynthesisVoice(language: "de-DE")
    synthesizer.speak(utterance)
    withExtendedLifetime(delegate) { _ = finished.wait(timeout: .now() + 8) }
}
// ASR is off the audio thread: pull each finished user turn from DuplexAudio
// and send it to the server as a single 0x04 message. Stops when done fires.
Thread.detachNewThread {
    while done.wait(timeout: .now() + 0.05) == .timedOut {
        while let (_, pcm) = audio.takePendingUserUtterance() {
            let seconds = Double(pcm.count) / 48_000
            diagnostics.event("audio.utterance_captured", [
                "seconds": seconds, "samples": pcm.count,
                "level": audio.inputLevel,
            ])
            if options.debug {
                view.log(String(format: "utterance: %.2f s captured, sending to ASR", seconds))
            }
            pcm.withUnsafeBufferPointer { conn.sendUtterance($0) }
            if !conn.lastError.isEmpty {
                view.log("⚠ FEHLER [socket_write_failed]: " + conn.lastError)
            }
        }
    }
}

do {
    try audio.start()
    diagnostics.event("audio.started", [
        "input": inDevice.name, "output": outDevice.name,
        "input_rate": inDevice.rate, "output_rate": outDevice.rate,
        "buffer_ms": options.bufferMs, "half_duplex": options.halfDuplex,
    ])
} catch {
    fail("Das Audiogerät konnte nicht gestartet werden.",
         code: "audio_start_failed", detail: String(describing: error),
         hint: "Prüfe Mikrofonberechtigung, Eingabegerät und ob eine andere App es blockiert.")
}
// The household reads two lines about its devices; the timing numbers are
// for whoever debugs the audio path and appear only with --debug.
var greeting = """
    Mikrofon: \(inDevice.name)
    Ausgabe:  \(outDevice.name)
    """
if options.debug {
    greeting += String(format: """
        | Puffer: %.1f/%.1f ms | Gerätelatenz: %d/%d ms | Takt: %.0f ms | Vorlauf: %.0f ms | Reserve: %.0f ms

        """, audio.inputBufferMs, audio.outputBufferMs, Int(audio.inLatency * 1000),
        Int(audio.outLatency * 1000), stepMs, audio.lead * 1000, audio.marginMs)
} else {
    greeting += "\n"
}
greeting += """
    Modus: \(options.halfDuplex ? "abwechselnd — du sprichst zuerst, Günther antwortet" : "gleichzeitig — Günther und du"). Jetzt sprechen (q, Esc oder Ctrl+C beendet).

    """
FileHandle.standardError.write(greeting.data(using: .utf8)!)
// Status: what the client is doing with the audio right now, redrawn 7 times a second.
Thread.detachNewThread {
    var previous = DuplexAudio.TurnState.listening
    var waitingSince = Date()
    var lastReportedConnectionError = ""
    while true {
        let meterLength = min(10, Int(audio.inputLevel * 100))
        let meter = "[" + String(repeating: "#", count: meterLength)
            + String(repeating: "-", count: 10 - meterLength) + "]"
        let turn = audio.turn
        if turn == .user && previous != .user {
            view.expectNewTurn()
            // Evidence over guesswork when debugging: every turn open shows
            // its numbers, so "noise opened a turn" or "my voice did not" is
            // visible. The household default keeps the terminal quiet.
            if options.debug {
                let snapshot = audio.triggerSnapshot
                view.log("trigger: " + snapshot)
                diagnostics.debug("audio.turn_opened", ["trigger": snapshot,
                                                        "level": audio.inputLevel])
            }
        }
        if turn == .waiting && previous != .waiting {
            waitingSince = Date()
        }
        previous = turn
        var label: String
        if !options.halfDuplex {
            label = "gleichzeitig: Günther und du"
        } else {
            switch turn {
            case .listening: label = "bereit: sprich, Günther hört zu"
            case .user: label = "du sprichst"
            case .waiting:
                // After an idle pause the first answer can take tens of
                // seconds (measured 15-45 s on the MLX host); say so instead
                // of looking dead.
                label = Date().timeIntervalSince(waitingSince) >= 3
                    ? "Günther wacht auf … die erste Antwort nach einer Pause dauert manchmal"
                    : "du bist still, Günther antwortet"
            case .model: label = "Günther spricht (Mikrofon stumm)"
            }
        }
        if !conn.lastError.isEmpty && conn.lastError != lastReportedConnectionError {
            lastReportedConnectionError = conn.lastError
            diagnostics.error("connection.status", code: "socket_error",
                              message: "Die Verbindung zum Sprachserver ist gestört.",
                              detail: conn.lastError, stage: "connection",
                              retryable: true)
        }
        view.setAudioStatus(label: label, meter: meter,
                            connectionError: !conn.lastError.isEmpty)
        Thread.sleep(forTimeInterval: 0.15)
    }
}
signal(SIGINT) { _ in done.signal() }

// A second way out that does not depend on the terminal's signal: q, Esc
// (a lone one; arrow keys share the prefix) or Ctrl+D. Raw mode only turns
// off line buffering and echo - ISIG stays, so Ctrl+C keeps working.
var quitTermios: termios?
func startQuitWatcher() {
    guard isatty(STDIN_FILENO) != 0, quitTermios == nil else { return }
    var old = termios()
    guard tcgetattr(STDIN_FILENO, &old) == 0 else { return }
    var raw = old
    raw.c_lflag &= ~tcflag_t(ICANON | ECHO)
    withUnsafeMutablePointer(to: &raw.c_cc) {
        $0.withMemoryRebound(to: cc_t.self, capacity: Int(NCCS)) {
            $0[Int(VMIN)] = 1
            $0[Int(VTIME)] = 0
        }
    }
    guard tcsetattr(STDIN_FILENO, TCSANOW, &raw) == 0 else { return }
    quitTermios = old
    Thread.detachNewThread {
        while true {
            var byte: UInt8 = 0
            let count = read(STDIN_FILENO, &byte, 1)
            if count <= 0 || byte == UInt8(ascii: "q") || byte == UInt8(ascii: "Q")
                || byte == 0x04 {
                done.signal()
                return
            }
            if byte == 0x1B {
                var pending = pollfd(fd: STDIN_FILENO, events: Int16(POLLIN), revents: 0)
                if poll(&pending, 1, 30) == 0 {   // a lone Esc, not an arrow key
                    done.signal()
                    return
                }
            }
        }
    }
}
func restoreQuitWatcher() {
    guard var old = quitTermios else { return }
    quitTermios = nil
    tcsetattr(STDIN_FILENO, TCSANOW, &old)
}
startQuitWatcher()
_ = done.wait(timeout: options.seconds.map { .now() + $0 } ?? .distantFuture)
restoreQuitWatcher()
let r = audio.report()  // before stopping: once the input stops, no more frames come
audio.stop()
conn.close()
view.finish()
if !conn.lastError.isEmpty {
    diagnostics.event("client.end", [
        "socket_error": conn.lastError, "frames": r.frames,
        "underruns": r.underruns, "latency_p50_ms": r.p50 * 1000,
        "latency_p95_ms": r.p95 * 1000, "latency_max_ms": r.maximum * 1000,
    ])
    FileHandle.standardError.write(("fluxibri: Verbindung beendet: " + conn.lastError + "\n").data(using: .utf8)!)
} else {
    diagnostics.event("client.end", [
        "frames": r.frames, "underruns": r.underruns,
        "latency_p50_ms": r.p50 * 1000, "latency_p95_ms": r.p95 * 1000,
        "latency_max_ms": r.maximum * 1000,
    ])
}

if r.frames > 0 && options.debug {
    print(String(format: "\n[latency] %d frames: user frame end (ADC) -> model reply (DAC) p50 %.0f ms, p95 %.0f ms, min %.0f ms, max %.0f ms | underruns %d, caught up %.0f ms",
                 r.frames, r.p50 * 1000, r.p95 * 1000, r.minimum * 1000, r.maximum * 1000,
                 r.underruns, r.caughtUpMs))
    print("[latency] p50 parts: " + r.parts.map { String(format: "%@ %.1f ms", $0.0, $0.1 * 1000) }
        .joined(separator: ", "))
}
