import Cocoa
import Foundation

struct Config: Codable {
    let repo: String
    let url: String
    let piBin: String?
}

func loadConfig() -> Config {
    if let path = Bundle.main.path(forResource: "config", ofType: "json"),
       let data = try? Data(contentsOf: URL(fileURLWithPath: path)),
       let config = try? JSONDecoder().decode(Config.self, from: data) {
        return config
    }
    return Config(repo: FileManager.default.homeDirectoryForCurrentUser
                    .appendingPathComponent("Projects/fluxibri_core").path,
                  url: "http://127.0.0.1:8091", piBin: nil)
}

final class FluxibriController: NSViewController {
    private let config = loadConfig()
    private let question = NSTextField()
    private let answer = NSTextView()
    private let energy = NSTextField(labelWithString: "Fluxibri wird geprüft …")
    private let askButton = NSButton(title: "Fragen", target: nil, action: nil)
    private let doctorButton = NSButton(title: "Prüfen", target: nil, action: nil)
    private var runningHarness: Process?

    override func loadView() {
        let root = NSView(frame: NSRect(x: 0, y: 0, width: 460, height: 420))

        let title = NSTextField(labelWithString: "Frag das Haus")
        title.font = NSFont.boldSystemFont(ofSize: 16)
        title.frame = NSRect(x: 18, y: 382, width: 300, height: 24)
        root.addSubview(title)

        energy.frame = NSRect(x: 18, y: 356, width: 424, height: 20)
        energy.textColor = .secondaryLabelColor
        root.addSubview(energy)

        question.frame = NSRect(x: 18, y: 318, width: 342, height: 26)
        question.placeholderString = "Was möchtest du wissen?"
        question.target = self
        question.action = #selector(ask)
        root.addSubview(question)

        askButton.frame = NSRect(x: 368, y: 316, width: 74, height: 30)
        askButton.bezelStyle = .rounded
        askButton.keyEquivalent = "\r"
        askButton.target = self
        askButton.action = #selector(ask)
        root.addSubview(askButton)

        let scroll = NSScrollView(frame: NSRect(x: 18, y: 54, width: 424, height: 250))
        scroll.hasVerticalScroller = true
        scroll.borderType = .bezelBorder
        answer.isEditable = false
        answer.isRichText = false
        answer.font = NSFont.systemFont(ofSize: 14)
        answer.textContainerInset = NSSize(width: 8, height: 8)
        answer.string = "Stelle eine Frage. Wenn die Sonne nicht reicht, sagt Fluxibri dir das ehrlich."
        scroll.documentView = answer
        root.addSubview(scroll)

        doctorButton.frame = NSRect(x: 18, y: 16, width: 90, height: 28)
        doctorButton.bezelStyle = .rounded
        doctorButton.target = self
        doctorButton.action = #selector(runDoctor)
        root.addSubview(doctorButton)

        let quit = NSButton(title: "Beenden", target: NSApp, action: #selector(NSApplication.terminate(_:)))
        quit.frame = NSRect(x: 368, y: 16, width: 74, height: 28)
        quit.bezelStyle = .rounded
        root.addSubview(quit)

        self.view = root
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
        guard let url = URL(string: config.url + "/power") else { return }
        URLSession.shared.dataTask(with: url) { [weak self] data, _, error in
            var text = "Fluxibri ist nicht erreichbar."
            if error == nil, let data = data,
               let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                let signals = obj["signals"] as? [String: Any] ?? [:]
                let decision = obj["decision"] as? [String: Any] ?? [:]
                let allowed = (decision["allowed"] as? Bool) == true
                text = String(format: "Sonne %.0f W · Überschuss %.0f W · %@",
                              (signals["pv_w"] as? Double) ?? 0,
                              (decision["surplus_w"] as? Double) ?? 0,
                              allowed ? "Antworten erlaubt" : "gerade nicht")
            }
            DispatchQueue.main.async { self?.energy.stringValue = text }
        }.resume()
    }

    @objc private func ask() {
        let text = question.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }
        runHarness("harness/ask.py", ["--progress", "--", text],
                   opening: "Fluxibri denkt nach …")
    }

    @objc private func runDoctor() {
        runHarness("scripts/doctor.py", [], opening: "Prüfung läuft …")
    }

    private func runHarness(_ path: String, _ arguments: [String], opening: String) {
        guard askButton.isEnabled else { return }
        askButton.isEnabled = false
        doctorButton.isEnabled = false
        show(opening)
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/env")
        process.arguments = ["python3", config.repo + "/" + path, "--url", config.url]
            + arguments
        process.currentDirectoryURL = URL(fileURLWithPath: config.repo, isDirectory: true)
        var environment = ProcessInfo.processInfo.environment
        environment["PYTHONUNBUFFERED"] = "1"
        if let pi = config.piBin {
            let directory = URL(fileURLWithPath: pi).deletingLastPathComponent().path
            environment["FLUXIBRI_PI_BIN"] = pi
            environment["PATH"] = directory + ":" + (environment["PATH"] ?? "/usr/bin:/bin")
        }
        process.environment = environment
        let pipe = Pipe()
        process.standardOutput = pipe
        process.standardError = pipe
        do {
            try process.run()
        } catch {
            show("Fluxibri konnte nicht starten: \(error.localizedDescription)")
            askButton.isEnabled = true
            doctorButton.isEnabled = true
            return
        }
        runningHarness = process
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            var output = Data()
            while true {
                let chunk = pipe.fileHandleForReading.availableData
                if chunk.isEmpty { break }
                output.append(chunk)
                let text = String(decoding: output, as: UTF8.self)
                DispatchQueue.main.async { self?.show(text) }
            }
            process.waitUntilExit()
            let emptyOutput = output.isEmpty
            DispatchQueue.main.async {
                self?.runningHarness = nil
                if emptyOutput { self?.show("Fluxibri hat keine Antwort geliefert.") }
                self?.askButton.isEnabled = true
                self?.doctorButton.isEnabled = true
                self?.refreshStatus()
            }
        }
    }

    func cancelHarness() {
        if runningHarness?.isRunning == true { runningHarness?.interrupt() }
    }

}

final class AppDelegate: NSObject, NSApplicationDelegate {
    private var statusItem: NSStatusItem!
    private let popover = NSPopover()

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory)
        popover.behavior = .transient
        popover.contentViewController = FluxibriController()
        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        if let button = statusItem.button {
            button.title = "☀"
            button.toolTip = "Fluxibri fragen"
            button.target = self
            button.action = #selector(togglePopover)
        }
    }

    func applicationWillTerminate(_ notification: Notification) {
        (popover.contentViewController as? FluxibriController)?.cancelHarness()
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

let application = NSApplication.shared
let delegate = AppDelegate()
application.delegate = delegate
application.run()
