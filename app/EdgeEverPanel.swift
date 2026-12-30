import AppKit
import Foundation
import WebKit

public typealias WorkspaceResolveCallback = @convention(c) (
    UnsafePointer<UInt8>?, Int, UnsafePointer<UInt8>?, Int
) -> Void

private let keychainService = "fluxibri-edgeever"
private let companionGap: CGFloat = 10.0
private let studioWhite = NSColor(srgbRed: 1.0, green: 1.0, blue: 1.0, alpha: 1.0)

private func mixSRGB(_ a: NSColor, _ b: NSColor, fraction: CGFloat) -> NSColor {
    let ca = a.usingColorSpace(.sRGB) ?? a
    let cb = b.usingColorSpace(.sRGB) ?? b
    return ca.blended(withFraction: fraction, of: cb) ?? ca
}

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

private func onboardingHTML(url: String, status: String, themeOverride: String = "") -> String {
    let trimmedStatus = status.trimmingCharacters(in: .whitespacesAndNewlines)
    let fallbackStatus = url.isEmpty ? "Setup required" : "Offline · Unreachable"
    let safeStatus = escapeHTML(trimmedStatus.isEmpty ? fallbackStatus : trimmedStatus)
    let safeURL = escapeHTML(url.isEmpty ? "Automatic setup" : url)
    let stateClass = url.isEmpty ? "setup" : "offline"
    let headline = url.isEmpty
        ? "Notes ready to connect"
        : "EdgeEver is unreachable"
    let lead = url.isEmpty
        ? "Fluxibri can store your research results in editable EdgeEver notebooks — server, token, and login are set up in one step."
        : "Fluxibri could not reach your EdgeEver server. Check that the service is running and reload."
    let themeAttr = (themeOverride == "light" || themeOverride == "dark")
        ? " data-fx-theme=\"\(themeOverride)\""
        : ""
    return """
    <!doctype html>
    <html lang="en" data-fx-page="onboarding"\(themeAttr)>
    <head>
      <meta charset="utf-8">
      <meta name="viewport" content="width=device-width,initial-scale=1">
      <style>
        :root,
        html[data-fx-theme="light"] {
          color-scheme: light;
          --fx-bg:
            radial-gradient(46rem 24rem at 50% -6%, rgba(\(FxTheme.cyanRGB), 0.055), transparent 68%),
            linear-gradient(180deg, rgba(255, 255, 255, 0.98) 0%, \(FxTheme.paper) 48%, color-mix(in srgb, \(FxTheme.paper) 96%, \(FxTheme.ink)) 100%);
          --fx-fg: \(FxTheme.ink);
          --fx-muted: color-mix(in srgb, \(FxTheme.ink) 74%, \(FxTheme.paper));
          --fx-card-bg: linear-gradient(180deg, rgba(255, 255, 255, 0.96) 0%, rgba(\(FxTheme.paperRGB), 0.94) 100%);
          --fx-card-border: rgba(\(FxTheme.inkRGB), 0.11);
          --fx-card-shadow:
            inset 0 1px 0 rgba(255, 255, 255, 0.96),
            inset 0 -1px 0 rgba(\(FxTheme.inkRGB), 0.06),
            0 12px 32px rgba(\(FxTheme.inkRGB), 0.08),
            0 2px 6px rgba(\(FxTheme.inkRGB), 0.04);
          --fx-gloss: linear-gradient(180deg, rgba(255, 255, 255, 0.68) 0%, rgba(255, 255, 255, 0.14) 55%, transparent 100%);
          --fx-badge-setup-bg: rgba(\(FxTheme.yellowRGB), 0.14);
          --fx-badge-setup-border: rgba(\(FxTheme.yellowRGB), 0.44);
          --fx-badge-setup-dot: \(FxTheme.yellow);
          --fx-badge-off-bg: rgba(\(FxTheme.pinkRGB), 0.13);
          --fx-badge-off-border: rgba(\(FxTheme.pinkRGB), 0.44);
          --fx-badge-off-dot: \(FxTheme.pink);
          --fx-badge-fg: \(FxTheme.ink);
          --fx-accent: \(FxTheme.violet);
          --fx-accent-text: color-mix(in srgb, \(FxTheme.violet) 72%, \(FxTheme.ink));
          --fx-meta-bg: rgba(\(FxTheme.inkRGB), 0.035);
          --fx-meta-border: rgba(\(FxTheme.inkRGB), 0.10);
          --fx-pre-bg: \(FxTheme.ink);
          --fx-pre-border: rgba(\(FxTheme.inkRGB), 0.22);
          --fx-pre-hover: rgba(\(FxTheme.violetRGB), 0.65);
          --fx-pre-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.12), 0 6px 18px rgba(\(FxTheme.inkRGB), 0.14);
          --fx-pre-fg: \(FxTheme.paper);
          --fx-code-bg: rgba(\(FxTheme.violetRGB), 0.10);
          --fx-code-border: rgba(\(FxTheme.violetRGB), 0.18);
          --fx-code-fg: \(FxTheme.ink);
        }
        @media (prefers-color-scheme: dark) {
          :root:not([data-fx-theme="light"]) {
            color-scheme: dark;
            --fx-bg:
              radial-gradient(46rem 24rem at 50% -6%, rgba(\(FxTheme.violetRGB), 0.09), transparent 68%),
              linear-gradient(180deg, \(FxTheme.ink) 0%, color-mix(in srgb, \(FxTheme.ink) 24%, \(FxTheme.ink2)) 100%);
            --fx-fg: \(FxTheme.paper);
            --fx-muted: color-mix(in srgb, \(FxTheme.paper) 78%, \(FxTheme.ink2));
            --fx-card-bg: linear-gradient(180deg, rgba(\(FxTheme.ink2RGB), 0.94) 0%, rgba(\(FxTheme.inkRGB), 0.92) 100%);
            --fx-card-border: rgba(255, 255, 255, 0.12);
            --fx-card-shadow:
              inset 0 1px 0 rgba(255, 255, 255, 0.16),
              inset 0 -1px 0 rgba(0, 0, 0, 0.48),
              0 18px 42px rgba(0, 0, 0, 0.50),
              0 4px 12px rgba(0, 0, 0, 0.30);
            --fx-gloss: linear-gradient(180deg, rgba(255, 255, 255, 0.09) 0%, rgba(255, 255, 255, 0.02) 55%, transparent 100%);
            --fx-badge-setup-bg: rgba(\(FxTheme.yellowRGB), 0.15);
            --fx-badge-setup-border: rgba(\(FxTheme.yellowRGB), 0.46);
            --fx-badge-setup-dot: \(FxTheme.yellow);
            --fx-badge-off-bg: rgba(\(FxTheme.pinkRGB), 0.16);
            --fx-badge-off-border: rgba(\(FxTheme.pinkRGB), 0.48);
            --fx-badge-off-dot: \(FxTheme.pink);
            --fx-badge-fg: \(FxTheme.paper);
            --fx-accent: \(FxTheme.cyan);
            --fx-accent-text: color-mix(in srgb, \(FxTheme.cyan) 78%, \(FxTheme.paper));
            --fx-meta-bg: rgba(255, 255, 255, 0.045);
            --fx-meta-border: rgba(255, 255, 255, 0.12);
            --fx-pre-bg: rgba(\(FxTheme.inkRGB), 0.92);
            --fx-pre-border: rgba(255, 255, 255, 0.14);
            --fx-pre-hover: rgba(\(FxTheme.cyanRGB), 0.65);
            --fx-pre-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.10), 0 8px 20px rgba(0, 0, 0, 0.38);
            --fx-pre-fg: \(FxTheme.paper);
            --fx-code-bg: rgba(\(FxTheme.cyanRGB), 0.14);
            --fx-code-border: rgba(\(FxTheme.cyanRGB), 0.24);
            --fx-code-fg: \(FxTheme.paper);
          }
        }
        html[data-fx-theme="dark"] {
          color-scheme: dark;
          --fx-bg:
            radial-gradient(46rem 24rem at 50% -6%, rgba(\(FxTheme.violetRGB), 0.09), transparent 68%),
            linear-gradient(180deg, \(FxTheme.ink) 0%, color-mix(in srgb, \(FxTheme.ink) 24%, \(FxTheme.ink2)) 100%);
          --fx-fg: \(FxTheme.paper);
          --fx-muted: color-mix(in srgb, \(FxTheme.paper) 78%, \(FxTheme.ink2));
          --fx-card-bg: linear-gradient(180deg, rgba(\(FxTheme.ink2RGB), 0.94) 0%, rgba(\(FxTheme.inkRGB), 0.92) 100%);
          --fx-card-border: rgba(255, 255, 255, 0.12);
          --fx-card-shadow:
            inset 0 1px 0 rgba(255, 255, 255, 0.16),
            inset 0 -1px 0 rgba(0, 0, 0, 0.48),
            0 18px 42px rgba(0, 0, 0, 0.50),
            0 4px 12px rgba(0, 0, 0, 0.30);
          --fx-gloss: linear-gradient(180deg, rgba(255, 255, 255, 0.09) 0%, rgba(255, 255, 255, 0.02) 55%, transparent 100%);
          --fx-badge-setup-bg: rgba(\(FxTheme.yellowRGB), 0.15);
          --fx-badge-setup-border: rgba(\(FxTheme.yellowRGB), 0.46);
          --fx-badge-setup-dot: \(FxTheme.yellow);
          --fx-badge-off-bg: rgba(\(FxTheme.pinkRGB), 0.16);
          --fx-badge-off-border: rgba(\(FxTheme.pinkRGB), 0.48);
          --fx-badge-off-dot: \(FxTheme.pink);
          --fx-badge-fg: \(FxTheme.paper);
          --fx-accent: \(FxTheme.cyan);
          --fx-accent-text: color-mix(in srgb, \(FxTheme.cyan) 78%, \(FxTheme.paper));
          --fx-meta-bg: rgba(255, 255, 255, 0.045);
          --fx-meta-border: rgba(255, 255, 255, 0.12);
          --fx-pre-bg: rgba(\(FxTheme.inkRGB), 0.92);
          --fx-pre-border: rgba(255, 255, 255, 0.14);
          --fx-pre-hover: rgba(\(FxTheme.cyanRGB), 0.65);
          --fx-pre-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.10), 0 8px 20px rgba(0, 0, 0, 0.38);
          --fx-pre-fg: \(FxTheme.paper);
          --fx-code-bg: rgba(\(FxTheme.cyanRGB), 0.14);
          --fx-code-border: rgba(\(FxTheme.cyanRGB), 0.24);
          --fx-code-fg: \(FxTheme.paper);
        }
        * { box-sizing: border-box; }
        body {
          margin: 0;
          padding: 24px 24px;
          min-height: 100vh;
          font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", sans-serif;
          -webkit-font-smoothing: antialiased;
          color: var(--fx-fg);
          background: var(--fx-bg);
        }
        .card {
          max-width: 680px;
          margin: 0 auto;
          padding: 24px 28px;
          border-radius: 20px;
          background: var(--fx-card-bg);
          border: 1px solid var(--fx-card-border);
          box-shadow: var(--fx-card-shadow);
          position: relative;
          overflow: hidden;
        }
        .card::after {
          content: "";
          position: absolute;
          left: 0; right: 0; top: 0; height: 34%;
          pointer-events: none;
          border-radius: 20px 20px 50% 50% / 20px 20px 20px 20px;
          background: var(--fx-gloss);
        }
        .card > * { position: relative; z-index: 1; }
        .badge {
          display: inline-flex;
          align-items: center;
          gap: 7px;
          padding: 4px 12px;
          border-radius: 999px;
          font-size: 11px;
          font-weight: 600;
          letter-spacing: 0.04em;
          margin-bottom: 14px;
          background: var(--fx-badge-setup-bg);
          border: 1px solid var(--fx-badge-setup-border);
          color: var(--fx-badge-fg);
        }
        .badge .dot {
          width: 7px;
          height: 7px;
          border-radius: 999px;
          flex-shrink: 0;
          background: var(--fx-badge-setup-dot);
        }
        .badge.offline {
          background: var(--fx-badge-off-bg);
          border-color: var(--fx-badge-off-border);
        }
        .badge.offline .dot {
          background: var(--fx-badge-off-dot);
        }
        h1 {
          margin: 0 0 8px;
          font-size: clamp(20px, 3vw, 24px);
          font-weight: 700;
          letter-spacing: -0.02em;
          line-height: 1.24;
          color: var(--fx-fg);
        }
        p {
          margin: 0 0 10px;
          font-size: 13.5px;
          line-height: 1.56;
          color: var(--fx-muted);
        }
        p.lead {
          margin-bottom: 16px;
        }
        p:last-child {
          margin-bottom: 0;
        }
        strong {
          color: var(--fx-fg);
          font-weight: 600;
        }
        code {
          font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
          font-size: 12px;
          padding: 1.5px 6px;
          border-radius: 6px;
          background: var(--fx-code-bg);
          border: 1px solid var(--fx-code-border);
          color: var(--fx-code-fg);
        }
        .meta {
          font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
          font-size: 12px;
          padding: 9px 12px;
          border-radius: 12px;
          background: var(--fx-meta-bg);
          border: 1px solid var(--fx-meta-border);
          color: var(--fx-accent-text);
          margin-bottom: 18px;
        }
        h2 {
          font-size: 11.5px;
          font-weight: 700;
          text-transform: uppercase;
          letter-spacing: 0.06em;
          color: var(--fx-accent-text);
          margin: 18px 0 6px;
          padding-left: 10px;
          border-left: 2px solid var(--fx-accent);
          overflow-wrap: anywhere;
        }
        .card, .meta, pre { max-width: 100%; overflow-wrap: anywhere; }
        pre {
          margin: 6px 0 10px;
          padding: 11px 14px;
          border-radius: 12px;
          font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
          font-size: 12.5px;
          line-height: 1.5;
          overflow-x: auto;
          background: var(--fx-pre-bg);
          border: 1px solid var(--fx-pre-border);
          box-shadow: var(--fx-pre-shadow);
          color: var(--fx-pre-fg);
          transition: border-color 140ms ease, transform 140ms ease;
        }
        @media (hover: hover) {
          pre:hover {
            border-color: var(--fx-pre-hover);
            transform: translateY(-1px);
          }
        }
        @media (max-width: 520px) {
          body { padding: 16px; }
          .card { padding: 20px; }
        }
        @media (prefers-reduced-motion: reduce) {
          pre { transition: none; }
          pre:hover { transform: none; }
        }
      </style>
    </head>
    <body>
      <div class="card">
        <div class="badge \(stateClass)"><span class="dot"></span><span>\(safeStatus)</span></div>
        <h1>\(headline)</h1>
        <p class="lead">\(lead)</p>
        <div class="meta">\(safeURL)</div>
        <h2>1. One-step setup (prefers Linux nodes · 0 MB Mac VM RAM)</h2>
        <pre>fluxibri workspace install</pre>
        <p>The assistant sets up the container, notebook, MCP connection, and login automatically — no manual token copying or JSON editing is needed.</p>
        <h2>2. Login without searching</h2>
        <p>Your credentials are stored securely in the <strong>macOS Keychain</strong> (Linux: <code>~/.fluxibri/edgeever.login.json</code>). Click <strong>Login</strong> above and paste the password with <code>⌘V</code>.</p>
        <h2>3. Work together in notes</h2>
        <p>Write <code>- [ ] @fluxibri: compare prices</code> directly into a note and click <strong>Comments</strong> above. Click <strong>⇄ Fluxibri</strong> to place both windows side by side.</p>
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
        let flat = NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency
            || NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast

        if flat {
            (dark ? FxTheme.inkColor : FxTheme.paperColor).setFill()
            bounds.fill()
        } else if dark {
            // Smoked obsidian vertical studio header matching Fluxibri.app's draw_neon_backdrop.
            let bottom = mixSRGB(FxTheme.inkColor, FxTheme.ink2Color, fraction: 0.78)
            if let base = NSGradient(colors: [bottom, FxTheme.inkColor]) {
                base.draw(in: bounds, angle: 90)
            } else {
                FxTheme.inkColor.setFill()
                bounds.fill()
            }
            let sheen = mixSRGB(FxTheme.cyanColor, FxTheme.violetColor, fraction: 0.50)
            if let ambient = NSGradient(colors: [
                sheen.withAlphaComponent(0.0),
                sheen.withAlphaComponent(0.055),
            ]) {
                ambient.draw(in: bounds, angle: 90)
            }
        } else {
            // Clean porcelain vertical studio header matching Fluxibri.app's draw_neon_backdrop.
            let top = mixSRGB(FxTheme.paperColor, studioWhite, fraction: 0.35)
            let bottom = mixSRGB(FxTheme.paperColor, FxTheme.inkColor, fraction: 0.032)
            if let base = NSGradient(colors: [bottom, top]) {
                base.draw(in: bounds, angle: 90)
            } else {
                FxTheme.paperColor.setFill()
                bounds.fill()
            }
            let sheen = mixSRGB(FxTheme.cyanColor, FxTheme.violetColor, fraction: 0.45)
            if let ambient = NSGradient(colors: [
                sheen.withAlphaComponent(0.0),
                sheen.withAlphaComponent(0.035),
            ]) {
                ambient.draw(in: bounds, angle: 90)
            }
        }

        // Ultra-delicate 1.5 pt pearlescent glass specular hairline along the top edge (matches Fluxibri.app).
        let edgeAlpha: CGFloat = dark ? 0.30 : 0.26
        let edgeStops: [NSColor] = [
            studioWhite.withAlphaComponent(dark ? 0.03 : 0.0),
            FxTheme.cyanColor.withAlphaComponent(edgeAlpha * 0.85),
            FxTheme.violetColor.withAlphaComponent(edgeAlpha),
            FxTheme.cyanColor.withAlphaComponent(edgeAlpha * 0.80),
            studioWhite.withAlphaComponent(dark ? 0.03 : 0.0),
        ]
        let topHairline = NSRect(x: 0, y: bounds.maxY - 1.5, width: bounds.width, height: 1.5)
        if let bar = NSGradient(colors: edgeStops) {
            bar.draw(in: topHairline, angle: 0)
        }
        if !flat {
            studioWhite.withAlphaComponent(dark ? 0.08 : 0.42).setFill()
            NSRect(x: 0, y: bounds.maxY - 2.0, width: bounds.width, height: 0.5).fill()
        }
    }
}

@MainActor
private final class FxHairlineDividerView: NSView {
    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) is not supported")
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
        // Fill opaque studio base first so transparent pixels never bleed through in Dark mode.
        let base = dark
            ? mixSRGB(FxTheme.inkColor, FxTheme.ink2Color, fraction: 0.78)
            : mixSRGB(FxTheme.paperColor, FxTheme.inkColor, fraction: 0.032)
        base.setFill()
        bounds.fill()
        if highContrast {
            (dark ? FxTheme.paperColor : FxTheme.inkColor).withAlphaComponent(0.45).setFill()
            bounds.fill()
            return
        }
        let color = dark ? studioWhite : FxTheme.inkColor
        let edgeAlpha: CGFloat = dark ? 0.06 : 0.05
        let midAlpha: CGFloat = dark ? 0.14 : 0.11
        let stops: [NSColor] = [
            color.withAlphaComponent(edgeAlpha),
            color.withAlphaComponent(midAlpha),
            color.withAlphaComponent(edgeAlpha),
        ]
        if let gradient = NSGradient(colors: stops) {
            gradient.draw(in: bounds, angle: 0)
        } else {
            color.withAlphaComponent(midAlpha).setFill()
            bounds.fill()
        }
    }
}

@MainActor
private final class FxToolbarButton: NSButton {
    var isPrimaryNeon = false {
        didSet {
            updateElevation()
            invalidateIntrinsicContentSize()
            needsDisplay = true
        }
    }
    private var tracking: NSTrackingArea?
    private var hovered = false
    private var pressed = false

    override var intrinsicContentSize: NSSize {
        let font = self.font ?? NSFont.systemFont(ofSize: 12.0, weight: isPrimaryNeon ? .semibold : .medium)
        let titleWidth = ceil((title as NSString).size(withAttributes: [.font: font]).width)
        let horizontalPadding: CGFloat = title.count <= 2 ? 16.0 : 18.0
        let width = max(32.0, titleWidth + horizontalPadding)
        return NSSize(width: width, height: 28.0)
    }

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

    func refreshAppearance() {
        updateElevation()
        needsDisplay = true
    }

    private func updateElevation() {
        let flat = NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency
            || NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast
        guard isEnabled && !flat else {
            shadow = nil
            return
        }
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let lifted = hovered && !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion
        let s = NSShadow()
        if isPrimaryNeon {
            s.shadowColor = dark
                ? FxTheme.inkColor.withAlphaComponent(lifted ? 0.68 : 0.52)
                : FxTheme.violetColor.withAlphaComponent(lifted ? 0.32 : 0.20)
            s.shadowBlurRadius = pressed ? 2.0 : (lifted ? 9.0 : 6.0)
            s.shadowOffset = NSSize(width: 0, height: pressed ? -0.5 : (lifted ? -2.5 : -1.75))
        } else {
            s.shadowColor = FxTheme.inkColor.withAlphaComponent(
                dark ? (lifted ? 0.56 : 0.40) : (lifted ? 0.12 : 0.07)
            )
            s.shadowBlurRadius = pressed ? 1.5 : (lifted ? 6.0 : 3.5)
            s.shadowOffset = NSSize(width: 0, height: pressed ? -0.5 : (lifted ? -2.0 : -1.25))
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
            updateElevation()
            needsDisplay = true
        }
        super.mouseEntered(with: event)
    }

    override func mouseExited(with event: NSEvent) {
        hovered = false
        updateElevation()
        needsDisplay = true
        super.mouseExited(with: event)
    }

    override func mouseDown(with event: NSEvent) {
        if isEnabled {
            pressed = true
            if !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion {
                alphaValue = 0.90
            }
            updateElevation()
            needsDisplay = true
        }
        super.mouseDown(with: event)
        pressed = false
        glideAlpha(1.0)
        updateElevation()
        needsDisplay = true
    }

    override var isEnabled: Bool {
        didSet {
            if !isEnabled {
                hovered = false
            }
            alphaValue = 1.0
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
        // NSButton uses flipped coordinates (y = 0 at top, y = maxY at bottom).
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let highContrast = NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast
        let flat = NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency || highContrast
        let yShift: CGFloat = (pressed && !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion) ? 0.75 : 0.0
        let inset = bounds.insetBy(dx: 0.5, dy: 2.0).offsetBy(dx: 0, dy: yShift)
        guard inset.width > 4.0, inset.height > 4.0 else { return }
        let radius = inset.height / 2.0
        let pill = NSBezierPath(roundedRect: inset, xRadius: radius, yRadius: radius)

        func makeUpperDome(in rect: NSRect) -> NSBezierPath {
            let x0 = rect.minX
            let y0 = rect.minY
            let w = rect.width
            let h = rect.height
            let edgeY = y0 + h * 0.48
            let sag = min(3.4, max(1.6, h * 0.11))
            let dome = NSBezierPath()
            dome.move(to: NSPoint(x: x0, y: y0))
            dome.line(to: NSPoint(x: x0 + w, y: y0))
            dome.line(to: NSPoint(x: x0 + w, y: edgeY))
            dome.curve(
                to: NSPoint(x: x0, y: edgeY),
                controlPoint1: NSPoint(x: x0 + w * 0.68, y: edgeY + sag),
                controlPoint2: NSPoint(x: x0 + w * 0.32, y: edgeY + sag)
            )
            dome.close()
            return dome
        }

        if isPrimaryNeon && isEnabled {
            // Deep studio-glossy VIOLET -> CYAN lacquer matching NeonButton (>= 7.0:1 vs crisp white).
            let baseStart = mixSRGB(FxTheme.violetColor, FxTheme.inkColor, fraction: 0.36)
            let baseEnd = mixSRGB(FxTheme.cyanColor, FxTheme.inkColor, fraction: 0.42)
            let start = pressed ? mixSRGB(baseStart, FxTheme.inkColor, fraction: 0.14) : baseStart
            let end = pressed ? mixSRGB(baseEnd, FxTheme.inkColor, fraction: 0.14) : baseEnd
            let mid = mixSRGB(start, end, fraction: 0.45)

            NSGraphicsContext.saveGraphicsState()
            pill.addClip()
            if let gradient = NSGradient(colors: [start, mid, end]) {
                gradient.draw(in: pill, angle: 16)
            }
            if !flat {
                let dome = makeUpperDome(in: inset)
                let boost: CGFloat = hovered ? 0.08 : 0.0
                if let sheen = NSGradient(colors: [
                    studioWhite.withAlphaComponent(min(0.42, 0.30 + boost)),
                    studioWhite.withAlphaComponent(0.07),
                    studioWhite.withAlphaComponent(0.0),
                ]) {
                    sheen.draw(in: dome, angle: 90)
                }
                let rimInset = max(5.0, radius * 0.65)
                if inset.width > 2.0 * rimInset + 2.0 {
                    studioWhite.withAlphaComponent(0.52).setFill()
                    NSRect(x: inset.minX + rimInset, y: inset.minY + 0.5, width: inset.width - 2.0 * rimInset, height: 1.0).fill()
                    FxTheme.inkColor.withAlphaComponent(0.30).setFill()
                    NSRect(x: inset.minX + rimInset, y: inset.maxY - 1.25, width: inset.width - 2.0 * rimInset, height: 1.0).fill()
                }
            }
            NSGraphicsContext.restoreGraphicsState()

            let borderColor = (highContrast || dark) ? studioWhite : FxTheme.inkColor
            let borderAlpha: CGFloat = highContrast ? 0.90 : (dark ? 0.24 : 0.20)
            borderColor.withAlphaComponent(borderAlpha).setStroke()
            pill.lineWidth = highContrast ? 1.5 : 0.85
            pill.stroke()
            drawCenteredTitle(in: inset, color: studioWhite)
            return
        }

        // Neutral porcelain (Light) / smoked obsidian (Dark) glossy capsule matching NeonButton secondary pills.
        let baseColor: NSColor
        if dark {
            baseColor = pressed
                ? mixSRGB(FxTheme.inkColor, FxTheme.ink2Color, fraction: 0.60)
                : mixSRGB(FxTheme.ink2Color, studioWhite, fraction: hovered ? 0.075 : 0.045)
        } else {
            baseColor = pressed
                ? mixSRGB(FxTheme.paperColor, FxTheme.inkColor, fraction: 0.06)
                : mixSRGB(FxTheme.paperColor, studioWhite, fraction: hovered ? 0.96 : 0.90)
        }
        let baseAlpha: CGFloat
        if !isEnabled {
            baseAlpha = dark ? 0.42 : 0.54
        } else if flat {
            baseAlpha = 0.99
        } else {
            baseAlpha = dark ? 0.90 : 0.95
        }

        NSGraphicsContext.saveGraphicsState()
        pill.addClip()
        baseColor.withAlphaComponent(baseAlpha).setFill()
        pill.fill()
        if !flat && isEnabled {
            if !dark {
                if let depth = NSGradient(colors: [
                    FxTheme.inkColor.withAlphaComponent(0.0),
                    FxTheme.inkColor.withAlphaComponent(0.026),
                ]) {
                    depth.draw(in: inset, angle: 90)
                }
            }
            let dome = makeUpperDome(in: inset)
            let boost: CGFloat = hovered ? 0.05 : 0.0
            let topA: CGFloat = dark ? min(0.22, 0.11 + boost) : min(0.94, 0.84 + boost)
            let midA: CGFloat = dark ? min(0.09, 0.032 + boost * 0.3) : min(0.46, 0.30 + boost)
            if let sheen = NSGradient(colors: [
                studioWhite.withAlphaComponent(topA),
                studioWhite.withAlphaComponent(midA),
                studioWhite.withAlphaComponent(0.0),
            ]) {
                sheen.draw(in: dome, angle: 90)
            }
            let rimInset = max(5.0, radius * 0.65)
            if inset.width > 2.0 * rimInset + 2.0 {
                studioWhite.withAlphaComponent(dark ? min(0.34, 0.22 + boost) : 0.96).setFill()
                NSRect(x: inset.minX + rimInset, y: inset.minY + 0.5, width: inset.width - 2.0 * rimInset, height: 1.0).fill()
                FxTheme.inkColor.withAlphaComponent(dark ? 0.48 : 0.08).setFill()
                NSRect(x: inset.minX + rimInset, y: inset.maxY - 1.25, width: inset.width - 2.0 * rimInset, height: 1.0).fill()
            }
        }
        NSGraphicsContext.restoreGraphicsState()

        let borderColor: NSColor
        let borderAlpha: CGFloat
        if highContrast {
            borderColor = dark ? FxTheme.paperColor : FxTheme.inkColor
            borderAlpha = isEnabled ? 0.85 : 0.32
        } else if !isEnabled {
            borderColor = dark ? studioWhite : FxTheme.inkColor
            borderAlpha = dark ? 0.10 : 0.10
        } else if hovered {
            borderColor = dark ? FxTheme.cyanColor : FxTheme.violetColor
            borderAlpha = dark ? 0.52 : 0.42
        } else {
            borderColor = dark ? studioWhite : FxTheme.inkColor
            borderAlpha = dark ? 0.18 : 0.13
        }
        borderColor.withAlphaComponent(borderAlpha).setStroke()
        pill.lineWidth = highContrast ? 1.5 : 1.0
        pill.stroke()
        drawCenteredTitle(
            in: inset,
            color: isEnabled ? NSColor.labelColor : NSColor.secondaryLabelColor
        )
    }

    private func drawCenteredTitle(in inset: NSRect, color: NSColor) {
        let font = self.font ?? NSFont.systemFont(ofSize: 12.0, weight: .medium)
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
            x: inset.minX + 6.0,
            y: inset.midY - size.height / 2.0,
            width: max(0.0, inset.width - 12.0),
            height: size.height
        )
        text.draw(in: textRect, withAttributes: attrs)
    }
}

@MainActor
private final class FxStatusDotView: NSView {
    var color: NSColor = FxTheme.limeColor {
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
        let dotRect = bounds.insetBy(dx: 0.5, dy: 0.5)
        let circle = NSBezierPath(ovalIn: dotRect)
        color.setFill()
        circle.fill()
        if !NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency {
            let highlightRect = NSRect(
                x: dotRect.minX + dotRect.width * 0.22,
                y: dotRect.midY,
                width: dotRect.width * 0.56,
                height: dotRect.height * 0.36
            )
            studioWhite.withAlphaComponent(0.38).setFill()
            NSBezierPath(ovalIn: highlightRect).fill()
        }
    }
}

@MainActor
private final class FxStatusPill: NSView {
    var accent: NSColor = FxTheme.limeColor {
        didSet {
            updateElevation()
            needsDisplay = true
        }
    }

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        updateElevation()
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) is not supported")
    }

    func refreshAppearance() {
        updateElevation()
        needsDisplay = true
    }

    private func updateElevation() {
        let flat = NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency
            || NSWorkspace.shared.accessibilityDisplayShouldIncreaseContrast
        if flat {
            shadow = nil
            return
        }
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let s = NSShadow()
        s.shadowOffset = NSSize(width: 0, height: -1.5)
        s.shadowBlurRadius = 5.0
        s.shadowColor = FxTheme.inkColor.withAlphaComponent(dark ? 0.50 : 0.08)
        shadow = s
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
        let inset = bounds.insetBy(dx: 0.75, dy: 0.75)
        guard inset.width > 4.0, inset.height > 4.0 else { return }
        let radius = inset.height / 2.0
        let path = NSBezierPath(roundedRect: inset, xRadius: radius, yRadius: radius)

        let baseColor = dark
            ? mixSRGB(FxTheme.inkColor, FxTheme.ink2Color, fraction: 0.88)
            : mixSRGB(FxTheme.paperColor, studioWhite, fraction: 0.88)
        let baseAlpha: CGFloat = flat ? 0.99 : (dark ? 0.92 : 0.95)

        NSGraphicsContext.saveGraphicsState()
        path.addClip()
        baseColor.withAlphaComponent(baseAlpha).setFill()
        path.fill()
        if !flat {
            if let wash = NSGradient(colors: [
                accent.withAlphaComponent(dark ? 0.11 : 0.06),
                accent.withAlphaComponent(0.0),
            ]) {
                wash.draw(in: inset, angle: 0)
            }
            let dome = NSRect(x: inset.minX, y: inset.midY, width: inset.width, height: inset.height * 0.5)
            if let sheen = NSGradient(colors: [
                studioWhite.withAlphaComponent(0.0),
                studioWhite.withAlphaComponent(dark ? 0.12 : 0.68),
            ]) {
                sheen.draw(in: dome, angle: 90)
            }
            let rimInset = max(6.0, radius * 0.70)
            if inset.width > 2.0 * rimInset + 2.0 {
                studioWhite.withAlphaComponent(dark ? 0.22 : 0.92).setFill()
                NSRect(x: inset.minX + rimInset, y: inset.maxY - 1.0, width: inset.width - 2.0 * rimInset, height: 1.0).fill()
                FxTheme.inkColor.withAlphaComponent(dark ? 0.42 : 0.07).setFill()
                NSRect(x: inset.minX + rimInset, y: inset.minY, width: inset.width - 2.0 * rimInset, height: 1.0).fill()
            }
        }
        NSGraphicsContext.restoreGraphicsState()

        let borderColor = highContrast ? (dark ? FxTheme.paperColor : FxTheme.inkColor) : accent
        borderColor.withAlphaComponent(highContrast ? 0.92 : (dark ? 0.44 : 0.34)).setStroke()
        path.lineWidth = highContrast ? 1.5 : 1.0
        path.stroke()
    }
}

@MainActor
private final class EdgeEverPanelController: NSObject, WKNavigationDelegate, NSWindowDelegate {
    static let shared = EdgeEverPanelController()

    private var window: NSWindow?
    private var toolbarView: FxToolbarView?
    private var dividerView: FxHairlineDividerView?
    private var webView: WKWebView?
    private var statusPill: FxStatusPill?
    private var statusDot: FxStatusDotView?
    private var statusLabel: NSTextField?
    private var urlLabel: NSTextField?
    private var toolbarButtons: [FxToolbarButton] = []
    private var loginButton: FxToolbarButton?
    private var resolveButton: FxToolbarButton?
    private var openButton: FxToolbarButton?
    private var copyButton: FxToolbarButton?
    private var currentURL: String = ""
    private var currentMemo: String = ""
    private var currentStatus: String = "Setup required"
    private var appearanceMode: Int32 = 0 // 0 = system, 1 = light, 2 = dark
    private var hasDockedOnce: Bool = false
    private var urlObservation: NSKeyValueObservation?
    private var windowAppearanceObservation: NSKeyValueObservation?
    private var appearanceObserver: NSObjectProtocol?
    private var callback: WorkspaceResolveCallback?

    private func normalizedAppearanceMode(_ mode: Int32) -> Int32 {
        switch mode {
        case 1, 2:
            return mode
        default:
            return 0
        }
    }

    private func themeOverrideAttribute() -> String {
        switch appearanceMode {
        case 1: return "light"
        case 2: return "dark"
        default: return ""
        }
    }

    private func effectiveIsDark() -> Bool {
        switch appearanceMode {
        case 1:
            return false
        case 2:
            return true
        default:
            let appearance = window?.effectiveAppearance ?? NSApp.effectiveAppearance
            return appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        }
    }

    private func applyWindowAppearance() {
        guard let win = window else { return }
        switch appearanceMode {
        case 1:
            win.appearance = NSAppearance(named: .aqua)
        case 2:
            win.appearance = NSAppearance(named: .darkAqua)
        default:
            win.appearance = nil
        }
    }

    private func refreshTheme() {
        toolbarView?.needsDisplay = true
        dividerView?.needsDisplay = true
        statusPill?.refreshAppearance()
        statusDot?.needsDisplay = true
        for button in toolbarButtons {
            button.refreshAppearance()
        }
        window?.contentView?.needsDisplay = true
        window?.displayIfNeeded()
        syncWebViewTheme()
    }

    func setAppearance(_ mode: Int32) {
        appearanceMode = normalizedAppearanceMode(mode)
        applyWindowAppearance()
        refreshTheme()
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

    private func fluxibriThemeScript(isDark: Bool, explicitTheme: String) -> String {
        let darkFlag = isDark ? "true" : "false"
        let explicitLiteral = explicitTheme.isEmpty ? "null" : "\"\(explicitTheme)\""
        return """
        (function() {
          window.__fluxibriApplyTheme = function(dark, explicitTheme) {
            try {
              var root = document.documentElement;
              if (!root) return;
              if (explicitTheme === "light" || explicitTheme === "dark") {
                root.setAttribute("data-fx-theme", explicitTheme);
                root.style.colorScheme = explicitTheme;
              } else {
                root.removeAttribute("data-fx-theme");
                root.style.colorScheme = dark ? "dark" : "light";
              }
              root.classList.toggle("dark", Boolean(dark));
              if (root.getAttribute("data-fx-page") === "onboarding") {
                if (explicitTheme !== "light" && explicitTheme !== "dark") {
                  root.style.colorScheme = "light dark";
                }
                return;
              }
              root.lang = "en-US";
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
                "  --background: 225 33% 98% !important;",
                "  --foreground: 222 29% 7% !important;",
                "  --card: 225 33% 99% !important;",
                "  --card-foreground: 222 29% 7% !important;",
                "  --muted: 224 24% 94% !important;",
                "  --muted-foreground: 223 16% 38% !important;",
                "  --border: 224 20% 86% !important;",
                "  --brand-green: \(FxTheme.violet) !important;",
                "  --brand-green-hover: color-mix(in srgb, \(FxTheme.violet) 78%, \(FxTheme.ink)) !important;",
                "  --brand-green-text: color-mix(in srgb, \(FxTheme.violet) 72%, \(FxTheme.ink)) !important;",
                "  --workspace-canvas: \(FxTheme.paper) !important;",
                "  --workspace-sidebar: color-mix(in srgb, \(FxTheme.ink) 3%, \(FxTheme.paper)) !important;",
                "  --workspace-memo-list: color-mix(in srgb, \(FxTheme.ink) 1.5%, \(FxTheme.paper)) !important;",
                "  --workspace-editor: \(FxTheme.paper) !important;",
                "  --workspace-divider: color-mix(in srgb, \(FxTheme.ink) 11%, \(FxTheme.paper)) !important;",
                "  --workspace-memo-divider: color-mix(in srgb, \(FxTheme.ink) 8%, \(FxTheme.paper)) !important;",
                "  --workspace-selection: color-mix(in srgb, \(FxTheme.violet) 15%, \(FxTheme.paper)) !important;",
                "}",
                "html.dark {",
                "  --background: 222 29% 7% !important;",
                "  --foreground: 225 33% 98% !important;",
                "  --card: 224 27% 11% !important;",
                "  --card-foreground: 225 33% 98% !important;",
                "  --muted: 224 24% 15% !important;",
                "  --muted-foreground: 224 18% 72% !important;",
                "  --accent: 224 24% 18% !important;",
                "  --accent-foreground: 225 33% 98% !important;",
                "  --border: 224 22% 22% !important;",
                "  --input: 224 22% 22% !important;",
                "  --brand-green: \(FxTheme.cyan) !important;",
                "  --brand-green-hover: \(FxTheme.lime) !important;",
                "  --brand-green-text: color-mix(in srgb, \(FxTheme.cyan) 78%, \(FxTheme.paper)) !important;",
                "  --workspace-canvas: \(FxTheme.ink) !important;",
                "  --workspace-sidebar: color-mix(in srgb, \(FxTheme.ink2) 78%, \(FxTheme.ink)) !important;",
                "  --workspace-memo-list: color-mix(in srgb, \(FxTheme.ink2) 52%, \(FxTheme.ink)) !important;",
                "  --workspace-editor: \(FxTheme.ink) !important;",
                "  --workspace-divider: color-mix(in srgb, \(FxTheme.paper) 12%, \(FxTheme.ink)) !important;",
                "  --workspace-memo-divider: color-mix(in srgb, \(FxTheme.paper) 8%, \(FxTheme.ink)) !important;",
                "  --workspace-selection: color-mix(in srgb, \(FxTheme.violet) 28%, \(FxTheme.ink)) !important;",
                "}",
                "html, body { -webkit-font-smoothing: antialiased; }",
                "*, *::before, *::after { backdrop-filter: none !important; -webkit-backdrop-filter: none !important; }",
                "::selection { background: rgba(\(FxTheme.violetRGB), 0.24); }",
                "html.dark ::selection { background: rgba(\(FxTheme.cyanRGB), 0.28); color: \(FxTheme.paper); }",
                ":focus-visible { outline: 2px solid \(FxTheme.violet) !important; outline-offset: 2px; }",
                "html.dark :focus-visible { outline-color: \(FxTheme.cyan) !important; }",
                "aside[aria-label*=\\"chat\\" i], aside[aria-label*=\\"assistant\\" i], aside[aria-label*=\\"assistent\\" i] { display: none !important; }",
                "@media (max-width: 960px) { body { font-size: 13.5px; } }"
              ].join("\\n");
            } catch (e) {}
          };
          window.__fluxibriApplyTheme(\(darkFlag), \(explicitLiteral));
        })();
        """
    }

    private func syncWebViewTheme() {
        let isDark = effectiveIsDark()
        let flag = isDark ? "true" : "false"
        let explicit = themeOverrideAttribute()
        let explicitLiteral = explicit.isEmpty ? "null" : "\"\(explicit)\""
        let js = """
        (function() {
          if (window.__fluxibriApplyTheme) {
            window.__fluxibriApplyTheme(\(flag), \(explicitLiteral));
          } else if (document.documentElement) {
            var root = document.documentElement;
            if (\(explicitLiteral) === "light" || \(explicitLiteral) === "dark") {
              root.setAttribute("data-fx-theme", \(explicitLiteral));
              root.style.colorScheme = \(explicitLiteral);
            } else {
              root.removeAttribute("data-fx-theme");
              root.style.colorScheme = root.getAttribute("data-fx-page") === "onboarding" ? "light dark" : (\(flag) ? "dark" : "light");
            }
            root.classList.toggle("dark", \(flag));
          }
        })();
        """
        webView?.evaluateJavaScript(js, completionHandler: nil)
    }

    private func syncObservedURL(_ candidate: URL?) {
        guard let loaded = candidate?.absoluteString, isAllowedWebURL(loaded) != nil else { return }
        currentURL = loaded
        urlLabel?.stringValue = loaded
        urlLabel?.toolTip = loaded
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
        self.toolbarView = toolbar

        let windowTitle = NSTextField(labelWithString: "Fluxibri Workspace · EdgeEver")
        windowTitle.font = .systemFont(ofSize: 12.0, weight: .semibold)
        windowTitle.textColor = .secondaryLabelColor
        windowTitle.alignment = .center
        windowTitle.lineBreakMode = .byTruncatingTail
        windowTitle.maximumNumberOfLines = 1
        windowTitle.usesSingleLineMode = true
        windowTitle.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(windowTitle)

        let pill = FxStatusPill(frame: .zero)
        pill.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(pill)
        self.statusPill = pill

        let dot = FxStatusDotView(frame: .zero)
        dot.translatesAutoresizingMaskIntoConstraints = false
        pill.addSubview(dot)
        self.statusDot = dot

        let badge = NSTextField(labelWithString: "Setup required")
        badge.font = .systemFont(ofSize: 11.5, weight: .semibold)
        badge.textColor = .labelColor
        badge.lineBreakMode = .byTruncatingTail
        badge.maximumNumberOfLines = 1
        badge.usesSingleLineMode = true
        if let cell = badge.cell as? NSTextFieldCell {
            cell.usesSingleLineMode = true
            cell.lineBreakMode = .byTruncatingTail
            cell.truncatesLastVisibleLine = true
        }
        badge.translatesAutoresizingMaskIntoConstraints = false
        pill.addSubview(badge)
        self.statusLabel = badge

        let urlPill = NSTextField(labelWithString: "")
        urlPill.font = .monospacedSystemFont(ofSize: 10.5, weight: .regular)
        urlPill.textColor = .secondaryLabelColor
        urlPill.lineBreakMode = .byTruncatingMiddle
        urlPill.maximumNumberOfLines = 1
        urlPill.usesSingleLineMode = true
        if let cell = urlPill.cell as? NSTextFieldCell {
            cell.usesSingleLineMode = true
            cell.lineBreakMode = .byTruncatingMiddle
            cell.truncatesLastVisibleLine = true
        }
        urlPill.translatesAutoresizingMaskIntoConstraints = false
        toolbar.addSubview(urlPill)
        self.urlLabel = urlPill

        func makeToolbarButton(_ title: String, action: Selector, tip: String) -> FxToolbarButton {
            let btn = FxToolbarButton(title: title, target: self, action: action)
            btn.bezelStyle = .rounded
            btn.controlSize = .regular
            btn.font = .systemFont(ofSize: 12.0, weight: .medium)
            btn.toolTip = tip
            btn.alphaValue = 1.0
            btn.isEnabled = true
            btn.translatesAutoresizingMaskIntoConstraints = false
            btn.setContentHuggingPriority(.required, for: .horizontal)
            btn.setContentCompressionResistancePriority(.required, for: .horizontal)
            return btn
        }

        let dockBtn = makeToolbarButton("⇄ Fluxibri", action: #selector(dockAction), tip: "Arrange Fluxibri and EdgeEver side by side")
        toolbar.addSubview(dockBtn)

        let reloadBtn = makeToolbarButton("↻", action: #selector(reloadAction), tip: "Reload workspace")
        toolbar.addSubview(reloadBtn)

        let loginBtn = makeToolbarButton("Login", action: #selector(copyLoginAction), tip: "Copy EdgeEver password from macOS Keychain")
        toolbar.addSubview(loginBtn)
        self.loginButton = loginBtn

        let copyBtn = makeToolbarButton("URL", action: #selector(copyAction), tip: "Copy current note URL")
        toolbar.addSubview(copyBtn)
        self.copyButton = copyBtn

        let openBtn = makeToolbarButton("↗", action: #selector(openExternalAction), tip: "Open in default browser")
        toolbar.addSubview(openBtn)
        self.openButton = openBtn

        let resolveBtn = makeToolbarButton("Comments", action: #selector(resolveAction), tip: "Resolve open @fluxibri comments in the workspace (⌘⇧R)")
        resolveBtn.font = .systemFont(ofSize: 12.0, weight: .semibold)
        resolveBtn.isPrimaryNeon = true
        resolveBtn.keyEquivalent = "r"
        resolveBtn.keyEquivalentModifierMask = [.command, .shift]
        toolbar.addSubview(resolveBtn)
        self.resolveButton = resolveBtn

        self.toolbarButtons = [dockBtn, reloadBtn, loginBtn, copyBtn, openBtn, resolveBtn]

        let hairline = FxHairlineDividerView(frame: .zero)
        hairline.translatesAutoresizingMaskIntoConstraints = false
        content.addSubview(hairline)
        self.dividerView = hairline

        let config = WKWebViewConfiguration()
        config.websiteDataStore = .default()
        let sidebarScript = WKUserScript(
            source: edgeEverSidebarScript(),
            injectionTime: .atDocumentStart,
            forMainFrameOnly: true
        )
        config.userContentController.addUserScript(sidebarScript)
        let themeScript = WKUserScript(
            source: fluxibriThemeScript(isDark: effectiveIsDark(), explicitTheme: themeOverrideAttribute()),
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
        self.windowAppearanceObservation = win.observe(\.effectiveAppearance, options: [.new]) { [weak self] _, _ in
            DispatchQueue.main.async {
                self?.refreshTheme()
            }
        }
        self.appearanceObserver = DistributedNotificationCenter.default().addObserver(
            forName: Notification.Name("AppleInterfaceThemeChangedNotification"),
            object: nil,
            queue: .main
        ) { [weak self] _ in
            DispatchQueue.main.async {
                self?.refreshTheme()
            }
        }

        NSLayoutConstraint.activate([
            toolbar.topAnchor.constraint(equalTo: content.topAnchor),
            toolbar.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            toolbar.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            toolbar.heightAnchor.constraint(equalToConstant: 76),

            // Seamless titlebar row (safe of traffic-light buttons at x = 0..76).
            windowTitle.topAnchor.constraint(equalTo: toolbar.topAnchor, constant: 8),
            windowTitle.leadingAnchor.constraint(greaterThanOrEqualTo: toolbar.leadingAnchor, constant: 80),
            windowTitle.trailingAnchor.constraint(lessThanOrEqualTo: toolbar.trailingAnchor, constant: -80),
            windowTitle.centerXAnchor.constraint(equalTo: toolbar.centerXAnchor),

            // Single-line glossy status pill below the titlebar band.
            pill.leadingAnchor.constraint(equalTo: toolbar.leadingAnchor, constant: 16),
            pill.centerYAnchor.constraint(equalTo: resolveBtn.centerYAnchor),
            pill.heightAnchor.constraint(equalToConstant: 26),
            pill.widthAnchor.constraint(lessThanOrEqualToConstant: 240),

            dot.leadingAnchor.constraint(equalTo: pill.leadingAnchor, constant: 10),
            dot.centerYAnchor.constraint(equalTo: pill.centerYAnchor),
            dot.widthAnchor.constraint(equalToConstant: 7),
            dot.heightAnchor.constraint(equalToConstant: 7),

            badge.leadingAnchor.constraint(equalTo: dot.trailingAnchor, constant: 6),
            badge.trailingAnchor.constraint(equalTo: pill.trailingAnchor, constant: -10),
            badge.centerYAnchor.constraint(equalTo: pill.centerYAnchor),

            urlPill.leadingAnchor.constraint(equalTo: pill.trailingAnchor, constant: 12),
            urlPill.centerYAnchor.constraint(equalTo: pill.centerYAnchor),
            urlPill.trailingAnchor.constraint(lessThanOrEqualTo: dockBtn.leadingAnchor, constant: -12),

            resolveBtn.trailingAnchor.constraint(equalTo: toolbar.trailingAnchor, constant: -16),
            resolveBtn.bottomAnchor.constraint(equalTo: toolbar.bottomAnchor, constant: -10),
            resolveBtn.heightAnchor.constraint(equalToConstant: 28),

            openBtn.trailingAnchor.constraint(equalTo: resolveBtn.leadingAnchor, constant: -8),
            openBtn.centerYAnchor.constraint(equalTo: resolveBtn.centerYAnchor),
            openBtn.heightAnchor.constraint(equalToConstant: 28),

            copyBtn.trailingAnchor.constraint(equalTo: openBtn.leadingAnchor, constant: -8),
            copyBtn.centerYAnchor.constraint(equalTo: resolveBtn.centerYAnchor),
            copyBtn.heightAnchor.constraint(equalToConstant: 28),

            loginBtn.trailingAnchor.constraint(equalTo: copyBtn.leadingAnchor, constant: -8),
            loginBtn.centerYAnchor.constraint(equalTo: resolveBtn.centerYAnchor),
            loginBtn.heightAnchor.constraint(equalToConstant: 28),

            reloadBtn.trailingAnchor.constraint(equalTo: loginBtn.leadingAnchor, constant: -8),
            reloadBtn.centerYAnchor.constraint(equalTo: resolveBtn.centerYAnchor),
            reloadBtn.heightAnchor.constraint(equalToConstant: 28),

            dockBtn.trailingAnchor.constraint(equalTo: reloadBtn.leadingAnchor, constant: -8),
            dockBtn.centerYAnchor.constraint(equalTo: resolveBtn.centerYAnchor),
            dockBtn.heightAnchor.constraint(equalToConstant: 28),

            hairline.topAnchor.constraint(equalTo: toolbar.bottomAnchor),
            hairline.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            hairline.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            hairline.heightAnchor.constraint(equalToConstant: 1),

            web.topAnchor.constraint(equalTo: hairline.bottomAnchor),
            web.leadingAnchor.constraint(equalTo: content.leadingAnchor),
            web.trailingAnchor.constraint(equalTo: content.trailingAnchor),
            web.bottomAnchor.constraint(equalTo: content.bottomAnchor),
        ])

        pill.setContentHuggingPriority(.defaultHigh, for: .horizontal)
        pill.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        badge.setContentHuggingPriority(.defaultHigh, for: .horizontal)
        badge.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        urlPill.setContentHuggingPriority(.defaultLow, for: .horizontal)
        urlPill.setContentCompressionResistancePriority(.fittingSizeCompression, for: .horizontal)

        win.contentView = content
        self.window = win
        applyWindowAppearance()
    }

    func open(url: String, memo: String, status: String, reachable: Bool, callback: WorkspaceResolveCallback?) {
        ensureWindow()
        self.currentURL = url
        self.currentMemo = memo
        self.callback = callback
        let hasWebURL = isAllowedWebURL(url) != nil
        urlLabel?.stringValue = hasWebURL ? url : ""
        urlLabel?.toolTip = hasWebURL ? url : nil
        copyButton?.isEnabled = hasWebURL
        openButton?.isEnabled = hasWebURL
        resolveButton?.isEnabled = reachable

        let trimmedStatus = status.trimmingCharacters(in: .whitespacesAndNewlines)
        let resolvedStatus: String
        if !trimmedStatus.isEmpty {
            resolvedStatus = trimmedStatus
        } else if reachable {
            resolvedStatus = "Live · Connected"
        } else if hasWebURL {
            resolvedStatus = "Offline · Unreachable"
        } else {
            resolvedStatus = "Setup required"
        }
        setStatus(resolvedStatus, reload: false)

        if reachable, let target = isAllowedWebURL(url) {
            webView?.load(URLRequest(url: target))
        } else {
            webView?.loadHTMLString(
                onboardingHTML(url: url, status: resolvedStatus, themeOverride: themeOverrideAttribute()),
                baseURL: nil
            )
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
        let display = status.trimmingCharacters(in: .whitespacesAndNewlines)
        let labelText = display.isEmpty ? "Setup required" : display
        self.currentStatus = labelText
        let lower = labelText.lowercased()
        let dotColor: NSColor
        if lower.contains("live") || lower.contains("connected") || lower.contains("done") || lower.contains("ready") || lower.contains("copied") || lower.contains("docked") {
            dotColor = FxTheme.limeColor
        } else if lower.contains("setup") || lower.contains("work") || lower.contains("check") || lower.contains("loading") || lower.contains("wait") {
            dotColor = FxTheme.yellowColor
        } else {
            dotColor = FxTheme.pinkColor
        }
        statusPill?.accent = dotColor
        statusDot?.color = dotColor
        statusLabel?.stringValue = labelText
        statusLabel?.toolTip = labelText
        statusPill?.toolTip = labelText
        statusDot?.toolTip = labelText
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
            setStatus("Loading…", reload: false)
            webView?.load(URLRequest(url: target))
        } else {
            setStatus("Setup required", reload: false)
            webView?.loadHTMLString(
                onboardingHTML(url: currentURL, status: "Setup required", themeOverride: themeOverrideAttribute()),
                baseURL: nil
            )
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
                let item = NSPasteboardItem()
                item.setString(creds.password, forType: .string)
                item.setData(Data(), forType: NSPasteboard.PasteboardType("org.nspasteboard.ConcealedType"))
                item.setData(Data(), forType: NSPasteboard.PasteboardType("org.nspasteboard.TransientType"))
                board.writeObjects([item])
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
        setStatus("Offline · Unreachable", reload: false)
        resolveButton?.isEnabled = false
        webView.loadHTMLString(
            onboardingHTML(url: currentURL, status: "Offline · Unreachable", themeOverride: themeOverrideAttribute()),
            baseURL: nil
        )
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        syncObservedURL(webView.url)
        if isAllowedWebURL(webView.url?.absoluteString ?? "") != nil {
            let lower = currentStatus.lowercased()
            if lower.contains("loading") || lower.contains("offline") || lower.contains("setup") {
                setStatus("Live · Connected", reload: false)
            }
        }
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

@_cdecl("fluxibri_workspace_set_appearance")
public func fluxibri_workspace_set_appearance(_ mode: Int32) {
    DispatchQueue.main.async {
        EdgeEverPanelController.shared.setAppearance(mode)
    }
}

@_cdecl("fluxibri_workspace_close")
public func fluxibri_workspace_close() {
    DispatchQueue.main.async {
        EdgeEverPanelController.shared.close()
    }
}
