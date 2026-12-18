import Foundation

struct InputKey {
	var text: String = ""
	var code: UInt16 = 0
	var capsLock = false
	var shortcut = false
	var controlOnly = false
	var isModifierChange = false
	var leftShiftDown = false
	var rightShiftDown = false
	var otherModifier = false
}

struct InputCandidate: Equatable {
	let text: String
	let remainingCode: String
}
