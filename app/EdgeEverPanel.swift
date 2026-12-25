import AppKit
import Foundation
import WebKit

public typealias WorkspaceResolveCallback = @convention(c) (
    UnsafePointer<UInt8>?, Int, UnsafePointer<UInt8>?, Int
) -> Void

private let keychainService = "fluxibri-edgeever"

private func utf8String(_ pointer: UnsafePointer<UInt8>?, _ length: Int) -> String {
    guard let pointer, length > 0 else { return "" }
    let buffer = UnsafeBufferPointer(start: pointer, count: length)
    return String(decoding: buffer, as: UTF8.self)
}

private func isAllowedWebURL(_ raw: String) -> URL? {
    let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty, let url = URL(string: trimmed),
          let scheme = url.scheme?.lowercased(),
          scheme == "http" || scheme == "https",
          url.host != nil else { return nil }
    return url
}

private func escapeHTML(_ text: String) -> String {
    var out = text
    out = out.replacingOccurrences(of: "&", with: "&amp;")
    out = out.replacingOccurrences(of: "<", with: "&lt;")
    out = out.replacingOccurrences(of: ">", with: "&gt;")
    out = out.replacingOccurrences(of: "\"", with: "&quot;")
    return out
}

private func runSecurity(_ arguments: [String]) -> (status: Int32, stdout: String) {
    let proc = Process()
    proc.executableURL = URL(fileURLWithPath: "/usr/bin/security")
    proc.arguments = arguments
    let outPipe = Pipe()
    let errPipe = Pipe()
    proc.standardOutput = outPipe
    proc.standardError = errPipe
    do {
        try proc.run()
        let outData = outPipe.fileHandleForReading.readDataToEndOfFile()
        proc.waitUntilExit()
        return (proc.terminationStatus, String(data: outData, encoding: .utf8) ?? "")
    } catch {
        return (-1, "")
    }
}

private func parseKeychainAccount(_ output: String) -> String {
    guard let regex = try? NSRegularExpression(pattern: "\"acct\"<blob>=\"([^\"]*)\""),
          let match = regex.firstMatch(in: output, range: NSRange(output.startIndex..., in: output)),
          let range = Range(match.range(at: 1), in: output) else {
        return "admin"
    }
    let user = String(output[range]).trimmingCharacters(in: .whitespacesAndNewlines)
    return user.isEmpty ? "admin" : user
}

private func readStoredEdgeEverLogin() -> (username: String, password: String)? {
    let meta = runSecurity(["find-generic-password", "-s", keychainService])
    if meta.status == 0 {
        let pwRes = runSecurity(["find-generic-password", "-s", keychainService, "-w"])
        if pwRes.status == 0 {
            let pw = pwRes.stdout.trimmingCharacters(in: CharacterSet(charactersIn: "\r\n"))
            if !pw.isEmpty {
                return (parseKeychainAccount(meta.stdout), pw)
            }
        }
    }
    let fallbackURL = FileManager.default.homeDirectoryForCurrentUser
        .appendingPathComponent(".fluxibri/edgeever.login.json")
    if let data = try? Data(contentsOf: fallbackURL),
       let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
       let pw = json["password"] as? String, !pw.isEmpty {
        let rawUser = (json["username"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return (rawUser.isEmpty ? "admin" : rawUser, pw)
    }
    return nil
}

private func onboardingHTML(url: String, status: String) -> String {
    let safeStatus = escapeHTML(status.isEmpty ? "EdgeEver noch nicht eingerichtet" : status)
    let safeURL = escapeHTML(url.isEmpty ? "Automatische Einrichtung" : url)
    let stateClass = url.isEmpty ? "setup" : "offline"
    let headline = url.isEmpty
        ? "Notizen bereit zum Verbinden"
        : "EdgeEver gerade nicht erreichbar"
    let lead = url.isEmpty
        ? "Fluxibri legt deine Recherche-Ergebnisse automatisch in editierbaren EdgeEver-Notizbüchern ab — Server, Token und Login werden in einem Schritt eingerichtet."
        : "Fluxibri konnte deinen EdgeEver-Server nicht erreichen. Prüfe kurz, ob der Dienst läuft, und lade neu."
    return """
    <!doctype html>
    <html lang="de">
    <head>
      <meta charset="utf-8">
      <meta name="viewport" content="width=device-width,initial-scale=1">
      <style>
        :root { color-scheme: light dark; }
        * { box-sizing: border-box; }
        body {
          margin: 0;
          padding: 36px 28px;
          min-height: 100vh;
          font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", sans-serif;
          color: #eef9fc;
          background:
            radial-gradient(42rem 28rem at 12% 8%, rgba(0, 229, 255, 0.24), transparent 62%),
            radial-gradient(38rem 26rem at 88% 14%, rgba(255, 107, 157, 0.25), transparent 60%),
            radial-gradient(36rem 24rem at 76% 86%, rgba(255, 209, 102, 0.16), transparent 62%),
            radial-gradient(32rem 24rem at 16% 88%, rgba(192, 132, 252, 0.22), transparent 62%),
            linear-gradient(145deg, #06131f 0%, #0e253e 45%, #241345 100%);
        }
        .card {
          max-width: 680px;
          margin: 0 auto;
          padding: 28px 30px;
          border-radius: 22px;
          background: rgba(12, 26, 40, 0.72);
          border: 1px solid rgba(255, 158, 196, 0.34);
          backdrop-filter: blur(18px);
          box-shadow: inset 0 1px 0 rgba(255,255,255,0.16), 0 22px 58px rgba(0,0,0,0.48), 0 0 42px rgba(0,229,255,0.14);
          position: relative;
          overflow: hidden;
        }
        .card::before {
          content: "";
          position: absolute;
          top: 0; left: 0; right: 0; height: 4px;
          background: linear-gradient(95deg, #ffd166, #ff9e64, #ff6b9d, #c084fc, #00e5ff, #00f5a0);
        }
        .badge {
          display: inline-flex;
          align-items: center;
          gap: 7px;
          padding: 5px 12px;
          border-radius: 999px;
          font-size: 11px;
          font-weight: 700;
          letter-spacing: 0.06em;
          text-transform: uppercase;
          margin-bottom: 14px;
          background: rgba(255, 209, 102, 0.16);
          border: 1px solid rgba(255, 209, 102, 0.55);
          color: #ffe072;
        }
        .badge.offline {
          background: rgba(255, 107, 157, 0.18);
          border-color: rgba(255, 107, 157, 0.6);
          color: #ffb2d1;
        }
        h1 {
          margin: 0 0 10px;
          font-size: 26px;
          line-height: 1.2;
          background: linear-gradient(95deg, #ffe072, #ff6b9d, #c084fc, #4ef0ff);
          -webkit-background-clip: text;
          color: transparent;
        }
        p { margin: 0 0 16px; font-size: 14px; line-height: 1.62; color: #cce6ee; }
        .meta {
          font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
          font-size: 12px;
          padding: 9px 12px;
          border-radius: 10px;
          background: rgba(255,255,255,0.06);
          border: 1px solid rgba(0,229,255,0.24);
          color: #7ef6ff;
          margin-bottom: 20px;
        }
        h2 { font-size: 12px; text-transform: uppercase; letter-spacing: 0.08em; color: #00f5a0; margin: 18px 0 8px; }
        pre {
          margin: 0;
          padding: 13px 15px;
          border-radius: 12px;
          font-size: 12px;
          line-height: 1.55;
          overflow-x: auto;
          background: rgba(5, 16, 26, 0.85);
          border: 1px solid rgba(192, 132, 252, 0.34);
          color: #eaf7ff;
        }
      </style>
    </head>
    <body>
      <div class="card">
        <div class="badge \(stateClass)">&#9679; \(safeStatus)</div>
        <h1>\(headline)</h1>
        <p>\(lead)</p>
        <div class="meta">\(safeURL)</div>
        <h2>1. Ein-Schritt-Einrichtung (bevorzugt Linux-Nodes · 0 MB Mac-VM-RAM)</h2>
        <pre>fluxibri workspace install</pre>
        <p style="margin-top:8px;">Der Assistent richtet Container, Notizbuch, MCP-Verbindung und deinen Login automatisch ein — kein manuelles Token-Kopieren oder JSON-Bearbeiten nötig.</p>
        <h2>2. Login ohne Suchen</h2>
        <p>Deine Zugangsdaten liegen sicher im <strong>macOS-Schlüsselbund</strong> (Linux: <code>~/.fluxibri/edgeever.login.json</code>). Klicke in der Leiste oben auf <strong>Login kopieren</strong> und füge das Passwort mit <code>⌘V</code> ein.</p>
        <h2>3. Gemeinsam in Notizen arbeiten</h2>
        <p>Schreibe <code>- [ ] @fluxibri: bitte Preise vergleichen</code> direkt in eine Notiz und klicke oben auf <strong>Kommentare abarbeiten</strong>.</p>
      </div>
    </body>
    </html>
    """
}

@MainActor
private final class EdgeEverPanelController: NSObject, WKNavigationDelegate, NSWindowDelegate {
    static let shared = EdgeEverPanelController()

    private var window: NSWindow?
    private var webView: WKWebView?
    private var statusLabel: NSTextField?
    private var urlLabel: NSTextField?
    private var loginButton: NSButton?
    private var resolveButton: NSButton?
    private var openButton: NSButton?
    private var copyButton: NSButton?
    private var currentURL: String = ""
    private var currentMemo: String = ""
    private var callback: WorkspaceResolveCallback?

    private func ensureWindow() {
        if window != nil { return }
        let frame = NSRect(x: 0, y: 0, width: 980, height: 700)
        let win = NSWindow(
            contentRect: frame,
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered,
            defer: false
        )
        win.title = "Fluxibri Workspace · EdgeEver"
        win.minSize = NSSize(width: 780, height: 480)
        win.isReleasedWhenClosed = false
        win.delegate = self
        win.center()

        let content = NSView(frame: frame)
        content.wantsLayer = true

        let toolbar = NSVisualEffectView(frame: .zero)
        toolbar.material = .headerView
        toolbar.blendingMode = .withinWindow
        toolbar.translatesAutoresizingMaskIntoConstraints = false
        content.addSubview(toolbar)

        let badge = NSTextField(labelWithString: "● Ready")
        badge.font = .systemFont(ofSize: 11.5, weight: .semibold)
        badge.textColor = NSColor(calibratedRed: 0.0, green: 0.72, blue: 0.56, alpha: 1.0)
        badge.lineBreakMode = .byTruncatingTail
        badge.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(badge)
        self.statusLabel = badge

        let urlPill = NSTextField(labelWithString: "")
        urlPill.font = .monospacedSystemFont(ofSize: 11, weight: .regular)
        urlPill.textColor = .secondaryLabelColor
        urlPill.lineBreakMode = .byTruncatingMiddle
        urlPill.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(urlPill)
        self.urlLabel = urlPill

        let reloadBtn = NSButton(title: "↻", target: self, action: #selector(reloadAction))
        reloadBtn.bezelStyle = .rounded
        reloadBtn.toolTip = "Neu laden"
        reloadBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(reloadBtn)

        let loginBtn = NSButton(title: "Login kopieren", target: self, action: #selector(copyLoginAction))
        loginBtn.bezelStyle = .rounded
        loginBtn.toolTip = "EdgeEver-Passwort aus dem macOS-Schlüsselbund in die Zwischenablage kopieren"
        loginBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(loginBtn)
        self.loginButton = loginBtn

        let copyBtn = NSButton(title: "Kopieren", target: self, action: #selector(copyAction))
        copyBtn.bezelStyle = .rounded
        copyBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(copyBtn)
        self.copyButton = copyBtn

        let openBtn = NSButton(title: "↗ Browser", target: self, action: #selector(openExternalAction))
        openBtn.bezelStyle = .rounded
        openBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(openBtn)
        self.openButton = openBtn

        let resolveBtn = NSButton(title: "Kommentare abarbeiten", target: self, action: #selector(resolveAction))
        resolveBtn.bezelStyle = .rounded
        resolveBtn.contentTintColor = NSColor(calibratedRed: 0.9, green: 0.24, blue: 0.56, alpha: 1.0)
        resolveBtn.keyEquivalent = "r"
        resolveBtn.keyEquivalentModifierMask = [.command, .shift]
        resolveBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(resolveBtn)
        self.resolveButton = resolveBtn

        let hairline = NSBox()
        hairline.boxType = .separator
        hairline.translatesAutoresizingMaskIntoConstraints = false
        content.addSubview(hairline)

        let config = WKWebViewConfiguration()
        config.websiteDataStore = .default()
        let web = WKWebView(frame: .zero, configuration: config)
        web.navigationDelegate = self
        web.translatesAutoresizingMaskIntoConstraints = false
        content.addSubview(web)
        self.webView = web

        NSLayoutConstraint.activate([
            toolbar.topAnchor.constraint(equalTo: content.topAnchor),
            toolbar.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            toolbar.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            toolbar.heightAnchor.constraint(equalToConstant: 48),

            badge.leadingAnchor.constraint(equalTo: toolbar.leadingAnchor, constant: 14),
            badge.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),
            badge.widthAnchor.constraint(lessThanOrEqualToConstant: 240),

            urlPill.leadingAnchor.constraint(equalTo: badge.trailingAnchor, constant: 10),
            urlPill.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),
            urlPill.trailingAnchor.constraint(lessThanOrEqualTo: reloadBtn.leadingAnchor, constant: -10),

            resolveBtn.trailingAnchor.constraint(equalTo: toolbar.trailingAnchor, constant: -14),
            resolveBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            openBtn.trailingAnchor.constraint(equalTo: resolveBtn.leadingAnchor, constant: -8),
            openBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            copyBtn.trailingAnchor.constraint(equalTo: openBtn.leadingAnchor, constant: -8),
            copyBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            loginBtn.trailingAnchor.constraint(equalTo: copyBtn.leadingAnchor, constant: -8),
            loginBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            reloadBtn.trailingAnchor.constraint(equalTo: loginBtn.leadingAnchor, constant: -8),
            reloadBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            hairline.topAnchor.constraint(equalTo: toolbar.bottomAnchor),
            hairline.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            hairline.trailingAnchor.constraint(equalTo: content.trailingAnchor),

            web.topAnchor.constraint(equalTo: hairline.bottomAnchor),
            web.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            web.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            web.bottomAnchor.constraint(equalTo: content.bottomAnchor),
        ])

        badge.setContentCompressionResistancePriority(.defaultHigh, for: .horizontal)
        urlPill.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)

        win.contentView = content
        self.window = win
    }

    func open(url: String, memo: String, status: String, reachable: Bool, callback: WorkspaceResolveCallback?) {
        ensureWindow()
        self.currentURL = url
        self.currentMemo = memo
        self.callback = callback
        let hasWebURL = isAllowedWebURL(url) != nil
        urlLabel?.stringValue = hasWebURL ? url : ""
        copyButton?.isEnabled = hasWebURL
        openButton?.isEnabled = hasWebURL
        resolveButton?.isEnabled = reachable && (!memo.isEmpty || url.contains("/memos/"))
        setStatus(status, reload: false)

        if reachable, let target = isAllowedWebURL(url) {
            webView?.load(URLRequest(url: target))
        } else {
            webView?.loadHTMLString(onboardingHTML(url: url, status: status), baseURL: nil)
        }
        window?.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    func setStatus(_ status: String, reload: Bool) {
        statusLabel?.stringValue = "● \(status)"
        let lower = status.lowercased()
        if lower.contains("live") || lower.contains("done") || lower.contains("erledigt") || lower.contains("ready") || lower.contains("kopiert") {
            statusLabel?.textColor = NSColor(calibratedRed: 0.0, green: 0.72, blue: 0.54, alpha: 1.0)
        } else if lower.contains("work") || lower.contains("check") || lower.contains("läuf") {
            statusLabel?.textColor = NSColor(calibratedRed: 0.9, green: 0.55, blue: 0.0, alpha: 1.0)
        } else {
            statusLabel?.textColor = NSColor(calibratedRed: 0.9, green: 0.24, blue: 0.52, alpha: 1.0)
        }
        if reload {
            reloadAction()
        }
    }

    func close() {
        window?.orderOut(nil)
    }

    @objc private func reloadAction() {
        if let target = isAllowedWebURL(currentURL) {
            webView?.load(URLRequest(url: target))
        } else {
            webView?.loadHTMLString(onboardingHTML(url: currentURL, status: statusLabel?.stringValue ?? "Not configured"), baseURL: nil)
        }
    }

    @objc private func copyLoginAction() {
        loginButton?.isEnabled = false
        DispatchQueue.global(qos: .userInitiated).async {
            let creds = readStoredEdgeEverLogin()
            DispatchQueue.main.async {
                self.loginButton?.isEnabled = true
                guard let creds else {
                    self.setStatus("Kein Login gespeichert", reload: false)
                    return
                }
                let board = NSPasteboard.general
                board.clearContents()
                board.setString(creds.password, forType: .string)
                self.setStatus("Login kopiert · \(creds.username) + ⌘V", reload: false)
            }
        }
    }

    @objc private func copyAction() {
        guard !currentURL.isEmpty else { return }
        let board = NSPasteboard.general
        board.clearContents()
        board.setString(currentURL, forType: .string)
        setStatus("Link kopiert", reload: false)
    }

    @objc private func openExternalAction() {
        guard let target = isAllowedWebURL(currentURL) else { return }
        NSWorkspace.shared.open(target)
    }

    @objc private func resolveAction() {
        guard let cb = callback else { return }
        setStatus("Kommentare werden geprüft…", reload: false)
        let urlBytes = Array(currentURL.utf8)
        let memoBytes = Array(currentMemo.utf8)
        urlBytes.withUnsafeBufferPointer { uBuf in
            memoBytes.withUnsafeBufferPointer { mBuf in
                cb(uBuf.baseAddress, uBuf.count, mBuf.baseAddress, mBuf.count)
            }
        }
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        let message = "Offline: \(error.localizedDescription)"
        setStatus("Offline", reload: false)
        webView.loadHTMLString(onboardingHTML(url: currentURL, status: message), baseURL: nil)
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        if let loaded = webView.url?.absoluteString, isAllowedWebURL(loaded) != nil {
            currentURL = loaded
            urlLabel?.stringValue = loaded
            let hasMemo = !currentMemo.isEmpty || loaded.contains("/memos/")
            resolveButton?.isEnabled = hasMemo
        }
    }
}

@_cdecl("fluxibri_workspace_open")
public func fluxibri_workspace_open(
    _ urlPtr: UnsafePointer<UInt8>?, _ urlLen: Int,
    _ memoPtr: UnsafePointer<UInt8>?, _ memoLen: Int,
    _ statusPtr: UnsafePointer<UInt8>?, _ statusLen: Int,
    _ reachable: Bool,
    _ callback: WorkspaceResolveCallback?
) {
    let url = utf8String(urlPtr, urlLen)
    let memo = utf8String(memoPtr, memoLen)
    let status = utf8String(statusPtr, statusLen)
    DispatchQueue.main.async {
        EdgeEverPanelController.shared.open(
            url: url, memo: memo, status: status, reachable: reachable, callback: callback
        )
    }
}

@_cdecl("fluxibri_workspace_set_status")
public func fluxibri_workspace_set_status(
    _ statusPtr: UnsafePointer<UInt8>?, _ statusLen: Int, _ reload: Bool
) {
    let status = utf8String(statusPtr, statusLen)
    DispatchQueue.main.async {
        EdgeEverPanelController.shared.setStatus(status, reload: reload)
    }
}

@_cdecl("fluxibri_workspace_close")
public func fluxibri_workspace_close() {
    DispatchQueue.main.async {
        EdgeEverPanelController.shared.close()
    }
}
