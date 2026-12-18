import Cocoa
import InputMethodKit

private enum CandidateColors {
    static let primary = NSColor(name: NSColor.Name("TaosuPrimary")) { appearance in
        appearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
            ? NSColor(calibratedWhite: 0.78, alpha: 1) : .labelColor
    }
    static let secondary = NSColor(name: NSColor.Name("TaosuSecondary")) { appearance in
        appearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
            ? NSColor(calibratedWhite: 0.50, alpha: 1) : .secondaryLabelColor
    }
}

private final class CandidateBackgroundView: NSView {
    override var wantsUpdateLayer: Bool { true }

    override func updateLayer() {
        // CGColor is a snapshot: resolve it again whenever the system appearance changes.
        effectiveAppearance.performAsCurrentDrawingAppearance {
            layer?.backgroundColor = NSColor.windowBackgroundColor.cgColor
        }
    }

    override func viewDidChangeEffectiveAppearance() {
        super.viewDidChangeEffectiveAppearance()
        needsDisplay = true
        subviews.forEach { $0.needsDisplay = true }
    }
}

// Use the same text layout for drawing and hit testing, including wrapped candidates.
private final class CandidateLabel: NSView {
    static let candidateWord = NSAttributedString.Key("TaosuCandidateWord")
    static let candidateCode = NSAttributedString.Key("TaosuCandidateCode")
    var onDelete: ((String, String?) -> Void)?
    private var chosenEntry: (word: String, code: String?)?
    private var menuClientPID: pid_t?
    var trackingMenuForCurrentApp: Bool {
        guard let menuClientPID else { return false }
        return NSWorkspace.shared.frontmostApplication?.processIdentifier == menuClientPID
    }
    private let storage = NSTextStorage()
    private let layout = NSLayoutManager()
    private let container = NSTextContainer(size: .zero)
    var attributedStringValue = NSAttributedString(string: "") {
        didSet { storage.setAttributedString(attributedStringValue); needsDisplay = true }
    }
    override var isFlipped: Bool { true }
    override var acceptsFirstResponder: Bool { false }

    override init(frame: NSRect) {
        super.init(frame: frame)
        container.lineFragmentPadding = 0
        layout.addTextContainer(container)
        storage.addLayoutManager(layout)
    }
    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    private func prepareLayout() {
        container.containerSize = NSSize(width: max(1, bounds.width - 4), height: .greatestFiniteMagnitude)
        layout.ensureLayout(for: container)
    }
    override func draw(_ dirtyRect: NSRect) {
        prepareLayout()
        let glyphs = layout.glyphRange(for: container)
        layout.drawBackground(forGlyphRange: glyphs, at: NSPoint(x: 2, y: 0))
        layout.drawGlyphs(forGlyphRange: glyphs, at: NSPoint(x: 2, y: 0))
    }
    private func candidateMenu(for event: NSEvent) -> NSMenu? {
        prepareLayout()
        let point = convert(event.locationInWindow, from: nil)
        let location = NSPoint(x: point.x - 2, y: point.y)
        guard storage.length > 0, layout.usedRect(for: container).contains(location) else { return nil }
        let glyph = layout.glyphIndex(for: location, in: container)
        guard NSLocationInRange(glyph, layout.glyphRange(for: container)) else { return nil }
        let character = layout.characterIndexForGlyph(at: glyph)
        guard let word = storage.attribute(Self.candidateWord, at: character, effectiveRange: nil) as? String else { return nil }
        let menu = NSMenu()
        let item = NSMenuItem(title: "删除此词条", action: #selector(deleteCandidate(_:)), keyEquivalent: "")
        item.target = self
        item.representedObject = [word]
        if let code = storage.attribute(Self.candidateCode, at: character, effectiveRange: nil) as? String {
            let codeItem = NSMenuItem(title: "删除五笔编码 \(code)", action: #selector(deleteCandidate(_:)), keyEquivalent: "")
            codeItem.target = self
            codeItem.representedObject = [word, code]
            menu.addItem(codeItem)
        }
        menu.addItem(item)
        return menu
    }
    override func mouseDown(with event: NSEvent) {
        if event.modifierFlags.contains(.control) {
            rightMouseDown(with: event)
        } else {
            super.mouseDown(with: event)
        }
    }

    override func rightMouseDown(with event: NSEvent) {
        guard onDelete != nil, let menu = candidateMenu(for: event) else { return }
        chosenEntry = nil
        menuClientPID = NSWorkspace.shared.frontmostApplication?.processIdentifier
        NSMenu.popUpContextMenu(menu, with: event, for: self)
        let entry = trackingMenuForCurrentApp ? chosenEntry : nil
        menuClientPID = nil
        chosenEntry = nil
        if let entry { onDelete?(entry.word, entry.code) }
    }

    @objc private func deleteCandidate(_ sender: NSMenuItem) {
        guard let fields = sender.representedObject as? [String], let word = fields.first else { return }
        chosenEntry = (word, fields.dropFirst().first)
    }
}

@objc(TaosuInputController)
class TaosuInputController: IMKInputController {
	private let engine = RemoteEngine()
	private var corePollTimer: Timer?
    private var manualKeyReleases = ManualKeyReleases()
    private var code: String { engine.code }
    private var page: Int { engine.page }
    private var panel: NSPanel?
    private var hintDismissal: DispatchWorkItem?
    private let label = CandidateLabel(frame: .zero)
    private let missingRange = NSRange(location: NSNotFound, length: 0)
	override func menu() -> NSMenu! {
		let menu = NSMenu(title: "桃酥")
		menu.autoenablesItems = false
		let reload = NSMenuItem(title: "重新加载词库", action: #selector(reloadDictionaries(_:)), keyEquivalent: "")
		reload.target = self
		menu.addItem(reload)
		let open = NSMenuItem(title: "打开用户词库目录", action: #selector(openDictionaryDirectory(_:)), keyEquivalent: "")
		open.target = self
		menu.addItem(open)
		return menu
	}

	@objc private func reloadDictionaries(_ sender: Any?) {
		if let currentClient: IMKTextInput = client() {
			apply(engine.commit(), to: currentClient)
			apply(engine.reload(), to: currentClient)
		} else { _ = engine.reload() }
	}

    @objc private func openDictionaryDirectory(_ sender: Any?) {
        NSWorkspace.shared.open(CoreService.dataDirectory)
    }

    override func recognizedEvents(_ sender: Any!) -> Int {
        Int(NSEvent.EventTypeMask.keyDown.union(.keyUp).union(.flagsChanged).rawValue)
    }

    override func handle(_ event: NSEvent!, client sender: Any!) -> Bool {
        guard let event, let client = sender as? IMKTextInput,
              event.type == .keyDown || event.type == .keyUp || event.type == .flagsChanged else { return false }
        if event.type == .keyUp { return manualKeyReleases.consume(key: event.keyCode) }
        // Modifier notifications can follow the Shift release that shows the mode hint.
        if event.type == .keyDown { dismissQuoteHint() }
		let wasEditing = engine.privateEditing
        let result = engine.handle(InputKey(event: event))
        if event.type == .keyDown {
            manualKeyReleases.record(key: event.keyCode, handled: result.handled,
									wasEditing: wasEditing, isEditing: engine.privateEditing)
        }
        apply(result.effects, to: client)
        return result.handled
    }

    override func commitComposition(_ sender: Any!) {
        // InputMethodKit may request a commit after a mode switch even with no preedit.
        // That is not new input and must not dismiss the just-shown hint.
        // The private editor's marked text is only a routing placeholder. Never
        // commit it; deactivateServer removes it and mode switches preserve the draft.
        // Tracking our own context menu can interrupt the client's input session.
        guard !label.trackingMenuForCurrentApp,
			!engine.privateEditing, !code.isEmpty, let client = sender as? IMKTextInput else { return }
        dismissQuoteHint()
        apply(engine.commit(), to: client)
    }

    override func deactivateServer(_ sender: Any!) {
        guard !label.trackingMenuForCurrentApp else { return }
		corePollTimer?.invalidate(); corePollTimer = nil
        manualKeyReleases.reset()
        dismissQuoteHint()
        let effects = engine.deactivate()
        if let client = sender as? IMKTextInput { apply(effects, to: client) }
        panel?.orderOut(nil)
        super.deactivateServer(sender)
    }

	private func apply(_ effects: [CoreEffect], to client: IMKTextInput) {
		for effect in effects {
			switch effect {
			case .insert(let text):
				client.insertText(text, replacementRange: missingRange)
				panel?.orderOut(nil)
			case .refresh: refresh(client)
			case .beep: NSSound.beep()
			case .hint(let text): showQuoteHint(text, client: client)
			}
		}
		updatePolling(client)
	}

	private func updatePolling(_ client: IMKTextInput) {
		guard engine.needsPolling else { corePollTimer?.invalidate(); corePollTimer = nil; return }
		guard corePollTimer == nil else { return }
		let timer = Timer(timeInterval: 0.1, repeats: true) { [weak self] _ in
			guard let self else { return }
			self.apply(self.engine.poll(), to: client)
		}
		corePollTimer = timer
		RunLoop.main.add(timer, forMode: .common)
	}

	deinit { corePollTimer?.invalidate() }

    private func refresh(_ client: IMKTextInput) {
        let marked = engine.markedText
        client.setMarkedText(marked, selectionRange: NSRange(location: marked.utf16.count, length: 0), replacementRange: missingRange)
        refreshCandidatePanel(client)
    }

    private func unicodeCandidatePreview(_ text: String) -> String {
        let scalars = text.unicodeScalars
        if scalars.allSatisfy({ $0.properties.isDefaultIgnorableCodePoint || $0.properties.isWhitespace }) {
            return "⟨不可见⟩"
        }
        // Isolate the preview from the left-to-right code point and name columns.
        let category = scalars.first?.properties.generalCategory
        let combining = category == .nonspacingMark || category == .spacingMark || category == .enclosingMark
        return "\u{2066}" + (combining ? "◌" : "") + text + "\u{2069}"
    }

    private func refreshCandidatePanel(_ client: IMKTextInput) {
		// Candidate results supersede any temporary hint and its dismissal timer.
		hintDismissal?.cancel()
		hintDismissal = nil
		guard !code.isEmpty || engine.privateEditing else { panel?.orderOut(nil); return }
		if engine.showingCalendar {
			showCalendar(code, client: client)
			return
		}
        let visible = engine.visibleCandidates
		guard !visible.isEmpty || engine.privateEditing else { panel?.orderOut(nil); return }
        let start = page * RemoteEngine.pageSize
		let calculationResult = engine.calculating && code != "z="
        let text = NSMutableAttributedString(string: "")
        let wordFont = NSFont.systemFont(ofSize: 13)
        let numberFont = NSFont.monospacedSystemFont(ofSize: 11, weight: .regular)
        let paragraphStyle = NSMutableParagraphStyle()
        paragraphStyle.lineSpacing = 3
		if engine.searchingUnicode || engine.calculating { paragraphStyle.baseWritingDirection = .leftToRight }
        let wordAttributes: [NSAttributedString.Key: Any] = [
            .font: wordFont,
            .foregroundColor: CandidateColors.primary,
            .paragraphStyle: paragraphStyle,
        ]
        let numberAttributes: [NSAttributedString.Key: Any] = [
            .font: numberFont,
            .foregroundColor: CandidateColors.secondary,
            .paragraphStyle: paragraphStyle,
            .baselineOffset: (wordFont.ascender + wordFont.descender - numberFont.ascender - numberFont.descender) / 2,
        ]
        var leftWidth: CGFloat = 0
        var remainingWidth: CGFloat = 0
        var codePointWidth: CGFloat = 0
        if let buffer = engine.manualBuffer {
            let mode = engine.pinyinMode ? "拼" : "五"
            let title = "造词 [\(mode)]：\(buffer)" + (code.isEmpty ? "" : "  " + code)
            let header = NSAttributedString(string: title + (visible.isEmpty ? "" : "\n"), attributes: wordAttributes)
            text.append(header)
            leftWidth = NSAttributedString(string: title, attributes: wordAttributes).size().width
        }
		if engine.calculating {
			var attributes = wordAttributes
			attributes[.font] = NSFont.monospacedSystemFont(ofSize: 13, weight: .regular)
			let title = code + (engine.view.notice.isEmpty ? "" : "\n" + engine.view.notice)
			text.append(NSAttributedString(string: title + (visible.isEmpty ? "" : "\n"), attributes: attributes))
			for line in title.split(separator: "\n") {
				leftWidth = max(leftWidth, NSAttributedString(string: String(line), attributes: attributes).size().width)
			}
		}
        for (index, candidate) in visible.enumerated() {
            if index > 0 { text.append(NSAttributedString(string: "\n", attributes: wordAttributes)) }
            let rowStart = text.length
			var prefix = "\(index + 1) "
			if engine.calculating {
				prefix = calculationResult ? "" : (start + index == engine.selectedIndex ? "› " : "  ")
			}
			let number = NSAttributedString(string: prefix, attributes: numberAttributes)
            text.append(number)
            let foregroundColor = start + index == engine.selectedIndex
                ? CandidateColors.primary : CandidateColors.secondary
            var attributes = wordAttributes
            attributes[.foregroundColor] = foregroundColor
            let preview = engine.searchingUnicode ? unicodeCandidatePreview(candidate.text) : candidate.text
            let word = NSAttributedString(string: preview, attributes: attributes)
            text.append(word)
            leftWidth = max(leftWidth, number.size().width + word.size().width)
			let annotation = candidate.remainingCode
            if engine.searchingUnicode {
                let columns = annotation.split(separator: "\t", maxSplits: 1)
                var annotationAttributes = numberAttributes
                annotationAttributes[.foregroundColor] = foregroundColor
                let codePoints = NSAttributedString(string: String(columns.first ?? ""), attributes: annotationAttributes)
                let name = NSAttributedString(string: String(columns.last ?? ""), attributes: annotationAttributes)
                let tab = NSAttributedString(string: "\t", attributes: numberAttributes)
                text.append(tab)
                text.append(codePoints)
                text.append(tab)
                text.append(name)
                codePointWidth = max(codePointWidth, codePoints.size().width)
                remainingWidth = max(remainingWidth, name.size().width)
            } else if !annotation.isEmpty {
                let remaining = NSAttributedString(string: annotation, attributes: numberAttributes)
                text.append(NSAttributedString(string: "\t", attributes: numberAttributes))
                text.append(remaining)
                remainingWidth = max(remainingWidth, remaining.size().width)
            }
			if !engine.collectingPhrase && !engine.privateEditing && !engine.searchingUnicode {
                let range = NSRange(location: rowStart, length: text.length - rowStart)
                text.addAttribute(CandidateLabel.candidateWord, value: candidate.text, range: range)
                if !engine.usesPinyin {
                    text.addAttribute(CandidateLabel.candidateCode, value: code + candidate.remainingCode, range: range)
                }
            }
        }
        if engine.searchingUnicode {
            let codePointStart = ceil(leftWidth) + 12
            let nameStart = codePointStart + ceil(codePointWidth) + 12
            let tabStops = [codePointStart, nameStart].map {
                NSTextTab(textAlignment: .left, location: $0, options: [:])
            }
            present(text, client: client, contentWidth: nameStart + remainingWidth, tabStops: tabStops)
        } else {
            let contentWidth = ceil(leftWidth + (remainingWidth > 0 ? 12 + remainingWidth : 0))
            present(text, client: client, contentWidth: contentWidth)
        }
    }


	private func showCalendar(_ calendar: String, client: IMKTextInput) {
		let lines = calendar.components(separatedBy: "\n")
		guard lines.count >= 3 else { return }
		let font = NSFont.monospacedSystemFont(ofSize: 13, weight: .regular)
		let style = NSMutableParagraphStyle()
		style.lineSpacing = 1
		style.baseWritingDirection = .leftToRight
		let attributes: [NSAttributedString.Key: Any] = [
			.font: font, .foregroundColor: CandidateColors.secondary, .paragraphStyle: style,
		]
		let cellWidth = ceil(max(
			NSAttributedString(string: "00", attributes: attributes).size().width,
			NSAttributedString(string: "四", attributes: attributes).size().width)) + 6
		let text = NSMutableAttributedString(string: lines[0], attributes: attributes)
		text.addAttribute(.foregroundColor, value: CandidateColors.primary, range: NSRange(location: 0, length: text.length))
		let now = Date()
		let date = Calendar.current.dateComponents([.year, .month, .day], from: now)
		let currentMonth = lines[0] == "\(date.year!)年\(date.month!)月"
		let today = date.day!
		for (row, line) in lines.dropFirst().enumerated() {
			text.append(NSAttributedString(string: "\n", attributes: attributes))
			let cells: [String]
			if row == 0 {
				cells = line.components(separatedBy: " ")
			} else {
				let characters = Array(line)
				cells = stride(from: 0, to: characters.count, by: 3).map {
					String(characters[$0..<min($0 + 2, characters.count)]).trimmingCharacters(in: .whitespaces)
				}
			}
			for cell in cells {
				var cellAttributes = attributes
				if currentMonth && row > 0 && Int(cell) == today { cellAttributes[.foregroundColor] = CandidateColors.primary }
				text.append(NSAttributedString(string: "\t" + cell, attributes: cellAttributes))
			}
		}
		let stops = (1...7).map { NSTextTab(textAlignment: .right, location: CGFloat($0) * cellWidth, options: [:]) }
		present(text, client: client, contentWidth: 7 * cellWidth, tabStops: stops, centeredHeader: true)
	}

	private func deleteCandidate(_ word: String, wubiCode: String?) {
		guard let currentClient: IMKTextInput = client(), !code.isEmpty else { return }
		let effects = engine.exclude(word, code: wubiCode)
		// A successful exclusion's notice must not replace the remaining candidates.
		hintDismissal?.cancel()
		hintDismissal = nil
		for effect in effects {
			switch effect {
			case .refresh:
				refreshCandidatePanel(currentClient)
			case .hint("已删除"):
				break
			default:
				apply([effect], to: currentClient)
			}
		}
		updatePolling(currentClient)
	}

    private func dismissQuoteHint() {
        guard let dismissal = hintDismissal else { return }
        dismissal.cancel()
        hintDismissal = nil
        panel?.orderOut(nil)
    }

    private func showQuoteHint(_ message: String, client: IMKTextInput) {
        dismissQuoteHint()
        present(NSAttributedString(string: message, attributes: [
            .font: NSFont.systemFont(ofSize: 13),
            .foregroundColor: CandidateColors.primary,
        ]), client: client)
		// Progress belongs to the running query, not the transient hint timeout.
		if engine.view.busy && message == engine.view.notice { return }
        let dismissal = DispatchWorkItem { [weak self] in
            guard let self else { return }
			self.hintDismissal = nil
			self.refreshCandidatePanel(client)
        }
        hintDismissal = dismissal
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.8, execute: dismissal)
    }

    private func present(_ text: NSAttributedString, client: IMKTextInput,
                         contentWidth: CGFloat? = nil, tabStops: [NSTextTab]? = nil,
						 centeredHeader: Bool = false) {
        if panel == nil {
            let window = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
            window.hasShadow = true
            window.isOpaque = false
            window.backgroundColor = .clear
            window.contentView = CandidateBackgroundView(frame: .zero)
            window.contentView?.wantsLayer = true
            window.contentView?.layer?.masksToBounds = true
            window.isFloatingPanel = true
            window.hidesOnDeactivate = false
            window.ignoresMouseEvents = false
            label.onDelete = { [weak self] word, code in
                guard let self, !self.engine.collectingPhrase, !self.engine.editingManualPhrase else { return }
                self.deleteCandidate(word, wubiCode: code)
            }
            window.contentView?.addSubview(label)
            panel = window
        }
        var rect = NSRect.zero
        _ = client.attributes(forCharacterIndex: 0, lineHeightRectangle: &rect)
        let screen = NSScreen.screens.first { $0.frame.intersects(rect) } ?? NSScreen.main
        // Candidate panels may overlap the Dock to stay close to the insertion point.
        let bounds = screen?.frame ?? NSRect(x: 0, y: 0, width: 1440, height: 900)
        // Measure the current page, independent of the previous label frame.
        // Include the label's internal inset in addition to the window padding.
        let width = min(bounds.width, ceil(contentWidth ?? text.size().width) + 16)
        let rendered = NSMutableAttributedString(attributedString: text)
        if contentWidth != nil, text.length > 0 {
            let style = (text.attribute(.paragraphStyle, at: 0, effectiveRange: nil) as? NSParagraphStyle)?.mutableCopy() as? NSMutableParagraphStyle
                ?? NSMutableParagraphStyle()
            style.tabStops = tabStops ?? [NSTextTab(textAlignment: .right, location: max(1, width - 16), options: [:])]
            if let lastTab = tabStops?.last, lastTab.location < width - 16 {
                style.headIndent = lastTab.location
            }
            rendered.addAttribute(.paragraphStyle, value: style, range: NSRange(location: 0, length: rendered.length))
        }
		if centeredHeader, rendered.length > 0 {
			let range = (rendered.string as NSString).paragraphRange(for: NSRange(location: 0, length: 0))
			let style = (rendered.attribute(.paragraphStyle, at: 0, effectiveRange: nil) as? NSParagraphStyle)?.mutableCopy() as? NSMutableParagraphStyle
				?? NSMutableParagraphStyle()
			style.alignment = .center
			rendered.addAttribute(.paragraphStyle, value: style, range: range)
		}
        label.attributedStringValue = rendered
        let measured = rendered.boundingRect(
            with: NSSize(width: max(1, width - 16), height: .greatestFiniteMagnitude),
            options: [.usesLineFragmentOrigin, .usesFontLeading])
        let height = ceil(measured.height) + 8
        label.frame = NSRect(x: 6, y: 4, width: width - 12, height: height - 8)
        let x = min(max(rect.minX, bounds.minX), max(bounds.minX, bounds.maxX - width))
        let y = rect.minY - height - 4 < bounds.minY ? min(rect.maxY + 4, bounds.maxY - height) : rect.minY - height - 4
        panel?.setFrame(NSRect(x: x, y: max(bounds.minY, y), width: width, height: height), display: true)
        // Input clients such as launchers can sit above the normal popup level.
        // Recompute for each presentation so switching clients also lowers it again.
        panel?.level = NSWindow.Level(rawValue: max(NSWindow.Level.popUpMenu.rawValue, Int(client.windowLevel()) + 1))
        panel?.orderFrontRegardless()
    }
}
