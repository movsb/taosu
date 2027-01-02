import AVFoundation
import AudioToolbox
import CoreHaptics
import CoreText
import UIKit

// The keyboard root view must itself adopt UIInputViewAudioFeedback, so the
// system click follows the Keyboard Feedback sound setting and silent mode.
private final class KeyboardInputView: UIInputView, UIInputViewAudioFeedback {
	var enableInputClicksWhenVisible: Bool { true }
}

private final class KeyboardFeedback {
	enum Sound: Hashable {
		case input, delete, modifier

		var fileName: String {
			switch self {
			case .input: return "key_press_click"
			case .delete: return "key_press_delete"
			case .modifier: return "key_press_modifier"
			}
		}

		var fallbackID: SystemSoundID {
			switch self {
			case .input: return 1104
			case .delete: return 1155
			case .modifier: return 1156
			}
		}
	}

	private static let soundGain: Float = 1.2
	private static let hapticIntensity: Float = 0.65

	private let fallbackHaptic = UIImpactFeedbackGenerator(style: .rigid)
	private var hapticEngine: CHHapticEngine?
	private var hapticPlayer: CHHapticPatternPlayer?
	private var soundIDs: [Sound: SystemSoundID] = [:]
	var hapticsAvailable: Bool {
		didSet {
			guard hapticsAvailable != oldValue else { return }
			if hapticsAvailable {
				prepareHaptics()
			} else {
				hapticEngine?.stop(completionHandler: nil)
				hapticEngine = nil
				hapticPlayer = nil
			}
		}
	}
	private var soundEnabled = true

	init(hapticsAvailable: Bool) {
		self.hapticsAvailable = hapticsAvailable
		prepareSounds()
		refreshSoundSetting()
		if hapticsAvailable { prepareHaptics() }
	}

	deinit {
		hapticEngine?.stop(completionHandler: nil)
		for id in soundIDs.values { AudioServicesDisposeSystemSoundID(id) }
	}

	private func prepareSounds() {
		for sound in [Sound.input, .delete, .modifier] {
			if let id = Self.makeBoostedSound(fileName: sound.fileName, gain: Self.soundGain) {
				soundIDs[sound] = id
			}
		}
	}

	private static func makeBoostedSound(fileName: String, gain: Float) -> SystemSoundID? {
		let source = URL(fileURLWithPath: "/System/Library/Audio/UISounds/\(fileName).caf")
		guard let input = try? AVAudioFile(forReading: source) else { return nil }
		let format = input.processingFormat
		let frames = AVAudioFrameCount(input.length)
		guard frames > 0,
			let buffer = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: frames),
			(try? input.read(into: buffer)) != nil,
			let channels = buffer.floatChannelData else { return nil }
		for channel in 0..<Int(format.channelCount) {
			let samples = channels[channel]
			for frame in 0..<Int(buffer.frameLength) {
				samples[frame] = max(-1, min(1, samples[frame] * gain))
			}
		}
		let destination = FileManager.default.temporaryDirectory.appendingPathComponent("taosu-\(fileName).wav")
		try? FileManager.default.removeItem(at: destination)
		do {
			try autoreleasepool {
				let output = try AVAudioFile(forWriting: destination, settings: input.fileFormat.settings)
				try output.write(from: buffer)
			}
		} catch { return nil }
		var id: SystemSoundID = 0
		guard AudioServicesCreateSystemSoundID(destination as CFURL, &id) == kAudioServicesNoError else { return nil }
		return id
	}

	private func prepareHaptics() {
		guard CHHapticEngine.capabilitiesForHardware().supportsHaptics else {
			fallbackHaptic.prepare()
			return
		}
		do {
			let engine = try CHHapticEngine()
			engine.playsHapticsOnly = true
			engine.isAutoShutdownEnabled = false
			engine.resetHandler = { [weak self] in
				try? self?.hapticEngine?.start()
			}
			try engine.start()
			let event = CHHapticEvent(eventType: .hapticTransient, parameters: [
				CHHapticEventParameter(parameterID: .hapticIntensity, value: Self.hapticIntensity),
				CHHapticEventParameter(parameterID: .hapticSharpness, value: 1.0),
			], relativeTime: 0)
			let pattern = try CHHapticPattern(events: [event], parameters: [])
			hapticPlayer = try engine.makePlayer(with: pattern)
			hapticEngine = engine
		} catch {
			hapticEngine = nil
			hapticPlayer = nil
			fallbackHaptic.prepare()
		}
	}

	func refreshSoundSetting() {
		let domain = "com.apple.preferences.sounds"
		guard let prefs = UserDefaults.standard.persistentDomain(forName: domain) else { return }
		if let enabled = prefs["keyboard-audio"] as? Bool {
			soundEnabled = enabled
		} else if let enabled = prefs["keyboard"] as? Bool {
			soundEnabled = enabled
		}
	}

	func keyDown(_ sound: Sound = .input) {
		if soundEnabled {
			if let id = soundIDs[sound] {
				AudioServicesPlaySystemSound(id)
			} else if sound == .input {
				UIDevice.current.playInputClick()
			} else {
				AudioServicesPlaySystemSound(sound.fallbackID)
			}
		}
		haptic()
	}

	func haptic() {
		guard hapticsAvailable else { return }
		if let player = hapticPlayer {
			do {
				try player.start(atTime: CHHapticTimeImmediate)
				return
			} catch {}
		}
		fallbackHaptic.impactOccurred(intensity: CGFloat(Self.hapticIntensity))
		fallbackHaptic.prepare()
	}
}

// Rounded, flat key caps matching the current system keyboard.
private final class KeyboardKey: UIButton {
	enum Style { case letter, function, plain }
	let style: Style
	var sound: KeyboardFeedback.Sound = .input
	var onTouchDown: (() -> Void)?
	var toneOptions: [String] = []
	// The filled smiley glyph carries more visual weight than the line icons;
	// mute it slightly in dark mode so it does not glare on the keyboard.
	var dimIconInDarkMode = false
	// The button frame tiles the whole grid including key gaps; the visible
	// cap is drawn inset by these margins so the touch area stays continuous.
	var capInsets: UIEdgeInsets = .zero { didSet { setNeedsLayout() } }
	private let capView = UIView()
	var isTonePressed = false { didSet { refreshAppearance() } }
	var isLongPressed = false { didSet { refreshAppearance() } }

	init(_ title: String, style: Style = .letter, size: CGFloat = 25, action: @escaping () -> Void) {
		self.style = style
		super.init(frame: .zero)
		capView.isUserInteractionEnabled = false
		capView.layer.cornerRadius = 10
		capView.layer.cornerCurve = .continuous
		insertSubview(capView, at: 0)
		// The keyboard host only routes touches over rendered pixels, so fill
		// the whole button frame (including the invisible margin) with a 1/255
		// alpha tint that is visually imperceptible.
		backgroundColor = UIColor(white: 1, alpha: 1.0 / 255.0)
		setTitle(title, for: .normal)
		titleLabel?.font = .systemFont(ofSize: size)
		titleLabel?.adjustsFontSizeToFitWidth = true
		titleLabel?.minimumScaleFactor = 0.65
		// System keyboard feedback is immediate on touch down; the character
		// itself is committed on touch up.
		addAction(UIAction { [weak self] _ in self?.onTouchDown?() }, for: .touchDown)
		addAction(UIAction { _ in action() }, for: .touchUpInside)
		refreshAppearance()
	}

	required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
	override var isHighlighted: Bool { didSet { refreshAppearance() } }
	override var isEnabled: Bool { didSet { refreshAppearance() } }
	override var isSelected: Bool { didSet { refreshAppearance() } }

	override func layoutSubviews() {
		super.layoutSubviews()
		// UIImageView and titleLabel can be inserted later; keep the cap behind
		// both so the translucent fill never washes out SF Symbol icons.
		sendSubviewToBack(capView)
		capView.frame = bounds.inset(by: capInsets)
		let cap = capView.frame
		if let titleLabel {
			titleLabel.frame.size.width = min(titleLabel.frame.width, cap.width)
			titleLabel.center = CGPoint(x: cap.midX, y: cap.midY)
		}
		if let imageView {
			imageView.center = CGPoint(x: cap.midX, y: cap.midY)
		}
	}

	func icon(_ name: String, label: String) {
		setTitle(nil, for: .normal)
		let image = UIImage(systemName: name, withConfiguration: UIImage.SymbolConfiguration(pointSize: 22, weight: .regular))?
			.withRenderingMode(.alwaysTemplate)
		setImage(image, for: .normal)
		sendSubviewToBack(capView)
		accessibilityLabel = label
		refreshAppearance()
	}

	override func traitCollectionDidChange(_ previousTraitCollection: UITraitCollection?) {
		super.traitCollectionDidChange(previousTraitCollection)
		refreshAppearance()
	}

	private func refreshAppearance() {
		let dark = traitCollection.userInterfaceStyle == .dark
		let foreground: UIColor = dark ? .white : .black
		let iconForeground = dark && dimIconInDarkMode ? UIColor(white: 1, alpha: 0.72) : foreground
		tintColor = iconForeground
		setTitleColor(foreground, for: .normal)
		setTitleColor(foreground.withAlphaComponent(0.25), for: .disabled)
		imageView?.tintColor = iconForeground
		imageView?.alpha = isEnabled ? 1 : 0.25
		capView.layer.shadowOpacity = 0
		if style == .plain {
			capView.backgroundColor = isHighlighted ? foreground.withAlphaComponent(0.12)
				: isSelected ? (dark ? foreground.withAlphaComponent(0.18) : UIColor(white: 1, alpha: 0.7)) : .clear
		} else {
			// System key caps are a translucent tint over the keyboard material,
			// not opaque fills, so the host backdrop remains visible through them.
			capView.backgroundColor = isHighlighted || isTonePressed || isLongPressed
				? (dark ? UIColor(white: 1, alpha: 0.32) : UIColor(white: 0, alpha: 0.2))
				: isSelected
					? (dark ? UIColor(white: 1, alpha: 0.3) : UIColor(white: 0, alpha: 0.14))
					: (dark ? UIColor(white: 1, alpha: 0.15) : UIColor(white: 1, alpha: 0.8))
		}
	}
}

// Long-press callout for pinyin tone vowels, styled after the system keyboard.
final class TonePopupView: UIView {
	// Matches the system keyboard's 124px (@3x) cell pitch and gray selection
	// box, using one unified compact bar size for every row (6pt vertical
	// padding, 34.5pt cell) so all rows share the same height and padding.
	static let cellWidth: CGFloat = 124.0 / 3.0
	static let cellHeight: CGFloat = 103.5 / 3.0
	static let padding: CGFloat = 10
	static let verticalPadding: CGFloat = 6
	static let bodyHeight: CGFloat = cellHeight + verticalPadding * 2
	static let keyGap: CGFloat = 2.5
	static let boxCornerRadius: CGFloat = 8
	static let bodyCornerRadius: CGFloat = min(18, bodyHeight * 0.28)
	let options: [String]
	var selectedIndex = -1 {
		didSet {
			guard oldValue != selectedIndex else { return }
			refreshOptions()
		}
	}
	private var labels: [UILabel] = []

	static func width(count: Int) -> CGFloat {
		CGFloat(count) * cellWidth + padding * 2
	}

	// Like the system keyboard: a/e/v highlight the first tone, while u/i/o
	// highlight the fourth tone so releasing in place types it immediately.
	static func defaultSelectedIndex(for letter: String, count: Int) -> Int {
		guard count > 0 else { return -1 }
		return letter == "u" || letter == "i" || letter == "o" ? count - 1 : 0
	}

	init(options: [String]) {
		self.options = options
		super.init(frame: .zero)
		backgroundColor = .clear
		isOpaque = false
		isUserInteractionEnabled = false
		accessibilityIdentifier = "taosu-tone-popup"
		// Small downward-biased shadow: its top spread (radius - offset = 2pt)
		// stays inside the top-row bar's margin and never reaches the host seam.
		layer.shadowColor = UIColor.black.cgColor
		layer.shadowOpacity = 0.22
		layer.shadowRadius = 4
		layer.shadowOffset = CGSize(width: 0, height: 2)
		let fontSize: CGFloat = 24
		for (index, option) in options.enumerated() {
			let label = UILabel()
			label.text = option
			label.textAlignment = .center
			label.font = .systemFont(ofSize: fontSize)
			label.adjustsFontSizeToFitWidth = true
			label.minimumScaleFactor = 0.75
			label.isAccessibilityElement = true
			label.accessibilityLabel = option
			label.accessibilityIdentifier = "taosu-tone-option-\(index)"
			addSubview(label)
			labels.append(label)
		}
		refreshOptions()
	}

	required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

	override func layoutSubviews() {
		super.layoutSubviews()
		for (index, label) in labels.enumerated() {
			label.frame = CGRect(x: Self.padding + CGFloat(index) * Self.cellWidth, y: Self.verticalPadding,
				width: Self.cellWidth, height: Self.cellHeight)
		}
		updateShadow()
	}

	override func draw(_ rect: CGRect) {
		let body = UIBezierPath(roundedRect: CGRect(x: 0, y: 0, width: bounds.width, height: Self.bodyHeight), cornerRadius: Self.bodyCornerRadius)
		let color = UIColor { traits in
			traits.userInterfaceStyle == .dark ? UIColor(white: 0.29, alpha: 1) : UIColor(white: 1, alpha: 1)
		}.resolvedColor(with: traitCollection)
		// No hairline stroke: the soft shadow defines the edge. A stroke shows up
		// as a hard line along the top edge where the shadow is clipped by the
		// extension view boundary.
		color.setFill()
		body.fill()
		// Draw the selected cell with Core Graphics instead of a rounded
		// UILabel.backgroundColor: at non-integer pixel heights (34.5pt) the
		// label's composited corner mask produces a dark 1px line along its top.
		guard options.indices.contains(selectedIndex) else { return }
		let box = CGRect(x: Self.padding + CGFloat(selectedIndex) * Self.cellWidth, y: Self.verticalPadding,
			width: Self.cellWidth, height: Self.cellHeight)
		let boxColor = UIColor { traits in
			traits.userInterfaceStyle == .dark
				? UIColor(white: 1, alpha: 0.24)
				: UIColor(red: 228 / 255, green: 228 / 255, blue: 230 / 255, alpha: 1)
		}.resolvedColor(with: traitCollection)
		boxColor.setFill()
		UIBezierPath(roundedRect: box, cornerRadius: Self.boxCornerRadius).fill()
	}

	override func traitCollectionDidChange(_ previousTraitCollection: UITraitCollection?) {
		super.traitCollectionDidChange(previousTraitCollection)
		setNeedsDisplay()
		refreshOptions()
	}

	// Map the finger's horizontal position to an option. Vertical position is
	// ignored so sliding left/right on the original key row selects options
	// without lifting the finger into (and hiding) the popup.
	func optionIndex(at point: CGPoint) -> Int {
		guard !options.isEmpty else { return -1 }
		let x = point.x - Self.padding
		return min(options.count - 1, max(0, Int(floor(x / Self.cellWidth))))
	}

	private func updateShadow() {
		let body = CGRect(x: 0, y: 0, width: bounds.width, height: Self.bodyHeight)
		layer.shadowPath = UIBezierPath(roundedRect: body, cornerRadius: Self.bodyCornerRadius).cgPath
	}

	private func refreshOptions() {
		for (index, label) in labels.enumerated() {
			let selected = index == selectedIndex
			label.accessibilityTraits = selected ? [.staticText, .selected] : [.staticText]
			label.textColor = .label
		}
		setNeedsDisplay()
	}
}

// Keep the host's marked range in sync with the engine's composition. A single
// engine action may commit a word and begin the next code at the same time.
final class KeyboardComposition {
	private var hasMarkedText = false

	func update(code: String, commit: String, proxy: UITextDocumentProxy) {
		if !commit.isEmpty {
			if hasMarkedText {
				// Replace the existing preedit before confirming it. Clearing it
				// and inserting separately lets asynchronous host updates restore
				// the old code or overwrite the candidate and caret position.
				proxy.setMarkedText(commit, selectedRange: NSRange(location: commit.utf16.count, length: 0))
				proxy.unmarkText()
				hasMarkedText = false
			} else {
				proxy.insertText(commit)
			}
		}
		if !code.isEmpty {
			proxy.setMarkedText(code, selectedRange: NSRange(location: code.utf16.count, length: 0))
			hasMarkedText = true
		} else if hasMarkedText {
			proxy.setMarkedText("", selectedRange: NSRange(location: 0, length: 0))
			proxy.unmarkText()
			hasMarkedText = false
		}
	}

	func finish(proxy: UITextDocumentProxy) {
		if hasMarkedText { proxy.unmarkText() }
		hasMarkedText = false
	}
}

private final class CandidateCell: UICollectionViewCell {
	private let label = UILabel()
	private let detailLabel = UILabel()
	private var first = false

	override init(frame: CGRect) {
		super.init(frame: frame)
		label.font = .systemFont(ofSize: 20)
		label.textAlignment = .center
		label.adjustsFontSizeToFitWidth = true
		label.minimumScaleFactor = 0.75
		detailLabel.font = .systemFont(ofSize: 9)
		detailLabel.textColor = .secondaryLabel
		detailLabel.textAlignment = .center
		detailLabel.adjustsFontSizeToFitWidth = true
		detailLabel.minimumScaleFactor = 0.65
		detailLabel.lineBreakMode = .byTruncatingMiddle
		contentView.addSubview(label)
		contentView.addSubview(detailLabel)
		contentView.layer.cornerRadius = 10
		contentView.layer.cornerCurve = .continuous
	}
	required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
	override func layoutSubviews() {
		super.layoutSubviews()
		if detailLabel.isHidden {
			label.font = .systemFont(ofSize: 20)
			label.frame = contentView.bounds.insetBy(dx: 10, dy: 0)
		} else {
			label.font = .systemFont(ofSize: 19)
			let textHeight: CGFloat = 21
			let detailHeight: CGFloat = 11
			let top = max(0, (contentView.bounds.height - textHeight - detailHeight) / 2)
			label.frame = CGRect(x: 6, y: top, width: contentView.bounds.width - 12, height: textHeight)
			detailLabel.frame = CGRect(x: 6, y: top + textHeight - 1, width: contentView.bounds.width - 12, height: detailHeight)
		}
	}
	override var isHighlighted: Bool { didSet { refreshAppearance() } }
	override func traitCollectionDidChange(_ previousTraitCollection: UITraitCollection?) {
		super.traitCollectionDidChange(previousTraitCollection)
		refreshAppearance()
	}
	func configure(text: String, detail: String, index: Int, external: Bool, accessibility: String? = nil) {
		label.textColor = external ? .systemBlue : .label
		label.text = text
		detailLabel.text = detail
		detailLabel.isHidden = detail.isEmpty
		first = index == 0
		isAccessibilityElement = true
		accessibilityLabel = accessibility ?? (external ? "外部词，" + text : text)
		accessibilityTraits = .button
		accessibilityIdentifier = "taosu-candidate-\(index)"
		setNeedsLayout()
		refreshAppearance()
	}
	private func refreshAppearance() {
		let dark = traitCollection.userInterfaceStyle == .dark
		contentView.backgroundColor = isHighlighted ? UIColor.label.withAlphaComponent(0.12)
			: first ? UIColor(white: dark ? 0.28 : 1, alpha: dark ? 1 : 0.7) : .clear
	}
}

private final class CandidateStrip: UICollectionView, UICollectionViewDataSource, UICollectionViewDelegateFlowLayout {
	private var words: [String] = []
	private var details: [String] = []
	private var labels: [String] = []
	private var localCount = 0
	private var code = ""
	var rowHeight: CGFloat = 33
	var select: ((Int) -> Void)?

	init() {
		let layout = UICollectionViewFlowLayout()
		layout.scrollDirection = .horizontal
		layout.minimumLineSpacing = 0
		layout.minimumInteritemSpacing = 0
		super.init(frame: .zero, collectionViewLayout: layout)
		dataSource = self
		delegate = self
		register(CandidateCell.self, forCellWithReuseIdentifier: "candidate")
		// Touch routing in the keyboard host only follows rendered pixels; a
		// 1/255 alpha keeps the whole candidate area draggable without showing.
		backgroundColor = UIColor(white: 1, alpha: 1.0 / 255.0)
		showsHorizontalScrollIndicator = false
		contentInsetAdjustmentBehavior = .never
		isPagingEnabled = false
		decelerationRate = .normal
		delaysContentTouches = false
		accessibilityIdentifier = "taosu-candidates"
		if #available(iOS 26.0, *) {
			topEdgeEffect.isHidden = true
			bottomEdgeEffect.isHidden = true
			leftEdgeEffect.isHidden = true
			rightEdgeEffect.isHidden = true
		}
	}
	required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
	func update(words: [String], external: [String], code: String, details: [String] = [], labels: [String] = []) {
		let all = words + external
		let paddedDetails = details + Array(repeating: "", count: max(0, all.count - details.count))
		let paddedLabels = labels + Array(repeating: "", count: max(0, all.count - labels.count))
		guard all != self.words || paddedDetails != self.details || paddedLabels != self.labels || code != self.code || localCount != words.count else { return }
		let appendOnly = self.code == code && words == self.words && paddedDetails == self.details && !external.isEmpty
		localCount = words.count
		self.code = code
		self.words = all
		self.details = paddedDetails
		self.labels = paddedLabels
		// A late result extends the list without moving the current scroll position.
		if !appendOnly { setContentOffset(.zero, animated: false) }
		reloadData()
	}

	func showExternal() {
		guard localCount < words.count else { return }
		scrollToItem(at: IndexPath(item: localCount, section: 0), at: .left, animated: true)
	}

	func collectionView(_ collectionView: UICollectionView, numberOfItemsInSection section: Int) -> Int { words.count }
	func collectionView(_ collectionView: UICollectionView, cellForItemAt indexPath: IndexPath) -> UICollectionViewCell {
		let cell = dequeueReusableCell(withReuseIdentifier: "candidate", for: indexPath) as! CandidateCell
		cell.configure(text: words[indexPath.item], detail: details[indexPath.item], index: indexPath.item,
			external: indexPath.item >= localCount, accessibility: labels[indexPath.item].isEmpty ? nil : labels[indexPath.item])
		return cell
	}
	func collectionView(_ collectionView: UICollectionView, layout collectionViewLayout: UICollectionViewLayout, sizeForItemAt indexPath: IndexPath) -> CGSize {
		let textWidth = (words[indexPath.item] as NSString).size(withAttributes: [.font: UIFont.systemFont(ofSize: details[indexPath.item].isEmpty ? 20 : 19)]).width
		let detailWidth = (details[indexPath.item] as NSString).size(withAttributes: [.font: UIFont.systemFont(ofSize: 9)]).width
		let width = max(textWidth, detailWidth)
		let limit: CGFloat = details[indexPath.item].isEmpty ? 0 : 150
		return CGSize(width: max(36, min(limit > 0 ? limit : .greatestFiniteMagnitude, ceil(width) + 20)), height: max(1, rowHeight))
	}
	func collectionView(_ collectionView: UICollectionView, didSelectItemAt indexPath: IndexPath) {
		select?(indexPath.item)
	}
}

class KeyboardViewController: UIInputViewController, UIGestureRecognizerDelegate {
	static let toneOptions: [Character: [String]] = [
		"a": ["ā", "á", "ǎ", "à"],
		"e": ["ē", "é", "ě", "è"],
		"i": ["ī", "í", "ǐ", "ì"],
		"o": ["ō", "ó", "ǒ", "ò"],
		"u": ["ū", "ú", "ǔ", "ù"],
		"v": ["ü", "ǖ", "ǘ", "ǚ", "ǜ"]
	]
	private let engine = MobileEngine()
	private let composition = KeyboardComposition()
	private var feedback: KeyboardFeedback?
	private let contentView = UIView()
	private let errorLabel = UILabel()
	private let phraseLabel = UILabel()
	private var savePhrase: KeyboardKey!
	private var phraseHeight: CGFloat { engine.view.composing || engine.view.unicode || engine.view.pinyin ? 40 : 0 }
	private let candidateBar = CandidateStrip()
	var externalIndex: URL? { SharedDictionary.index }
	private var externalWords: [String] = []
	private var pendingCode = ""
	private var lookupTask: Task<Void, Never>?
	private(set) var unicodeResults: [UnicodeResult] = []
	private var unicodeQuery = ""
	private var unicodeLoading = false
	private var unicodeTask: Task<Void, Never>?
	private let spaceHint = UILabel()
	private var keyboardNameTimer: Timer?
	private var letterRows: [[KeyboardKey]] = []
	private var symbolRows: [[KeyboardKey]] = []
	// Two symbol pages matching the system Wubi keyboard, including its
	// half-width/full-width punctuation choices. Rows hold 10, 10 and 6 keys.
	static let symbolPages: [[[String]]] = [
		[
			Array("1234567890").map { String($0) },
			Array("-/：；（）¥@“”").map { String($0) },
			Array("。，、？！.").map { String($0) }
		],
		[
			Array("【】｛｝#%^*+=").map { String($0) },
			Array("_—\\｜～《》$&·").map { String($0) },
			["…", "，", "^_^", "？", "！", "'"]
		]
	]
	private static let englishNumberPage = [
		Array("1234567890").map { String($0) },
		Array("-/:;()$&@\"").map { String($0) },
		Array(".,/?!'").map { String($0) }
	]
	private var globe: KeyboardKey!
	private var layoutButton: KeyboardKey!
	private var emojiButton: KeyboardKey!
	private var emojiPanel: EmojiKeyboardView!
	private var emojiMode = false
	private var symbolPageButton: KeyboardKey!
	private var deleteButton: KeyboardKey!
	private var spaceButton: KeyboardKey!
	private var englishButton: KeyboardKey!
	private var englishMode = false
	private var returnButton: KeyboardKey!
	private enum ShiftState { case off, once, locked }
	private var shift = ShiftState.off
	private var lastShiftTap: TimeInterval = 0
	private static let shiftDoubleTapInterval: TimeInterval = 0.5
	private var lastSpaceTap: TimeInterval = 0
	var periodShortcutEnabled = true
	private static let periodShortcutInterval: TimeInterval = 0.5
	private var symbols = false
	private var extraSymbols = false
	private var deleteTimer: Timer?
	private var cursorTracking = false
	private var cursorTrackingLastX: CGFloat = 0
	private var cursorTrackingRemainder: CGFloat = 0
	// Roughly one character per 12pt of horizontal finger movement, matching
	// the system keyboard trackpad feel.
	private static let cursorTrackingStep: CGFloat = 12
	private var tonePopup: TonePopupView?
	private weak var toneKey: KeyboardKey?
	private var heightConstraint: NSLayoutConstraint?
	private var updatingText = false

	// Keys along the left/right screen edges otherwise wait for the system
	// back-swipe gesture to fail before receiving touches, which feels like a
	// half-second hold and can commit a character without a pressed state.
	override var preferredScreenEdgesDeferringSystemGestures: UIRectEdge { [.left, .right] }

	// needsInputModeSwitchKey is undefined until the proxy is connected. Face ID
	// phones always have the system globe/dictation footer. Resolve that from
	// the phone screen before the very first measurement, not from proxy timing.
	static func hasSystemFooter(idiom: UIUserInterfaceIdiom, screenSize: CGSize) -> Bool {
		guard idiom == .phone else { return false }
		let short = min(screenSize.width, screenSize.height)
		let long = max(screenSize.width, screenSize.height)
		return short > 0 && long / short > 2
	}

	private var showsGlobeKey: Bool {
		if Self.hasSystemFooter(idiom: UIDevice.current.userInterfaceIdiom, screenSize: UIScreen.main.bounds.size) {
			return false
		}
		return needsInputModeSwitchKey
	}

	override func loadView() {
		// Configure the owned height before the host's first measurement. Using
		// UIKit's initial full-screen frame until viewWillAppear can cache a
		// different backdrop extent than subsequent keyboard switches.
		view = KeyboardInputView(frame: .zero, inputViewStyle: .keyboard)
		view.accessibilityIdentifier = "taosu-keyboard"
		let width = view.bounds.width > 0 ? view.bounds.width : UIScreen.main.bounds.width
		view.frame.size = CGSize(width: width, height: Self.totalHeight(width: width, showsGlobe: showsGlobeKey))
		updateHeight()
	}

	override func viewDidLoad() {
		super.viewDidLoad()
		setNeedsUpdateOfScreenEdgesDeferringSystemGestures()
		// Keyboard extensions may produce haptics only with open access; the
		// system still decides using the Haptics and Vibration preferences.
		feedback = KeyboardFeedback(hapticsAvailable: hasFullAccess)
		contentView.accessibilityIdentifier = "taosu-keyboard-content"
		contentView.translatesAutoresizingMaskIntoConstraints = false
		view.addSubview(contentView)
		NSLayoutConstraint.activate([
			contentView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
			contentView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
			contentView.topAnchor.constraint(equalTo: view.topAnchor),
			contentView.bottomAnchor.constraint(equalTo: view.bottomAnchor)
		])
		candidateBar.select = { [weak self] index in
			self?.feedback?.keyDown()
			guard let self else { return }
			if self.engine.view.unicode {
				guard self.unicodeResults.indices.contains(index) else { return }
				self.perform("unicode-commit", text: self.unicodeResults[index].text)
				return
			}
			let offset = index - self.engine.view.total
			if offset < 0 {
				self.perform("select-candidate", text: String(index))
			} else if self.externalWords.indices.contains(offset) {
				self.perform("external", text: self.externalWords[offset])
			}
		}
		contentView.addSubview(candidateBar)
		errorLabel.font = .systemFont(ofSize: 13)
		errorLabel.textColor = .secondaryLabel
		errorLabel.isHidden = true
		contentView.addSubview(errorLabel)
		phraseLabel.font = .systemFont(ofSize: 17)
		phraseLabel.lineBreakMode = .byTruncatingHead
		phraseLabel.adjustsFontSizeToFitWidth = true
		phraseLabel.minimumScaleFactor = 0.35
		contentView.addSubview(phraseLabel)
		savePhrase = addKey("保存", style: .plain, size: 16) { [weak self] in self?.perform("save") }

		for letters in ["qwertyuiop", "asdfghjkl", "zxcvbnm"] {
			letterRows.append(letters.map { character in
				let value = String(character)
				let key = addKey(value) { [weak self] in
					guard let self else { return }
					if self.shift != .off {
						if self.shift == .once { self.shift = .off }
						self.lastShiftTap = 0
						if self.engine.view.unicode {
							self.perform("key", key: .text, text: value.uppercased())
						} else {
							self.perform("literal", text: value.uppercased())
						}
						return
					}
					if self.englishMode && !self.symbols && !self.engine.view.unicode {
						self.textDocumentProxy.insertText(value)
					} else {
						self.perform("key", key: .text, text: value)
					}
				}
				if let options = Self.toneOptions[character] {
					key.toneOptions = options
					let gesture = UILongPressGestureRecognizer(target: self, action: #selector(handleTonePress(_:)))
					gesture.minimumPressDuration = 0.45
					gesture.allowableMovement = 24
					gesture.delegate = self
					key.addGestureRecognizer(gesture)
				}
				return key
			})
		}
		for (rowIndex, row) in Self.symbolPages[0].enumerated() {
			symbolRows.append(row.enumerated().map { (index, value) in
				return addKey(value) { [weak self] in
					guard let self else { return }
					let value = self.symbolValue(row: rowIndex, index: index)
					if self.engine.view.unicode {
						let query = Self.unicodeSymbolValue(for: value)
						for character in query {
							self.perform("key", key: .text, text: String(character))
						}
						return
					}
					// Wubi returns to letters after punctuation; English keeps the current symbol page.
					if !self.englishMode && !value.allSatisfy({ $0.isNumber }) {
						self.resetShift()
						self.symbols = false
						self.extraSymbols = false
					}
					// The engine's literal action takes one character; the kaomoji
					// key commits its "^_^" glyph one character at a time.
					for character in value {
						self.perform("literal", text: String(character))
					}
				}
			})
		}
		globe = addKey("", style: .plain) {}
		globe.sound = .modifier
		globe.icon("globe", label: "切换系统键盘")
		globe.addTarget(self, action: #selector(handleInputModeList(from:with:)), for: .allTouchEvents)
		layoutButton = addKey("123", style: .function, size: 16) { [weak self] in
			guard let self else { return }
			self.resetShift()
			self.symbols.toggle()
			self.extraSymbols = false
			self.render()
		}
		layoutButton.sound = .modifier
		emojiButton = addKey("", size: 20) { [weak self] in
			guard let self, !self.engine.view.unicode else { return }
			self.enterEmojiPanel()
		}
		let unicodePress = UILongPressGestureRecognizer(target: self, action: #selector(handleUnicodePress(_:)))
		unicodePress.minimumPressDuration = 0.45
		unicodePress.allowableMovement = 24
		unicodePress.delegate = self
		emojiButton.addGestureRecognizer(unicodePress)
		emojiButton.dimIconInDarkMode = true
		symbolPageButton = addKey("", style: .function, size: 16) { [weak self] in
			guard let self else { return }
			if self.symbols {
				self.extraSymbols.toggle()
				self.render()
			} else {
				self.toggleShift()
				self.render()
			}
		}
		symbolPageButton.sound = .modifier
		symbolPageButton.accessibilityIdentifier = "taosu-shift"
		deleteButton = addKey("", style: .function) { [weak self] in self?.perform("key", key: .backspace) }
		deleteButton.sound = .delete
		deleteButton.icon("delete.left", label: "退格")
		deleteButton.addGestureRecognizer(UILongPressGestureRecognizer(target: self, action: #selector(repeatDelete(_:))))

		spaceButton = addKey("", size: 17) { [weak self] in self?.perform("key", key: .space) }
		spaceButton.accessibilityIdentifier = "taosu-space"
		spaceButton.accessibilityLabel = "空格"
		let spaceDrag = UILongPressGestureRecognizer(target: self, action: #selector(handleSpaceCursorTracking(_:)))
		spaceDrag.minimumPressDuration = 0.45
		spaceDrag.allowableMovement = 20
		spaceDrag.delegate = self
		spaceButton.addGestureRecognizer(spaceDrag)
		// A drag before the long-press deadline must cancel the button tap too.
		// Once cursor tracking begins, its long press owns the touch instead.
		let cancelSpaceTap = UIPanGestureRecognizer(target: self, action: #selector(cancelSpaceTapAfterDrag(_:)))
		cancelSpaceTap.cancelsTouchesInView = true
		spaceButton.addGestureRecognizer(cancelSpaceTap)
		englishButton = addKey("英", style: .function, size: 16) { [weak self] in
			guard let self else { return }
			if !self.englishMode && !self.engine.view.code.isEmpty {
				self.perform("key", key: .enter)
			}
			self.englishMode.toggle()
			self.resetShift()
			self.render()
		}
		englishButton.sound = .modifier
		returnButton = addKey("换行", style: .function, size: 17) { [weak self] in
			guard let self else { return }
			if self.engine.view.unicode {
				guard let first = self.unicodeResults.first else { return }
				self.perform("unicode-commit", text: first.text)
				return
			}
			self.perform("key", key: .enter)
		}
		returnButton.sound = .modifier
		spaceHint.text = "五"
		spaceHint.font = .systemFont(ofSize: 12)
		spaceHint.textColor = .tertiaryLabel
		spaceButton.addSubview(spaceHint)
		emojiPanel = EmojiKeyboardView()
		emojiPanel.isHidden = true
		emojiPanel.onReturn = { [weak self] in self?.leaveEmojiPanel() }
		emojiPanel.onSelect = { [weak self] emoji in self?.selectEmoji(emoji) }
		emojiPanel.onDelete = { [weak self] in self?.deleteEmoji() }
		emojiPanel.onFeedback = { [weak self] sound in self?.feedback?.keyDown(sound) }
		contentView.addSubview(emojiPanel)
		render()
	}

	static func tonePopupFrame(keyMidX: CGFloat, keyMinY: CGFloat, defaultIndex: Int, count: Int, containerWidth: CGFloat) -> CGRect {
		let width = TonePopupView.width(count: count)
		let height = TonePopupView.bodyHeight
		// Center the default highlighted cell on the pressed key, like iOS: a/e/v
		// extend to the right of the key and u/i/o extend to the left.
		let idealX = keyMidX - TonePopupView.padding - (CGFloat(defaultIndex) + 0.5) * TonePopupView.cellWidth
		let margin: CGFloat = 4
		let x: CGFloat
		if width + margin * 2 <= containerWidth {
			x = min(max(margin, idealX), containerWidth - margin - width)
		} else {
			x = 0
		}
		// Every row uses the same height. Keep the popup inside view.bounds
		// even when the host temporarily allocates less height than requested.
		let y = max(0, keyMinY - height - TonePopupView.keyGap)
		return CGRect(x: x, y: y, width: width, height: height)
	}

	private func showTonePopup(for key: KeyboardKey) {
		hideTonePopup()
		let options = key.toneOptions
		guard !options.isEmpty, contentView.bounds.width > 0 else { return }
		let defaultIndex = TonePopupView.defaultSelectedIndex(for: key.currentTitle ?? "", count: options.count)
		let popup = TonePopupView(options: options)
		let cap = key.frame.inset(by: key.capInsets)
		popup.frame = Self.tonePopupFrame(keyMidX: cap.midX, keyMinY: cap.minY,
			defaultIndex: defaultIndex, count: options.count, containerWidth: contentView.bounds.width)
		popup.selectedIndex = defaultIndex
		contentView.addSubview(popup)
		tonePopup = popup
		toneKey = key
		key.isTonePressed = true
	}

	private func hideTonePopup() {
		toneKey?.isTonePressed = false
		toneKey = nil
		tonePopup?.removeFromSuperview()
		tonePopup = nil
	}

	private func updateToneSelection(_ gesture: UILongPressGestureRecognizer) {
		guard let popup = tonePopup else { return }
		let index = popup.optionIndex(at: gesture.location(in: popup))
		guard index >= 0, index != popup.selectedIndex else { return }
		popup.selectedIndex = index
		feedback?.keyDown()
	}

	@objc private func handleTonePress(_ gesture: UILongPressGestureRecognizer) {
		guard let key = gesture.view as? KeyboardKey else { return }
		switch gesture.state {
		case .began:
			showTonePopup(for: key)
			feedback?.keyDown()
		case .changed:
			guard toneKey === key else { return }
			updateToneSelection(gesture)
		case .ended:
			guard let popup = tonePopup, toneKey === key else { return }
			updateToneSelection(gesture)
			let index = popup.selectedIndex
			let options = key.toneOptions
			hideTonePopup()
			guard options.indices.contains(index) else { return }
			perform("literal", text: options[index])
		default:
			guard toneKey === key else { return }
			hideTonePopup()
		}
	}

	private func enterEmojiPanel() {
		guard !emojiMode, !engine.view.composing else { return }
		hideTonePopup()
		if !engine.view.code.isEmpty {
			if engine.view.total > 0 {
				perform("commit")
			} else {
				perform("key", key: .enter)
			}
		}
		resetShift()
		emojiMode = true
		emojiPanel.loadIfNeeded()
		render()
	}

	private func leaveEmojiPanel() {
		guard emojiMode else { return }
		emojiMode = false
		render()
	}

	private func selectEmoji(_ emoji: String) {
		guard emojiMode else { return }
		perform("emoji", text: emoji)
	}

	private func deleteEmoji() {
		guard emojiMode else { return }
		perform("key", key: .backspace)
	}

	func beginUnicodeSearch() {
		hideTonePopup()
		resetShift()
		symbols = false
		extraSymbols = false
		emojiMode = false
		perform("unicode")
	}

	@objc private func handleUnicodePress(_ gesture: UILongPressGestureRecognizer) {
		guard gesture.state == .began, !engine.view.composing, !engine.view.unicode, !engine.view.pinyin else { return }
		feedback?.haptic()
		beginUnicodeSearch()
	}

	func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
		guard let key = gestureRecognizer.view as? KeyboardKey else { return true }
		if key === spaceButton {
			return !engine.view.composing && !engine.view.unicode && !engine.view.pinyin && engine.view.code.isEmpty && !key.isHidden
		}
		if key === emojiButton {
			return !engine.view.composing && !engine.view.unicode && !engine.view.pinyin && !key.isHidden
		}
		guard !key.toneOptions.isEmpty else { return true }
		return shift == .off && !symbols && !engine.view.composing && !engine.view.unicode && !engine.view.pinyin && !key.isHidden
	}

	@objc private func cancelSpaceTapAfterDrag(_ gesture: UIPanGestureRecognizer) {
		if gesture.state == .began { lastSpaceTap = 0 }
	}

	@objc private func handleSpaceCursorTracking(_ gesture: UILongPressGestureRecognizer) {
		let point = gesture.location(in: view)
		switch gesture.state {
		case .began:
			beginCursorTracking(at: point)
		case .changed:
			updateCursorTracking(to: point)
		case .ended, .cancelled, .failed:
			endCursorTracking()
		default:
			break
		}
	}

	// Long-pressing the space bar enters a trackpad-like cursor drag: horizontal
	// finger movement moves the host caret, and releasing never inserts a space.
	func beginCursorTracking(at point: CGPoint) {
		guard !cursorTracking else { return }
		cursorTracking = true
		cursorTrackingLastX = point.x
		cursorTrackingRemainder = 0
		spaceButton.isLongPressed = true
		spaceButton.accessibilityValue = "光标拖动"
		feedback?.keyDown()
	}

	func updateCursorTracking(to point: CGPoint) {
		guard cursorTracking else { return }
		cursorTrackingRemainder += point.x - cursorTrackingLastX
		cursorTrackingLastX = point.x
		let offset = Int(cursorTrackingRemainder / Self.cursorTrackingStep)
		guard offset != 0 else { return }
		cursorTrackingRemainder -= CGFloat(offset) * Self.cursorTrackingStep
		textDocumentProxy.adjustTextPosition(byCharacterOffset: offset)
		feedback?.haptic()
	}

	func endCursorTracking() {
		guard cursorTracking else { return }
		cursorTracking = false
		cursorTrackingRemainder = 0
		spaceButton.isLongPressed = false
		spaceButton.accessibilityValue = nil
	}

	private func resetShift() {
		shift = .off
		lastShiftTap = 0
		lastSpaceTap = 0
	}

	private func refreshPeriodShortcutSetting() {
		for domain in ["com.apple.keyboard.preferences", "com.apple.Preferences"] {
			guard let preferences = UserDefaults.standard.persistentDomain(forName: domain),
				let value = preferences["KeyboardPeriodShortcut"] as? NSNumber else { continue }
			periodShortcutEnabled = value.boolValue
			return
		}
		periodShortcutEnabled = true
	}

	private func toggleShift() {
		let now = ProcessInfo.processInfo.systemUptime
		switch shift {
		case .off:
			shift = .once
			lastShiftTap = now
		case .once:
			if now - lastShiftTap <= Self.shiftDoubleTapInterval {
				shift = .locked
			} else {
				shift = .off
			}
			lastShiftTap = 0
		case .locked:
			shift = .off
			lastShiftTap = 0
		}
		lastSpaceTap = 0
	}

	private func addKey(_ title: String, style: KeyboardKey.Style = .letter, size: CGFloat = 25, action: @escaping () -> Void) -> KeyboardKey {
		let key = KeyboardKey(title, style: style, size: size, action: action)
		key.onTouchDown = { [weak self, weak key] in
			guard let self else { return }
			self.feedback?.keyDown(key?.sound ?? .input)
		}
		contentView.addSubview(key)
		return key
	}

	static func contentHeight(width: CGFloat, showsGlobe: Bool) -> CGFloat {
		let landscape = width > 600
		if #available(iOS 26.0, *), !landscape, !showsGlobe {
			// On Face ID phones UIKit wraps an extension in 17pt above and
			// below, in addition to the 58pt system footer. The native keyboard
			// has a 44pt candidate strip and a 226pt key area on a 402pt phone:
			// 44 + 226 - 2 * 17 = 236; with the host this totals 328pt. Wider
			// phones grow the key area; a 440pt phone uses a 246pt key area
			// (273pt extension, 348pt with the host).
			let keyArea: CGFloat
			if width > 402 {
				keyArea = 226 + (width - 402) * 20 / 38
			} else {
				keyArea = width >= 390 ? 226 : 216
			}
			return 44 + keyArea - 34
		}
		return landscape ? 194 : 261
	}

	// Always request the full content height. Some hosts add a separate 17pt
	// band, but guessing that state can erase our own candidate padding.
	static func topInset(width: CGFloat, showsGlobe: Bool) -> CGFloat {
		guard #available(iOS 26.0, *), width <= 600, !showsGlobe else { return 0 }
		return 17
	}

	static func totalHeight(width: CGFloat, showsGlobe: Bool) -> CGFloat {
		contentHeight(width: width, showsGlobe: showsGlobe) + topInset(width: width, showsGlobe: showsGlobe)
	}

	private var usesModernPhoneLayout: Bool {
		if #available(iOS 26.0, *), view.bounds.width <= 600, !showsGlobeKey { return true }
		return false
	}

	private func updateHeight() {
		let width = view.bounds.width > 0 ? view.bounds.width : UIScreen.main.bounds.width
		let height = Self.totalHeight(width: width, showsGlobe: showsGlobeKey) + phraseHeight
		if let heightConstraint {
			if heightConstraint.constant != height { heightConstraint.constant = height }
		} else {
			let constraint = view.heightAnchor.constraint(equalToConstant: height)
			constraint.identifier = "TaosuKeyboardContentHeight"
			constraint.isActive = true
			heightConstraint = constraint
		}
	}

	override func viewWillAppear(_ animated: Bool) {
		super.viewWillAppear(animated)
		// The outgoing keyboard can still be behind our keys during the transition.
		// Keep UIInputView's own .keyboard material intact underneath this cover.
		contentView.backgroundColor = UIColor { traits in
			traits.userInterfaceStyle == .dark
				? UIColor(white: 0.14, alpha: 1)
				: UIColor(red: 224/255, green: 226/255, blue: 232/255, alpha: 1)
		}
		contentView.isOpaque = true
		updateHeight()
		feedback?.hapticsAvailable = hasFullAccess
		feedback?.refreshSoundSetting()
		refreshPeriodShortcutSetting()
		startSync()
		setNeedsUpdateOfScreenEdgesDeferringSystemGestures()
		disableEdgeGestureDelays()
	}

	override func viewDidAppear(_ animated: Bool) {
		super.viewDidAppear(animated)
		keyboardNameTimer?.invalidate()
		spaceButton.setTitle("桃酥", for: .normal)
		keyboardNameTimer = Timer.scheduledTimer(withTimeInterval: 1, repeats: false) { [weak self] _ in
			self?.spaceButton.setTitle("", for: .normal)
			self?.keyboardNameTimer = nil
		}
		view.setNeedsLayout()
		contentView.isOpaque = false
		contentView.backgroundColor = .clear
		setNeedsUpdateOfScreenEdgesDeferringSystemGestures()
		disableEdgeGestureDelays()
	}

	// Walk only the views above the keyboard so the keyboard's own long-press
	// and scrolling recognizers keep their normal touch cancellation behavior.
	func disableEdgeGestureDelays() {
		var visited = Set<ObjectIdentifier>()
		var current = view.superview
		while let target = current, visited.insert(ObjectIdentifier(target)).inserted {
			disableEdgeGestureDelays(in: target)
			if target === view.window { break }
			current = target.superview
		}
		if let window = view.window, visited.insert(ObjectIdentifier(window)).inserted {
			disableEdgeGestureDelays(in: window)
			if let root = window.rootViewController?.view, visited.insert(ObjectIdentifier(root)).inserted {
				disableEdgeGestureDelays(in: root)
			}
		}
	}

	private func disableEdgeGestureDelays(in target: UIView) {
		for gesture in target.gestureRecognizers ?? [] {
			if gesture is UIScreenEdgePanGestureRecognizer {
				gesture.isEnabled = false
			} else {
				gesture.delaysTouchesBegan = false
				gesture.delaysTouchesEnded = false
				gesture.cancelsTouchesInView = false
			}
		}
	}

	override func viewWillLayoutSubviews() {
		super.viewWillLayoutSubviews()
		updateHeight()
	}

	override func viewDidLayoutSubviews() {
		super.viewDidLayoutSubviews()
		let width = view.bounds.width
		let landscape = width > 600
		let margin: CGFloat = 6
		let gap: CGFloat = landscape ? 7 : 6
		let modern: Bool
		if #available(iOS 26.0, *) { modern = true } else { modern = false }
		let rowGap: CGFloat = landscape ? 7 : modern ? 11 : 10
		let candidateMargin: CGFloat = 3
		let header: CGFloat
		let phraseTop: CGFloat
		let candidateBottomGap: CGFloat
		if usesModernPhoneLayout {
			phraseTop = 8
			candidateBottomGap = 8
			header = 46 + phraseHeight
		} else {
			header = (landscape ? 32 : modern ? 36 : 46) + phraseHeight
			phraseTop = candidateMargin
			candidateBottomGap = candidateMargin
		}
		let bottomInset: CGFloat = 7
		let footer: CGFloat = showsGlobeKey ? (landscape ? 30 : 40) : 0
		// Use the allocated content area for keys; the requested height above
		// is independent of all temporary frames during keyboard switching.
		let keyHeight = max(1, (contentView.bounds.height - header - footer - bottomInset - rowGap * 3) / 4)
		let pitch = (width - margin * 2 + gap) / 10
		let keyWidth = pitch - gap

		func place(_ keys: [KeyboardKey], y: CGFloat, inset: CGFloat) {
			for (index, key) in keys.enumerated() {
				key.frame = CGRect(x: inset + CGFloat(index) * pitch, y: y, width: keyWidth, height: keyHeight)
			}
		}
		for (index, keys) in letterRows.enumerated() {
			let inset = index == 0 ? margin : index == 1 ? margin + pitch / 2 : margin + pitch * 1.5
			place(keys, y: header + CGFloat(index) * (keyHeight + rowGap), inset: inset)
		}
		for (index, keys) in symbolRows.enumerated() {
			// The last symbol row uses six wider punctuation keys, like the
			// system Wubi keyboard.
			let y = header + CGFloat(index) * (keyHeight + rowGap)
			if index < 2 { place(keys, y: y, inset: margin) }
			else {
				let start = margin + pitch * 1.4
				let available = width - start * 2
				let count = CGFloat(keys.count)
				let symbolWidth = (available - gap * (count - 1)) / count
				for (index, key) in keys.enumerated() {
					key.frame = CGRect(x: start + CGFloat(index) * (symbolWidth + gap), y: y, width: symbolWidth, height: keyHeight)
				}
			}
		}
		let thirdY = header + 2 * (keyHeight + rowGap)
		let functionWidth = pitch * 1.25 - gap
		symbolPageButton.frame = CGRect(x: margin, y: thirdY, width: functionWidth, height: keyHeight)
		deleteButton.frame = CGRect(x: width - margin - functionWidth, y: thirdY, width: functionWidth, height: keyHeight)
		let lastY = header + 3 * (keyHeight + rowGap)
		let smallWidth = pitch * 1.15 - gap
		let returnWidth = pitch * (englishButton.isHidden ? 2.4 : 1.6) - gap
		layoutButton.frame = CGRect(x: margin, y: lastY, width: returnWidth, height: keyHeight)
		returnButton.frame = CGRect(x: width - margin - returnWidth, y: lastY, width: returnWidth, height: keyHeight)
		emojiButton.frame = CGRect(x: layoutButton.frame.maxX + gap, y: lastY, width: smallWidth, height: keyHeight)
		let spaceX = emojiButton.frame.maxX + gap
		englishButton.frame = CGRect(x: returnButton.frame.minX - gap - smallWidth, y: lastY, width: smallWidth, height: keyHeight)
		let spaceEnd = englishButton.isHidden ? returnButton.frame.minX : englishButton.frame.minX
		spaceButton.frame = CGRect(x: spaceX, y: lastY, width: max(0, spaceEnd - gap - spaceX), height: keyHeight)
		globe.frame = CGRect(x: 18, y: lastY + keyHeight + 4, width: 42, height: max(0, footer - 4))
		globe.isHidden = !showsGlobeKey

		// Make adjacent keys actually abut and keep the visible key caps in
		// their original places with inset margins. This turns the gaps into
		// real button area, splitting each gap at the midpoint.
		let halfRowGap = rowGap / 2
		for key in letterRows.flatMap({ $0 }) + symbolRows.flatMap({ $0 }) {
			key.capInsets = .zero
		}
		for key in [symbolPageButton, deleteButton, layoutButton, emojiButton, spaceButton, englishButton, returnButton, savePhrase, globe] {
			key?.capInsets = .zero
		}
		func fillGaps(_ keys: [KeyboardKey], top: CGFloat, bottom: CGFloat) {
			let ordered = keys.sorted { $0.frame.minX < $1.frame.minX }
			let visuals = ordered.map(\.frame)
			for (index, key) in ordered.enumerated() {
				let visual = visuals[index]
				// Outer edge keys, including row 2's a and l, own the side
				// margins all the way to the screen edge like the system
				// keyboard, so those blank areas are not dead zones.
				let left = index > 0 ? max(0, (visual.minX - visuals[index - 1].maxX) / 2) : max(0, visual.minX)
				let right = index + 1 < ordered.count ? max(0, (visuals[index + 1].minX - visual.maxX) / 2) : max(0, width - visual.maxX)
				key.capInsets = UIEdgeInsets(top: top, left: left, bottom: bottom, right: right)
				key.frame = visual.inset(by: UIEdgeInsets(top: -top, left: -left, bottom: -bottom, right: -right))
			}
		}
		let activeRows = symbols ? symbolRows : letterRows
		for index in 0..<2 {
			let top: CGFloat = index == 0 ? 0 : halfRowGap
			fillGaps(activeRows[index], top: top, bottom: halfRowGap)
		}
		fillGaps([symbolPageButton] + activeRows[2] + [deleteButton], top: halfRowGap, bottom: halfRowGap)
		fillGaps([layoutButton, emojiButton, spaceButton] + (englishButton.isHidden ? [] : [englishButton]) + [returnButton], top: halfRowGap, bottom: 0)
		let spaceCap = spaceButton.bounds.inset(by: spaceButton.capInsets)
		spaceHint.frame = CGRect(x: spaceCap.maxX - 20, y: spaceCap.maxY - 18, width: 15, height: 15)

		savePhrase.frame = CGRect(x: width - margin - 56, y: phraseTop, width: 56, height: phraseHeight)
		if engine.view.unicode {
			phraseLabel.frame = CGRect(x: margin, y: phraseTop, width: max(0, width - margin * 2), height: phraseHeight)
		} else if engine.view.composing {
			phraseLabel.frame = CGRect(x: margin, y: phraseTop, width: max(0, savePhrase.frame.minX - margin * 2), height: phraseHeight)
		} else {
			phraseLabel.frame = CGRect(x: margin, y: phraseTop, width: max(0, width - margin * 2), height: phraseHeight)
		}
		let candidateTop = phraseTop + phraseHeight
		let candidateHeight = header - candidateBottomGap - candidateTop
		errorLabel.frame = CGRect(x: margin, y: candidateTop, width: width - margin * 2, height: candidateHeight)
		// Extend the collection view over the whole header so touches in the
		// blank margins above, below and beside the candidates also scroll.
		candidateBar.rowHeight = candidateHeight
		if let layout = candidateBar.collectionViewLayout as? UICollectionViewFlowLayout {
			let bottom = max(0, header - candidateTop - candidateHeight)
			layout.sectionInset = UIEdgeInsets(top: candidateTop, left: margin, bottom: bottom, right: margin)
			layout.invalidateLayout()
		}
		candidateBar.frame = CGRect(x: 0, y: 0, width: width, height: header)
		if emojiPanel != nil {
			emojiPanel.frame = contentView.bounds
		}
	}

	private func symbolValue(row: Int, index: Int) -> String {
		if englishMode && !extraSymbols {
			return Self.englishNumberPage[row][index]
		}
		let value = Self.symbolPages[extraSymbols ? 1 : 0][row][index]
		return englishMode ? Self.unicodeSymbolValue(for: value) : value
	}

	static func unicodeSymbolValue(for value: String) -> String {
		switch value {
		case "：": return ":"
		case "；": return ";"
		case "（": return "("
		case "）": return ")"
		case "¥": return "$"
		case "“", "”": return "\""
		case "。", "·", "…": return "."
		case "，": return ","
		case "、": return "/"
		case "？": return "?"
		case "！": return "!"
		case "【": return "["
		case "】": return "]"
		case "｛": return "{"
		case "｝": return "}"
		case "｜": return "|"
		case "～": return "~"
		case "《": return "<"
		case "》": return ">"
		case "—": return "-"
		default: return value
		}
	}

	private func perform(_ action: String, key: MobileEngine.Key = .other, text: String = "", index: Int? = nil) {
		view.accessibilityValue = "h=\(Int(view.bounds.height))"
		let wasUnicode = engine.view.unicode
		let wasPinyin = engine.view.pinyin
		let now = ProcessInfo.processInfo.systemUptime
		let isIdleSpace = action == "key" && key == .space && !wasUnicode && !wasPinyin
		let doubleSpace = isIdleSpace && periodShortcutEnabled
			&& lastSpaceTap > 0 && now - lastSpaceTap <= Self.periodShortcutInterval
			&& engine.view.total == 0 && engine.view.code.isEmpty && !engine.view.composing
			&& externalWords.isEmpty
		if !isIdleSpace { lastSpaceTap = 0 }
		let result: MobileView
		if action == "key", key == .space, !wasUnicode, !wasPinyin, engine.view.total == 0, let first = externalWords.first {
			result = engine.request("external", text: first)
		} else {
			result = engine.request(action, key: key, text: text, index: index)
		}
		if wasUnicode != result.unicode || wasPinyin != result.pinyin {
			symbols = false
			extraSymbols = false
			resetShift()
		}
		updatingText = true
		if result.error.isEmpty {
			composition.update(code: result.hostCode, commit: result.commit, proxy: textDocumentProxy)
		}
		if result.error.isEmpty && !result.handled && action == "key" {
			switch key {
			case .backspace:
				textDocumentProxy.deleteBackward()
				lastSpaceTap = 0
			case .space:
				if doubleSpace {
					textDocumentProxy.deleteBackward()
					textDocumentProxy.insertText(englishMode ? "." : "。")
					lastSpaceTap = 0
				} else {
					let previous = textDocumentProxy.documentContextBeforeInput?.last
					let canStartShortcut = previous.map { !$0.isWhitespace && !$0.isPunctuation } ?? false
					textDocumentProxy.insertText(" ")
					lastSpaceTap = isIdleSpace && periodShortcutEnabled && canStartShortcut ? now : 0
				}
				if englishMode && symbols && !wasUnicode && !wasPinyin {
					symbols = false
					extraSymbols = false
				}
			case .enter:
				textDocumentProxy.insertText("\n")
				lastSpaceTap = 0
			case .text:
				textDocumentProxy.insertText(text)
				lastSpaceTap = 0
			default:
				lastSpaceTap = 0
			}
		} else if !isIdleSpace || result.handled || !result.error.isEmpty {
			lastSpaceTap = 0
		}
		updatingText = false
		render()
		if result.saved {
			DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { [weak self] in
				guard let self, self.engine.view.saved else { return }
				self.engine.request("view")
				self.render()
			}
		}
	}

	private func resetUnicodeSearch() {
		unicodeTask?.cancel()
		unicodeTask = nil
		unicodeQuery = ""
		unicodeResults = []
		unicodeLoading = false
	}

	private func syncUnicodeSearch(_ query: String) {
		guard query != unicodeQuery else { return }
		unicodeTask?.cancel()
		unicodeTask = nil
		unicodeQuery = query
		unicodeResults = []
		let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
		unicodeLoading = !trimmed.isEmpty
		guard !trimmed.isEmpty else { return }
		unicodeTask = Task { [weak self] in
			do { try await Task.sleep(nanoseconds: 120_000_000) } catch { return }
			let results = await Task.detached(priority: .userInitiated) {
				MobileEngine.unicodeResults(query: query)
			}.value
			guard !Task.isCancelled, let self, self.engine.view.unicode, self.unicodeQuery == query else { return }
			self.unicodeResults = results
			self.unicodeLoading = false
			self.unicodeTask = nil
			self.render()
		}
	}

	// Only refresh on a new composition. UIKit also renders for unrelated text
	// notifications, which must not postpone or restart the three-second delay.
	private func scheduleLookup(_ code: String) {
		guard pendingCode != code else { return }
		lookupTask?.cancel()
		pendingCode = code
		externalWords = []
		guard (1...4).contains(code.utf8.count), !code.hasPrefix("z") else { return }
		lookupTask = Task { [weak self] in
			do { try await Task.sleep(nanoseconds: 3_000_000_000) } catch { return }
			guard let index = self?.externalIndex else { return }
			let words = await Task.detached(priority: .utility) {
				MobileEngine.externalWords(code: code, index: index)
			}.value
			guard !Task.isCancelled, let self, self.pendingCode == code, !words.isEmpty else { return }
			self.externalWords = words
			self.render()
		}
	}

	private func render() {
		let current = engine.view
		let unicodeMode = current.unicode
		let pinyinMode = current.pinyin
		if emojiMode {
			if unicodeMode || pinyinMode || current.composing {
				emojiMode = false
			} else {
				emojiPanel.setReturnMode(english: englishMode)
				emojiPanel.isHidden = false
				candidateBar.isHidden = true
				errorLabel.isHidden = true
				phraseLabel.isHidden = true
				savePhrase.isHidden = true
				for key in letterRows.flatMap({ $0 }) + symbolRows.flatMap({ $0 }) {
					key.isHidden = true
				}
				for key in [symbolPageButton, deleteButton, layoutButton, emojiButton, spaceButton, englishButton, returnButton, savePhrase, globe] {
					key?.isHidden = true
				}
				view.setNeedsLayout()
				return
			}
		}
		emojiPanel.isHidden = true
		for key in [symbolPageButton, deleteButton, layoutButton, emojiButton, spaceButton, englishButton, returnButton] {
			key?.isHidden = false
		}
		globe.isHidden = !showsGlobeKey
		if unicodeMode {
			syncUnicodeSearch(current.query)
		} else {
			resetUnicodeSearch()
		}
		let active = !current.code.isEmpty
		let editingPhrase = current.composing
		phraseLabel.isHidden = !(editingPhrase || unicodeMode || pinyinMode)
		phraseLabel.textAlignment = .left
		savePhrase.isHidden = !editingPhrase
		savePhrase.isEnabled = current.canSave
		returnButton.isEnabled = unicodeMode ? !unicodeResults.isEmpty : pinyinMode ? current.total > 0 : (!editingPhrase || current.canSave)
		for button in [layoutButton, symbolPageButton, emojiButton, englishButton] {
			button?.isEnabled = !editingPhrase && !pinyinMode
		}
		var message = current.error
		if pinyinMode {
			phraseLabel.lineBreakMode = .byClipping
			phraseLabel.text = "临时拼音：" + current.query
			if message.isEmpty {
				if current.query.isEmpty {
					message = "请输入单字拼音，ü 使用 v"
				} else if current.total == 0 {
					message = "没有匹配的汉字"
				}
			}
		} else if unicodeMode {
			let trimmed = current.query.trimmingCharacters(in: .whitespacesAndNewlines)
			phraseLabel.lineBreakMode = .byClipping
			phraseLabel.text = "搜索 Unicode 字符：" + current.query
			if message.isEmpty {
				if trimmed.isEmpty {
					message = "输入名称或码位"
				} else if trimmed == "+" || trimmed.uppercased() == "U+" || trimmed.lowercased() == "u+" {
					message = "输入十六进制码位"
				} else if unicodeLoading {
					message = "正在搜索…"
				} else if unicodeResults.isEmpty {
					message = "没有匹配的字符"
				}
			}
		} else {
			phraseLabel.lineBreakMode = .byTruncatingTail
			var phraseText = "造词：" + current.phrase
			if active {
				phraseText += current.phrase.isEmpty ? current.code : "  " + current.code
			}
			phraseLabel.text = phraseText
			if message.isEmpty {
				if current.saved {
					message = "已添加"
				} else if current.composing && !active && current.phrase.count >= 2 {
					message = current.phraseCode.isEmpty ? "无法生成五笔编码" : "五笔：" + current.phraseCode
				} else if !current.composing && current.code == "z" {
					message = "z"
				}
			}
		}
		errorLabel.text = message
		errorLabel.isHidden = message.isEmpty
		candidateBar.isHidden = !message.isEmpty
		scheduleLookup(unicodeMode || pinyinMode || editingPhrase || symbols || !current.error.isEmpty ? "" : current.code)
		if unicodeMode {
			candidateBar.update(words: unicodeResults.map(\.text), external: [], code: "u:" + current.query,
				details: unicodeResults.map { $0.codePoints.joined(separator: " ") },
				labels: unicodeResults.map { "\($0.text)，\($0.name)，\($0.codePoints.joined(separator: " "))" })
		} else if pinyinMode {
			let words = current.candidates ?? []
			let details = current.details ?? []
			candidateBar.update(words: words, external: [], code: "zp:" + current.query, details: details,
				labels: words.enumerated().map { index, word in
					let hint = details.indices.contains(index) ? details[index] : ""
					return word + "，五笔：" + (hint.isEmpty ? "无编码" : hint)
				})
		} else {
			candidateBar.update(words: current.candidates ?? [], external: externalWords, code: current.code)
		}
		let letterValues = ["qwertyuiop", "asdfghjkl", "zxcvbnm"]
		for (rowIndex, row) in letterRows.enumerated() {
			let letters = Array(letterValues[rowIndex])
			for (index, key) in row.enumerated() {
				key.isHidden = symbols
				let title = String(letters[index])
				key.setTitle(shift == .off ? title : title.uppercased(), for: .normal)
			}
		}
		for (rowIndex, row) in symbolRows.enumerated() {
			for (index, key) in row.enumerated() {
				key.isHidden = !symbols
				let value = symbolValue(row: rowIndex, index: index)
				key.setTitle(unicodeMode ? Self.unicodeSymbolValue(for: value) : value, for: .normal)
				// Match the system Wubi accessibility naming for special keys.
				if value == "&" { key.accessibilityIdentifier = "“与”符号" }
				else if value == "^_^" { key.accessibilityIdentifier = "颜文字" }
				else { key.accessibilityIdentifier = nil }
			}
		}
		layoutButton.setTitle(symbols ? (unicodeMode ? "字母" : englishMode ? "英语" : "五笔") : "123", for: .normal)
		emojiButton.icon("face.smiling", label: "表情符号")
		emojiButton.accessibilityIdentifier = "taosu-emoji"
		if symbols {
			let title = extraSymbols ? "123" : "#+="
			symbolPageButton.setImage(nil, for: .normal)
			symbolPageButton.setTitle(title, for: .normal)
			symbolPageButton.accessibilityLabel = title
			symbolPageButton.accessibilityValue = nil
			symbolPageButton.isSelected = false
		} else {
			let active = shift != .off
			symbolPageButton.icon(active ? "shift.fill" : "shift", label: "大写")
			symbolPageButton.accessibilityValue = shift == .locked ? "已锁定" : active ? "单次" : nil
			symbolPageButton.isSelected = shift == .locked
		}
		englishButton.isEnabled = !editingPhrase && !pinyinMode && !unicodeMode
		englishButton.setTitle(englishMode ? "五" : "英", for: .normal)
		englishButton.isHidden = symbols || unicodeMode || pinyinMode || editingPhrase
		spaceHint.isHidden = unicodeMode
		spaceHint.text = pinyinMode ? "拼" : englishMode ? "英" : "五"

		let titles: [UIReturnKeyType: String] = [.go: "前往", .search: "搜索", .send: "发送", .done: "完成", .next: "下一项", .join: "加入"]
		let returnTitle = active ? "原码" : titles[textDocumentProxy.returnKeyType ?? .default] ?? "换行"
		if current.composing {
			returnButton.setImage(nil, for: .normal)
			returnButton.setTitle("保存", for: .normal)
			returnButton.accessibilityLabel = "保存"
		} else if unicodeMode || pinyinMode {
			returnButton.setImage(nil, for: .normal)
			returnButton.setTitle("确认", for: .normal)
			returnButton.accessibilityLabel = "确认"
		} else if active || textDocumentProxy.returnKeyType == nil || textDocumentProxy.returnKeyType == .default {
			returnButton.icon("return", label: returnTitle)
		} else {
			returnButton.setImage(nil, for: .normal)
			returnButton.setTitle(returnTitle, for: .normal)
			returnButton.accessibilityLabel = returnTitle
		}
		view.setNeedsLayout()
	}

	@objc private func repeatDelete(_ gesture: UILongPressGestureRecognizer) {
		switch gesture.state {
		case .began:
			beginRepeatingDelete()
		case .ended, .cancelled, .failed:
			endRepeatingDelete()
		default:
			break
		}
	}
	// The long-press recognizer cancels the button's touch tracking when it
	// begins, so keep the pressed appearance explicitly until the finger lifts.
	func beginRepeatingDelete() {
		stopDeleting()
		deleteButton.isLongPressed = true
		perform("key", key: .backspace)
		deleteTimer = Timer.scheduledTimer(withTimeInterval: 0.12, repeats: true) { [weak self] _ in
			self?.feedback?.keyDown(.delete)
			self?.perform("key", key: .backspace)
		}
	}
	func endRepeatingDelete() {
		deleteButton.isLongPressed = false
		stopDeleting()
	}
	private func stopDeleting() { deleteTimer?.invalidate(); deleteTimer = nil }

	override func textWillChange(_ textInput: UITextInput?) {
		super.textWillChange(textInput)
		// Our own repeating backspace reports text changes too; ignore them so
		// the delete timer keeps running until the finger lifts. The same applies
		// to caret updates during a cursor drag.
		guard !updatingText, !cursorTracking else { return }
		stopDeleting()
		hideTonePopup()
		resetShift()
		composition.finish(proxy: textDocumentProxy)
		_ = engine.request("discard")
		if isViewLoaded { render() }
	}
	override func textDidChange(_ textInput: UITextInput?) {
		super.textDidChange(textInput)
		guard !updatingText, !cursorTracking else { return }
		if isViewLoaded { render() }
	}
	override func viewWillDisappear(_ animated: Bool) {
		super.viewWillDisappear(animated)
		keyboardNameTimer?.invalidate()
		keyboardNameTimer = nil
		spaceButton.setTitle("", for: .normal)
		TaosuSync(nil, nil)
		deleteButton?.isLongPressed = false
		stopDeleting()
		endCursorTracking()
		hideTonePopup()
		resetShift()
		emojiMode = false
		composition.finish(proxy: textDocumentProxy)
		_ = engine.request("discard")
		render()
	}

	private func startSync() {
		TaosuSync(nil, nil)
		// Offline keyboards can read the shared index without accessing sync credentials.
		guard hasFullAccess else { return }
		do {
			let store = try SyncStore.shared()
			guard let config = try store.read(SyncStore.settings, as: SyncSettings.self),
				config.enabled, config.endpoint != nil else { return }
			let last = try store.read(SyncStore.receipt, as: SyncReceipt.self)
			let changed = last?.revision != config.revision
			let request = KeyboardSyncRequest(server: config.server, token: config.token,
				revision: config.revision, reset: config.reset,
				force: changed || last?.success == nil || last?.message == "请允许桃酥键盘完全访问")
			let data = try JSONEncoder().encode(request)
			if changed { SyncStore.report(config.revision, "正在同步") }
			let error = TaosuSync(String(decoding: data, as: UTF8.self)) { value, success in
				guard let value, let id = UUID(uuidString: String(cString: value)) else { return }
				SyncStore.report(id, success == 1 ? "同步成功" : "同步失败，稍后重试", success: success == 1)
			}
			if let error {
				defer { TaosuFree(error) }
				SyncStore.report(config.revision, String(cString: error))
			}
		} catch {
			errorLabel.text = "无法读取同步设置，请在桃酥 App 中检查"
			errorLabel.isHidden = false
		}
	}
}

// Emoji palette inside the keyboard: each category is a vertical grid and
// swiping horizontally switches between categories. Selecting an emoji
// commits it and keeps the palette open; the bottom-left key returns to Wubi.
private final class EmojiKeyboardView: UIView, UIScrollViewDelegate, UICollectionViewDataSource, UICollectionViewDelegate {
	private struct Group {
		let title: String
		let icon: String
		let emojis: [String]
	}

	private final class GridCell: UICollectionViewCell {
		let label = UILabel()

		override init(frame: CGRect) {
			super.init(frame: frame)
			contentView.layer.cornerRadius = 8
			contentView.layer.cornerCurve = .continuous
			contentView.backgroundColor = UIColor(white: 1, alpha: 1.0 / 255.0)
			label.textAlignment = .center
			label.font = .systemFont(ofSize: 30)
			label.adjustsFontSizeToFitWidth = true
			label.minimumScaleFactor = 0.7
			contentView.addSubview(label)
		}

		required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

		override func layoutSubviews() {
			super.layoutSubviews()
			label.frame = contentView.bounds.insetBy(dx: 2, dy: 2)
		}

		override var isHighlighted: Bool {
			didSet {
				contentView.backgroundColor = isHighlighted
					? UIColor.label.withAlphaComponent(0.12)
					: UIColor(white: 1, alpha: 1.0 / 255.0)
			}
		}

		func configure(_ emoji: String, group: Int, index: Int) {
			label.text = emoji
			isAccessibilityElement = true
			accessibilityLabel = emoji
			accessibilityIdentifier = "taosu-emoji-\(group)-\(index)"
			accessibilityTraits = .button
		}
	}

	private final class GroupGridLayout: UICollectionViewLayout {
		var columns = 8
		var rowHeight: CGFloat = 44
		var itemCount = 0

		override var collectionViewContentSize: CGSize {
			guard let collectionView else { return .zero }
			let count = max(1, columns)
			let rows = itemCount == 0 ? 0 : Int(ceil(Double(itemCount) / Double(count)))
			return CGSize(width: collectionView.bounds.width, height: CGFloat(rows) * rowHeight)
		}

		private func attributes(for item: Int) -> UICollectionViewLayoutAttributes? {
			guard let collectionView, item >= 0, item < itemCount else { return nil }
			let width = collectionView.bounds.width
			guard width > 0, rowHeight > 0 else { return nil }
			let count = max(1, columns)
			let cellWidth = width / CGFloat(count)
			let column = item % count
			let row = item / count
			let attributes = UICollectionViewLayoutAttributes(forCellWith: IndexPath(item: item, section: 0))
			attributes.frame = CGRect(x: CGFloat(column) * cellWidth, y: CGFloat(row) * rowHeight,
				width: cellWidth, height: rowHeight)
			return attributes
		}

		override func layoutAttributesForElements(in rect: CGRect) -> [UICollectionViewLayoutAttributes]? {
			guard let collectionView, collectionView.bounds.width > 0, itemCount > 0, rowHeight > 0 else { return [] }
			let count = max(1, columns)
			let totalRows = Int(ceil(Double(itemCount) / Double(count)))
			let firstRow = max(0, Int(floor(rect.minY / rowHeight)))
			let lastRow = min(totalRows - 1, Int(floor(max(rect.minY, rect.maxY - 0.001) / rowHeight)))
			guard firstRow <= lastRow else { return [] }
			var result: [UICollectionViewLayoutAttributes] = []
			for row in firstRow...lastRow {
				let start = row * count
				let end = min(itemCount, start + count)
				for item in start..<end {
					if let itemAttributes = attributes(for: item) { result.append(itemAttributes) }
				}
			}
			return result
		}

		override func layoutAttributesForItem(at indexPath: IndexPath) -> UICollectionViewLayoutAttributes? {
			attributes(for: indexPath.item)
		}
	}

	var onReturn: (() -> Void)?
	var onSelect: ((String) -> Void)?
	var onDelete: (() -> Void)?
	var onFeedback: ((KeyboardFeedback.Sound) -> Void)?

	private static let emojiFont = CTFontCreateWithName("AppleColorEmoji" as CFString, 30, nil)

	private static func isRenderable(_ emoji: String) -> Bool {
		guard let scalar = emoji.unicodeScalars.first else { return false }
		// ASCII keycap bases fall back to the system text font.
		if scalar.value < 0x2000 { return true }
		var characters = Array(String(scalar).utf16)
		var glyphs = [CGGlyph](repeating: 0, count: characters.count)
		return CTFontGetGlyphsForCharacters(emojiFont, &characters, &glyphs, characters.count)
	}

	private let groupsScrollView = UIScrollView()
	private var horizontalStartGroup = 0
	private var horizontalStartOffset: CGFloat = 0
	private var grids: [UICollectionView] = []
	private var gridLayouts: [GroupGridLayout] = []
	private var returnKey: KeyboardKey!
	private var deleteKey: KeyboardKey!
	private var categoryKeys: [KeyboardKey] = []
	private var groups: [Group] = []
	private var selectedGroup = 0
	private var layoutColumns = 0
	private var layoutRowHeight: CGFloat = 0
	private var loaded = false

	override init(frame: CGRect) {
		super.init(frame: frame)
		// Touch routing in the keyboard host only follows rendered pixels; a
		// 1/255 alpha keeps blank grid areas swipeable without being visible.
		backgroundColor = UIColor(white: 1, alpha: 1.0 / 255.0)
		accessibilityIdentifier = "taosu-emoji-panel"
		groupsScrollView.backgroundColor = UIColor(white: 1, alpha: 1.0 / 255.0)
		groupsScrollView.showsHorizontalScrollIndicator = false
		groupsScrollView.showsVerticalScrollIndicator = false
		groupsScrollView.isPagingEnabled = true
		groupsScrollView.decelerationRate = .fast
		groupsScrollView.contentInsetAdjustmentBehavior = .never
		groupsScrollView.delaysContentTouches = false
		groupsScrollView.delegate = self
		groupsScrollView.accessibilityIdentifier = "taosu-emoji-groups"
		if #available(iOS 26.0, *) {
			groupsScrollView.topEdgeEffect.isHidden = true
			groupsScrollView.bottomEdgeEffect.isHidden = true
			groupsScrollView.leftEdgeEffect.isHidden = true
			groupsScrollView.rightEdgeEffect.isHidden = true
		}
		addSubview(groupsScrollView)
		returnKey = KeyboardKey("五笔", style: .plain, size: 17) { [weak self] in self?.onReturn?() }
		returnKey.onTouchDown = { [weak self] in self?.onFeedback?(.modifier) }
		returnKey.accessibilityLabel = "返回五笔"
		returnKey.accessibilityIdentifier = "taosu-emoji-return"
		addSubview(returnKey)
		deleteKey = KeyboardKey("", style: .plain) { [weak self] in self?.onDelete?() }
		deleteKey.onTouchDown = { [weak self] in self?.onFeedback?(.delete) }
		deleteKey.icon("delete.left", label: "退格")
		deleteKey.accessibilityIdentifier = "taosu-emoji-delete"
		addSubview(deleteKey)
	}

	required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

	func setReturnMode(english: Bool) {
		returnKey.setTitle(english ? "英语" : "五笔", for: .normal)
		returnKey.accessibilityLabel = english ? "返回英文" : "返回五笔"
	}

	func loadIfNeeded() {
		guard !loaded else { return }
		loaded = true
		let metadata: [String: (title: String, icon: String)] = [
			"Smileys & Emotion": ("笑脸", "😀"),
			"People & Body": ("人物", "👋"),
			"Animals & Nature": ("动物", "🐻"),
			"Food & Drink": ("食物", "🍎"),
			"Travel & Places": ("旅行", "✈️"),
			"Activities": ("活动", "⚽️"),
			"Objects": ("物品", "💡"),
			"Symbols": ("符号", "❤️"),
			"Flags": ("旗帜", "🏁")
		]
		for group in MobileEngine.emojiGroups() where !group.emojis.isEmpty {
			let emojis = group.emojis.filter(Self.isRenderable)
			guard !emojis.isEmpty else { continue }
			let info = metadata[group.name] ?? (group.name, "•")
			groups.append(Group(title: info.title, icon: info.icon, emojis: emojis))
		}
		for (index, group) in groups.enumerated() {
			let key = KeyboardKey(group.icon, style: .plain, size: 20) { [weak self] in
				self?.jump(toGroup: index)
			}
			key.onTouchDown = { [weak self] in self?.onFeedback?(.modifier) }
			key.accessibilityLabel = group.title
			key.accessibilityIdentifier = "taosu-emoji-category-\(index)"
			categoryKeys.append(key)
			addSubview(key)

			let layout = GroupGridLayout()
			layout.itemCount = group.emojis.count
			let grid = UICollectionView(frame: .zero, collectionViewLayout: layout)
			grid.tag = index
			grid.dataSource = self
			grid.delegate = self
			grid.register(GridCell.self, forCellWithReuseIdentifier: "emoji")
			grid.backgroundColor = UIColor(white: 1, alpha: 1.0 / 255.0)
			grid.showsVerticalScrollIndicator = false
			grid.showsHorizontalScrollIndicator = false
			grid.contentInsetAdjustmentBehavior = .never
			grid.delaysContentTouches = false
			grid.accessibilityIdentifier = "taosu-emoji-grid-\(index)"
			if #available(iOS 26.0, *) {
				grid.topEdgeEffect.isHidden = true
				grid.bottomEdgeEffect.isHidden = true
				grid.leftEdgeEffect.isHidden = true
				grid.rightEdgeEffect.isHidden = true
			}
			gridLayouts.append(layout)
			grids.append(grid)
			groupsScrollView.addSubview(grid)
		}
		updateCategorySelection()
		updateGroupIndicator()
		setNeedsLayout()
	}

	override func layoutSubviews() {
		super.layoutSubviews()
		guard bounds.width > 0, bounds.height > 0 else { return }
		let barHeight = min(46, max(34, bounds.height * 0.2))
		let gridHeight = max(1, bounds.height - barHeight)
		let gridFrame = CGRect(x: 0, y: 0, width: bounds.width, height: gridHeight)
		if groupsScrollView.frame != gridFrame { groupsScrollView.frame = gridFrame }
		layoutBar(y: gridHeight, height: barHeight)
		guard loaded, !groups.isEmpty else { return }
		let columns = bounds.width > 600 ? 12 : 8
		let rows = max(2, Int((gridHeight - 4) / 44))
		let rowHeight = gridHeight / CGFloat(rows)
		let contentWidth = CGFloat(groups.count) * bounds.width
		let contentSize = CGSize(width: contentWidth, height: gridHeight)
		if groupsScrollView.contentSize != contentSize {
			groupsScrollView.contentSize = contentSize
		}
		for (index, grid) in grids.enumerated() {
			let frame = CGRect(x: CGFloat(index) * bounds.width, y: 0, width: bounds.width, height: gridHeight)
			if grid.frame != frame { grid.frame = frame }
		}
		if columns != layoutColumns || abs(rowHeight - layoutRowHeight) > 0.1 {
			layoutColumns = columns
			layoutRowHeight = rowHeight
			for layout in gridLayouts {
				layout.columns = columns
				layout.rowHeight = rowHeight
				layout.invalidateLayout()
			}
		}
		let targetX = CGFloat(selectedGroup) * bounds.width
		if !groupsScrollView.isDragging && !groupsScrollView.isDecelerating && !groupsScrollView.isTracking
			&& abs(groupsScrollView.contentOffset.x - targetX) > 0.5 {
			groupsScrollView.setContentOffset(CGPoint(x: targetX, y: 0), animated: false)
		}
	}

	private func layoutBar(y: CGFloat, height: CGFloat) {
		let margin: CGFloat = 4
		let returnWidth = min(64, max(48, bounds.width * 0.14))
		let deleteWidth = min(52, max(40, bounds.width * 0.11))
		returnKey.frame = CGRect(x: margin, y: y, width: returnWidth, height: height)
		deleteKey.frame = CGRect(x: bounds.width - margin - deleteWidth, y: y, width: deleteWidth, height: height)
		let start = returnKey.frame.maxX + 1
		let end = deleteKey.frame.minX - 1
		let count = categoryKeys.count
		guard count > 0, end > start else { return }
		let width = (end - start) / CGFloat(count)
		for (index, key) in categoryKeys.enumerated() {
			key.frame = CGRect(x: start + CGFloat(index) * width, y: y, width: width, height: height)
		}
	}

	private func jump(toGroup index: Int, animated: Bool = false) {
		guard groups.indices.contains(index), groupsScrollView.bounds.width > 0 else { return }
		selectedGroup = index
		updateCategorySelection()
		updateGroupIndicator()
		groupsScrollView.setContentOffset(CGPoint(x: CGFloat(index) * groupsScrollView.bounds.width, y: 0), animated: animated)
	}

	func scrollViewWillBeginDragging(_ scrollView: UIScrollView) {
		guard scrollView === groupsScrollView else { return }
		horizontalStartGroup = selectedGroup
		horizontalStartOffset = scrollView.contentOffset.x
	}

	func scrollViewWillEndDragging(_ scrollView: UIScrollView, withVelocity velocity: CGPoint, targetContentOffset: UnsafeMutablePointer<CGPoint>) {
		guard scrollView === groupsScrollView, scrollView.bounds.width > 0, !groups.isEmpty else { return }
		let width = scrollView.bounds.width
		let delta = scrollView.contentOffset.x - horizontalStartOffset
		let predicted = targetContentOffset.pointee.x - horizontalStartOffset
		let direction: Int
		if abs(delta) > 20 {
			direction = delta > 0 ? 1 : -1
		} else if abs(velocity.x) > 100 {
			direction = predicted >= 0 && predicted != 0 ? (predicted > 0 ? 1 : -1) : (delta >= 0 ? 1 : -1)
		} else {
			direction = 0
		}
		let targetGroup = min(groups.count - 1, max(0, horizontalStartGroup + direction))
		targetContentOffset.pointee = CGPoint(x: CGFloat(targetGroup) * width, y: 0)
	}

	func scrollViewDidScroll(_ scrollView: UIScrollView) {
		guard scrollView === groupsScrollView, scrollView.bounds.width > 0, !groups.isEmpty else { return }
		let group = min(groups.count - 1,
			max(0, Int((scrollView.contentOffset.x + scrollView.bounds.width / 2) / scrollView.bounds.width)))
		if group != selectedGroup {
			selectedGroup = group
			updateCategorySelection()
			updateGroupIndicator()
		}
	}

	private func updateGroupIndicator() {
		if groups.indices.contains(selectedGroup) {
			accessibilityValue = groups[selectedGroup].title
		}
	}

	private func updateCategorySelection() {
		for (index, key) in categoryKeys.enumerated() {
			key.isSelected = index == selectedGroup
		}
	}

	func collectionView(_ collectionView: UICollectionView, numberOfItemsInSection section: Int) -> Int {
		guard groups.indices.contains(collectionView.tag) else { return 0 }
		return groups[collectionView.tag].emojis.count
	}

	func collectionView(_ collectionView: UICollectionView, cellForItemAt indexPath: IndexPath) -> UICollectionViewCell {
		let cell = collectionView.dequeueReusableCell(withReuseIdentifier: "emoji", for: indexPath) as! GridCell
		let group = collectionView.tag
		let emoji = groups[group].emojis[indexPath.item]
		cell.configure(emoji, group: group, index: indexPath.item)
		return cell
	}

	func collectionView(_ collectionView: UICollectionView, didSelectItemAt indexPath: IndexPath) {
		let groupIndex = collectionView.tag
		guard groups.indices.contains(groupIndex),
			groups[groupIndex].emojis.indices.contains(indexPath.item) else { return }
		onFeedback?(.input)
		onSelect?(groups[groupIndex].emojis[indexPath.item])
	}

}

private struct KeyboardSyncRequest: Encodable {
	let server: String
	let token: String
	let revision: UUID
	let reset: String?
	let force: Bool
}
