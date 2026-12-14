import Cocoa

final class ResultTextView: NSTextView {
    var copySelection: ((String) -> Void)?

    override func copy(_ sender: Any?) {
        let selection = selectedRange()
        guard selection.length > 0 else { return }
        if let copySelection {
            copySelection((string as NSString).substring(with: selection))
        } else {
            super.copy(sender)
        }
    }

    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        let modifiers = event.modifierFlags.intersection([.command, .control, .option, .shift])
        if window?.firstResponder === self, modifiers == .command,
           event.charactersIgnoringModifiers?.lowercased() == "c", selectedRange().length > 0 {
            copy(nil)
            return true
        }
        return super.performKeyEquivalent(with: event)
    }
}

/// Native layout shared by the Ask, Conversations and Tasks views.
final class WorkspaceView: NSView {
    static let size = NSSize(width: 538, height: 610)

    let question = NSTextField()
    let answer = ResultTextView()
    let energy = NSTextField(labelWithString: "Checking Fluxibri…")
    let energyIcon = NSImageView()
    let voiceStatus = NSTextField(labelWithString: "")
    let voiceButton = NSButton(title: "Start voice", target: nil, action: nil)
    let askButton = NSButton(title: "Ask", target: nil, action: nil)
    let doctorButton = NSButton(title: "Diagnostics", target: nil, action: nil)
    let quitButton = NSButton(title: "Quit", target: nil, action: nil)
    let copyButton = NSButton(title: "Copy", target: nil, action: nil)
    let navigation = NSSegmentedControl()
    let records = NSPopUpButton()
    let notes = NSPopUpButton()
    let refreshButton = NSButton(title: "Refresh", target: nil, action: nil)
    let resumeButton = NSButton(title: "Resume work", target: nil, action: nil)
    let resultTitle = NSTextField(labelWithString: "Answer")
    let feedback = NSTextField(labelWithString: "")
    let queueStatus = NSTextField(labelWithString: "")
    let cancelReply = NSButton(title: "Cancel", target: nil, action: nil)
    let savedNotes = NSButton(title: "Open note", target: nil, action: nil)
    let voiceCard = NSBox()
    let composer = NSStackView()
    let recordPicker = NSStackView()
    let notePicker = NSStackView()

    init() {
        super.init(frame: NSRect(origin: .zero, size: Self.size))
        configure()
    }

    required init?(coder: NSCoder) { nil }

    override func draw(_ dirtyRect: NSRect) {
        NSColor.windowBackgroundColor.setFill()
        dirtyRect.fill()
        super.draw(dirtyRect)
    }

    private func configure() {
        let body = Self.column()
        addSubview(body)
        Self.pin(body, in: self, horizontal: 20, vertical: 18)

        let brand = NSTextField(labelWithString: "Fluxibri")
        brand.font = .systemFont(ofSize: 24, weight: .semibold)
        let sun = Self.icon("sun.max.fill", color: .systemOrange, size: 23)
        sun.setAccessibilityElement(false)
        let wordmark = Self.row([sun, brand])

        energy.font = .systemFont(ofSize: 11, weight: .medium)
        energy.lineBreakMode = .byTruncatingTail
        energyIcon.symbolConfiguration = .init(pointSize: 10, weight: .semibold)
        energyIcon.setAccessibilityElement(false)
        let power = Self.row([energyIcon, energy], spacing: 5)
        power.setContentHuggingPriority(.required, for: .horizontal)
        body.addArrangedSubview(Self.row([wordmark, NSView(), power]))

        navigation.segmentCount = 3
        for (index, label) in ["Ask", "Conversations", "Tasks"].enumerated() {
            navigation.setLabel(label, forSegment: index)
        }
        navigation.selectedSegment = 0
        navigation.segmentStyle = .rounded
        navigation.segmentDistribution = .fillEqually
        navigation.controlSize = .large
        navigation.setAccessibilityLabel("Workspace")
        body.addArrangedSubview(navigation)
        navigation.widthAnchor.constraint(equalTo: body.widthAnchor).isActive = true

        Self.configure(voiceButton, symbol: "mic.fill")
        let voiceLabel = NSTextField(labelWithString: "Voice")
        voiceLabel.font = .systemFont(ofSize: 13, weight: .semibold)
        voiceStatus.font = .systemFont(ofSize: 12)
        voiceStatus.textColor = .secondaryLabelColor
        voiceStatus.lineBreakMode = .byTruncatingTail
        let voiceLabels = Self.column(spacing: 3)
        voiceLabels.alignment = .leading
        voiceLabels.addArrangedSubview(voiceLabel)
        voiceLabels.addArrangedSubview(voiceStatus)
        let voiceBackground = NSColor(name: nil) { appearance in
            let dark = appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            return dark ? NSColor(srgbRed: 0.13, green: 0.21, blue: 0.22, alpha: 1)
                : NSColor(srgbRed: 0.92, green: 0.96, blue: 0.95, alpha: 1)
        }
        Self.card(voiceCard, fill: voiceBackground)
        Self.pin(Self.row([voiceLabels, NSView(), voiceButton]), in: voiceCard,
                 horizontal: 13, vertical: 9)
        voiceCard.heightAnchor.constraint(equalToConstant: 58).isActive = true
        body.addArrangedSubview(voiceCard)

        question.controlSize = .large
        question.font = .systemFont(ofSize: 14)
        question.setContentHuggingPriority(.defaultLow, for: .horizontal)
        Self.configure(askButton)
        Self.configure(cancelReply)
        askButton.keyEquivalent = "\r"
        askButton.keyEquivalentModifierMask = []
        Self.arrange([question, cancelReply, askButton], in: composer)
        body.addArrangedSubview(composer)

        Self.configure(refreshButton, symbol: "arrow.clockwise")
        Self.configure(resumeButton)
        records.setAccessibilityLabel("Saved conversations or tasks")
        notes.setAccessibilityLabel("Conversation or saved note")
        for picker in [records, notes] {
            picker.setContentHuggingPriority(.defaultLow, for: .horizontal)
            picker.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        }
        Self.arrange([records, refreshButton], in: recordPicker)
        Self.arrange([notes, resumeButton], in: notePicker)
        body.addArrangedSubview(recordPicker)
        body.addArrangedSubview(notePicker)
        for picker in [recordPicker, notePicker] {
            picker.widthAnchor.constraint(equalTo: body.widthAnchor).isActive = true
        }
        queueStatus.font = .systemFont(ofSize: 12)
        queueStatus.textColor = .secondaryLabelColor
        queueStatus.lineBreakMode = .byTruncatingTail
        body.addArrangedSubview(queueStatus)
        queueStatus.widthAnchor.constraint(equalTo: body.widthAnchor).isActive = true

        let reading = NSBox()
        Self.card(reading, fill: .textBackgroundColor)
        reading.setContentHuggingPriority(.defaultLow, for: .vertical)
        let pane = Self.column(spacing: 8)
        Self.pin(pane, in: reading, horizontal: 12, vertical: 10)
        resultTitle.font = .systemFont(ofSize: 12, weight: .semibold)
        resultTitle.textColor = .secondaryLabelColor
        resultTitle.lineBreakMode = .byTruncatingTail
        Self.configure(copyButton, symbol: "document.on.document")
        Self.configure(savedNotes, symbol: "doc.text")
        copyButton.keyEquivalent = "c"
        copyButton.keyEquivalentModifierMask = [.command, .shift]
        copyButton.toolTip = "Copy the complete displayed result (Command-Shift-C)"
        pane.addArrangedSubview(Self.row([resultTitle, NSView(), savedNotes, copyButton]))
        let line = NSBox()
        line.boxType = .separator
        pane.addArrangedSubview(line)

        let scroll = NSScrollView()
        scroll.hasVerticalScroller = true
        scroll.drawsBackground = false
        answer.isEditable = false
        answer.isSelectable = true
        answer.isRichText = false
        answer.drawsBackground = false
        answer.font = .systemFont(ofSize: 14)
        answer.textContainerInset = NSSize(width: 3, height: 7)
        answer.textContainer?.widthTracksTextView = true
        answer.isVerticallyResizable = true
        answer.isHorizontallyResizable = false
        answer.autoresizingMask = .width
        answer.setAccessibilityLabel("Result text")
        scroll.documentView = answer
        scroll.heightAnchor.constraint(greaterThanOrEqualToConstant: 175).isActive = true
        pane.addArrangedSubview(scroll)
        body.addArrangedSubview(reading)

        feedback.font = .systemFont(ofSize: 11, weight: .medium)
        feedback.textColor = .secondaryLabelColor
        feedback.lineBreakMode = .byTruncatingTail
        Self.configure(doctorButton)
        Self.configure(quitButton)
        body.addArrangedSubview(Self.row([feedback, NSView(), doctorButton, quitButton]))
    }

    private static func arrange(_ views: [NSView], in row: NSStackView) {
        row.orientation = .horizontal
        row.alignment = .centerY
        row.spacing = 8
        for view in views { row.addArrangedSubview(view) }
    }

    private static func row(_ views: [NSView], spacing: CGFloat = 8) -> NSStackView {
        let row = NSStackView()
        arrange(views, in: row)
        row.spacing = spacing
        return row
    }

    private static func column(spacing: CGFloat = 11) -> NSStackView {
        let column = NSStackView()
        column.orientation = .vertical
        column.alignment = .width
        column.spacing = spacing
        column.detachesHiddenViews = true
        return column
    }

    private static func card(_ box: NSBox, fill: NSColor) {
        box.boxType = .custom
        box.cornerRadius = 11
        box.fillColor = fill
        box.borderColor = .separatorColor
        box.borderWidth = 0.5
    }

    private static func pin(_ view: NSView, in container: NSView, horizontal: CGFloat, vertical: CGFloat) {
        if view.superview !== container { container.addSubview(view) }
        view.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            view.leadingAnchor.constraint(equalTo: container.leadingAnchor, constant: horizontal),
            view.trailingAnchor.constraint(equalTo: container.trailingAnchor, constant: -horizontal),
            view.topAnchor.constraint(equalTo: container.topAnchor, constant: vertical),
            view.bottomAnchor.constraint(equalTo: container.bottomAnchor, constant: -vertical),
        ])
    }

    private static func icon(_ name: String, color: NSColor, size: CGFloat) -> NSImageView {
        let view = NSImageView()
        view.image = NSImage(systemSymbolName: name, accessibilityDescription: nil)
        view.symbolConfiguration = .init(pointSize: size, weight: .semibold)
        view.contentTintColor = color
        return view
    }

    private static func configure(_ button: NSButton, symbol: String? = nil) {
        button.bezelStyle = .rounded
        button.controlSize = .regular
        button.setContentHuggingPriority(.required, for: .horizontal)
        if let symbol {
            button.image = NSImage(systemSymbolName: symbol, accessibilityDescription: nil)
            button.imagePosition = .imageLeading
        }
    }
}
