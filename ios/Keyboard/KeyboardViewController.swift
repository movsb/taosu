import AudioToolbox
import UIKit

// The keyboard root view must itself adopt UIInputViewAudioFeedback, so the
// system click follows the Keyboard Feedback sound setting and silent mode.
private final class KeyboardInputView: UIInputView, UIInputViewAudioFeedback {
	var enableInputClicksWhenVisible: Bool { true }
}

private final class KeyboardFeedback {
	enum Sound {
		case input, delete, modifier

		var systemSoundID: SystemSoundID? {
			switch self {
			case .input: return nil
			case .delete: return 1155
			case .modifier: return 1156
			}
		}
	}

	private let haptic = UIImpactFeedbackGenerator(style: .rigid)
	var hapticsAvailable: Bool {
		didSet { if hapticsAvailable { haptic.prepare() } }
	}
	private var soundEnabled = true

	init(hapticsAvailable: Bool) {
		self.hapticsAvailable = hapticsAvailable
		if hapticsAvailable { haptic.prepare() }
		refreshSoundSetting()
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
		if let id = sound.systemSoundID {
			if soundEnabled { AudioServicesPlaySystemSound(id) }
		} else {
			UIDevice.current.playInputClick()
		}
		if hapticsAvailable {
			// System keyboard haptics are a short, crisp tap; .rigid is closer
			// than the softer, longer .light waveform.
			haptic.impactOccurred(intensity: 0.55)
			haptic.prepare()
		}
	}
}

// Rounded, flat key caps matching the current system keyboard.
private final class KeyboardKey: UIButton {
	enum Style { case letter, function, plain }
	let style: Style
	var sound: KeyboardFeedback.Sound = .input
	var onTouchDown: (() -> Void)?

	init(_ title: String, style: Style = .letter, size: CGFloat = 25, action: @escaping () -> Void) {
		self.style = style
		super.init(frame: .zero)
		setTitle(title, for: .normal)
		titleLabel?.font = .systemFont(ofSize: size)
		titleLabel?.adjustsFontSizeToFitWidth = true
		titleLabel?.minimumScaleFactor = 0.65
		layer.cornerRadius = 10
		layer.cornerCurve = .continuous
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

	func icon(_ name: String, label: String) {
		setTitle(nil, for: .normal)
		setImage(UIImage(systemName: name, withConfiguration: UIImage.SymbolConfiguration(pointSize: 22, weight: .regular)), for: .normal)
		accessibilityLabel = label
	}

	override func traitCollectionDidChange(_ previousTraitCollection: UITraitCollection?) {
		super.traitCollectionDidChange(previousTraitCollection)
		refreshAppearance()
	}

	private func refreshAppearance() {
		let dark = traitCollection.userInterfaceStyle == .dark
		let foreground: UIColor = dark ? .white : .black
		tintColor = foreground
		setTitleColor(foreground, for: .normal)
		setTitleColor(foreground.withAlphaComponent(0.25), for: .disabled)
		imageView?.alpha = isEnabled ? 1 : 0.25
		layer.shadowOpacity = 0
		if style == .plain {
			backgroundColor = isHighlighted ? foreground.withAlphaComponent(0.12)
				: isSelected ? (dark ? foreground.withAlphaComponent(0.18) : UIColor(white: 1, alpha: 0.7)) : .clear
		} else {
			// System key caps are a translucent tint over the keyboard material,
			// not opaque fills, so the host backdrop remains visible through them.
			backgroundColor = isHighlighted
				? (dark ? UIColor(white: 1, alpha: 0.32) : UIColor(white: 0, alpha: 0.2))
				: (dark ? UIColor(white: 1, alpha: 0.15) : UIColor(white: 1, alpha: 0.8))
		}
	}
}

// Keep the host's marked range in sync with the engine's composition. A single
// engine action may commit a word and begin the next code at the same time.
final class KeyboardComposition {
	private var hasMarkedText = false

	func update(code: String, commit: String, proxy: UITextDocumentProxy) {
		if !commit.isEmpty {
			if hasMarkedText {
				// Some hosts (e.g. Flutter text fields) do not replace the marked
				// range when insertText is called directly, and unmarkText after
				// marking the commit can drop the first commit. Clear the preedit,
				// then insert the committed text explicitly.
				proxy.setMarkedText("", selectedRange: NSRange(location: 0, length: 0))
				proxy.unmarkText()
				hasMarkedText = false
			}
			proxy.insertText(commit)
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
	private var first = false

	override init(frame: CGRect) {
		super.init(frame: frame)
		label.font = .systemFont(ofSize: 20)
		label.textAlignment = .center
		contentView.addSubview(label)
		contentView.layer.cornerRadius = 10
		contentView.layer.cornerCurve = .continuous
	}
	required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
	override func layoutSubviews() {
		super.layoutSubviews()
		label.frame = contentView.bounds.insetBy(dx: 10, dy: 0)
	}
	override var isHighlighted: Bool { didSet { refreshAppearance() } }
	override func traitCollectionDidChange(_ previousTraitCollection: UITraitCollection?) {
		super.traitCollectionDidChange(previousTraitCollection)
		refreshAppearance()
	}
	func configure(text: String, index: Int, external: Bool) {
		label.textColor = external ? .systemBlue : .label
		label.text = text
		first = index == 0
		isAccessibilityElement = true
		accessibilityLabel = external ? "外部词，" + text : text
		accessibilityTraits = .button
		accessibilityIdentifier = "taosu-candidate-\(index)"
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
	private var localCount = 0
	private var code = ""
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
		backgroundColor = .clear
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
	func update(words: [String], external: [String], code: String) {
		let all = words + external
		guard all != self.words || code != self.code || localCount != words.count else { return }
		let appendOnly = self.code == code && words == self.words && !external.isEmpty
		localCount = words.count
		self.code = code
		self.words = all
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
		cell.configure(text: words[indexPath.item], index: indexPath.item, external: indexPath.item >= localCount)
		return cell
	}
	func collectionView(_ collectionView: UICollectionView, layout collectionViewLayout: UICollectionViewLayout, sizeForItemAt indexPath: IndexPath) -> CGSize {
		let width = (words[indexPath.item] as NSString).size(withAttributes: [.font: UIFont.systemFont(ofSize: 20)]).width
		return CGSize(width: max(36, ceil(width) + 20), height: max(1, bounds.height))
	}
	func collectionView(_ collectionView: UICollectionView, didSelectItemAt indexPath: IndexPath) {
		select?(indexPath.item)
	}
}

class KeyboardViewController: UIInputViewController {
	private let engine = MobileEngine()
	private let composition = KeyboardComposition()
	private var feedback: KeyboardFeedback?
	private let contentView = UIView()
	private let errorLabel = UILabel()
	private let phraseLabel = UILabel()
	private var cancelPhrase: KeyboardKey!
	private var savePhrase: KeyboardKey!
	private var phraseHeight: CGFloat { engine.view.composing ? 40 : 0 }
	private let candidateBar = CandidateStrip()
	private let externalButton = UIButton(type: .system)
	var externalIndex: URL? { SharedDictionary.index }
	private var externalWords: [String] = []
	private var pendingCode = ""
	private var lookupTask: Task<Void, Never>?
	private let spaceHint = UILabel()
	private var letterRows: [[KeyboardKey]] = []
	private var symbolRows: [[KeyboardKey]] = []
	private var globe: KeyboardKey!
	private var layoutButton: KeyboardKey!
	private var commaButton: KeyboardKey!
	private var symbolPageButton: KeyboardKey!
	private var deleteButton: KeyboardKey!
	private var spaceButton: KeyboardKey!
	private var returnButton: KeyboardKey!
	private var symbols = false
	private var extraSymbols = false
	private var deleteTimer: Timer?
	private var heightConstraint: NSLayoutConstraint?
	private static var lastDocumentIdentifier: UUID?
	private var compensated = false
	private var resolvedMode = false
	private var appeared = false
	private var measuredHeight: [Int] = []
	private var updatingText = false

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
		view.frame.size = CGSize(width: width, height: Self.totalHeight(width: width, showsGlobe: showsGlobeKey, compensated: compensated))
		updateHeight()
	}

	override func viewDidLoad() {
		super.viewDidLoad()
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
			let offset = index - self.engine.view.total
			if offset < 0 {
				self.perform("select-candidate", text: String(index))
			} else if self.externalWords.indices.contains(offset) {
				self.perform("external", text: self.externalWords[offset])
			}
		}
		contentView.addSubview(candidateBar)
		externalButton.setTitle("外词", for: .normal)
		externalButton.titleLabel?.font = .systemFont(ofSize: 14, weight: .medium)
		externalButton.accessibilityLabel = "跳到外部候选"
		externalButton.addAction(UIAction { [weak self] _ in self?.candidateBar.showExternal() }, for: .touchUpInside)
		contentView.addSubview(externalButton)
		errorLabel.font = .systemFont(ofSize: 13)
		errorLabel.textColor = .secondaryLabel
		errorLabel.isHidden = true
		contentView.addSubview(errorLabel)
		phraseLabel.font = .systemFont(ofSize: 17)
		phraseLabel.lineBreakMode = .byTruncatingHead
		contentView.addSubview(phraseLabel)
		cancelPhrase = addKey("取消", style: .plain, size: 16) { [weak self] in self?.perform("discard") }
		savePhrase = addKey("保存", style: .plain, size: 16) { [weak self] in self?.perform("save") }

		for letters in ["qwertyuiop", "asdfghjkl", "zxcvbnm"] {
			letterRows.append(letters.map { character in
				let value = String(character)
				return addKey(value) { [weak self] in
					guard let self else { return }
					self.perform("key", key: .text, text: value)
				}
			})
		}
		for letters in ["1234567890", "-/:;()¥&@\"", "。，？！、"] {
			symbolRows.append(letters.map { character in
				let value = String(character)
				return addKey(value) { [weak self] in
					guard let self else { return }
					let value = self.symbolValue(for: value)
					// Like the system Wubi keyboard, symbols return to letters but digits stay.
					if !value.allSatisfy({ $0.isNumber }) {
						self.symbols = false
						self.extraSymbols = false
					}
					self.perform("literal", text: value)
				}
			})
		}
		globe = addKey("", style: .plain) {}
		globe.sound = .modifier
		globe.icon("globe", label: "切换系统键盘")
		globe.addTarget(self, action: #selector(handleInputModeList(from:with:)), for: .allTouchEvents)
		layoutButton = addKey("123", style: .function, size: 16) { [weak self] in
			guard let self else { return }
			self.symbols.toggle()
			self.extraSymbols = false
			self.render()
		}
		layoutButton.sound = .modifier
		commaButton = addKey("，", size: 20) { [weak self] in
			guard let self else { return }
			if self.symbols {
				self.symbols = false
				self.extraSymbols = false
			}
			self.perform("literal", text: "，")
		}
		symbolPageButton = addKey("#+=", style: .function, size: 16) { [weak self] in
			guard let self else { return }
			if self.symbols { self.extraSymbols.toggle() }
			else { self.symbols = true; self.extraSymbols = true }
			self.render()
		}
		symbolPageButton.sound = .modifier
		deleteButton = addKey("", style: .function) { [weak self] in self?.perform("key", key: .backspace) }
		deleteButton.sound = .delete
		deleteButton.icon("delete.left", label: "退格")
		deleteButton.addGestureRecognizer(UILongPressGestureRecognizer(target: self, action: #selector(repeatDelete(_:))))

		spaceButton = addKey("", size: 17) { [weak self] in self?.perform("key", key: .space) }
		returnButton = addKey("换行", style: .function, size: 17) { [weak self] in self?.perform("key", key: .enter) }
		returnButton.sound = .modifier
		spaceHint.text = "五"
		spaceHint.font = .systemFont(ofSize: 12)
		spaceHint.textColor = .tertiaryLabel
		spaceButton.addSubview(spaceHint)
		render()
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

	// On iOS 26/27 the host normally leaves the 17pt band above the candidates
	// to the extension, but after an input-mode switch it adds another host-owned
	// 17pt band outside the extension. When that happens the extension drops its
	// own 17pt inset and height so the total keyboard height stays 328pt and the
	// candidate strip stays in the same screen position.
	static func topInset(width: CGFloat, showsGlobe: Bool) -> CGFloat {
		guard #available(iOS 26.0, *), width <= 600, !showsGlobe else { return 0 }
		return 17
	}

	static func totalHeight(width: CGFloat, showsGlobe: Bool, compensated: Bool = false) -> CGFloat {
		contentHeight(width: width, showsGlobe: showsGlobe) + (compensated ? 0 : topInset(width: width, showsGlobe: showsGlobe))
	}

	private var canCompensate: Bool {
		if #available(iOS 26.0, *), view.bounds.width <= 600, !showsGlobeKey { return true }
		return false
	}

	private var effectiveTopInset: CGFloat {
		guard !compensated else { return 0 }
		return Self.topInset(width: view.bounds.width, showsGlobe: showsGlobeKey)
	}

	private func updateHeight() {
		let width = view.bounds.width > 0 ? view.bounds.width : UIScreen.main.bounds.width
		let height = Self.totalHeight(width: width, showsGlobe: showsGlobeKey, compensated: compensated) + phraseHeight
		if let heightConstraint {
			if heightConstraint.constant != height { heightConstraint.constant = height }
		} else {
			let constraint = view.heightAnchor.constraint(equalToConstant: height)
			constraint.identifier = "TaosuKeyboardContentHeight"
			constraint.isActive = true
			heightConstraint = constraint
		}
	}

	// Start each host at full height. A cached shorter frame belongs to this
	// host, whereas a process-wide flag can leak across apps and text fields.
	private func resolveHostModeIfNeeded() {
		guard !resolvedMode, canCompensate else { return }
		let height = view.bounds.height
		if measuredHeight.count < 10 { measuredHeight.append(Int(height)) }
		guard appeared else { return }
		let width = view.bounds.width
		let compact = Self.contentHeight(width: width, showsGlobe: false)
		if abs(height - 216) < 0.5 {
			compensated = false
		} else if abs(height - (compact - 10)) < 0.5 || abs(height - compact) < 0.5 {
			compensated = true
		} else if let requested = heightConstraint?.constant, abs(height - requested) < 0.5 {
			compensated = Self.lastDocumentIdentifier == textDocumentProxy.documentIdentifier
		} else {
			return
		}
		resolvedMode = true
		Self.lastDocumentIdentifier = textDocumentProxy.documentIdentifier
		updateHeight()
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
		startSync()
	}

	override func viewDidAppear(_ animated: Bool) {
		super.viewDidAppear(animated)
		// The proxy may not have a document identifier during initial layout.
		appeared = true
		resolveHostModeIfNeeded()
		view.setNeedsLayout()
		contentView.isOpaque = false
		contentView.backgroundColor = .clear
	}

	override func viewWillLayoutSubviews() {
		super.viewWillLayoutSubviews()
		updateHeight()
	}

	override func viewDidLayoutSubviews() {
		super.viewDidLayoutSubviews()
		resolveHostModeIfNeeded()
		let width = view.bounds.width
		let landscape = width > 600
		let topInset = effectiveTopInset
		let margin: CGFloat = 6
		let gap: CGFloat = landscape ? 7 : 6
		let modern: Bool
		if #available(iOS 26.0, *) { modern = true } else { modern = false }
		let rowGap: CGFloat = landscape ? 7 : modern ? 11 : 10
		let header: CGFloat = (landscape ? 32 : modern ? 36 + topInset : 46) + phraseHeight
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
			// The last symbol row uses five wider punctuation keys, like iOS.
			let y = header + CGFloat(index) * (keyHeight + rowGap)
			if index < 2 { place(keys, y: y, inset: margin) }
			else {
				let start = margin + pitch * 1.5
				let available = width - start * 2
				let symbolWidth = (available - gap * 4) / 5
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
		let returnWidth = pitch * 2.4 - gap
		layoutButton.frame = CGRect(x: margin, y: lastY, width: smallWidth, height: keyHeight)
		returnButton.frame = CGRect(x: width - margin - returnWidth, y: lastY, width: returnWidth, height: keyHeight)
		commaButton.frame = CGRect(x: layoutButton.frame.maxX + gap, y: lastY, width: smallWidth, height: keyHeight)
		let spaceX = commaButton.frame.maxX + gap
		spaceButton.frame = CGRect(x: spaceX, y: lastY, width: returnButton.frame.minX - gap - spaceX, height: keyHeight)
		spaceHint.frame = CGRect(x: spaceButton.bounds.width - 20, y: keyHeight - 18, width: 15, height: 15)
		globe.frame = CGRect(x: 18, y: lastY + keyHeight + 4, width: 42, height: max(0, footer - 4))
		globe.isHidden = !showsGlobeKey

		let candidateMargin: CGFloat = 3
		let phraseTop = canCompensate ? topInset : candidateMargin
		cancelPhrase.frame = CGRect(x: margin, y: phraseTop, width: 56, height: phraseHeight)
		savePhrase.frame = CGRect(x: width - margin - 56, y: phraseTop, width: 56, height: phraseHeight)
		phraseLabel.frame = CGRect(x: 68, y: phraseTop, width: max(0, width - 136), height: phraseHeight)
		let candidateTop = phraseTop + phraseHeight
		let candidateHeight = header - candidateMargin - candidateTop
		errorLabel.frame = CGRect(x: margin, y: candidateTop, width: width - margin * 2, height: candidateHeight)
		let shortcut: CGFloat = externalButton.isHidden ? 0 : 46
		externalButton.frame = CGRect(x: width - margin - shortcut, y: candidateTop, width: shortcut, height: candidateHeight)
		candidateBar.frame = CGRect(x: margin, y: candidateTop, width: max(0, width - margin * 2 - shortcut), height: candidateHeight)
		candidateBar.collectionViewLayout.invalidateLayout()
	}

	private func symbolValue(for value: String) -> String {
		guard extraSymbols else { return value }
		let base = Array("1234567890-/:;()¥&@\"。，？！、")
		let alternate = Array("[]{}#%^*+=_\\|~<>$€£·…，?!'")
		guard let index = base.firstIndex(of: Character(value)), index < alternate.count else { return value }
		return String(alternate[index])
	}

	private func perform(_ action: String, key: MobileEngine.Key = .other, text: String = "", index: Int? = nil) {
		let mode = resolvedMode ? (compensated ? "comp" : "norm") : "pend"
		view.accessibilityValue = "mode=\(mode) initial=\(measuredHeight) h=\(Int(view.bounds.height)) doc=\(textDocumentProxy.documentIdentifier)"
		let result: MobileView
		if action == "key", key == .space, engine.view.total == 0, let first = externalWords.first {
			result = engine.request("external", text: first)
		} else {
			result = engine.request(action, key: key, text: text, index: index)
		}
		updatingText = true
		if result.error.isEmpty {
			composition.update(code: result.hostCode, commit: result.commit, proxy: textDocumentProxy)
		}
		if result.error.isEmpty && !result.handled && action == "key" {
			switch key {
			case .backspace: textDocumentProxy.deleteBackward()
			case .space: textDocumentProxy.insertText(" ")
			case .enter: textDocumentProxy.insertText("\n")
			case .text: textDocumentProxy.insertText(text)
			default: break
			}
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
		let active = !current.code.isEmpty
		phraseLabel.isHidden = !current.composing
		cancelPhrase.isHidden = !current.composing
		savePhrase.isHidden = !current.composing
		savePhrase.isEnabled = current.canSave
		returnButton.isEnabled = !current.composing || current.canSave
		for button in [layoutButton, symbolPageButton, commaButton] {
			button?.isEnabled = !current.composing
		}
		let draft = current.phrase.isEmpty && !active ? "请输入词语" : current.phrase
		phraseLabel.text = "造词：" + draft + (active ? "  " + current.code : "")
		var message = current.error
		if message.isEmpty {
			if current.saved {
				message = "已添加"
			} else if current.composing && !active && current.phrase.count >= 2 {
				message = current.phraseCode.isEmpty ? "无法生成五笔编码" : "五笔：" + current.phraseCode
			} else if !current.composing && current.code == "z" {
				message = "z"
			}
		}
		errorLabel.text = message
		errorLabel.isHidden = message.isEmpty
		candidateBar.isHidden = !message.isEmpty
		scheduleLookup(current.composing || symbols || !current.error.isEmpty ? "" : current.code)
		externalButton.isHidden = externalWords.isEmpty || current.total == 0
		candidateBar.update(words: current.candidates ?? [], external: externalWords, code: current.code)
		for row in letterRows { for key in row { key.isHidden = symbols } }
		let symbolValues = ["1234567890", "-/:;()¥&@\"", "。，？！、"]
		for (rowIndex, row) in symbolRows.enumerated() {
			for (index, key) in row.enumerated() {
				key.isHidden = !symbols
				key.setTitle(symbolValue(for: String(Array(symbolValues[rowIndex])[index])), for: .normal)
			}
		}
		layoutButton.setTitle(symbols ? "五笔" : "123", for: .normal)
		symbolPageButton.setTitle(symbols ? (extraSymbols ? "123" : "#+=") : "符", for: .normal)

		let titles: [UIReturnKeyType: String] = [.go: "前往", .search: "搜索", .send: "发送", .done: "完成", .next: "下一项", .join: "加入"]
		let returnTitle = active ? "原码" : titles[textDocumentProxy.returnKeyType ?? .default] ?? "换行"
		if current.composing {
			returnButton.setImage(nil, for: .normal)
			returnButton.setTitle("保存", for: .normal)
			returnButton.accessibilityLabel = "保存"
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
		if gesture.state == .began {
			stopDeleting()
			perform("key", key: .backspace)
			deleteTimer = Timer.scheduledTimer(withTimeInterval: 0.12, repeats: true) { [weak self] _ in
				self?.feedback?.keyDown(.delete)
				self?.perform("key", key: .backspace)
			}
		} else if gesture.state == .ended || gesture.state == .cancelled || gesture.state == .failed { stopDeleting() }
	}
	private func stopDeleting() { deleteTimer?.invalidate(); deleteTimer = nil }

	override func textWillChange(_ textInput: UITextInput?) {
		super.textWillChange(textInput)
		stopDeleting()
		guard !updatingText else { return }
		composition.finish(proxy: textDocumentProxy)
		_ = engine.request("discard")
		if isViewLoaded { render() }
	}
	override func textDidChange(_ textInput: UITextInput?) {
		super.textDidChange(textInput)
		guard !updatingText else { return }
		if isViewLoaded { render() }
	}
	override func viewWillDisappear(_ animated: Bool) {
		super.viewWillDisappear(animated)
		appeared = false
		TaosuSync(nil, nil)
		stopDeleting()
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

private struct KeyboardSyncRequest: Encodable {
	let server: String
	let token: String
	let revision: UUID
	let reset: String?
	let force: Bool
}
