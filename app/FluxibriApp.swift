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
    private struct NoteLink {
        let sessionID: String
        let file: String
    }

    private struct Reading {
        let title: String
        let body: String
        var clipboard: String? = nil
        var copyTitle = "Copy"
        var footer = ""
        var transcript = false
        var notes: [NoteLink] = []
    }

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

    private let socketPath: String
    private let pasteboard: NSPasteboard
    private let workspace = WorkspaceView()

    init(socketPath: String = sessionSocket(), pasteboard: NSPasteboard = .general) {
        self.socketPath = socketPath
        self.pasteboard = pasteboard
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { nil }

    private var surface = Surface.ask
    private var reading = Reading(title: "Answer", body: "")
    private var askReading: Reading?
    private var askDraft = ""
    private var clarificationQuestion: String?
    private var taskDraft = ""
    private var recoveryAction: RecoveryAction?
    private var activeRequest: SessionRequest?
    private var statusRequest: SessionRequest?
    private var voiceSession: MenuVoiceSession?
    private var voiceRunning = false
    private var voicePersona = ""
    private var voiceStage = ""
    private var voiceAvailability = ""
    private var transcript = ""
    private var voiceReply = ""
    private var afterVoiceStops: (() -> Void)?
    private let speech = AVSpeechSynthesizer()

    override func loadView() {
        preferredContentSize = WorkspaceView.size
        view = workspace
        workspace.navigation.target = self
        workspace.navigation.action = #selector(changeSurface)
        workspace.question.target = self
        workspace.question.action = #selector(ask)
        workspace.askButton.target = self
        workspace.askButton.action = #selector(ask)
        workspace.cancelReply.target = self
        workspace.cancelReply.action = #selector(cancelClarification)
        workspace.savedNotes.target = self
        workspace.savedNotes.action = #selector(openSavedNotes)
        workspace.voiceButton.target = self
        workspace.voiceButton.action = #selector(toggleVoice)
        workspace.records.target = self
        workspace.records.action = #selector(openRecord)
        workspace.refreshButton.target = self
        workspace.refreshButton.action = #selector(reloadRecords)
        workspace.notes.target = self
        workspace.notes.action = #selector(openNote)
        workspace.resumeButton.target = self
        workspace.resumeButton.action = #selector(recoverTurn)
        workspace.doctorButton.target = self
        workspace.doctorButton.action = #selector(runDoctor)
        workspace.quitButton.target = NSApp
        workspace.quitButton.action = #selector(NSApplication.terminate(_:))
        workspace.copyButton.target = self
        workspace.copyButton.action = #selector(copyResult)
        workspace.answer.copySelection = { [weak self] text in self?.writeToClipboard(text) }
        showAskResult()
        updateControls()
        updateVoiceStatus()
    }

    override func viewDidAppear() {
        super.viewDidAppear()
        if surface == .ask { view.window?.makeFirstResponder(workspace.question) }
        refreshStatus()
    }

    private func show(_ text: String) {
        show(Reading(title: reading.title, body: text))
    }

    private func show(_ content: Reading, streaming: Bool = false) {
        reading = content
        workspace.resultTitle.stringValue = content.title
        workspace.copyButton.title = content.copyTitle
        workspace.copyButton.isEnabled = content.clipboard?.isEmpty == false
        workspace.savedNotes.isHidden = content.notes.isEmpty
        workspace.savedNotes.title = content.notes.count > 1 ? "Open notes" : "Open note"
        workspace.feedback.stringValue = content.footer
        let selection = workspace.answer.selectedRange()
        let wasSelecting = streaming && selection.length > 0
        let paragraph = NSMutableParagraphStyle()
        paragraph.lineSpacing = 3
        paragraph.paragraphSpacing = 4
        let text = NSMutableAttributedString(string: content.body, attributes: [
            .font: NSFont.systemFont(ofSize: 14),
            .foregroundColor: NSColor.textColor,
            .paragraphStyle: paragraph,
        ])
        let emphasis = content.transcript ? Self.speakerPattern : Self.headingPattern
        let range = NSRange(location: 0, length: text.length)
        for match in emphasis.matches(in: content.body, range: range) {
            text.addAttribute(.font, value: NSFont.systemFont(ofSize: content.transcript ? 14 : 16,
                                                              weight: .semibold), range: match.range)
        }
        workspace.answer.textStorage?.setAttributedString(text)
        if wasSelecting && NSMaxRange(selection) <= text.length {
            workspace.answer.setSelectedRange(selection)
        } else {
            let caret = streaming ? text.length : 0
            workspace.answer.setSelectedRange(NSRange(location: caret, length: 0))
            workspace.answer.scrollRangeToVisible(NSRange(location: caret, length: 0))
        }
    }

    private static let speakerPattern = try! NSRegularExpression(
        pattern: #"^(?:You:|Fluxibri:|Turn failed ·|Pending question ·)"#, options: .anchorsMatchLines)
    private static let headingPattern = try! NSRegularExpression(
        pattern: #"^#{1,3}[^\S\n]+.+"#, options: .anchorsMatchLines)

    private func showAskResult() {
        show(askReading ?? Reading(title: "Answer", body: ""))
    }

    @objc private func copyResult() {
        guard let text = reading.clipboard, !text.isEmpty else { return }
        writeToClipboard(text)
    }

    @discardableResult
    private func writeToClipboard(_ text: String) -> Bool {
        pasteboard.clearContents()
        let copied = pasteboard.setString(text, forType: .string)
        workspace.feedback.stringValue = copied ? "Copied to clipboard." : "Clipboard unavailable."
        return copied
    }

    @objc private func refreshStatus() {
        statusRequest?.cancel()
        let request = SessionRequest(path: socketPath, readTimeout: 5)
        statusRequest = request
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let result = try? request.call("status.get")
            DispatchQueue.main.async {
                guard let self, self.statusRequest === request else { return }
                self.statusRequest = nil
                self.updateEnergy(result)
                self.voicePersona = result?["persona_name"] as? String ?? ""
                let power = result?["power"] as? [String: Any]
                let voice = power?["voice"] as? [String: Any]
                if voice?["busy"] as? Bool == true { self.voiceAvailability = "In use" }
                else if voice?["allowed"] as? Bool == true { self.voiceAvailability = "Ready" }
                else if voice != nil { self.voiceAvailability = "Waiting for power" }
                else { self.voiceAvailability = "" }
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
        return String(format: "%.0f W solar · %+.0f W surplus · %@", solar, surplus, status)
    }

    private func updateEnergy(_ result: [String: Any]?) {
        let power = result?["power"] as? [String: Any]
        let decision = power?["decision"] as? [String: Any]
        let (symbol, tint): (String, NSColor)
        if result == nil || power?["reachable"] as? Bool != true ||
            (power?["error"] as? String)?.isEmpty == false {
            (symbol, tint) = ("exclamationmark.triangle.fill", .systemOrange)
        } else if power?["mode"] as? String == "off" {
            (symbol, tint) = ("flask.fill", .systemPurple)
        } else if decision?["allowed"] as? Bool == true {
            (symbol, tint) = ("sun.max.fill", .systemTeal)
        } else {
            (symbol, tint) = ("pause.circle.fill", .systemOrange)
        }
        workspace.energyIcon.image = NSImage(systemSymbolName: symbol, accessibilityDescription: nil)
        workspace.energyIcon.contentTintColor = tint
        workspace.energy.stringValue = result.map(Self.powerSummary) ?? "Session service unavailable"
    }

    @objc private func ask() {
        let text = workspace.question.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }
        if surface == .tasks {
            request("task.create", parameters: ["prompt": text], opening: "Queuing…") { [weak self] result in
                self?.workspace.question.stringValue = ""
                self?.loadRecords(selecting: result["id"] as? String)
            }
            return
        }
        let original = clarificationQuestion ?? text
        var parameters: [String: Any] = ["question": original, "progress": true]
        if clarificationQuestion != nil { parameters["clarification_reply"] = text }
        request("session.ask", parameters: parameters,
                opening: "Working…") { [weak self] result in
            guard let self else { return }
            self.askReading = Self.answerReading(result)
            let receipt = result["receipt"] as? [String: Any]
            let clarification = receipt?["clarification"] as? [String: Any]
            self.clarificationQuestion = clarification != nil ? original : nil
            if self.clarificationQuestion != nil {
                self.workspace.question.stringValue = ""
                self.view.window?.makeFirstResponder(self.workspace.question)
            }
            self.showAskResult()
            self.updateControls()
        }
    }

    @objc private func cancelClarification() {
        clarificationQuestion = nil
        askReading = nil
        workspace.question.stringValue = ""
        showAskResult()
        updateControls()
        view.window?.makeFirstResponder(workspace.question)
    }

    private static func answerReading(_ result: [String: Any]) -> Reading {
        let receipt = result["receipt"] as? [String: Any]
        if let clarification = receipt?["clarification"] as? [String: Any],
           let prompt = clarification["prompt"] as? String {
            return Reading(title: "Clarification", body: prompt)
        }
        let files = receipt?["notes"] as? [String] ?? []
        let notes = (receipt?["session_id"] as? String).map { id in
            files.map { NoteLink(sessionID: id, file: $0) }
        } ?? []
        let partial = receipt?["partial_answer"] as? String
        if let answer = receipt?["answer"] as? String ?? partial, !answer.isEmpty {
            let footer = partial != nil ? "The model reached its length limit." : ""
            return Reading(title: partial == nil ? "Answer" : "Partial answer", body: answer,
                           clipboard: answer, copyTitle: "Copy answer", footer: footer, notes: notes)
        }
        if !notes.isEmpty {
            return Reading(title: notes.count == 1 ? "Note saved" : "Notes saved",
                           body: notes.map(\.file).joined(separator: "\n"), notes: notes)
        }
        let output = result["output"] as? String
        return Reading(title: "Request", body: output.flatMap { $0.isEmpty ? nil : $0 }
                       ?? "Fluxibri returned no answer.")
    }

    @objc private func changeSurface() {
        guard let next = Surface(rawValue: workspace.navigation.selectedSegment) else { return }
        if surface == .ask { askDraft = workspace.question.stringValue }
        if surface == .tasks { taskDraft = workspace.question.stringValue }
        surface = next
        workspace.question.stringValue = next == .tasks ? taskDraft : askDraft
        recoveryAction = nil
        workspace.records.removeAllItems()
        workspace.notes.removeAllItems()
        if next == .ask {
            showAskResult()
        } else {
            show(Reading(title: next == .tasks ? "Task result" : "Conversation", body: ""))
        }
        updateControls()
        if next != .ask { reloadRecords() }
    }

    @objc private func reloadRecords() {
        loadRecords(selecting: workspace.records.selectedItem?.representedObject as? String)
    }

    private func loadRecords(selecting id: String?) {
        let chats = surface == .conversations
        request(chats ? "session.recent" : "task.list", opening: "Loading…") { [weak self] result in
            guard let self else { return }
            let rows = chats ? Self.rows(result, "sessions")
                : Self.rows(result, "pending") + Self.rows(result, "finished")
            if !chats { self.showSchedulerStatus(result) }
            self.workspace.records.removeAllItems()
            for row in rows {
                guard let identifier = row["id"] as? String else { continue }
                let title = Self.recordTitle(row, conversation: chats)
                let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
                item.representedObject = identifier
                self.workspace.records.menu?.addItem(item)
            }
            if let id,
               let index = self.workspace.records.itemArray.firstIndex(where: { $0.representedObject as? String == id }) {
                self.workspace.records.selectItem(at: index)
            }
            self.updateControls()
            if self.workspace.records.numberOfItems == 0 {
                self.show(chats ? "No saved conversations." : "No queued or finished tasks.")
            } else {
                self.openRecord()
            }
        }
    }

    @objc private func openRecord() {
        guard let id = workspace.records.selectedItem?.representedObject as? String else { return }
        recoveryAction = nil
        workspace.notes.removeAllItems()
        if surface == .tasks {
            request("task.get", parameters: ["id": id], opening: "Loading task…") { [weak self] result in
                let prompt = result["prompt"] as? String ?? ""
                let answer = result["answer"] as? String
                self?.showSchedulerStatus(result)
                if let answer, !answer.isEmpty {
                    self?.show(Reading(title: "Task result", body: answer,
                                       clipboard: answer, copyTitle: "Copy result"))
                } else {
                    let finished = result["state"] as? String == "finished"
                    self?.show(Reading(title: finished ? "Task result" : "Queued",
                                       body: prompt))
                }
            }
            return
        }
        request("session.history", parameters: ["session_id": id], opening: "Loading conversation…") { [weak self] result in
            guard let self else { return }
            self.workspace.notes.addItem(withTitle: "Conversation")
            for note in Self.rows(result, "notes") {
                guard let file = note["file"] as? String,
                      !self.workspace.notes.itemArray.contains(where: { $0.representedObject as? String == file }) else { continue }
                self.workspace.notes.addItem(withTitle: file)
                self.workspace.notes.lastItem?.representedObject = file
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
            let body = parts.joined(separator: "\n\n")
            self.show(Reading(title: "Conversation",
                              body: body.isEmpty ? "This conversation has no recorded turns." : body,
                              clipboard: body, copyTitle: "Copy conversation", transcript: true))
            self.updateControls()
        }
    }

    @objc private func openNote() {
        guard let id = workspace.records.selectedItem?.representedObject as? String else { return }
        guard let file = workspace.notes.selectedItem?.representedObject as? String else {
            openRecord()
            return
        }
        readNote(NoteLink(sessionID: id, file: file))
    }

    @objc private func openSavedNotes(_ button: NSButton) {
        guard let first = reading.notes.first else { return }
        if reading.notes.count == 1 {
            readNote(first)
            return
        }
        let menu = NSMenu()
        for note in reading.notes {
            let item = NSMenuItem(title: note.file, action: #selector(openSavedNote(_:)), keyEquivalent: "")
            item.target = self
            item.representedObject = note
            menu.addItem(item)
        }
        menu.popUp(positioning: nil, at: NSPoint(x: button.bounds.minX, y: button.bounds.minY), in: button)
    }

    @objc private func openSavedNote(_ item: NSMenuItem) {
        if let note = item.representedObject as? NoteLink { readNote(note) }
    }

    private func readNote(_ note: NoteLink) {
        request("session.note", parameters: ["session_id": note.sessionID, "file": note.file],
                opening: "Loading note…") { [weak self] result in
            let body = result["text"] as? String ?? ""
            let truncated = result["truncated"] as? Bool == true
            self?.show(Reading(title: note.file, body: body, clipboard: body,
                               copyTitle: truncated ? "Copy preview" : "Copy note",
                               footer: truncated ? "Only the visible preview is loaded." : ""))
        }
    }

    @objc private func recoverTurn() {
        guard let action = recoveryAction else { return }
        request("session.ask", parameters: action.parameters,
                opening: "\(action.title)…") { [weak self] result in
            self?.show(Self.answerReading(result))
            if result["exit_code"] as? Int == 0 {
                self?.recoveryAction = nil
                self?.updateControls()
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
        let title = String(text.split(whereSeparator: \.isWhitespace).joined(separator: " ").prefix(68))
        if conversation { return title }
        let state = row["state"] as? String == "finished" ? "Finished" : "Waiting"
        return "\(state) · \(title)"
    }

    @objc private func runDoctor() {
        run("diagnostics.run", opening: "Checking Fluxibri…") { result in
            let count = (result["sessions"] as? [[String: Any]])?.count ?? 0
            let appVersion = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "development"
            let serviceVersion = result["version"] as? String ?? "unknown"
            return "Fluxibri \(appVersion)\nSession service \(serviceVersion) · Ready\n\(Self.powerSummary(result))\nSaved sessions: \(count)"
        }
    }

    @objc private func toggleVoice() {
        if let voiceSession {
            voiceSession.stop()
            if voiceRunning {
                voiceStage = "Stopping…"
                workspace.voiceButton.isEnabled = false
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
        show(Reading(title: "Voice transcript", body: ""))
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
            workspace.feedback.stringValue = message
        case .farewell(let text):
            let utterance = AVSpeechUtterance(string: text)
            utterance.voice = AVSpeechSynthesisVoice(language: "de-DE")
            speech.speak(utterance)
        }
    }

    private func showTranscript() {
        let name = voicePersona.isEmpty ? "Fluxibri" : voicePersona
        let body = [transcript.isEmpty ? "" : "You: \(transcript)",
                    voiceReply.isEmpty ? "" : "\(name): \(voiceReply)"]
            .filter { !$0.isEmpty }.joined(separator: "\n\n")
        let content = Reading(title: "Voice transcript", body: body,
                              clipboard: voiceReply.isEmpty ? nil : voiceReply,
                              copyTitle: "Copy answer", transcript: true)
        askReading = content
        show(content, streaming: true)
    }

    private func finishVoice(_ session: MenuVoiceSession, message: String?) {
        guard voiceSession === session else { return }
        voiceRunning = false
        voiceSession = nil
        onMicrophoneActive?(false)
        voiceStage = message == nil ? "Voice ended" : "Voice unavailable"
        if let message {
            if reading.body.isEmpty { show(message) }
            else { workspace.feedback.stringValue = message }
        }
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
        let name = voicePersona.isEmpty ? "Fluxibri" : voicePersona
        workspace.voiceStatus.stringValue = [name, voiceStage.isEmpty ? voiceAvailability : voiceStage]
            .filter { !$0.isEmpty }
            .joined(separator: " · ")
    }

    private func updateControls() {
        let free = activeRequest == nil && voiceSession == nil
        let onAsk = surface == .ask
        let onChats = surface == .conversations
        let isClarifying = onAsk && clarificationQuestion != nil
        workspace.navigation.isEnabled = free
        workspace.recordPicker.isHidden = onAsk
        workspace.records.isEnabled = free && workspace.records.numberOfItems > 0
        workspace.refreshButton.isEnabled = free
        workspace.notes.isEnabled = free && workspace.notes.numberOfItems > 1
        workspace.notePicker.isHidden = !onChats || (workspace.notes.numberOfItems < 2 && recoveryAction == nil)
        workspace.resumeButton.isHidden = recoveryAction == nil
        workspace.resumeButton.isEnabled = free && recoveryAction != nil
        workspace.resumeButton.title = recoveryAction?.title ?? "Resume work"
        if case .retry(let question) = recoveryAction {
            workspace.resumeButton.toolTip = question
        } else {
            workspace.resumeButton.toolTip = nil
        }
        workspace.composer.isHidden = onChats
        workspace.question.placeholderString = isClarifying ? "Type the place" :
            onAsk ? "Type your question" : "Describe a background task"
        workspace.askButton.title = isClarifying ? "Continue" : onAsk ? "Ask" : "Queue"
        workspace.cancelReply.isHidden = !isClarifying
        workspace.cancelReply.isEnabled = free
        workspace.queueStatus.isHidden = surface != .tasks
        workspace.savedNotes.isEnabled = free
        workspace.voiceCard.isHidden = !onAsk
        workspace.askButton.isEnabled = free
        workspace.askButton.bezelColor = .systemTeal
        workspace.question.isEnabled = free
        workspace.doctorButton.isEnabled = free
        workspace.voiceButton.isEnabled = activeRequest == nil
        workspace.voiceButton.title = voiceSession == nil ? "Start voice" : "Stop voice"
        let voiceSymbol = voiceSession == nil ? "mic.fill" : "stop.fill"
        workspace.voiceButton.image = NSImage(systemSymbolName: voiceSymbol, accessibilityDescription: nil)
    }

    private func showSchedulerStatus(_ result: [String: Any]) {
        let scheduler = result["scheduler"] as? [String: Any]
        workspace.queueStatus.stringValue = scheduler?["message"] as? String ?? "Scheduler status unavailable"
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
                    DispatchQueue.main.async {
                        guard let self else { return }
                        self.show(Reading(title: self.reading.title, body: snapshot), streaming: true)
                    }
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
        let mainMenu = NSMenu()
        let editItem = NSMenuItem()
        let edit = NSMenu(title: "Edit")
        edit.addItem(withTitle: "Cut", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: "Select All", action: #selector(NSResponder.selectAll(_:)), keyEquivalent: "a")
        mainMenu.addItem(NSMenuItem())
        mainMenu.addItem(editItem)
        editItem.submenu = edit
        NSApp.mainMenu = mainMenu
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
