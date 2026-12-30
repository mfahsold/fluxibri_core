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
    var turnDetector: TurnDetectorMode = .dsp
    var useAEC = false
    var guidance: Double? = nil
    var debug = ProcessInfo.processInfo.environment["FLUXIBRI_DEBUG"] == "1"
    var configError: String? = nil

    mutating func needValue(_ flag: String,
                            from args: inout IndexingIterator<ArraySlice<String>>) -> String? {
        guard let value = args.next() else {
            configError = "Missing value for \(flag)."
            return nil
        }
        return value
    }

    mutating func needNumber(_ flag: String,
                             from args: inout IndexingIterator<ArraySlice<String>>) -> Double? {
        guard let raw = args.next(), let value = Double(raw) else {
            configError = "The value for \(flag) must be a number."
            return nil
        }
        return value
    }

    static func parse() -> Options {
        var o = Options()
        var cliTurnDetector: String? = nil
        var cliAEC: Bool? = nil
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
            case "--turn-detector":
                if let value = o.needValue("--turn-detector", from: &args) { cliTurnDetector = value }
            case "--aec": cliAEC = true
            case "--no-aec": cliAEC = false
            case "--guidance":
                if let value = o.needNumber("--guidance", from: &args) { o.guidance = value }
            case "--debug": o.debug = true
            case "--help", "-h":
                print("fluxibri-voice-client [--socket PATH] [--input NAME] [--output NAME] "
                    + "[--buffer-ms 2] [--margin-ms 15] [--seconds N] [--list-devices] "
                    + "[--half-duplex|--full-duplex] [--turn-detector dsp|smart_turn_v3|atd_nano] "
                    + "[--aec] [--guidance 1.5] [--debug]")
                exit(0)
            default:
                print("fluxibri-voice-client [--socket PATH] [--input NAME] [--output NAME] "
                    + "[--buffer-ms 2] [--margin-ms 15] [--seconds N] [--list-devices] "
                    + "[--half-duplex|--full-duplex] [--turn-detector dsp|smart_turn_v3|atd_nano] "
                    + "[--aec] [--guidance 1.5] [--debug]")
                exit(2)
            }
        }
        if o.configError == nil {
            let voiceOverride: [String: Any]? = cliTurnDetector.map { ["turn_detector": $0] }
            let audioOverride: [String: Any]? = cliAEC.map { ["aec": $0] }
            do {
                let resolved = try TurnAudioConfig.resolve(
                    voiceProfile: voiceOverride,
                    audioProfile: audioOverride
                )
                o.turnDetector = resolved.turnDetector
                o.useAEC = resolved.useAEC
            } catch {
                o.configError = String(describing: error)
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
    private var muted = false
    private var connectionError = false
    private var notice = ""
    private var stage = ""
    private var speechVoice: SpeechVoice?
    private var asrSummary = ""
    private var routeSummary = ""
    private var ttsSummary = ""
    private var clusterSummary = ""
    private var drawnLines = 0
    /// Turns already moved into the scrollback; separates them subtly.
    private var committedTurns = 0
    private var closed = false
    /// Set when the user starts a turn: the next ASR result and the next model
    /// reply replace whatever is on screen now.
    private var replaceOnNextUser = false
    private var replaceOnNextReply = false
    private let previewLines = 4
    private let userPrefix = "you: "
    private let replyPrefix = "Fluxibri: "
    private let displayLocale = newlocale(LC_CTYPE_MASK, "en_US.UTF-8", nil)

    deinit {
        if let displayLocale { freelocale(displayLocale) }
    }

    /// The audio thread's turn state and microphone meter.
    func setAudioStatus(label: String, meter: String, muted: Bool, connectionError: Bool) {
        lock.lock(); defer { lock.unlock() }
        audioLabel = label
        self.meter = meter
        self.muted = muted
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

    func setSpeechVoice(_ voice: SpeechVoice) {
        lock.lock(); defer { lock.unlock() }
        guard speechVoice != voice else { return }
        speechVoice = voice
        draw()
    }

    /// Structured ACTIVITY (0x19) telemetry: cluster summary, ASR, Brain route, TTS, stage & findings.
    func applyActivity(_ body: [String: Any]) {
        lock.lock(); defer { lock.unlock() }
        let kind = (body["kind"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        var changed = false
        switch kind {
        case "cluster":
            let online = (body["online"] as? Int) ?? 0
            let busy = (body["busy"] as? Int) ?? 0
            let standby = (body["standby"] as? Int) ?? 0
            let offline = (body["offline"] as? Int) ?? 0
            let inflight = (body["inflight"] as? Int) ?? 0
            let active = max(inflight, busy)
            let next: String
            if active > 0 && online > 0 {
                next = "\(active) active · \(online) online"
            } else if active > 0 {
                next = "\(active) active"
            } else if online > 0 && standby > 0 {
                next = "\(online) online, \(standby) standby"
            } else if online > 0 {
                next = "\(online) online"
            } else if standby > 0 {
                next = "\(standby) standby"
            } else if offline > 0 {
                next = "\(offline) offline"
            } else {
                next = ""
            }
            if clusterSummary != next {
                clusterSummary = next
                changed = true
            }
        case "asr":
            let mode = (body["mode"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let backend = (body["backend"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let model = (body["model"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let fallback = (body["fallback"] as? Bool) == true
            let detail: String
            if !model.isEmpty {
                if fallback {
                    detail = "\(model), fallback"
                } else if !mode.isEmpty && mode != model {
                    detail = "\(mode) · \(model)"
                } else {
                    detail = model
                }
            } else if !backend.isEmpty {
                detail = fallback ? "\(backend), fallback" : backend
            } else if !mode.isEmpty {
                detail = fallback ? "\(mode), fallback" : mode
            } else {
                detail = fallback ? "fallback" : ""
            }
            let next = detail.isEmpty ? "" : "Ear: \(detail)"
            if asrSummary != next {
                asrSummary = next
                changed = true
            }
        case "route":
            let channel = (body["channel"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let model = (body["model"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let phase = (body["phase"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let warm = body["warm"] as? Bool
            let loc: String
            if !channel.isEmpty && channel != "default" && !model.isEmpty {
                loc = "\(channel)/\(model)"
            } else if !model.isEmpty {
                loc = model
            } else if !channel.isEmpty && channel != "default" {
                loc = channel
            } else {
                loc = ""
            }
            let state: String
            if phase == "waking" {
                state = "waking"
            } else if warm == false {
                state = "cold"
            } else if warm == true {
                state = "warm"
            } else {
                state = ""
            }
            let next: String
            if !loc.isEmpty && !state.isEmpty {
                next = "Brain: \(loc) (\(state))"
            } else if !loc.isEmpty {
                next = "Brain: \(loc)"
            } else if !state.isEmpty {
                next = "Brain: \(state)"
            } else {
                next = ""
            }
            if routeSummary != next {
                routeSummary = next
                changed = true
            }
        case "tts":
            let tier = (body["tier"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let model = (body["model"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let fallback = (body["fallback"] as? Bool) == true
            var base: String
            if !tier.isEmpty && !model.isEmpty {
                base = "\(tier) · \(model)"
            } else if !model.isEmpty {
                base = model
            } else {
                base = tier
            }
            if fallback {
                base = base.isEmpty ? "fallback" : "\(base), fallback"
            }
            let next = base.isEmpty ? "" : "Mouth: \(base)"
            if ttsSummary != next {
                ttsSummary = next
                changed = true
            }
        case "stage":
            let stageCode = (body["stage"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let detail = (body["detail"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            if stageCode == "waking" {
                let next = detail.isEmpty ? "Waking worker…" : detail
                if stage != next {
                    stage = next
                    changed = true
                }
            } else if !detail.isEmpty && notice != detail {
                notice = detail
                changed = true
            }
        default:
            break
        }
        let finding = [body["text"], body["finding"], body["summary"]]
            .compactMap { ($0 as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) }
            .first { !$0.isEmpty }
        if let finding, notice != finding {
            notice = finding
            changed = true
        }
        if changed { draw() }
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
    func expectNewTurn(sources: String = "") {
        lock.lock(); defer { lock.unlock() }
        commit()
        if !sources.isEmpty { write(sources + "\n") }
        replaceOnNextUser = true
        replaceOnNextReply = true
        stage = ""
        notice = ""
        asrSummary = ""
        routeSummary = ""
        ttsSummary = ""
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
        if muted {
            if headline != "Microphone muted" { statusLine += "   Microphone muted" }
        } else if !meter.isEmpty {
            statusLine += "   Microphone \(meter)"
        }
        if connectionError { statusLine += "   ⚠ Connection lost" }
        lines += statusLines(statusLine, width: width)
        let telemetryParts = [asrSummary, routeSummary, ttsSummary, clusterSummary].filter { !$0.isEmpty }
        if !telemetryParts.isEmpty {
            let telemetryLine = telemetryParts.joined(separator: " · ")
            lines += wrap(telemetryLine, width: width).map { "\u{1B}[2m\($0)\u{1B}[0m" }
        }
        let up = drawnLines > 0 ? "\u{1B}[\(drawnLines)A" : ""
        write(up + "\r\u{1B}[J" + lines.joined(separator: "\n"))
        drawnLines = lines.count - 1
    }

    private func statusLines(_ text: String, width: Int) -> [String] {
        guard let speechVoice else { return wrap(text, width: width) }
        let compact = text + "   " + speechVoice.label
        let detailed = compact + " · " + speechVoice.model
        if wrap(detailed, width: width).count == 1 { return [detailed] }
        if wrap(compact, width: width).count == 1 { return [compact] }
        return wrap(text, width: width) + wrap(speechVoice.label, width: width)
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

struct SpeechVoice: Equatable {
    let label: String
    let model: String

    init?(status: [String: Any]) {
        guard let voice = status["tts_voice"] as? [String: Any],
              let name = voice["model"] as? String else { return nil }
        let model = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !model.isEmpty, model.utf8.count <= 80,
              model.rangeOfCharacter(from: .controlCharacters) == nil else { return nil }
        switch voice["tier"] as? String {
        case "economy": label = "Economy voice"
        case "quality": label = "Quality voice"
        case "standard": label = "Standard voice"
        default: return nil
        }
        self.model = model
    }
}

var options = Options.parse()
if let configError = options.configError {
    fail(configError, code: "client_bad_arguments",
         hint: "Use --help to see available options.")
}
diagnostics.debugEnabled = options.debug
diagnostics.event("client.options", [
    "socket": options.socket, "input": options.input ?? "default",
    "output": options.output ?? "default", "seconds": options.seconds ?? 0,
    "debug": options.debug, "half_duplex": options.halfDuplex,
    "turn_detector": options.turnDetector.rawValue, "aec": options.useAEC,
])
if options.listDevices {
    for d in audioDevices() {
        print("\(d.name): \(d.inputs) in, \(d.outputs) out, \(Int(d.rate)) Hz")
    }
    exit(0)
}
guard let inDevice = findDevice(options.input, input: true) else {
    fail("Microphone unavailable: " + (options.input ?? "Default input"),
         code: "audio_input_missing",
         hint: "Check --input and microphone access in System Settings.")
}
guard let outDevice = findDevice(options.output, input: false) else {
    fail("Audio output unavailable: " + (options.output ?? "Default output"),
         code: "audio_output_missing",
         hint: "Check --output and the selected speaker.")
}
guard let conn = Connection(path: options.socket) else {
    fail("The voice server is unreachable.",
         code: "server_unreachable",
         detail: "Socket: " + options.socket,
         hint: "Restart 'fluxibri voice' and check the server log for startup errors.")
}
diagnostics.event("server.connected", ["socket": options.socket])

let handshake = DispatchSemaphore(value: 0)
Thread.detachNewThread {
    if handshake.wait(timeout: .now() + 45) == .timedOut {
        diagnostics.error("server.handshake_timeout",
                          code: "server_handshake_timeout",
                          message: "The voice server did not respond for 45 seconds.",
                          stage: "server", retryable: true,
                          hint: "Check the server log and restart 'fluxibri voice'.")
        fail("The voice server did not respond for 45 seconds.",
             code: "server_handshake_timeout",
             hint: "Check the server log and restart 'fluxibri voice'.")
    }
}
var preferences = voiceStartPreferences(halfDuplex: options.halfDuplex,
                                        answerPreviews: false,
                                        turnDetector: options.turnDetector,
                                        useAEC: options.useAEC)
if let voice = options.voice { preferences["reference_path"] = URL(fileURLWithPath: voice).path }
if let guidance = options.guidance { preferences["guidance_scale"] = guidance }
let hello: [String: Any]
do {
    hello = try voiceBegin(conn, preferences: preferences) { note in
        diagnostics.event("grant.received", note)
        FileHandle.standardError.write((grantLine(note) + "\n").data(using: .utf8)!)
    }
} catch let error as VoiceClientError {
    switch error {
    case .noAssets:
        fail("The voice server did not start a valid session.",
             code: "protocol_no_assets",
             hint: "Restart the client and server from the same checkout.")
    case .closedDuringStartup:
        fail("The voice server closed the connection during startup.",
             code: "server_closed_handshake",
             hint: "Check the server log for the startup error.")
    case .server(let failure):
        let body = failure.body
        let code = body["code"] as? String ?? body["reason"] as? String ?? "server_error"
        diagnostics.error("server.error", code: code,
                          message: body["message"] as? String ?? "Server error",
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
} catch {
    fail(error.localizedDescription, code: "protocol_start_failed", detail: conn.lastError)
}
handshake.signal()
if let serverSession = hello["session_id"] as? String {
    diagnostics.serverSessionID = serverSession
}
diagnostics.event("session.ready", hello)
let timing: (frameSamples: Int, stepMs: Double)
do {
    timing = try audioTiming(hello)
} catch {
    fail(error.localizedDescription,
         code: "protocol_bad_hello",
         hint: "Restart the client and server from the same checkout.")
}

let activeTurnDetector = effectiveTurnDetector(hello: hello, requested: options.turnDetector)
if activeTurnDetector != options.turnDetector {
    diagnostics.warn("turn.detector_fallback", [
        "requested": options.turnDetector.rawValue,
        "active": activeTurnDetector.rawValue,
    ])
}

// Both audio callbacks enqueue into `Connection`'s bounded non-blocking ring
// buffer drained by its serial background writer so Core Audio's RT thread
// never blocks on POSIX socket I/O.
let audio = DuplexAudio(input: inDevice, output: outDevice, bufferMs: options.bufferMs,
                        marginMs: options.marginMs, frameSamples: timing.frameSamples,
                        stepMs: timing.stepMs,
                        onAudio: { conn.sendAudio($0) })
audio.halfDuplex = options.halfDuplex
audio.turnDetector = activeTurnDetector
audio.useAEC = options.useAEC
audio.onTurnChunk = activeTurnDetector.streamsTurnChunks ? { conn.sendAudioChunk($0) } : nil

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
conn.onInterrupt = { interrupt in
    audio.handleInterrupt(reason: interrupt.reason)
    diagnostics.event("turn.interrupted", ["reason": interrupt.reason ?? "interrupt"])
    if options.debug {
        view.log("barge-in: interrupted (\(interrupt.reason ?? "interrupt"))")
    }
    view.expectNewTurn()
}
conn.onTurnCommit = { status in
    audio.handleTurnCommit()
    diagnostics.event("turn.commit", status.body.filter { $0.key != "source_text" })
    view.setStage("Transcribing speech")
}
conn.onInterrupted = { status in
    audio.handleInterrupt(reason: status.body["reason"] as? String ?? "interrupted")
}
func readVoiceUpdates() throws {
    while let incoming = try voiceNext(conn) {
        switch incoming {
        case .frame(let index, let stepSeconds, let pcm):
            audio.gated = false   // the prompt is done: the model is listening
            audio.receive(index: index, pcm: pcm, step: stepSeconds)
        case .text(let text):
            if !audio.suppressesModel { view.append(text) }
        case .transcript(let text):
            diagnostics.event("asr.transcript", ["chars": text.count, "text": text])
            view.setUser(text)
        case .grant(let note):
            diagnostics.event("grant.received", note)
            view.setNotice(grantLine(note))
        case .activity(let body, _):
            diagnostics.event("turn.activity", body)
            view.applyActivity(body)
        case .interrupt:
            break  // handled via conn.onInterrupt
        case .status(let status):
            diagnostics.event("turn.status", status.body.filter { $0.key != "source_text" })
            if let voice = SpeechVoice(status: status.body) { view.setSpeechVoice(voice) }
            if status.turnCommit {
                break  // handled via conn.onTurnCommit
            } else if status.done {
                audio.finishReply()
                view.expectNewTurn(sources: status.sourceText ?? "")
            } else {
                view.setStage(stageLine(status.body))
            }
        case .error(let body, let message):
            let code = body["code"] as? String ?? body["reason"] as? String ?? "server_error"
            diagnostics.error("server.error", code: code, message: message,
                              detail: body["detail"] as? String ?? "",
                              stage: body["stage"] as? String ?? "",
                              retryable: body["retryable"] as? Bool ?? false,
                              hint: body["hint"] as? String ?? "")
            let headline = errorLine(body, fallback: message)
            let detail = errorDetail(body).map { "\n  " + $0 } ?? ""
            view.log(headline + detail, afterTurn: true)
            if body["reason"] as? String == "power" {
                view.setUser("Power: " + message)
                speakFarewell(body["spoken_message"] as? String ?? message)
                ending.request("power")
                return
            }
        case .ignored(let kind):
            diagnostics.debug("protocol.unknown_message", ["kind": kind])
        }
    }
    ending.request(conn.lastError.isEmpty ? "server_closed" : "socket_error")
}
Thread.detachNewThread {
    do {
        try readVoiceUpdates()
    } catch {
        diagnostics.error("protocol.invalid_message", code: "protocol_invalid_message",
                          message: error.localizedDescription, stage: "protocol")
        ending.request("protocol_error")
    }
}

/// One line for the power gate's voice verdict, shown as the status line.
@Sendable func grantLine(_ note: [String: Any]) -> String {
    switch note["state"] as? String {
    case "granted":
        let minutes = max(1, ((note["seconds_left"] as? Int) ?? 0) / 60)
        return "\u{2600} fluxibri: " + String(minutes) + " min of voice time"
    case "refused", "revoked":
        return "\u{26a0} fluxibri: " + (note["reason"] as? String ?? "Not enough surplus")
    default:
        return "fluxibri: \(note["state"] ?? "?")"
    }
}

/// An audible end, whenever the power gate revokes the session mid
/// conversation: the client already displays the text; now it says it.
@Sendable func speakFarewell(_ text: String) {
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
        "turn_detector": activeTurnDetector.rawValue,
        "aec_requested": options.useAEC, "aec_active": audio.aecActive,
    ])
} catch {
    fail("Could not start the audio device.",
         code: "audio_start_failed", detail: String(describing: error),
         hint: "Check microphone access, the input device, and whether another app is using it.")
}
// The household reads two lines about its devices; the timing numbers are
// for whoever debugs the audio path and appear only with --debug.
var greeting = """
    Microphone: \(inDevice.name)
    Output:     \(outDevice.name)
    """
if options.debug {
    greeting += String(format: """
        | Buffers: %.1f/%.1f ms | Device latency: %d/%d ms | Step: %.0f ms | Lead: %.0f ms | Margin: %.0f ms

        """, audio.inputBufferMs, audio.outputBufferMs, Int(audio.inLatency * 1000),
        Int(audio.outLatency * 1000), timing.stepMs, audio.lead * 1000, audio.marginMs)
} else {
    greeting += "\n"
}
greeting += """
    Mode: \(options.halfDuplex ? "take turns" : "speak at the same time").
    Speak now. Press m to mute or unmute the microphone, q or Esc to exit.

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
        let turn = audio.inputStatus.turn
        let muted = audio.isMicrophoneMuted
        let awaitingReply = audio.awaitingReply
        if !muted && turn == .user && previous != .user {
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
        if muted && !awaitingReply && turn != .model {
            label = "Microphone muted"
        } else if !options.halfDuplex {
            label = "Full-duplex conversation"
        } else {
            switch turn {
            case .listening:
                label = awaitingReply ? "Processing your request"
                    : "Ready to listen"
            case .user, .recording: label = "You are speaking"
            case .waiting:
                // After an idle pause the first answer can take tens of
                // seconds (measured 15-45 s on the MLX host); say so instead
                // of looking dead.
                label = Date().timeIntervalSince(waitingSince) >= 3
                    ? "Waking up. The first reply can take a moment."
                    : "Waiting for the reply"
            case .model: label = "Fluxibri Voice is speaking"
            }
        }
        if !conn.lastError.isEmpty && conn.lastError != lastReportedConnectionError {
            lastReportedConnectionError = conn.lastError
            diagnostics.error("connection.status", code: "socket_error",
                              message: "The voice server connection was interrupted.",
                              detail: conn.lastError, stage: "connection",
                              retryable: true)
        }
        view.setAudioStatus(label: label, meter: meter, muted: muted,
                            connectionError: !conn.lastError.isEmpty)
        Thread.sleep(forTimeInterval: 0.15)
    }
}
signal(SIGINT, SIG_IGN)
let interrupt = DispatchSource.makeSignalSource(signal: SIGINT, queue: .global())
interrupt.setEventHandler { ending.request("interrupt") }
interrupt.resume()

// Voice controls need individual keystrokes. Leave ISIG on for Ctrl+C.
var voiceTermios: termios?
func startKeyWatcher() {
    guard isatty(STDIN_FILENO) != 0, voiceTermios == nil else { return }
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
    voiceTermios = old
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
            if byte == UInt8(ascii: "m") || byte == UInt8(ascii: "M") {
                audio.setMicrophoneMuted(!audio.isMicrophoneMuted)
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
func restoreTerminal() {
    guard var old = voiceTermios else { return }
    voiceTermios = nil
    tcsetattr(STDIN_FILENO, TCSANOW, &old)
}
startKeyWatcher()
let exitReason = ending.wait(seconds: options.seconds)
restoreTerminal()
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
if conn.droppedAudioChunks > 0 { endFields["dropped_audio_chunks"] = conn.droppedAudioChunks }
diagnostics.event("client.end", endFields)
diagnostics.flush()
let connectionLost = exitReason == "server_closed" || exitReason == "socket_error"
if connectionLost {
    let message = "Fluxibri Voice: The voice server connection was interrupted.\n"
    FileHandle.standardError.write(Data(message.utf8))
}
if exitReason == "protocol_error" {
    FileHandle.standardError.write(Data("Fluxibri Voice: The voice server sent an invalid message.\n".utf8))
}

if r.frames > 0 && options.debug {
    print(String(format: "\n[latency] %d frames: user frame end (ADC) -> model reply (DAC) p50 %.0f ms, p95 %.0f ms, min %.0f ms, max %.0f ms | underruns %d",
                 r.frames, r.p50 * 1000, r.p95 * 1000, r.minimum * 1000, r.maximum * 1000,
                 r.underruns))
    print("[latency] p50 parts: " + r.parts.map { String(format: "%@ %.1f ms", $0.0, $0.1 * 1000) }
        .joined(separator: ", "))
}
if connectionLost || exitReason == "power" || exitReason == "protocol_error" { exit(1) }
if exitReason == "interrupt" { exit(130) }
