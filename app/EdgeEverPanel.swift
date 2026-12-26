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
        :root {
          color-scheme: light dark;
          --bg: \(FxTheme.paper);
          --fg: \(FxTheme.ink);
          --card-bg: rgba(\(FxTheme.paperRGB), 0.92);
          --card-border: rgba(\(FxTheme.violetRGB), 0.36);
          --card-shadow: inset 0 1.5px 0 rgba(255,255,255,0.95), inset 0 -1.5px 0 rgba(\(FxTheme.violetRGB), 0.14), 0 22px 54px rgba(\(FxTheme.inkRGB), 0.14), 0 6px 16px rgba(\(FxTheme.violetRGB), 0.10);
          --gloss: linear-gradient(180deg, rgba(255,255,255,0.68) 0%, rgba(255,255,255,0.18) 52%, transparent 100%);
          --badge-bg: rgba(\(FxTheme.yellowRGB), 0.34);
          --badge-border: rgba(\(FxTheme.orangeRGB), 0.60);
          --badge-fg: \(FxTheme.ink);
          --badge-shadow: inset 0 1px 0 rgba(255,255,255,0.8), 0 4px 12px rgba(\(FxTheme.orangeRGB), 0.16);
          --badge-off-bg: rgba(\(FxTheme.pinkRGB), 0.18);
          --badge-off-border: rgba(\(FxTheme.pinkRGB), 0.62);
          --badge-off-fg: \(FxTheme.ink);
          --h1-grad: linear-gradient(95deg, #6b1fd4, #b30660, #a63a00);
          --meta-bg: rgba(\(FxTheme.violetRGB), 0.08);
          --meta-border: rgba(\(FxTheme.violetRGB), 0.32);
          --meta-shadow: inset 0 1px 2px rgba(\(FxTheme.inkRGB), 0.08), inset 0 -1px 0 rgba(255,255,255,0.75);
          --meta-fg: #6b1fd4;
          --h2-a: #6b1fd4;
          --h2-b: #9c0c7c;
          --h2-c: #005b6b;
          --pre-bg: linear-gradient(180deg, rgba(22, 10, 44, 0.96) 0%, rgba(\(FxTheme.inkRGB), 0.98) 100%);
          --pre-border: rgba(\(FxTheme.violetRGB), 0.48);
          --pre-shadow: inset 0 1px 0 rgba(255,255,255,0.16), 0 10px 24px rgba(\(FxTheme.inkRGB), 0.22);
          --pre-fg: \(FxTheme.paper);
          --code-bg: rgba(\(FxTheme.violetRGB), 0.11);
          --code-fg: \(FxTheme.ink);
          --mesh:
            radial-gradient(38rem 26rem at 10% 8%, rgba(\(FxTheme.cyanRGB), 0.20), transparent 62%),
            radial-gradient(36rem 24rem at 90% 12%, rgba(\(FxTheme.pinkRGB), 0.18), transparent 60%),
            radial-gradient(34rem 24rem at 78% 88%, rgba(\(FxTheme.yellowRGB), 0.22), transparent 62%),
            radial-gradient(32rem 22rem at 14% 88%, rgba(\(FxTheme.violetRGB), 0.15), transparent 62%),
            radial-gradient(28rem 20rem at 52% 48%, rgba(\(FxTheme.limeRGB), 0.14), transparent 64%),
            linear-gradient(145deg, \(FxTheme.paper) 0%, #fff2fc 55%, #f7f4ff 100%);
        }
        @media (prefers-color-scheme: dark) {
          :root {
            --bg: \(FxTheme.ink);
            --fg: \(FxTheme.paper);
            --card-bg: linear-gradient(180deg, rgba(\(FxTheme.ink2RGB), 0.88) 0%, rgba(\(FxTheme.inkRGB), 0.84) 100%);
            --card-border: rgba(\(FxTheme.pinkRGB), 0.44);
            --card-shadow: inset 0 1.5px 0 rgba(255,255,255,0.24), inset 0 -1.5px 0 rgba(0,0,0,0.45), 0 28px 64px rgba(0,0,0,0.56), 0 0 42px rgba(\(FxTheme.cyanRGB), 0.16);
            --gloss: linear-gradient(180deg, rgba(255,255,255,0.16) 0%, rgba(255,255,255,0.04) 55%, transparent 100%);
            --badge-bg: rgba(\(FxTheme.yellowRGB), 0.16);
            --badge-border: rgba(\(FxTheme.yellowRGB), 0.6);
            --badge-fg: \(FxTheme.yellow);
            --badge-shadow: inset 0 1px 0 rgba(255,255,255,0.22), 0 4px 14px rgba(0,0,0,0.36);
            --badge-off-bg: rgba(\(FxTheme.pinkRGB), 0.20);
            --badge-off-border: rgba(\(FxTheme.pinkRGB), 0.65);
            --badge-off-fg: \(FxTheme.paper);
            --h1-grad: linear-gradient(95deg, \(FxTheme.yellow), \(FxTheme.orange), \(FxTheme.pink), \(FxTheme.cyan), \(FxTheme.lime));
            --meta-bg: rgba(255,255,255,0.06);
            --meta-border: rgba(\(FxTheme.cyanRGB),0.34);
            --meta-shadow: inset 0 1px 3px rgba(0,0,0,0.42), inset 0 -1px 0 rgba(255,255,255,0.10);
            --meta-fg: \(FxTheme.cyan);
            --h2-a: \(FxTheme.lime);
            --h2-b: \(FxTheme.cyan);
            --h2-c: \(FxTheme.yellow);
            --pre-bg: linear-gradient(180deg, rgba(\(FxTheme.inkRGB), 0.94) 0%, rgba(6, 3, 16, 0.98) 100%);
            --pre-border: rgba(\(FxTheme.violetRGB), 0.48);
            --pre-shadow: inset 0 1px 0 rgba(255,255,255,0.12), 0 12px 28px rgba(0,0,0,0.42);
            --pre-fg: \(FxTheme.paper);
            --code-bg: rgba(\(FxTheme.cyanRGB), 0.14);
            --code-fg: \(FxTheme.paper);
            --mesh:
              radial-gradient(42rem 28rem at 12% 8%, rgba(\(FxTheme.cyanRGB), 0.24), transparent 62%),
              radial-gradient(38rem 26rem at 88% 14%, rgba(\(FxTheme.pinkRGB), 0.26), transparent 60%),
              radial-gradient(36rem 24rem at 76% 86%, rgba(\(FxTheme.yellowRGB), 0.16), transparent 62%),
              radial-gradient(32rem 24rem at 16% 88%, rgba(\(FxTheme.violetRGB), 0.24), transparent 62%),
              radial-gradient(28rem 22rem at 52% 45%, rgba(\(FxTheme.limeRGB), 0.11), transparent 64%),
              linear-gradient(145deg, \(FxTheme.ink) 0%, \(FxTheme.ink2) 55%, \(FxTheme.ink) 100%);
          }
        }
        * { box-sizing: border-box; }
        body {
          margin: 0;
          padding: 40px 28px;
          min-height: 100vh;
          font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", sans-serif;
          color: var(--fg);
          background: var(--mesh);
        }
        @media (max-width: 520px) {
          body { padding: 22px 16px; }
          .card { padding: 24px 20px; }
        }
        .card {
          max-width: 680px;
          margin: 0 auto;
          padding: 34px 36px;
          border-radius: 24px;
          background: var(--card-bg);
          border: 1.5px solid var(--card-border);
          box-shadow: var(--card-shadow);
          position: relative;
          overflow: hidden;
        }
        .card::before {
          content: "";
          position: absolute;
          top: 0; left: 0; right: 0; height: 4px;
          background: linear-gradient(95deg, \(FxTheme.pink), \(FxTheme.orange), \(FxTheme.yellow), \(FxTheme.lime), \(FxTheme.cyan), \(FxTheme.violet), \(FxTheme.pink));
        }
        .badge {
          display: inline-flex;
          align-items: center;
          gap: 7px;
          padding: 6px 14px;
          border-radius: 999px;
          font-size: 11px;
          font-weight: 700;
          letter-spacing: 0.06em;
          text-transform: uppercase;
          margin-bottom: 18px;
          background: var(--badge-bg);
          border: 1px solid var(--badge-border);
          box-shadow: var(--badge-shadow);
          color: var(--badge-fg);
        }
        .badge.offline {
          background: var(--badge-off-bg);
          border-color: var(--badge-off-border);
          color: var(--badge-off-fg);
        }
        h1 {
          margin: 0 0 12px;
          font-size: clamp(22px, 4vw, 28px);
          line-height: 1.22;
          background: var(--h1-grad);
          -webkit-background-clip: text;
          color: transparent;
        }
        p { margin: 0 0 18px; font-size: 14px; line-height: 1.66; color: var(--fg); }
        code {
          font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
          font-size: 12.5px;
          padding: 2px 6px;
          border-radius: 6px;
          background: var(--code-bg);
          color: var(--code-fg);
        }
        .meta {
          font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
          font-size: 12px;
          padding: 11px 14px;
          border-radius: 12px;
          background: var(--meta-bg);
          border: 1px solid var(--meta-border);
          box-shadow: var(--meta-shadow);
          color: var(--meta-fg);
          margin-bottom: 24px;
        }
        h2 {
          font-size: 12px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--h2-a);
          margin: 24px 0 10px; padding-left: 12px; overflow-wrap: anywhere;
          border-left: 3px solid \(FxTheme.violet);
          border-image: linear-gradient(180deg, \(FxTheme.pink), \(FxTheme.orange), \(FxTheme.yellow), \(FxTheme.lime), \(FxTheme.cyan), \(FxTheme.violet)) 1;
        }
        h2:nth-of-type(3n+2) { color: var(--h2-b); }
        h2:nth-of-type(3n) { color: var(--h2-c); }
        .card, .meta, pre { max-width: 100%; overflow-wrap: anywhere; }
        .card::after {
          content: ""; position: absolute; left: 0; right: 0; top: 0; height: 42%; pointer-events: none;
          border-radius: 24px 24px 50% 50% / 24px 24px 26px 26px;
          background: var(--gloss);
        }
        pre {
          margin: 0 0 4px;
          padding: 15px 17px;
          border-radius: 14px;
          font-size: 12.5px;
          line-height: 1.58;
          overflow-x: auto;
          background: var(--pre-bg);
          border: 1px solid var(--pre-border);
          box-shadow: var(--pre-shadow);
          color: var(--pre-fg);
          transition: border-color 0.2s ease, box-shadow 0.2s ease, transform 0.2s ease;
        }
        @media (hover: hover) {
          pre:hover {
            border-color: \(FxTheme.pink);
            box-shadow: var(--pre-shadow), 0 0 22px rgba(\(FxTheme.pinkRGB), 0.32);
            transform: translateY(-1px);
          }
        }
        @media (prefers-reduced-motion: reduce) {
          pre { transition: none; }
          pre:hover { transform: none; }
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
private final class FxToolbarView: NSView {
    override func viewDidChangeEffectiveAppearance() {
        super.viewDidChangeEffectiveAppearance()
        needsDisplay = true
    }

    override func viewDidChangeBackingProperties() {
        super.viewDidChangeBackingProperties()
        needsDisplay = true
    }

    override func draw(_ dirtyRect: NSRect) {
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let reduceTransparency = NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency
        let base = dark ? FxTheme.inkColor : FxTheme.paperColor
        base.setFill()
        bounds.fill()
        if !reduceTransparency {
            let alpha: CGFloat = dark ? 0.16 : 0.10
            let colors: [NSColor] = [
                FxTheme.cyanColor.withAlphaComponent(alpha),
                FxTheme.violetColor.withAlphaComponent(alpha * 0.78),
                FxTheme.pinkColor.withAlphaComponent(alpha),
            ]
            if let gradient = NSGradient(colors: colors) {
                gradient.draw(in: bounds, angle: 0)
            }
            // Curved upper candy-lacquer gloss sheen across the top half of the seamless header.
            let glossRect = NSRect(x: 0, y: bounds.midY, width: bounds.width, height: bounds.height * 0.5)
            if let gloss = NSGradient(colors: [
                NSColor.white.withAlphaComponent(0.0),
                NSColor.white.withAlphaComponent(dark ? 0.09 : 0.42),
            ]) {
                gloss.draw(in: glossRect, angle: 90)
            }
            // Subtle bottom rim bevel.
            NSColor.black.withAlphaComponent(dark ? 0.28 : 0.06).setFill()
            NSRect(x: 0, y: 0, width: bounds.width, height: 1).fill()
        }
        // Crisp 3 pt full-spectrum rainbow edge along the very top of the window.
        let topBar = NSRect(x: 0, y: bounds.maxY - 3, width: bounds.width, height: 3)
        let rainbow: [NSColor] = [
            FxTheme.pinkColor,
            FxTheme.orangeColor,
            FxTheme.yellowColor,
            FxTheme.limeColor,
            FxTheme.cyanColor,
            FxTheme.violetColor,
            FxTheme.pinkColor,
        ]
        if let gradient = NSGradient(colors: rainbow) {
            gradient.draw(in: topBar, angle: 0)
        }
    }
}

@MainActor
private final class FxRainbowBarView: NSView {
    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) is not supported")
    }

    override func viewDidChangeBackingProperties() {
        super.viewDidChangeBackingProperties()
        needsDisplay = true
    }

    override func draw(_ dirtyRect: NSRect) {
        let stops: [NSColor] = [
            FxTheme.pinkColor,
            FxTheme.orangeColor,
            FxTheme.yellowColor,
            FxTheme.limeColor,
            FxTheme.cyanColor,
            FxTheme.violetColor,
            FxTheme.pinkColor,
        ]
        if let gradient = NSGradient(colors: stops) {
            gradient.draw(in: bounds, angle: 0)
        }
    }
}

@MainActor
private final class FxToolbarButton: NSButton {
    var isPrimaryNeon = false {
        didSet {
            updateElevation()
            needsDisplay = true
        }
    }
    private var tracking: NSTrackingArea?
    private var hovered = false
    private var pressed = false

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        if let tracking {
            removeTrackingArea(tracking)
        }
        let area = NSTrackingArea(
            rect: bounds,
            options: [.mouseEnteredAndExited, .activeInKeyWindow, .inVisibleRect],
            owner: self,
            userInfo: nil
        )
        addTrackingArea(area)
        tracking = area
    }

    private func updateElevation() {
        let flat = NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency
            || NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast
        guard isEnabled && !flat else {
            shadow = nil
            return
        }
        let s = NSShadow()
        if isPrimaryNeon {
            s.shadowColor = FxTheme.pinkColor.withAlphaComponent(hovered ? 0.44 : 0.28)
            s.shadowBlurRadius = pressed ? 2.5 : (hovered ? 8.0 : 5.0)
            s.shadowOffset = NSSize(width: 0, height: pressed ? -0.5 : -2.0)
        } else {
            let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            s.shadowColor = (dark ? NSColor.black : FxTheme.inkColor).withAlphaComponent(
                hovered ? (dark ? 0.46 : 0.16) : (dark ? 0.34 : 0.10)
            )
            s.shadowBlurRadius = pressed ? 1.5 : (hovered ? 6.0 : 3.5)
            s.shadowOffset = NSSize(width: 0, height: pressed ? -0.5 : -1.5)
        }
        shadow = s
    }

    private func glideAlpha(_ value: CGFloat) {
        if NSWorkspace.shared.accessibilityDisplayShouldReduceMotion {
            alphaValue = value
            return
        }
        NSAnimationContext.runAnimationGroup { ctx in
            ctx.duration = 0.14
            animator().alphaValue = value
        }
    }

    override func mouseEntered(with event: NSEvent) {
        hovered = true
        if isEnabled {
            glideAlpha(1.0)
            updateElevation()
            needsDisplay = true
        }
        super.mouseEntered(with: event)
    }

    override func mouseExited(with event: NSEvent) {
        hovered = false
        glideAlpha(isEnabled ? 0.96 : 0.56)
        updateElevation()
        needsDisplay = true
        super.mouseExited(with: event)
    }

    override func mouseDown(with event: NSEvent) {
        if isEnabled {
            pressed = true
            if !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion {
                alphaValue = 0.88
            }
            updateElevation()
            needsDisplay = true
        }
        super.mouseDown(with: event)
        pressed = false
        glideAlpha(hovered && isEnabled ? 1.0 : (isEnabled ? 0.96 : 0.56))
        updateElevation()
        needsDisplay = true
    }

    override var isEnabled: Bool {
        didSet {
            alphaValue = isEnabled ? (hovered ? 1.0 : 0.96) : 0.56
            updateElevation()
            needsDisplay = true
        }
    }

    override func viewDidChangeEffectiveAppearance() {
        super.viewDidChangeEffectiveAppearance()
        updateElevation()
        needsDisplay = true
    }

    override func viewDidChangeBackingProperties() {
        super.viewDidChangeBackingProperties()
        needsDisplay = true
    }

    override func draw(_ dirtyRect: NSRect) {
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let highContrast = NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast
        let flat = NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency || highContrast
        let yShift: CGFloat = (pressed && !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion) ? -0.75 : 0.0
        let inset = bounds.insetBy(dx: 1.0, dy: 2.0).offsetBy(dx: 0, dy: yShift)
        let radius = min(8.0, inset.height / 2.0)
        let pill = NSBezierPath(roundedRect: inset, xRadius: radius, yRadius: radius)

        if isPrimaryNeon && isEnabled {
            let stops: [NSColor] = pressed
                ? [FxTheme.pinkColor.blended(withFraction: 0.14, of: FxTheme.inkColor) ?? FxTheme.pinkColor,
                   FxTheme.orangeColor.blended(withFraction: 0.14, of: FxTheme.inkColor) ?? FxTheme.orangeColor]
                : [FxTheme.pinkColor, FxTheme.orangeColor]
            if let gradient = NSGradient(colors: stops) {
                gradient.draw(in: pill, angle: 0)
            }
            if !flat {
                NSGraphicsContext.saveGraphicsState()
                pill.addClip()
                let dome = NSRect(x: inset.minX, y: inset.midY, width: inset.width, height: inset.height * 0.5)
                if let sheen = NSGradient(colors: [
                    NSColor.white.withAlphaComponent(0.08),
                    NSColor.white.withAlphaComponent(hovered ? 0.46 : 0.36),
                ]) {
                    sheen.draw(in: dome, angle: 90)
                }
                NSColor.white.withAlphaComponent(0.55).setFill()
                NSRect(x: inset.minX + 3, y: inset.maxY - 1.25, width: max(0, inset.width - 6), height: 1.25).fill()
                FxTheme.inkColor.withAlphaComponent(0.24).setFill()
                NSRect(x: inset.minX + 2, y: inset.minY, width: max(0, inset.width - 4), height: 1.0).fill()
                NSGraphicsContext.restoreGraphicsState()
            }
            FxTheme.inkColor.withAlphaComponent(highContrast ? 0.72 : 0.24).setStroke()
            pill.lineWidth = highContrast ? 1.4 : 0.85
            pill.stroke()
            drawCenteredTitle(in: inset, color: FxTheme.inkColor)
            return
        }

        // Tactile 3D glossy glass pill for secondary toolbar buttons (AA labelColor in Light & Dark).
        let fillTop = dark
            ? FxTheme.ink2Color.blended(withFraction: hovered ? 0.24 : 0.14, of: FxTheme.violetColor) ?? FxTheme.ink2Color
            : FxTheme.paperColor.blended(withFraction: hovered ? 0.10 : 0.04, of: FxTheme.violetColor) ?? FxTheme.paperColor
        let fillBottom = dark
            ? FxTheme.inkColor.withAlphaComponent(0.92)
            : FxTheme.paperColor.blended(withFraction: 0.08, of: FxTheme.inkColor)?.withAlphaComponent(0.96) ?? FxTheme.paperColor
        if let gradient = NSGradient(colors: [fillBottom, fillTop]) {
            gradient.draw(in: pill, angle: 90)
        }
        if !flat && isEnabled {
            NSGraphicsContext.saveGraphicsState()
            pill.addClip()
            let dome = NSRect(x: inset.minX, y: inset.midY, width: inset.width, height: inset.height * 0.5)
            if let sheen = NSGradient(colors: [
                NSColor.white.withAlphaComponent(0.0),
                NSColor.white.withAlphaComponent(dark ? 0.16 : 0.62),
            ]) {
                sheen.draw(in: dome, angle: 90)
            }
            NSColor.white.withAlphaComponent(dark ? 0.24 : 0.85).setFill()
            NSRect(x: inset.minX + 3, y: inset.maxY - 1.0, width: max(0, inset.width - 6), height: 1.0).fill()
            NSColor.black.withAlphaComponent(dark ? 0.32 : 0.10).setFill()
            NSRect(x: inset.minX + 2, y: inset.minY, width: max(0, inset.width - 4), height: 1.0).fill()
            NSGraphicsContext.restoreGraphicsState()
        }
        let borderAccent = hovered
            ? (dark ? FxTheme.cyanColor : FxTheme.pinkColor)
            : (dark ? FxTheme.violetColor : FxTheme.violetColor)
        let borderAlpha: CGFloat = highContrast ? 0.95 : (hovered ? 0.85 : (dark ? 0.52 : 0.36))
        borderAccent.withAlphaComponent(isEnabled ? borderAlpha : 0.22).setStroke()
        pill.lineWidth = highContrast ? 1.4 : 1.0
        pill.stroke()
        drawCenteredTitle(
            in: inset,
            color: isEnabled ? NSColor.labelColor : NSColor.secondaryLabelColor
        )
    }

    private func drawCenteredTitle(in inset: NSRect, color: NSColor) {
        let font = self.font ?? NSFont.systemFont(ofSize: 11.5, weight: .medium)
        let paragraph = NSMutableParagraphStyle()
        paragraph.alignment = .center
        paragraph.lineBreakMode = .byTruncatingTail
        let attrs: [NSAttributedString.Key: Any] = [
            .foregroundColor: color,
            .font: font,
            .paragraphStyle: paragraph,
        ]
        let text = title as NSString
        let size = text.size(withAttributes: attrs)
        let textRect = NSRect(
            x: inset.minX + 4.0,
            y: inset.midY - size.height / 2.0,
            width: max(0.0, inset.width - 8.0),
            height: size.height
        )
        text.draw(in: textRect, withAttributes: attrs)
    }
}

@MainActor
private final class FxStatusPill: NSView {
    var accent: NSColor = FxTheme.limeColor {
        didSet { needsDisplay = true }
    }

    override func viewDidChangeEffectiveAppearance() {
        super.viewDidChangeEffectiveAppearance()
        needsDisplay = true
    }

    override func viewDidChangeBackingProperties() {
        super.viewDidChangeBackingProperties()
        needsDisplay = true
    }

    override func draw(_ dirtyRect: NSRect) {
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let highContrast = NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast
        let flat = NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency || highContrast
        let inset = bounds.insetBy(dx: 0.75, dy: 0.75)
        let radius = inset.height / 2.0
        let path = NSBezierPath(roundedRect: inset, xRadius: radius, yRadius: radius)
        let fill = dark
            ? FxTheme.ink2Color.withAlphaComponent(0.94)
            : FxTheme.paperColor.withAlphaComponent(0.96)
        fill.setFill()
        path.fill()
        if !flat {
            NSGraphicsContext.saveGraphicsState()
            path.addClip()
            let dome = NSRect(x: inset.minX, y: inset.midY, width: inset.width, height: inset.height * 0.5)
            if let sheen = NSGradient(colors: [
                NSColor.white.withAlphaComponent(0.0),
                NSColor.white.withAlphaComponent(dark ? 0.14 : 0.62),
            ]) {
                sheen.draw(in: dome, angle: 90)
            }
            NSColor.white.withAlphaComponent(dark ? 0.24 : 0.88).setFill()
            NSRect(x: inset.minX + 6, y: inset.maxY - 1.0, width: max(0, inset.width - 12), height: 1.0).fill()
            NSColor.black.withAlphaComponent(dark ? 0.32 : 0.08).setFill()
            NSRect(x: inset.minX + 6, y: inset.minY, width: max(0, inset.width - 12), height: 1.0).fill()
            NSGraphicsContext.restoreGraphicsState()
        }
        let borderColor = dark ? accent : FxTheme.violetColor
        borderColor.withAlphaComponent(highContrast ? 1.0 : 0.78).setStroke()
        path.lineWidth = highContrast ? 1.6 : 1.1
        path.stroke()
    }
}

@MainActor
private final class EdgeEverPanelController: NSObject, WKNavigationDelegate, NSWindowDelegate {
    static let shared = EdgeEverPanelController()

    private var window: NSWindow?
    private var webView: WKWebView?
    private var statusPill: FxStatusPill?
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
                "  --background: 307 100% 98% !important;",
                "  --foreground: 256 66% 6% !important;",
                "  --card: 307 100% 99% !important;",
                "  --card-foreground: 256 66% 6% !important;",
                "  --muted: 274 44% 94% !important;",
                "  --muted-foreground: 264 26% 36% !important;",
                "  --border: 274 36% 84% !important;",
                "  --brand-green: \(FxTheme.violet) !important;",
                "  --brand-green-hover: \(FxTheme.pink) !important;",
                "  --brand-green-text: #6b1fd4 !important;",
                "  --workspace-canvas: color-mix(in srgb, \(FxTheme.violet) 4%, \(FxTheme.paper)) !important;",
                "  --workspace-sidebar: color-mix(in srgb, \(FxTheme.pink) 5%, \(FxTheme.paper)) !important;",
                "  --workspace-memo-list: color-mix(in srgb, \(FxTheme.cyan) 4%, \(FxTheme.paper)) !important;",
                "  --workspace-editor: \(FxTheme.paper) !important;",
                "  --workspace-divider: color-mix(in srgb, \(FxTheme.violet) 22%, \(FxTheme.paper)) !important;",
                "  --workspace-memo-divider: color-mix(in srgb, \(FxTheme.pink) 16%, \(FxTheme.paper)) !important;",
                "  --workspace-selection: color-mix(in srgb, \(FxTheme.violet) 18%, \(FxTheme.paper)) !important;",
                "}",
                "html.dark {",
                "  --background: 256 66% 6% !important;",
                "  --foreground: 307 100% 98% !important;",
                "  --card: 262 65% 12% !important;",
                "  --card-foreground: 307 100% 98% !important;",
                "  --muted: 264 48% 16% !important;",
                "  --muted-foreground: 274 34% 76% !important;",
                "  --accent: 266 52% 20% !important;",
                "  --accent-foreground: 307 100% 98% !important;",
                "  --border: 268 42% 28% !important;",
                "  --input: 268 42% 28% !important;",
                "  --brand-green: \(FxTheme.cyan) !important;",
                "  --brand-green-hover: \(FxTheme.lime) !important;",
                "  --brand-green-text: \(FxTheme.cyan) !important;",
                "  --workspace-canvas: \(FxTheme.ink) !important;",
                "  --workspace-sidebar: color-mix(in srgb, \(FxTheme.ink2) 78%, \(FxTheme.ink)) !important;",
                "  --workspace-memo-list: color-mix(in srgb, \(FxTheme.ink2) 60%, \(FxTheme.ink)) !important;",
                "  --workspace-editor: color-mix(in srgb, \(FxTheme.ink) 94%, \(FxTheme.ink2)) !important;",
                "  --workspace-divider: color-mix(in srgb, \(FxTheme.violet) 34%, \(FxTheme.ink)) !important;",
                "  --workspace-memo-divider: color-mix(in srgb, \(FxTheme.pink) 24%, \(FxTheme.ink)) !important;",
                "  --workspace-selection: color-mix(in srgb, \(FxTheme.violet) 32%, \(FxTheme.ink)) !important;",
                "}",
                "html, body { -webkit-font-smoothing: antialiased; }",
                "*, *::before, *::after { backdrop-filter: none !important; -webkit-backdrop-filter: none !important; }",
                "::selection { background: rgba(\(FxTheme.violetRGB), 0.28); }",
                "html.dark ::selection { background: rgba(\(FxTheme.pinkRGB), 0.34); color: \(FxTheme.paper); }",
                ":focus-visible { outline: 2px solid \(FxTheme.violet) !important; outline-offset: 2px; }",
                "html.dark :focus-visible { outline-color: \(FxTheme.cyan) !important; }",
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
        let frame = NSRect(x: 0, y: 0, width: 900, height: 720)
        let win = NSWindow(
            contentRect: frame,
            styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
            backing: .buffered,
            defer: false
        )
        win.title = "Fluxibri Workspace · EdgeEver"
        win.titlebarAppearsTransparent = true
        win.titleVisibility = .hidden
        win.isMovableByWindowBackground = true
        win.minSize = NSSize(width: 520, height: 440)
        win.isReleasedWhenClosed = false
        win.delegate = self

        let content = NSView(frame: frame)
        content.wantsLayer = true

        let toolbar = FxToolbarView(frame: .zero)
        toolbar.translatesAutoresizingMaskIntoConstraints = false
        content.addSubview(toolbar)

        let windowTitle = NSTextField(labelWithString: "Fluxibri Workspace · EdgeEver")
        windowTitle.font = .systemFont(ofSize: 12.0, weight: .semibold)
        windowTitle.textColor = .secondaryLabelColor
        windowTitle.alignment = .center
        windowTitle.lineBreakMode = .byTruncatingTail
        windowTitle.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(windowTitle)

        let pill = FxStatusPill(frame: .zero)
        pill.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(pill)
        self.statusPill = pill

        let badge = NSTextField(labelWithString: "● Ready")
        badge.font = .systemFont(ofSize: 11.5, weight: .semibold)
        badge.textColor = .labelColor
        badge.lineBreakMode = .byTruncatingTail
        badge.translatesAutoresizingMaskIntoConstraints = false
        pill.addSubview(badge)
        self.statusLabel = badge

        let urlPill = NSTextField(labelWithString: "")
        urlPill.font = .monospacedSystemFont(ofSize: 10.5, weight: .regular)
        urlPill.textColor = .secondaryLabelColor
        urlPill.lineBreakMode = .byTruncatingMiddle
        urlPill.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(urlPill)
        self.urlLabel = urlPill

        func makeToolbarButton(_ title: String, action: Selector, tip: String) -> FxToolbarButton {
            let btn = FxToolbarButton(title: title, target: self, action: action)
            btn.bezelStyle = .rounded
            btn.controlSize = .small
            btn.font = .systemFont(ofSize: 11.5, weight: .medium)
            btn.toolTip = tip
            btn.alphaValue = 0.96
            btn.isEnabled = true
            btn.translatesAutoresizingMaskIntoConstraints = false
            return btn
        }

        let dockBtn = makeToolbarButton("⇄ Fluxibri", action: #selector(dockAction), tip: "Arrange Fluxibri and EdgeEver side by side")
        toolbar.addSubview(dockBtn)

        let reloadBtn = makeToolbarButton("↻", action: #selector(reloadAction), tip: "Reload")
        toolbar.addSubview(reloadBtn)

        let loginBtn = makeToolbarButton("Login", action: #selector(copyLoginAction), tip: "Copy the EdgeEver password from the macOS Keychain")
        toolbar.addSubview(loginBtn)
        self.loginButton = loginBtn

        let copyBtn = makeToolbarButton("URL", action: #selector(copyAction), tip: "Copy a link to the current note")
        toolbar.addSubview(copyBtn)
        self.copyButton = copyBtn

        let openBtn = makeToolbarButton("↗", action: #selector(openExternalAction), tip: "Open in browser")
        toolbar.addSubview(openBtn)
        self.openButton = openBtn

        let resolveBtn = makeToolbarButton("Kommentare", action: #selector(resolveAction), tip: "Process open @fluxibri comments in the Workspace (⌘⇧R)")
        resolveBtn.font = .systemFont(ofSize: 11.5, weight: .semibold)
        resolveBtn.isPrimaryNeon = true
        resolveBtn.keyEquivalent = "r"
        resolveBtn.keyEquivalentModifierMask = [.command, .shift]
        toolbar.addSubview(resolveBtn)
        self.resolveButton = resolveBtn

        let hairline = FxRainbowBarView(frame: .zero)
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
            toolbar.heightAnchor.constraint(equalToConstant: 78),

            // Seamless titlebar row (safe of traffic-light buttons at x = 0..76).
            windowTitle.topAnchor.constraint(equalTo: toolbar.topAnchor, constant: 8),
            windowTitle.leadingAnchor.constraint(greaterThanOrEqualTo: toolbar.leadingAnchor, constant: 80),
            windowTitle.trailingAnchor.constraint(lessThanOrEqualTo: toolbar.trailingAnchor, constant: -80),
            windowTitle.centerXAnchor.constraint(equalTo: toolbar.centerXAnchor),

            // Spacious toolbar row below the integrated titlebar band.
            pill.leadingAnchor.constraint(equalTo: toolbar.leadingAnchor, constant: 14),
            pill.bottomAnchor.constraint(equalTo: toolbar.bottomAnchor, constant: -11),
            pill.heightAnchor.constraint(equalToConstant: 26),
            pill.widthAnchor.constraint(lessThanOrEqualToConstant: 210),

            badge.leadingAnchor.constraint(equalTo: pill.leadingAnchor, constant: 10),
            badge.trailingAnchor.constraint(equalTo: pill.trailingAnchor, constant: -10),
            badge.centerYAnchor.constraint(equalTo: pill.centerYAnchor),

            urlPill.leadingAnchor.constraint(equalTo: pill.trailingAnchor, constant: 10),
            urlPill.centerYAnchor.constraint(equalTo: pill.centerYAnchor),
            urlPill.trailingAnchor.constraint(lessThanOrEqualTo: dockBtn.leadingAnchor, constant: -10),

            resolveBtn.trailingAnchor.constraint(equalTo: toolbar.trailingAnchor, constant: -14),
            resolveBtn.centerYAnchor.constraint(equalTo: pill.centerYAnchor),

            openBtn.trailingAnchor.constraint(equalTo: resolveBtn.leadingAnchor, constant: -6),
            openBtn.centerYAnchor.constraint(equalTo: pill.centerYAnchor),

            copyBtn.trailingAnchor.constraint(equalTo: openBtn.leadingAnchor, constant: -6),
            copyBtn.centerYAnchor.constraint(equalTo: pill.centerYAnchor),

            loginBtn.trailingAnchor.constraint(equalTo: copyBtn.leadingAnchor, constant: -6),
            loginBtn.centerYAnchor.constraint(equalTo: pill.centerYAnchor),

            reloadBtn.trailingAnchor.constraint(equalTo: loginBtn.leadingAnchor, constant: -6),
            reloadBtn.centerYAnchor.constraint(equalTo: pill.centerYAnchor),

            dockBtn.trailingAnchor.constraint(equalTo: reloadBtn.leadingAnchor, constant: -6),
            dockBtn.centerYAnchor.constraint(equalTo: pill.centerYAnchor),

            hairline.topAnchor.constraint(equalTo: toolbar.bottomAnchor),
            hairline.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            hairline.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            hairline.heightAnchor.constraint(equalToConstant: 3),

            web.topAnchor.constraint(equalTo: hairline.bottomAnchor),
            web.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            web.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            web.bottomAnchor.constraint(equalTo: content.bottomAnchor),
        ])

        badge.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        pill.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        urlPill.setContentCompressionResistancePriority(.fittingSizeCompression, for: .horizontal)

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
        let lower = status.lowercased()
        let dotColor: NSColor
        if lower.contains("live") || lower.contains("done") || lower.contains("erledigt") || lower.contains("ready") || lower.contains("kopiert") || lower.contains("copied") || lower.contains("docked") {
            dotColor = FxTheme.limeColor
        } else if lower.contains("work") || lower.contains("check") || lower.contains("läuf") {
            dotColor = FxTheme.orangeColor
        } else {
            dotColor = FxTheme.pinkColor
        }
        statusPill?.accent = dotColor
        let font = NSFont.systemFont(ofSize: 11.5, weight: .semibold)
        let attributed = NSMutableAttributedString(
            string: "● ",
            attributes: [.foregroundColor: dotColor, .font: font]
        )
        attributed.append(NSAttributedString(
            string: status,
            attributes: [.foregroundColor: NSColor.labelColor, .font: font]
        ))
        statusLabel?.attributedStringValue = attributed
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
