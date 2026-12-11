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

/// The last four lines from each speaker and a status line with the microphone
/// meter, redrawn in place until the turn moves into the scrollback.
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
    private let previewLines = 4
    private let userPrefix = "du: "
    private let replyPrefix = "günther: "
    private let displayLocale = newlocale(LC_CTYPE_MASK, "en_US.UTF-8", nil)

    deinit {
        if let displayLocale { freelocale(displayLocale) }
    }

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
    func log(_ text: String, afterTurn: Bool = false) {
        lock.lock(); defer { lock.unlock() }
        guard !closed else { return }
        if afterTurn {
            commit()
            stage = ""
        }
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
        let width = terminalWidth()
        var lines = speakerLines(userText, prefix: userPrefix, width: width)
        lines += speakerLines(reply, prefix: replyPrefix, width: width)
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
        let width = terminalWidth()
        var lines = speakerLines(userText, prefix: userPrefix, width: width, preview: true)
        lines += speakerLines(reply, prefix: replyPrefix, width: width, preview: true)
        if !notice.isEmpty { lines += wrap(notice, width: width) }
        let headline = stage.isEmpty ? audioLabel : stage
        var statusLine = "● \(headline)"
        if !meter.isEmpty { statusLine += "   Mikrofon \(meter)" }
        if connectionError { statusLine += "   ⚠ Verbindung gestört" }
        lines.append(wrap(statusLine, width: width)[0])
        let up = drawnLines > 0 ? "\u{1B}[\(drawnLines)A" : ""
        write(up + "\r\u{1B}[J" + lines.joined(separator: "\n"))
        drawnLines = lines.count - 1
    }

    private func terminalWidth() -> Int {
        var size = winsize()
        if ioctl(STDOUT_FILENO, TIOCGWINSZ, &size) == 0, size.ws_col > 1 {
            // Leave a column for the cursor to avoid implicit terminal wrapping.
            return min(76, Int(size.ws_col) - 1)
        }
        return 76
    }

    private func speakerLines(_ text: String, prefix: String, width: Int,
                              preview: Bool = false) -> [String] {
        guard text.contains(where: { !$0.isWhitespace }) else { return [] }
        let indent = String(repeating: " ", count: prefix.count)
        let marker = "… "
        let wrapped = wrap(text, width: width - prefix.count - (preview ? marker.count : 0))
        let shown = wrapped.suffix(preview ? previewLines : wrapped.count)
        let first = prefix + (wrapped.count > shown.count ? marker : "") + shown[shown.startIndex]
        return [first] + shown.dropFirst().map { indent + $0 }
    }

    private func wrap(_ text: String, width: Int) -> [String] {
        let previousLocale = uselocale(displayLocale)
        defer { uselocale(previousLocale) }
        let limit = max(1, width)
        var lines: [String] = []
        let paragraphs = text.replacingOccurrences(of: "\t", with: " ")
            .split(omittingEmptySubsequences: false, whereSeparator: \.isNewline)
        for paragraph in paragraphs {
            var remaining = paragraph.drop(while: \.isWhitespace)
            repeat {
                var end = remaining.startIndex
                var lastSpace: String.Index?
                var columns = 0
                while end < remaining.endIndex {
                    let character = remaining[end]
                    let cells = columnWidth(character)
                    if character.isWhitespace { lastSpace = end }
                    if columns + cells > limit, end != remaining.startIndex { break }
                    columns += cells
                    remaining.formIndex(after: &end)
                }
                if end < remaining.endIndex, let lastSpace { end = lastSpace }
                lines.append(remaining[..<end].trimmingCharacters(in: .whitespaces))
                remaining = remaining[end...].drop(while: \.isWhitespace)
            } while !remaining.isEmpty
        }
        return lines
    }

    private func columnWidth(_ character: Character) -> Int {
        let scalars = character.unicodeScalars
        if scalars.contains("\u{FE0F}") || scalars.first?.properties.isEmojiPresentation == true {
            return 2
        }
        return scalars.reduce(1) { max($0, Int(wcwidth(wchar_t($1.value)))) }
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
        FileHandle.standardError.write((grantLine(note) + "\n").data(using: .utf8)!)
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

final class SessionExit {
    private let lock = NSLock()
    private let ready = DispatchSemaphore(value: 0)
    private var requested: String?

    var reason: String? {
        lock.lock(); defer { lock.unlock() }
        return requested
    }

    func request(_ reason: String) {
        lock.lock(); defer { lock.unlock() }
        guard requested == nil else { return }
        requested = reason
        ready.signal()
    }

    func wait(seconds: Double?) -> String {
        if ready.wait(timeout: seconds.map({ .now() + $0 }) ?? .distantFuture) == .timedOut {
            request("time_limit")
        }
        return reason ?? "time_limit"
    }
}

let ending = SessionExit()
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
                audio.finishReply()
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
            let headline = errorLine(body, fallback: message)
            let detail = errorDetail(body).map { "\n  " + $0 } ?? ""
            view.log(headline + detail, afterTurn: true)
            if body["reason"] as? String == "power" {
                view.setUser("Leistung: " + message)
                speakFarewell(message)
                ending.request("power")
                return
            }
        } else {
            diagnostics.debug("protocol.unknown_message", ["kind": kind,
                                                            "bytes": payload.count])
        }
    }
    ending.request(conn.lastError.isEmpty ? "server_closed" : "socket_error")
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
        return "Günther arbeitet an der Antwort"
    case "writing":
        return "Günther schreibt die Notiz"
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
// and send it to the server as a single 0x04 message.
Thread.detachNewThread {
    while ending.reason == nil {
        while ending.reason == nil, let (_, pcm) = audio.takePendingUserUtterance() {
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
                ending.request("socket_error")
            }
        }
        Thread.sleep(forTimeInterval: 0.05)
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
    while ending.reason == nil {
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
            case .listening:
                label = audio.awaitingReply ? "Günther bearbeitet deine Anfrage"
                    : "bereit: sprich, Günther hört zu"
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
signal(SIGINT, SIG_IGN)
let interrupt = DispatchSource.makeSignalSource(signal: SIGINT, queue: .global())
interrupt.setEventHandler { ending.request("interrupt") }
interrupt.resume()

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
            if count < 0 && errno == EINTR { continue }
            if count <= 0 || byte == 0x04 {
                ending.request("terminal_closed")
                return
            }
            if byte == UInt8(ascii: "q") || byte == UInt8(ascii: "Q") {
                ending.request("quit_key")
                return
            }
            if byte == 0x1B {
                var pending = pollfd(fd: STDIN_FILENO, events: Int16(POLLIN), revents: 0)
                if poll(&pending, 1, 30) == 0 {   // a lone Esc, not an arrow key
                    ending.request("escape_key")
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
let exitReason = ending.wait(seconds: options.seconds)
restoreQuitWatcher()
conn.close()  // unblock in-flight I/O before stopping audio callbacks
let r = audio.report()  // before stopping: once the input stops, no more frames come
audio.stop()
view.finish()
var endFields: [String: Any] = [
    "reason": exitReason, "reply_pending": audio.awaitingReply,
    "frames": r.frames, "frames_received": r.receivedFrames, "frames_played": r.playedFrames,
    "underruns": r.underruns, "latency_p50_ms": r.p50 * 1000,
    "latency_p95_ms": r.p95 * 1000, "latency_max_ms": r.maximum * 1000,
]
if !conn.lastError.isEmpty { endFields["socket_error"] = conn.lastError }
diagnostics.event("client.end", endFields)
diagnostics.flush()
let connectionLost = exitReason == "server_closed" || exitReason == "socket_error"
if connectionLost {
    let message = "Fluxibri Voice: Die Verbindung zum Sprachserver wurde unterbrochen.\n"
    FileHandle.standardError.write(Data(message.utf8))
}

if r.frames > 0 && options.debug {
    print(String(format: "\n[latency] %d frames: user frame end (ADC) -> model reply (DAC) p50 %.0f ms, p95 %.0f ms, min %.0f ms, max %.0f ms | underruns %d, caught up %.0f ms",
                 r.frames, r.p50 * 1000, r.p95 * 1000, r.minimum * 1000, r.maximum * 1000,
                 r.underruns, r.caughtUpMs))
    print("[latency] p50 parts: " + r.parts.map { String(format: "%@ %.1f ms", $0.0, $0.1 * 1000) }
        .joined(separator: ", "))
}
if connectionLost || exitReason == "power" { exit(1) }
if exitReason == "interrupt" { exit(130) }
