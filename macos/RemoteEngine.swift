import Foundation

// Only platform key normalization lives here. Composition, mode changes,
// dictionary lookup and all phrase/query behavior live in the Go service.
struct NativeKeyTracker {
	private var leftPressed = false
	private var rightPressed = false
	private var leftPending = false
	private var rightPending = false
	mutating func reset() { self = Self() }
	mutating func normalize(_ key: InputKey) -> CoreEvent? {
		if key.isModifierChange {
			if key.code == 60 {
				leftPending = false
				let wasPressed = rightPressed
				rightPressed = key.rightShiftDown
				if rightPressed && !wasPressed {
					rightPending = !key.shortcut && !key.otherModifier && !key.leftShiftDown
				} else if !rightPressed && wasPressed {
					let tap = rightPending && !key.shortcut && !key.otherModifier && !key.leftShiftDown
					rightPending = false
					if tap { return CoreEvent(key: .rightShift) }
				}
				return nil
			}
			rightPending = false
			guard key.code == 56 else { leftPending = false; return nil }
			let wasPressed = leftPressed
			leftPressed = key.leftShiftDown
			if leftPressed && !wasPressed {
				leftPending = !key.shortcut && !key.otherModifier && !key.rightShiftDown
			} else if !leftPressed && wasPressed {
				let tap = leftPending && !key.shortcut && !key.otherModifier && !key.rightShiftDown
				leftPending = false
				if tap { return CoreEvent(key: .leftShift) }
			}
			return nil
		}
		leftPending = false; rightPending = false
		if key.controlOnly {
			switch key.text {
			case "a", "\u{1}":
				return CoreEvent(key: .text, text: "\u{1}", shortcut: true, capsLock: key.capsLock)
			case "b", "\u{2}":
				return CoreEvent(key: .text, text: "\u{2}", shortcut: true, capsLock: key.capsLock)
			case "f", "\u{6}":
				return CoreEvent(key: .text, text: "\u{6}", shortcut: true, capsLock: key.capsLock)
			case "e", "\u{5}":
				return CoreEvent(key: .text, text: "\u{5}", shortcut: true, capsLock: key.capsLock)
			case "u", "\u{15}":
				return CoreEvent(key: .text, text: "\u{15}", shortcut: true, capsLock: key.capsLock)
			default: break
			}
		}
		// Other modifier combinations may produce the same control characters.
		switch key.text {
		case "\u{1}", "\u{2}", "\u{5}", "\u{6}", "\u{15}":
			return CoreEvent(key: .other, shortcut: key.shortcut, capsLock: key.capsLock)
		default: break
		}
		let normalized: CoreKey
		switch key.code {
		case 49: normalized = .space
		case 48: normalized = key.leftShiftDown || key.rightShiftDown || key.otherModifier ? .other : .tab
		case 36, 76: normalized = .enter
		case 53: normalized = .escape
		case 51: normalized = .backspace
		case 126: normalized = .up
		case 125: normalized = .down
		case 123: normalized = .left
		case 124: normalized = .right
		case 117: normalized = .delete
		default: normalized = key.text.unicodeScalars.count == 1 ? .text : .other
		}
		return CoreEvent(key: normalized, text: normalized == .text ? key.text : "", shortcut: key.shortcut, capsLock: key.capsLock)
	}
}
enum CoreEffect {
	case insert(String), refresh, hint(String), beep
}
struct CoreInputResult {
	let handled: Bool
	var effects: [CoreEffect]
}
final class RemoteEngine {
	static let pageSize = 5
	private var client: CoreClient?
	private var session: UInt64 = 0
	private var savedMode: (current: UInt8, previous: UInt8) = (0, 0)
	private var tracker = NativeKeyTracker()
	private(set) var view = CoreView()
	private let connector: () throws -> CoreClient
	init(connector: @escaping () throws -> CoreClient = CoreService.connect) { self.connector = connector }
	deinit { if let client { _ = try? client.request(.close, session: session); client.close() } }
	var code: String { view.composition }
	var page: Int { Int(view.page) }
	var markedText: String { view.markedText }
	var editingManualPhrase: Bool { view.editingPhrase }
	var manualBuffer: String? { view.editingPhrase ? view.phrase : nil }
	var pinyinMode: Bool { view.mode == 1 }
	var usesPinyin: Bool { view.mode == 1 }
	var calculating: Bool { view.phase == 6 }
	var showingCalendar: Bool { view.phase == 7 }
	var selectingDateTime: Bool { view.phase == 8 }
	var privateEditing: Bool { editingManualPhrase || calculating || showingCalendar || selectingDateTime }
	var searchingUnicode: Bool { view.phase == 3 }
	var collectingPhrase: Bool { [2, 4, 5].contains(view.phase) }
	var selectedIndex: Int { page * Self.pageSize + (view.rows.firstIndex(where: \.selected) ?? 0) }
	var visibleCandidates: [InputCandidate] { view.rows.map { InputCandidate(text: $0.text, remainingCode: $0.hint) } }
	var needsPolling: Bool { view.busy || !view.markedText.isEmpty }
	private func connectIfNeeded() throws -> CoreClient {
		if let client { return client }
		let connected = try connector()
		do {
			let response = try connected.request(.open)
			guard response.session != 0, let initial = response.view else { throw CoreError(message: "核心会话创建失败") }
			client = connected; session = response.session; view = initial
			let restored = try connected.request(.restoreMode, session: session, mode: savedMode.current, previousMode: savedMode.previous)
			if let next = restored.view { view = next }
			return connected
		} catch { connected.close(); throw error }
	}
	private func apply(_ response: CoreResponse, includeHint: Bool = true) -> [CoreEffect] {
		if let next = response.view { view = next; savedMode = (next.persistentMode, next.previousMode) }
		var effects: [CoreEffect] = []
		if !response.commit.isEmpty { effects.append(.insert(response.commit)) }
		effects.append(.refresh)
		if response.beep { effects.append(.beep) }
		if includeHint && !calculating && !view.notice.isEmpty { effects.append(.hint(view.notice)) }
		return effects
	}
	private func failed(_ error: Error) -> [CoreEffect] {
		if error is CoreRequestError { return [.hint(error.localizedDescription), .beep] }
		client?.close(); client = nil; session = 0; view = CoreView(); tracker.reset()
		view.mode = savedMode.current; view.persistentMode = savedMode.current; view.previousMode = savedMode.previous
		NSLog("输入核心连接失败：%@", error.localizedDescription)
		return [.refresh, .hint("输入核心连接中断，请重新输入"), .beep]
	}
	func handle(_ key: InputKey) -> CoreInputResult {
		guard let event = tracker.normalize(key) else { return CoreInputResult(handled: false, effects: []) }
		do {
			let client = try connectIfNeeded()
			let response = try client.request(.handle, session: session, event: event)
			return CoreInputResult(handled: response.handled, effects: apply(response))
		} catch { return CoreInputResult(handled: false, effects: failed(error)) }
	}
	func commit() -> [CoreEffect] {
		guard let client else { return [] }
		do { return apply(try client.request(.commit, session: session), includeHint: false) }
		catch { return failed(error) }
	}
	func deactivate() -> [CoreEffect] {
		tracker.reset()
		guard let client else { return [] }
		do { return apply(try client.request(.deactivate, session: session), includeHint: false) }
		catch { return failed(error) }
	}
	func poll() -> [CoreEffect] {
		guard let client else { return [] }
		do {
			let old = view
			let response = try client.request(.poll, session: session)
			if response.view == old { return [] }
			return apply(response, includeHint: response.view?.notice != old.notice)
		} catch { return failed(error) }
	}
	func reload() -> [CoreEffect] {
		do { return apply(try connectIfNeeded().request(.reload, session: session)) }
		catch { return failed(error) }
	}
	func exclude(_ word: String, code: String?) -> [CoreEffect] {
		do { return apply(try connectIfNeeded().request(.exclude, session: session, word: word, code: code ?? "")) }
		catch { return failed(error) }
	}
}
