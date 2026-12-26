import AppKit
import Foundation
import WebKit

public typealias WorkspaceResolveCallback = @convention(c) (
    UnsafePointer<UInt8>?, Int, UnsafePointer<UInt8>?, Int
) -> Void

private let keychainService = "fluxibri-edgeever"
private let companionGap: CGFloat = 10.0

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
    let safeStatus = escapeHTML(status.isEmpty ? "EdgeEver not configured" : status)
    let safeURL = escapeHTML(url.isEmpty ? "Automatic setup" : url)
    let stateClass = url.isEmpty ? "setup" : "offline"
    let headline = url.isEmpty
        ? "Notes ready to connect"
        : "EdgeEver is unreachable"
    let lead = url.isEmpty
        ? "Fluxibri can store your research results in editable EdgeEver notebooks — server, token and login are set up in one step."
        : "Fluxibri could not reach your EdgeEver server. Check that the service is running and reload."
    return """
    <!doctype html>
    <html lang="en">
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
          color: \(FxTheme.paper);
          background:
            radial-gradient(42rem 28rem at 12% 8%, rgba(\(FxTheme.cyanRGB), 0.24), transparent 62%),
            radial-gradient(38rem 26rem at 88% 14%, rgba(\(FxTheme.pinkRGB), 0.25), transparent 60%),
            radial-gradient(36rem 24rem at 76% 86%, rgba(\(FxTheme.yellowRGB), 0.16), transparent 62%),
            radial-gradient(32rem 24rem at 16% 88%, rgba(\(FxTheme.violetRGB), 0.22), transparent 62%),
            linear-gradient(145deg, \(FxTheme.ink) 0%, \(FxTheme.ink2) 45%, \(FxTheme.ink2) 100%);
        }
        .card {
          max-width: 680px;
          margin: 0 auto;
          padding: 28px 30px;
          border-radius: 22px;
          background: rgba(\(FxTheme.inkRGB), 0.72);
          border: 1px solid rgba(\(FxTheme.pinkRGB), 0.34);
          box-shadow: inset 0 1px 0 rgba(255,255,255,0.16), 0 22px 58px rgba(0,0,0,0.48), 0 0 42px rgba(\(FxTheme.cyanRGB),0.14);
          position: relative;
          overflow: hidden;
        }
        .card::before {
          content: "";
          position: absolute;
          top: 0; left: 0; right: 0; height: 4px;
          background: linear-gradient(95deg, \(FxTheme.yellow), \(FxTheme.orange), \(FxTheme.pink), \(FxTheme.violet), \(FxTheme.cyan), \(FxTheme.lime));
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
          background: rgba(\(FxTheme.yellowRGB), 0.16);
          border: 1px solid rgba(\(FxTheme.yellowRGB), 0.55);
          color: \(FxTheme.yellow);
        }
        .badge.offline {
          background: rgba(\(FxTheme.pinkRGB), 0.18);
          border-color: rgba(\(FxTheme.pinkRGB), 0.6);
          color: \(FxTheme.pink);
        }
        h1 {
          margin: 0 0 10px;
          font-size: 26px;
          line-height: 1.2;
          background: linear-gradient(95deg, \(FxTheme.yellow), \(FxTheme.pink), \(FxTheme.violet), \(FxTheme.cyan));
          -webkit-background-clip: text;
          color: transparent;
        }
        p { margin: 0 0 16px; font-size: 14px; line-height: 1.62; color: \(FxTheme.paper); }
        .meta {
          font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
          font-size: 12px;
          padding: 9px 12px;
          border-radius: 10px;
          background: rgba(255,255,255,0.06);
          border: 1px solid rgba(\(FxTheme.cyanRGB),0.24);
          color: \(FxTheme.cyan);
          margin-bottom: 20px;
        }
        h2 { font-size: 12px; text-transform: uppercase; letter-spacing: 0.08em; color: \(FxTheme.lime); margin: 18px 0 8px; }
        pre {
          margin: 0;
          padding: 13px 15px;
          border-radius: 12px;
          font-size: 12px;
          line-height: 1.55;
          overflow-x: auto;
          background: rgba(\(FxTheme.inkRGB), 0.85);
          border: 1px solid rgba(\(FxTheme.violetRGB), 0.34);
          color: \(FxTheme.paper);
        }
      </style>
    </head>
    <body>
      <div class="card">
        <div class="badge \(stateClass)">&#9679; \(safeStatus)</div>
        <h1>\(headline)</h1>
        <p>\(lead)</p>
        <div class="meta">\(safeURL)</div>
        <h2>1. One-step setup (prefers Linux nodes · 0 MB Mac VM RAM)</h2>
        <pre>fluxibri workspace install</pre>
        <p style="margin-top:8px;">The assistant sets up the container, notebook, MCP connection and your login automatically — no manual token copying or JSON editing is needed.</p>
        <h2>2. Login without searching</h2>
        <p>Your credentials are stored securely in the <strong>macOS Keychain</strong> (Linux: <code>~/.fluxibri/edgeever.login.json</code>). Click <strong>Login</strong> above and paste the password with <code>⌘V</code>.</p>
        <h2>3. Work together in notes</h2>
        <p>Write <code>- [ ] @fluxibri: compare prices</code> directly into a note and click <strong>Kommentare</strong> above. With <strong>⇄ Fluxibri</strong> you place both windows side by side.</p>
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
    private var hasDockedOnce: Bool = false
    private var urlObservation: NSKeyValueObservation?
    private var appearanceObserver: NSObjectProtocol?
    private var callback: WorkspaceResolveCallback?

    private func systemPrefersDark() -> Bool {
        let name = NSApp.effectiveAppearance.bestMatch(from: [.darkAqua, .aqua])
        return name == .darkAqua
    }

    private func edgeEverSidebarScript() -> String {
        """
        (function() {
          try {
            window.localStorage.setItem("edgeever.aiSidebar.open", "false");
          } catch (e) {}
        })();
        """
    }

    private func fluxibriThemeScript(isDark: Bool) -> String {
        let darkFlag = isDark ? "true" : "false"
        return """
        (function() {
          window.__fluxibriApplyTheme = function(dark) {
            try {
              var root = document.documentElement;
              if (!root) return;
              root.lang = "en-US";
              root.classList.toggle("dark", Boolean(dark));
              root.style.colorScheme = dark ? "dark" : "light";
              try {
                window.localStorage.setItem("edgeever.aiSidebar.open", "false");
              } catch (e) {}
              var id = "fluxibri-edgeever-theme";
              var style = document.getElementById(id);
              if (!style) {
                style = document.createElement("style");
                style.id = id;
                (document.head || root).appendChild(style);
              }
              style.textContent = [
                ":root {",
                "  --background: 210 20% 97% !important;",
                "  --foreground: 215 24% 12% !important;",
                "  --card: 0 0% 100% !important;",
                "  --card-foreground: 215 24% 12% !important;",
                "  --muted-foreground: 215 16% 36% !important;",
                "  --border: 214 20% 82% !important;",
                "  --brand-green: \(FxTheme.violet) !important;",
                "  --brand-green-hover: \(FxTheme.pink) !important;",
                "  --brand-green-text: \(FxTheme.violet) !important;",
                "  --workspace-canvas: color-mix(in srgb, \(FxTheme.ink) 4%, \(FxTheme.paper)) !important;",
                "  --workspace-sidebar: color-mix(in srgb, \(FxTheme.ink) 7%, \(FxTheme.paper)) !important;",
                "  --workspace-memo-list: color-mix(in srgb, \(FxTheme.ink) 2%, \(FxTheme.paper)) !important;",
                "  --workspace-editor: \(FxTheme.paper) !important;",
                "  --workspace-divider: color-mix(in srgb, \(FxTheme.ink) 14%, \(FxTheme.paper)) !important;",
                "  --workspace-memo-divider: color-mix(in srgb, \(FxTheme.ink) 10%, \(FxTheme.paper)) !important;",
                "  --workspace-selection: color-mix(in srgb, \(FxTheme.violet) 16%, \(FxTheme.paper)) !important;",
                "}",
                "html.dark {",
                "  --background: 216 20% 8% !important;",
                "  --foreground: 210 22% 94% !important;",
                "  --card: 216 18% 12% !important;",
                "  --card-foreground: 210 22% 94% !important;",
                "  --muted: 216 16% 17% !important;",
                "  --muted-foreground: 212 16% 74% !important;",
                "  --accent: 216 16% 19% !important;",
                "  --accent-foreground: 210 22% 96% !important;",
                "  --border: 215 16% 26% !important;",
                "  --input: 215 16% 26% !important;",
                "  --brand-green: \(FxTheme.cyan) !important;",
                "  --brand-green-hover: \(FxTheme.lime) !important;",
                "  --brand-green-text: \(FxTheme.cyan) !important;",
                "  --workspace-canvas: color-mix(in srgb, \(FxTheme.ink) 100%, \(FxTheme.ink)) !important;",
                "  --workspace-sidebar: color-mix(in srgb, \(FxTheme.ink2) 70%, \(FxTheme.ink)) !important;",
                "  --workspace-memo-list: color-mix(in srgb, \(FxTheme.ink2) 55%, \(FxTheme.ink)) !important;",
                "  --workspace-editor: color-mix(in srgb, \(FxTheme.ink) 92%, \(FxTheme.ink)) !important;",
                "  --workspace-divider: color-mix(in srgb, \(FxTheme.ink2) 60%, \(FxTheme.ink)) !important;",
                "  --workspace-memo-divider: color-mix(in srgb, \(FxTheme.ink2) 45%, \(FxTheme.ink)) !important;",
                "  --workspace-selection: color-mix(in srgb, \(FxTheme.violet) 28%, \(FxTheme.ink)) !important;",
                "}",
                "html, body { -webkit-font-smoothing: antialiased; }",
                "aside[aria-label*=\\"chat\\" i], aside[aria-label*=\\"assistant\\" i], aside[aria-label*=\\"assistent\\" i] { display: none !important; }",
                "@media (max-width: 960px) { body { font-size: 13.5px; } }"
              ].join("\n");
            } catch (e) {}
          };
          window.__fluxibriApplyTheme(\(darkFlag));
        })();
        """
    }

    private func syncWebViewTheme() {
        let flag = systemPrefersDark() ? "true" : "false"
        webView?.evaluateJavaScript(
            "if (window.__fluxibriApplyTheme) window.__fluxibriApplyTheme(\(flag));",
            completionHandler: nil
        )
    }

    private func syncObservedURL(_ candidate: URL?) {
        guard let loaded = candidate?.absoluteString, isAllowedWebURL(loaded) != nil else { return }
        currentURL = loaded
        urlLabel?.stringValue = loaded
        copyButton?.isEnabled = true
        openButton?.isEnabled = true
        // EdgeEver SPA keeps window.location at "/"; the bridge scans the notebook when no /memos/<id> is in the URL.
        resolveButton?.isEnabled = true
    }

    private func findFluxibriMainWindow() -> NSWindow? {
        return NSApp.windows.first { candidate in
            candidate !== self.window && candidate.title == "Fluxibri"
        }
    }

    private func dockSideBySide(focusFluxibri: Bool = false) {
        guard let panel = self.window else { return }
        guard let fluxibri = findFluxibriMainWindow() else {
            panel.center()
            panel.makeKeyAndOrderFront(nil)
            return
        }
        let screen = fluxibri.screen ?? panel.screen ?? NSScreen.main
        if let visible = screen?.visibleFrame {
            let maxTotal = visible.width - companionGap
            var fluxFrame = fluxibri.frame
            fluxFrame.size.width = min(max(fluxFrame.width, 456.0), max(456.0, maxTotal * 0.42))
            fluxFrame.size.height = min(fluxFrame.height, visible.height)

            var panelFrame = panel.frame
            let remaining = max(panel.minSize.width, maxTotal - fluxFrame.width)
            panelFrame.size.width = min(max(panelFrame.width, 720.0), remaining)
            panelFrame.size.height = min(max(panelFrame.height, fluxFrame.height, 640.0), visible.height)

            let totalWidth = fluxFrame.width + companionGap + panelFrame.width
            let startX: CGFloat
            if totalWidth <= visible.width {
                startX = visible.minX + floor((visible.width - totalWidth) / 2.0)
            } else {
                startX = visible.minX
                panelFrame.size.width = max(panel.minSize.width, visible.width - fluxFrame.width - companionGap)
            }
            let topY = visible.maxY - max(0.0, floor((visible.height - max(fluxFrame.height, panelFrame.height)) / 2.0))
            fluxFrame.origin = NSPoint(x: startX, y: max(visible.minY, topY - fluxFrame.height))
            panelFrame.origin = NSPoint(
                x: min(visible.maxX - panelFrame.width, fluxFrame.maxX + companionGap),
                y: max(visible.minY, topY - panelFrame.height)
            )
            fluxibri.setFrame(fluxFrame, display: true, animate: false)
            panel.setFrame(panelFrame, display: true, animate: false)
        }
        if fluxibri.isMiniaturized {
            fluxibri.deminiaturize(nil)
        }
        if focusFluxibri {
            panel.orderFront(nil)
            fluxibri.makeKeyAndOrderFront(nil)
        } else {
            fluxibri.orderFront(nil)
            panel.makeKeyAndOrderFront(nil)
        }
        NSApp.activate(ignoringOtherApps: true)
    }

    private func ensureWindow() {
        if window != nil { return }
        let frame = NSRect(x: 0, y: 0, width: 880, height: 700)
        let win = NSWindow(
            contentRect: frame,
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered,
            defer: false
        )
        win.title = "Fluxibri Workspace · EdgeEver"
        win.minSize = NSSize(width: 720, height: 460)
        win.isReleasedWhenClosed = false
        win.delegate = self

        let content = NSView(frame: frame)
        content.wantsLayer = true

        let toolbar = NSVisualEffectView(frame: .zero)
        toolbar.material = .headerView
        toolbar.blendingMode = .withinWindow
        toolbar.translatesAutoresizingMaskIntoConstraints = false
        content.addSubview(toolbar)

        let badge = NSTextField(labelWithString: "● Ready")
        badge.font = .systemFont(ofSize: 11.5, weight: .semibold)
        badge.textColor = FxTheme.limeColor
        badge.lineBreakMode = .byTruncatingTail
        badge.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(badge)
        self.statusLabel = badge

        let urlPill = NSTextField(labelWithString: "")
        urlPill.font = .monospacedSystemFont(ofSize: 10.5, weight: .regular)
        urlPill.textColor = .secondaryLabelColor
        urlPill.lineBreakMode = .byTruncatingMiddle
        urlPill.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(urlPill)
        self.urlLabel = urlPill

        let dockBtn = NSButton(title: "⇄ Fluxibri", target: self, action: #selector(dockAction))
        dockBtn.bezelStyle = .rounded
        dockBtn.toolTip = "Fluxibri und EdgeEver nebeneinander anordnen"
        dockBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(dockBtn)

        let reloadBtn = NSButton(title: "↻", target: self, action: #selector(reloadAction))
        reloadBtn.bezelStyle = .rounded
        reloadBtn.toolTip = "Reload"
        reloadBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(reloadBtn)

        let loginBtn = NSButton(title: "Login", target: self, action: #selector(copyLoginAction))
        loginBtn.bezelStyle = .rounded
        loginBtn.toolTip = "Copy the EdgeEver password from the macOS Keychain"
        loginBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(loginBtn)
        self.loginButton = loginBtn

        let copyBtn = NSButton(title: "URL", target: self, action: #selector(copyAction))
        copyBtn.bezelStyle = .rounded
        copyBtn.toolTip = "Copy a link to the current note"
        copyBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(copyBtn)
        self.copyButton = copyBtn

        let openBtn = NSButton(title: "↗", target: self, action: #selector(openExternalAction))
        openBtn.bezelStyle = .rounded
        openBtn.toolTip = "Open in browser"
        openBtn.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(openBtn)
        self.openButton = openBtn

        let resolveBtn = NSButton(title: "Kommentare", target: self, action: #selector(resolveAction))
        resolveBtn.bezelStyle = .rounded
        resolveBtn.toolTip = "Process open @fluxibri comments in the Workspace (⌘⇧R)"
        resolveBtn.contentTintColor = FxTheme.pinkColor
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
        let sidebarScript = WKUserScript(
            source: edgeEverSidebarScript(),
            injectionTime: .atDocumentStart,
            forMainFrameOnly: true
        )
        config.userContentController.addUserScript(sidebarScript)
        let themeScript = WKUserScript(
            source: fluxibriThemeScript(isDark: systemPrefersDark()),
            injectionTime: .atDocumentEnd,
            forMainFrameOnly: true
        )
        config.userContentController.addUserScript(themeScript)
        let web = WKWebView(frame: .zero, configuration: config)
        web.navigationDelegate = self
        web.translatesAutoresizingMaskIntoConstraints = false
        content.addSubview(web)
        self.webView = web
        self.urlObservation = web.observe(\.url, options: [.new]) { [weak self] view, _ in
            DispatchQueue.main.async {
                self?.syncObservedURL(view.url)
            }
        }
        self.appearanceObserver = DistributedNotificationCenter.default().addObserver(
            forName: Notification.Name("AppleInterfaceThemeChangedNotification"),
            object: nil,
            queue: .main
        ) { [weak self] _ in
            DispatchQueue.main.async {
                self?.syncWebViewTheme()
            }
        }

        NSLayoutConstraint.activate([
            toolbar.topAnchor.constraint(equalTo: content.topAnchor),
            toolbar.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            toolbar.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            toolbar.heightAnchor.constraint(equalToConstant: 46),

            badge.leadingAnchor.constraint(equalTo: toolbar.leadingAnchor, constant: 12),
            badge.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),
            badge.widthAnchor.constraint(lessThanOrEqualToConstant: 205),

            urlPill.leadingAnchor.constraint(equalTo: badge.trailingAnchor, constant: 8),
            urlPill.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),
            urlPill.trailingAnchor.constraint(lessThanOrEqualTo: dockBtn.leadingAnchor, constant: -8),

            resolveBtn.trailingAnchor.constraint(equalTo: toolbar.trailingAnchor, constant: -12),
            resolveBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            openBtn.trailingAnchor.constraint(equalTo: resolveBtn.leadingAnchor, constant: -6),
            openBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            copyBtn.trailingAnchor.constraint(equalTo: openBtn.leadingAnchor, constant: -6),
            copyBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            loginBtn.trailingAnchor.constraint(equalTo: copyBtn.leadingAnchor, constant: -6),
            loginBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            reloadBtn.trailingAnchor.constraint(equalTo: loginBtn.leadingAnchor, constant: -6),
            reloadBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

            dockBtn.trailingAnchor.constraint(equalTo: reloadBtn.leadingAnchor, constant: -6),
            dockBtn.centerYAnchor.constraint(equalTo: toolbar.centerYAnchor),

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
        resolveButton?.isEnabled = reachable
        setStatus(status, reload: false)

        if reachable, let target = isAllowedWebURL(url) {
            webView?.load(URLRequest(url: target))
        } else {
            webView?.loadHTMLString(onboardingHTML(url: url, status: status), baseURL: nil)
        }
        if !hasDockedOnce {
            hasDockedOnce = true
            dockSideBySide(focusFluxibri: false)
        } else {
            if let fluxibri = findFluxibriMainWindow(), fluxibri.isVisible && !fluxibri.isMiniaturized {
                fluxibri.orderFront(nil)
            } else {
                dockSideBySide(focusFluxibri: false)
            }
            window?.makeKeyAndOrderFront(nil)
            NSApp.activate(ignoringOtherApps: true)
        }
    }

    func setStatus(_ status: String, reload: Bool) {
        statusLabel?.stringValue = "● \(status)"
        let lower = status.lowercased()
        if lower.contains("live") || lower.contains("done") || lower.contains("erledigt") || lower.contains("ready") || lower.contains("kopiert") || lower.contains("copied") || lower.contains("docked") {
            statusLabel?.textColor = FxTheme.limeColor
        } else if lower.contains("work") || lower.contains("check") || lower.contains("läuf") {
            statusLabel?.textColor = FxTheme.orangeColor
        } else {
            statusLabel?.textColor = FxTheme.pinkColor
        }
        if reload {
            reloadAction()
        }
    }

    func close() {
        window?.orderOut(nil)
    }

    @objc private func dockAction() {
        dockSideBySide(focusFluxibri: true)
        setStatus("Docked side by side", reload: false)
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
                    self.setStatus("No login saved", reload: false)
                    return
                }
                let board = NSPasteboard.general
                board.clearContents()
                board.setString(creds.password, forType: .string)
                self.setStatus("Login copied · \(creds.username) + ⌘V", reload: false)
            }
        }
    }

    @objc private func copyAction() {
        guard !currentURL.isEmpty else { return }
        let board = NSPasteboard.general
        board.clearContents()
        board.setString(currentURL, forType: .string)
        setStatus("Link copied", reload: false)
    }

    @objc private func openExternalAction() {
        guard let target = isAllowedWebURL(currentURL) else { return }
        NSWorkspace.shared.open(target)
    }

    @objc private func resolveAction() {
        guard let cb = callback else { return }
        setStatus("Checking comments…", reload: false)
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
        syncObservedURL(webView.url)
        syncWebViewTheme()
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
