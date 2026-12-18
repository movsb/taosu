import Cocoa
import IOKit.hidsystem

func runKeyEventTests() {
	func event(_ type: NSEvent.EventType, key: UInt16, flags: NSEvent.ModifierFlags = [], text: String = "") -> NSEvent {
		NSEvent.keyEvent(with: type, location: .zero, modifierFlags: flags, timestamp: 0,
			windowNumber: 0, context: nil, characters: text, charactersIgnoringModifiers: text, isARepeat: false, keyCode: key)!
	}
	let down = InputKey(event: event(.flagsChanged, key: 56, flags: .shift))
	let up = InputKey(event: event(.flagsChanged, key: 56))
	check(down.isModifierChange && down.text.isEmpty && down.leftShiftDown, "Shift down does not read AppKit characters")
	check(up.isModifierChange && up.text.isEmpty && !up.leftShiftDown, "Shift release conversion")
	var tracker = NativeKeyTracker()
	check(tracker.normalize(down) == nil, "modifier down is only tracked")
	check(tracker.normalize(up)?.key == .leftShift, "solitary native Shift release")
	check(tracker.normalize(up) == nil, "duplicate release is ignored")
	let physical = NSEvent.ModifierFlags(rawValue: NSEvent.ModifierFlags.shift.rawValue | UInt(NX_DEVICELSHIFTKEYMASK))
	check(InputKey(event: event(.flagsChanged, key: 56, flags: physical)).leftShiftDown, "device-specific Shift flags")
	_ = tracker.normalize(down)
	let uppercase = InputKey(event: event(.keyDown, key: 0, flags: .shift, text: "A"))
	check(tracker.normalize(uppercase)?.text == "A", "uppercase text stays native text")
	check(tracker.normalize(up) == nil, "Shift chord does not become a mode tap")
	let rightDown = InputKey(event: event(.flagsChanged, key: 60, flags: .shift))
	let rightUp = InputKey(event: event(.flagsChanged, key: 60))
	_ = tracker.normalize(rightDown)
	check(tracker.normalize(rightUp)?.key == .rightShift, "right Shift identity")
	_ = tracker.normalize(down)
	_ = tracker.normalize(InputKey(event: event(.keyDown, key: 8, flags: [.command, .shift], text: "C")))
	check(tracker.normalize(up) == nil, "shortcut cancels pending tap")
	let shortcut = tracker.normalize(InputKey(event: event(.keyDown, key: 8, flags: .command, text: "c")))
	check(shortcut?.shortcut == true, "native shortcut flag")
	check(tracker.normalize(InputKey(text: "\t", code: 48, leftShiftDown: true))?.key == .other, "Shift Tab remains an editing key")
	check(tracker.normalize(InputKey(text: "\t", code: 48))?.key == .tab, "unmodified Tab")
	check(tracker.normalize(InputKey(code: 123))?.key == .left, "left arrow has a distinct core key")
	check(tracker.normalize(InputKey(code: 124))?.key == .right, "right arrow has a distinct core key")
	check(tracker.normalize(InputKey(code: 117))?.key == .delete, "forward delete has a distinct core key")
	let controlA = InputKey(event: event(.keyDown, key: 0, flags: .control, text: "\u{1}"))
	let controlE = InputKey(event: event(.keyDown, key: 14, flags: .control, text: "\u{5}"))
	check(controlA.controlOnly && tracker.normalize(controlA)?.text == "\u{1}", "Control A stays a recognizable control character")
	check(controlE.controlOnly && tracker.normalize(controlE)?.text == "\u{5}", "Control E stays a recognizable control character")
	check(tracker.normalize(controlA)?.shortcut == true, "Control navigation preserves shortcut identity outside calculator")
	for flags: NSEvent.ModifierFlags in [.command, [.control, .shift], [.control, .option], [.control, .command]] {
		let modified = InputKey(event: event(.keyDown, key: 0, flags: flags, text: "\u{1}"))
		check(!modified.controlOnly, "modified shortcuts are not plain Control A")
		check(tracker.normalize(modified)?.key == .other, "other modifiers cannot alias calculator Control A")
	}
	let controlU = InputKey(event: event(.keyDown, key: 32, flags: .control, text: "\u{15}"))
	check(controlU.controlOnly && tracker.normalize(controlU)?.text == "\u{15}", "Control U uses the existing text protocol")
	let modifiedU = InputKey(event: event(.keyDown, key: 32, flags: [.control, .shift], text: "\u{15}"))
	check(tracker.normalize(modifiedU)?.key == .other, "Control Shift U cannot alias Control U")
	let controlKeys: [(UInt16, String)] = [(11, "\u{2}"), (3, "\u{6}")]
	for (key, character) in controlKeys {
		let control = InputKey(event: event(.keyDown, key: key, flags: .control, text: character))
		check(tracker.normalize(control)?.text == character && tracker.normalize(control)?.shortcut == true, "Ctrl B/F are calculator editing shortcuts")
		let modified = InputKey(event: event(.keyDown, key: key, flags: [.control, .shift], text: character))
		check(tracker.normalize(modified)?.key == .other, "Ctrl Shift B/F cannot alias plain Control shortcuts")
	}
	var releases = ManualKeyReleases()
	for key: UInt16 in [46, 53, 123, 124, 125, 126] {
		releases.record(key: key, handled: true, wasEditing: true, isEditing: false)
		check(releases.consume(key: key), "private editor consumes matching key up")
		check(!releases.consume(key: key), "matching release consumed once")
	}
	releases.record(key: 125, handled: false, wasEditing: true, isEditing: false)
	check(!releases.consume(key: 125), "unhandled shortcut preserves its release")
	releases.record(key: 125, handled: true, wasEditing: true, isEditing: true)
	releases.reset()
	check(!releases.consume(key: 125), "deactivation clears release tracking")
	print("PASS: native NSEvent normalization, physical modifiers and private-editor key releases")
}
