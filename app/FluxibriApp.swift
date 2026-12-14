import AVFoundation
import Cocoa
import Foundation

private struct Configuration: Decodable {
    let sessionSocket: String
}

private func sessionSocket() -> String {
    if let path = Bundle.main.url(forResource: "config", withExtension: "json"),
       let data = try? Data(contentsOf: path),
       let config = try? JSONDecoder().decode(Configuration.self, from: data) {
        return config.sessionSocket
    }
    return FileManager.default.homeDirectoryForCurrentUser
        .appendingPathComponent(".fluxibri/session.sock").path
}

final class FluxibriController: NSViewController {
    private enum Surface: Int { case ask, conversations, tasks }
    private enum RecoveryAction {
        case resume(String)
        case retry(String)

        var title: String {
            switch self {
            case .resume: return "Resume work"
            case .retry: return "Try again"
            }
        }

        var parameters: [String: Any] {
            switch self {
            case .resume(let id): return ["resume": id, "progress": true]
            case .retry(let question): return ["question": question, "progress": true]
            }
        }
    }

    var onMicrophoneActive: ((Bool) -> Void)?

    private let socketPath = sessionSocket()
    private let question = NSTextField()
    private let answer = NSTextView()
    private let energy = NSTextField(labelWithString: "Checking Fluxibri…")
    private let voiceStatus = NSTextField(labelWithString: "")
    private let voiceButton = NSButton(title: "Start voice", target: nil, action: nil)
    private let askButton = NSButton(title: "Ask", target: nil, action: nil)
    private let doctorButton = NSButton(title: "Diagnostics", target: nil, action: nil)
    private let navigation = NSSegmentedControl()
    private let records = NSPopUpButton()
    private let notes = NSPopUpButton()
    private let refreshButton = NSButton(title: "Refresh", target: nil, action: nil)
    private let resumeButton = NSButton(title: "Resume work", target: nil, action: nil)
    private var surface = Surface.ask
    private var askDraft = ""
    private var taskDraft = ""
    private var recoveryAction: RecoveryAction?
    private var activeRequest: SessionRequest?
    private var statusRequest: SessionRequest?
    private var voiceSession: MenuVoiceSession?
    private var voiceRunning = false
    private var voicePersona = ""
    private var voiceStage = ""
    private var transcript = ""
    private var voiceReply = ""
    private var afterVoiceStops: (() -> Void)?
    private let speech = AVSpeechSynthesizer()

    override func loadView() {
        let root = NSView(frame: NSRect(x: 0, y: 0, width: 460, height: 507))

        let title = NSTextField(labelWithString: "Fluxibri")
        title.font = NSFont.boldSystemFont(ofSize: 16)
        title.frame = NSRect(x: 18, y: 469, width: 424, height: 24)
        root.addSubview(title)

        energy.frame = NSRect(x: 18, y: 443, width: 424, height: 20)
        energy.textColor = .secondaryLabelColor
        root.addSubview(energy)

        navigation.segmentCount = 3
        for (index, label) in ["Ask", "Conversations", "Tasks"].enumerated() {
            navigation.setLabel(label, forSegment: index)
        }
        navigation.selectedSegment = Surface.ask.rawValue
        navigation.target = self
        navigation.action = #selector(changeSurface)
        navigation.frame = NSRect(x: 18, y: 402, width: 424, height: 26)
        root.addSubview(navigation)

        voiceButton.frame = NSRect(x: 18, y: 359, width: 108, height: 28)
        voiceButton.bezelStyle = .rounded
        voiceButton.target = self
        voiceButton.action = #selector(toggleVoice)
        root.addSubview(voiceButton)

        voiceStatus.frame = NSRect(x: 138, y: 363, width: 304, height: 20)
        voiceStatus.textColor = .secondaryLabelColor
        root.addSubview(voiceStatus)

        question.frame = NSRect(x: 18, y: 318, width: 342, height: 26)
        question.placeholderString = "Type your question"
        question.target = self
        question.action = #selector(ask)
        root.addSubview(question)

        askButton.frame = NSRect(x: 368, y: 316, width: 74, height: 30)
        askButton.bezelStyle = .rounded
        askButton.keyEquivalent = "\r"
        askButton.target = self
        askButton.action = #selector(ask)
        root.addSubview(askButton)

        records.frame = NSRect(x: 18, y: 358, width: 336, height: 28)
        records.target = self
        records.action = #selector(openRecord)
        root.addSubview(records)

        refreshButton.frame = NSRect(x: 366, y: 357, width: 76, height: 28)
        refreshButton.bezelStyle = .rounded
        refreshButton.target = self
        refreshButton.action = #selector(reloadRecords)
        root.addSubview(refreshButton)

        notes.frame = NSRect(x: 18, y: 317, width: 286, height: 28)
        notes.target = self
        notes.action = #selector(openNote)
        root.addSubview(notes)

        resumeButton.frame = NSRect(x: 314, y: 316, width: 128, height: 30)
        resumeButton.bezelStyle = .rounded
        resumeButton.target = self
        resumeButton.action = #selector(recoverTurn)
        root.addSubview(resumeButton)

        let scroll = NSScrollView(frame: NSRect(x: 18, y: 54, width: 424, height: 250))
        scroll.hasVerticalScroller = true
        scroll.borderType = .bezelBorder
        answer.isEditable = false
        answer.isRichText = false
        answer.font = NSFont.systemFont(ofSize: 14)
        answer.textContainerInset = NSSize(width: 8, height: 8)
        answer.frame = scroll.contentView.bounds
        answer.isVerticallyResizable = true
        answer.autoresizingMask = .width
        scroll.documentView = answer
        root.addSubview(scroll)

        doctorButton.frame = NSRect(x: 18, y: 16, width: 110, height: 28)
        doctorButton.bezelStyle = .rounded
        doctorButton.target = self
        doctorButton.action = #selector(runDoctor)
        root.addSubview(doctorButton)

        let quit = NSButton(title: "Quit", target: NSApp, action: #selector(NSApplication.terminate(_:)))
        quit.frame = NSRect(x: 368, y: 16, width: 74, height: 28)
        quit.bezelStyle = .rounded
        root.addSubview(quit)

        self.view = root
        updateControls()
    }

    override func viewDidAppear() {
        super.viewDidAppear()
        view.window?.makeFirstResponder(question)
        refreshStatus()
    }

    private func show(_ text: String) {
        answer.string = text
    }

    @objc private func refreshStatus() {
        statusRequest?.cancel()
        let request = SessionRequest(path: socketPath, readTimeout: 5)
        statusRequest = request
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let result = try? request.call("status.get")
            let text = result.map(Self.powerSummary) ?? "Session service unavailable"
            DispatchQueue.main.async {
                guard let self, self.statusRequest === request else { return }
                self.statusRequest = nil
                self.energy.stringValue = text
                self.voicePersona = result?["persona_name"] as? String ?? ""
                self.updateVoiceStatus()
            }
        }
    }

    private static func powerSummary(_ state: [String: Any]) -> String {
        guard let power = state["power"] as? [String: Any], power["reachable"] as? Bool == true
        else { return "Powergate unavailable" }
        if power["mode"] as? String == "off" { return "Development mode" }
        if let error = power["error"] as? String, !error.isEmpty { return "Power reading unavailable" }
        let signals = power["signals"] as? [String: Any]
        let decision = power["decision"] as? [String: Any]
        let status = decision?["allowed"] as? Bool == true ? "Ready" : "Waiting for power"
        guard let solar = signals?["pv_w"] as? Double,
              let surplus = decision?["surplus_w"] as? Double else { return status }
        return String(format: "Solar %.0f W · Surplus %.0f W · %@", solar, surplus, status)
    }

    @objc private func ask() {
        let text = question.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }
        if surface == .tasks {
            request("task.create", parameters: ["prompt": text], opening: "Queuing…") { [weak self] result in
                self?.question.stringValue = ""
                self?.loadRecords(selecting: result["id"] as? String)
            }
            return
        }
        run("session.ask", parameters: ["question": text, "progress": true],
            opening: "Working…") { result in
            let receipt = result["receipt"] as? [String: Any]
            let clarification = receipt?["clarification"] as? [String: Any]
            let output = result["output"] as? String
            return clarification?["prompt"] as? String
                ?? output.flatMap { $0.isEmpty ? nil : $0 }
                ?? "Fluxibri returned no answer."
        }
    }

    @objc private func changeSurface() {
        guard let next = Surface(rawValue: navigation.selectedSegment) else { return }
        if surface == .ask { askDraft = question.stringValue }
        if surface == .tasks { taskDraft = question.stringValue }
        surface = next
        question.stringValue = next == .tasks ? taskDraft : askDraft
        recoveryAction = nil
        records.removeAllItems()
        notes.removeAllItems()
        show("")
        updateControls()
        if next != .ask { reloadRecords() }
    }

    @objc private func reloadRecords() {
        loadRecords(selecting: records.selectedItem?.representedObject as? String)
    }

    private func loadRecords(selecting id: String?) {
        let chats = surface == .conversations
        request(chats ? "session.recent" : "task.list", opening: "Loading…") { [weak self] result in
            guard let self else { return }
            let rows = chats ? Self.rows(result, "sessions")
                : Self.rows(result, "pending") + Self.rows(result, "finished")
            self.records.removeAllItems()
            for row in rows {
                guard let identifier = row["id"] as? String else { continue }
                let title = Self.recordTitle(row, conversation: chats)
                self.records.addItem(withTitle: "\(title) · \(identifier)")
                self.records.lastItem?.representedObject = identifier
            }
            if let id,
               let index = self.records.itemArray.firstIndex(where: { $0.representedObject as? String == id }) {
                self.records.selectItem(at: index)
            }
            self.updateControls()
            if self.records.numberOfItems == 0 {
                self.show(chats ? "No saved conversations." : "No queued or finished tasks.")
            } else {
                self.openRecord()
            }
        }
    }

    @objc private func openRecord() {
        guard let id = records.selectedItem?.representedObject as? String else { return }
        recoveryAction = nil
        notes.removeAllItems()
        if surface == .tasks {
            run("task.get", parameters: ["id": id], opening: "Loading task…") { result in
                let prompt = result["prompt"] as? String ?? ""
                let answer = result["answer"] as? String
                let state = result["state"] as? String == "finished" ? "Finished" : "Waiting for a background grant"
                return [state, prompt, answer ?? ""].filter { !$0.isEmpty }.joined(separator: "\n\n")
            }
            return
        }
        request("session.history", parameters: ["session_id": id], opening: "Loading conversation…") { [weak self] result in
            guard let self else { return }
            self.notes.addItem(withTitle: "Conversation")
            for note in Self.rows(result, "notes") {
                guard let file = note["file"] as? String,
                      !self.notes.itemArray.contains(where: { $0.representedObject as? String == file }) else { continue }
                self.notes.addItem(withTitle: file)
                self.notes.lastItem?.representedObject = file
            }
            let turns = Self.rows(result, "turns")
            var parts = turns.flatMap { turn in
                let question = turn["user"] as? String ?? ""
                let reply = turn["assistant"] as? String ?? ""
                let failure = turn["failure"] as? [String: Any]
                let message = failure?["message"] as? String ?? ""
                return [question.isEmpty ? "" : "You: \(question)",
                        reply.isEmpty ? "" : "Fluxibri: \(reply)",
                        message.isEmpty ? "" : "Turn failed · \(message)"].filter { !$0.isEmpty }
            }
            if let unanswered = result["unanswered"] as? [String: Any], let text = unanswered["user"] as? String {
                parts.append("Pending question · \(text)")
            }
            if let work = result["work_checkpoint"] as? [String: Any], work["stage"] as? String != "saved" {
                if let id = work["id"] as? String { self.recoveryAction = .resume(id) }
                if let dossier = work["dossier"] as? [String: Any] {
                    let done = (dossier["sections"] as? [String] ?? []).count
                    parts.append("\(done) dossier sections saved")
                }
            }
            if self.recoveryAction == nil, result["unanswered"] == nil,
               let question = Self.latestRetryableQuestion(turns) {
                self.recoveryAction = .retry(question)
            }
            self.show(parts.isEmpty ? "This conversation has no recorded turns." : parts.joined(separator: "\n\n"))
            self.updateControls()
        }
    }

    @objc private func openNote() {
        guard let id = records.selectedItem?.representedObject as? String else { return }
        guard let file = notes.selectedItem?.representedObject as? String else {
            openRecord()
            return
        }
        run("session.note", parameters: ["session_id": id, "file": file], opening: "Loading note…") { result in
            let body = result["text"] as? String ?? ""
            return body + (result["truncated"] as? Bool == true ? "\n\nPreview limit reached." : "")
        }
    }

    @objc private func recoverTurn() {
        guard let action = recoveryAction else { return }
        request("session.ask", parameters: action.parameters,
                opening: "\(action.title)…") { [weak self] result in
            self?.show(result["output"] as? String ?? "No response was returned.")
            if result["exit_code"] as? Int == 0 {
                self?.recoveryAction = nil
                self?.updateControls()
                let receipt = result["receipt"] as? [String: Any]
                if receipt?["notes"] is [String], let session = receipt?["session_id"] as? String {
                    self?.loadRecords(selecting: session)
                }
            }
        }
    }

    private static func rows(_ result: [String: Any], _ key: String) -> [[String: Any]] {
        result[key] as? [[String: Any]] ?? []
    }

    private static func latestRetryableQuestion(_ turns: [[String: Any]]) -> String? {
        var answered: Set<String> = []
        for turn in turns.reversed() {
            guard let question = turn["user"] as? String, !question.isEmpty else { continue }
            if let reply = turn["assistant"] as? String, !reply.isEmpty {
                answered.insert(question)
                continue
            }
            if let failure = turn["failure"] as? [String: Any], failure["retryable"] as? Bool == true,
               turn["work_id"] == nil, !answered.contains(question) {
                return question
            }
        }
        return nil
    }

    private static func recordTitle(_ row: [String: Any], conversation: Bool) -> String {
        let label = conversation ? "Conversation" : "Task"
        let text = row[conversation ? "title" : "prompt"] as? String ?? label
        let title = String(text.split(whereSeparator: \.isWhitespace).joined(separator: " ").prefix(40))
        if conversation { return title }
        let state = row["state"] as? String == "finished" ? "Finished" : "Waiting"
        return "\(state) · \(title)"
    }

    @objc private func runDoctor() {
        run("diagnostics.run", opening: "Checking Fluxibri…") { result in
            let count = (result["sessions"] as? [[String: Any]])?.count ?? 0
            return "Session service ready\n\(Self.powerSummary(result))\nSaved sessions: \(count)"
        }
    }

    @objc private func toggleVoice() {
        if let voiceSession {
            voiceSession.stop()
            if voiceRunning {
                voiceStage = "Stopping…"
                voiceButton.isEnabled = false
                updateVoiceStatus()
            } else {
                finishVoice(voiceSession, message: nil)
            }
            return
        }
        guard activeRequest == nil else { return }
        let session = MenuVoiceSession(socketPath: socketPath)
        voiceSession = session
        voiceStage = "Checking microphone access…"
        transcript = ""
        voiceReply = ""
        speech.stopSpeaking(at: .immediate)
        show("")
        updateControls()
        updateVoiceStatus()
        switch AVCaptureDevice.authorizationStatus(for: .audio) {
        case .authorized:
            beginVoice(session)
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .audio) { allowed in
                DispatchQueue.main.async {
                    if allowed {
                        self.beginVoice(session)
                    } else {
                        self.finishVoice(session, message: Self.microphoneAccessHint)
                    }
                }
            }
        default:
            finishVoice(session, message: Self.microphoneAccessHint)
        }
    }

    private static let microphoneAccessHint =
        "Allow Fluxibri to use the microphone in System Settings → Privacy & Security."

    private func beginVoice(_ session: MenuVoiceSession) {
        guard voiceSession === session else { return }
        voiceRunning = true
        voiceStage = "Requesting a voice session…"
        updateVoiceStatus()
        let emit: (MenuVoiceSession.Event) -> Void = { [weak self] event in
            DispatchQueue.main.async {
                guard let self, self.voiceSession === session, !session.isCancelled else { return }
                self.renderVoice(event)
            }
        }
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let failure: String?
            do {
                try session.run(emit: emit)
                failure = nil
            } catch {
                failure = error.localizedDescription
            }
            DispatchQueue.main.async {
                self?.finishVoice(session, message: session.isCancelled ? nil : failure)
            }
        }
    }

    private func renderVoice(_ event: MenuVoiceSession.Event) {
        switch event {
        case .listening:
            voiceStage = "Listening"
            onMicrophoneActive?(true)
            updateVoiceStatus()
        case .status(let status):
            voiceStage = status
            updateVoiceStatus()
        case .transcript(let text):
            transcript = text
            voiceReply = ""
            showTranscript()
        case .reply(let chunk):
            voiceReply = String((voiceReply + chunk).suffix(65536))
            showTranscript()
        case .notice(let message):
            show(message)
        case .farewell(let text):
            let utterance = AVSpeechUtterance(string: text)
            utterance.voice = AVSpeechSynthesisVoice(language: "de-DE")
            speech.speak(utterance)
        }
    }

    private func showTranscript() {
        let name = voicePersona.isEmpty ? "Fluxibri" : voicePersona
        show([transcript.isEmpty ? "" : "You: \(transcript)",
              voiceReply.isEmpty ? "" : "\(name): \(voiceReply)"]
            .filter { !$0.isEmpty }.joined(separator: "\n\n"))
    }

    private func finishVoice(_ session: MenuVoiceSession, message: String?) {
        guard voiceSession === session else { return }
        voiceRunning = false
        voiceSession = nil
        onMicrophoneActive?(false)
        voiceStage = message == nil ? "Voice ended" : "Voice unavailable"
        if let message { show(message) }
        updateControls()
        updateVoiceStatus()
        if let completion = afterVoiceStops {
            afterVoiceStops = nil
            completion()
        } else {
            refreshStatus()
        }
    }

    private func updateVoiceStatus() {
        voiceStatus.stringValue = [voicePersona, voiceStage].filter { !$0.isEmpty }
            .joined(separator: " · ")
    }

    private func updateControls() {
        let free = activeRequest == nil && voiceSession == nil
        let onAsk = surface == .ask
        let onChats = surface == .conversations
        navigation.isEnabled = free
        records.isHidden = onAsk
        records.isEnabled = free && records.numberOfItems > 0
        refreshButton.isHidden = onAsk
        refreshButton.isEnabled = free
        notes.isHidden = !onChats
        notes.isEnabled = free && notes.numberOfItems > 1
        resumeButton.isHidden = !onChats
        resumeButton.isEnabled = free && recoveryAction != nil
        resumeButton.title = recoveryAction?.title ?? "Resume work"
        if case .retry(let question) = recoveryAction {
            resumeButton.toolTip = question
        } else {
            resumeButton.toolTip = nil
        }
        question.isHidden = onChats
        question.placeholderString = onAsk ? "Type your question" : "Describe a background task"
        askButton.isHidden = onChats
        askButton.title = onAsk ? "Ask" : "Queue"
        voiceButton.isHidden = !onAsk
        voiceStatus.isHidden = !onAsk
        askButton.isEnabled = free
        question.isEnabled = free
        doctorButton.isEnabled = free
        voiceButton.isEnabled = activeRequest == nil
        voiceButton.title = voiceSession == nil ? "Start voice" : "Stop voice"
    }

    private func run(_ method: String, parameters: [String: Any] = [:], opening: String,
                     render: @escaping ([String: Any]) -> String) {
        request(method, parameters: parameters, opening: opening) { [weak self] result in
            self?.show(render(result))
        }
    }

    private func request(_ method: String, parameters: [String: Any] = [:], opening: String,
                         complete: @escaping ([String: Any]) -> Void) {
        guard activeRequest == nil, voiceSession == nil else { return }
        show(opening)
        let request = SessionRequest(path: socketPath)
        activeRequest = request
        updateControls()
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            var output = ""
            let outcome = Result {
                try request.call(method, parameters: parameters) { chunk in
                    output = String((output + chunk).suffix(65536))
                    let snapshot = output
                    DispatchQueue.main.async { self?.show(snapshot) }
                }
            }
            DispatchQueue.main.async {
                guard let self else { return }
                self.activeRequest = nil
                self.updateControls()
                switch outcome {
                case .success(let result): complete(result)
                case .failure(let error):
                    self.show("Fluxibri could not complete the request.\n\(error.localizedDescription)")
                }
                if self.surface == .ask { self.refreshStatus() }
            }
        }
    }

    func cancelRequests() {
        activeRequest?.cancel()
        statusRequest?.cancel()
    }

    func stopVoiceForQuit(_ completion: @escaping () -> Void) -> Bool {
        guard let voiceSession else { return false }
        voiceSession.stop()
        guard voiceRunning else { return false }
        afterVoiceStops = completion
        return true
    }
}

final class AppDelegate: NSObject, NSApplicationDelegate {
    private var statusItem: NSStatusItem!
    private let popover = NSPopover()

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory)
        popover.behavior = .transient
        let controller = FluxibriController()
        controller.onMicrophoneActive = { [weak self] active in
            self?.setMicrophoneIndicator(active)
        }
        popover.contentViewController = controller
        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        if let button = statusItem.button {
            setMicrophoneIndicator(false)
            button.target = self
            button.action = #selector(togglePopover)
        }
    }

    private func setMicrophoneIndicator(_ active: Bool) {
        guard let button = statusItem.button else { return }
        button.image = active ? NSImage(systemSymbolName: "mic.fill",
                                       accessibilityDescription: "Voice active") : nil
        button.imagePosition = .imageLeading
        button.title = active ? "Fluxibri" : "☀ Fluxibri"
        button.toolTip = active ? "Fluxibri Voice is active" : "Fluxibri"
    }

    func applicationWillTerminate(_ notification: Notification) {
        (popover.contentViewController as? FluxibriController)?.cancelRequests()
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        let controller = popover.contentViewController as? FluxibriController
        if controller?.stopVoiceForQuit({ sender.reply(toApplicationShouldTerminate: true) }) == true {
            return .terminateLater
        }
        return .terminateNow
    }

    @objc private func togglePopover() {
        guard let button = statusItem.button else { return }
        if popover.isShown {
            popover.performClose(nil)
        } else {
            popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
            NSApp.activate(ignoringOtherApps: true)
        }
    }
}

@main
enum FluxibriApp {
    static func main() {
        let application = NSApplication.shared
        let delegate = AppDelegate()
        application.delegate = delegate
        withExtendedLifetime(delegate) { application.run() }
    }
}
