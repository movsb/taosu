import XCTest
import UIKit

@MainActor
final class KeyboardHeightTests: XCTestCase {
	func testKeyboardCoversOutgoingKeysOnlyDuringTransition() {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.loadViewIfNeeded()
		guard let content = controller.view.subviews.first(where: { $0.accessibilityIdentifier == "taosu-keyboard-content" }) else {
			return XCTFail("Missing keyboard content")
		}
		XCTAssertEqual((controller.view as? UIInputView)?.inputViewStyle, .keyboard)
		for animated in [false, true] {
			controller.beginAppearanceTransition(true, animated: animated)
			controller.view.layoutIfNeeded()
			XCTAssertEqual(content.frame, controller.view.bounds)
			XCTAssertTrue(content.isOpaque)
			for style in [UIUserInterfaceStyle.light, .dark] {
				let traits = UITraitCollection(userInterfaceStyle: style)
				XCTAssertEqual(content.backgroundColor?.resolvedColor(with: traits).cgColor.alpha, 1)
			}
			controller.endAppearanceTransition()
			XCTAssertFalse(content.isOpaque)
			XCTAssertEqual(content.backgroundColor?.cgColor.alpha, 0)
			controller.beginAppearanceTransition(false, animated: animated)
			controller.endAppearanceTransition()
		}
	}

	func testPhraseRowAndCancel() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.document.committed = "原文"
		controller.loadViewIfNeeded()
		let root = controller.view!
		let height = try XCTUnwrap(root.constraints.first { $0.identifier == "TaosuKeyboardContentHeight" })
		let initial = height.constant
		let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		func tap(_ title: String) throws {
			let key = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == title })
			key.sendActions(for: .touchUpInside)
			controller.viewWillLayoutSubviews()
		}
		try tap("z")
		try tap("m")
		XCTAssertEqual(height.constant, initial + 40)
		let saves = keys.filter { $0.currentTitle == "保存" && !$0.isHidden }
		XCTAssertEqual(saves.count, 2)
		XCTAssertTrue(saves.allSatisfy { !$0.isEnabled })
		for letter in "imde" { try tap(String(letter)) }
		XCTAssertTrue(saves.allSatisfy { !$0.isEnabled })
		let space = try XCTUnwrap(keys.first { $0.subviews.contains { ($0 as? UILabel)?.text == "五" } })
		space.sendActions(for: .touchUpInside)
		XCTAssertTrue(saves.allSatisfy { $0.isEnabled })
		XCTAssertNil(controller.document.marked)
		try tap("取消")
		XCTAssertEqual(controller.document.committed, "原文")
		XCTAssertNil(controller.document.marked)
		XCTAssertEqual(height.constant, initial)
		XCTAssertFalse(keys.contains { !$0.isHidden && $0.currentTitle == "保存" })
	}

	func testSystemFooterDoesNotDependOnConnectionOrRotation() {
		XCTAssertTrue(KeyboardViewController.hasSystemFooter(idiom: .phone, screenSize: CGSize(width: 402, height: 874)))
		XCTAssertTrue(KeyboardViewController.hasSystemFooter(idiom: .phone, screenSize: CGSize(width: 874, height: 402)))
		XCTAssertFalse(KeyboardViewController.hasSystemFooter(idiom: .phone, screenSize: CGSize(width: 375, height: 667)))
		XCTAssertFalse(KeyboardViewController.hasSystemFooter(idiom: .pad, screenSize: CGSize(width: 1024, height: 1366)))
	}

	func testFirstMeasurementAlreadyUsesTheFinalContentHeight() {
		let controller = KeyboardViewController()
		controller.loadViewIfNeeded()
		let root = controller.view!
		let heights = root.constraints.filter { $0.identifier == "TaosuKeyboardContentHeight" }
		XCTAssertEqual(heights.count, 1)
		XCTAssertEqual(root.bounds.height, heights.first?.constant)
		let firstHeight = heights.first?.constant
		controller.viewWillAppear(false)
		controller.viewWillLayoutSubviews()
		XCTAssertEqual(heights.first?.constant, firstHeight)
		controller.viewWillDisappear(false)
		controller.viewWillAppear(false)
		controller.viewWillLayoutSubviews()
		XCTAssertEqual(heights.first?.constant, firstHeight)
	}

	func testCandidateRowKeepsItsHeightAcrossHosts() throws {
		guard #available(iOS 26.0, *),
			KeyboardViewController.hasSystemFooter(idiom: UIDevice.current.userInterfaceIdiom, screenSize: UIScreen.main.bounds.size)
		else { throw XCTSkip("Requires a phone with the system keyboard footer") }
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		for initialHeight: CGFloat in [256, 273] {
			let controller = TestKeyboard()
			let root = controller.view!
			let height = try XCTUnwrap(root.constraints.first { $0.identifier == "TaosuKeyboardContentHeight" })
			controller.beginAppearanceTransition(true, animated: false)
			root.frame = CGRect(x: 0, y: 0, width: 440, height: initialHeight)
			controller.endAppearanceTransition()
			root.layoutIfNeeded()
			let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
			let strip = try XCTUnwrap(content.subviews.first { $0.accessibilityIdentifier == "taosu-candidates" })
			XCTAssertEqual(height.constant, initialHeight)
			XCTAssertEqual(strip.frame.minY, initialHeight - 256)
			XCTAssertEqual(strip.frame.height, 33)
		}
	}

	func testHeightDoesNotIncludeTheSystemMarginsTwice() {
		if #available(iOS 26.0, *) {
			XCTAssertEqual(KeyboardViewController.totalHeight(width: 402, showsGlobe: false) + 17 + 58, 328)
			XCTAssertEqual(KeyboardViewController.topInset(width: 402, showsGlobe: false), 17)
		}
		let controller = KeyboardViewController()
		controller.loadViewIfNeeded()
		let root = controller.view!
		let systemFooter = KeyboardViewController.hasSystemFooter(idiom: UIDevice.current.userInterfaceIdiom, screenSize: UIScreen.main.bounds.size)
		let expected = KeyboardViewController.totalHeight(width: 402, showsGlobe: systemFooter ? false : controller.needsInputModeSwitchKey)
		for proposedHeight: CGFloat in [216, 236, 253, 328, 600, 900, 216] {
			root.frame = CGRect(x: 0, y: 0, width: 402, height: proposedHeight)
			controller.viewWillAppear(false)
			controller.viewWillLayoutSubviews()
			let heights = root.constraints.filter { $0.identifier == "TaosuKeyboardContentHeight" }
			XCTAssertEqual(heights.count, 1)
			XCTAssertEqual(heights.first?.constant, expected)
			XCTAssertEqual(controller.preferredContentSize, .zero)
		}
	}

}

@MainActor
private final class CompositionDocument: NSObject, UITextDocumentProxy {
	var documentContextBeforeInput: String? { committed + (marked ?? "") }
	var documentContextAfterInput: String? { "" }
	var selectedText: String? { nil }
	var documentInputMode: UITextInputMode? { nil }
	let documentIdentifier = UUID()
	var hasText: Bool { !committed.isEmpty || marked != nil }
	var committed = ""
	var marked: String?
	func insertText(_ text: String) { marked = nil; committed += text }
	func deleteBackward() { if !committed.isEmpty { committed.removeLast() } }
	func adjustTextPosition(byCharacterOffset offset: Int) {}
	func setMarkedText(_ markedText: String, selectedRange: NSRange) {
		marked = markedText
	}
	func unmarkText() { committed += marked ?? ""; marked = nil }
}

@MainActor
final class KeyboardCompositionTests: XCTestCase {
	func testTypingReplacementAndReturn() {
		let document = CompositionDocument()
		let composition = KeyboardComposition()
		composition.update(code: "i", commit: "", proxy: document)
		composition.update(code: "imde", commit: "", proxy: document)
		XCTAssertEqual(document.marked, "imde")
		XCTAssertEqual(document.committed, "")
		composition.update(code: "", commit: "染", proxy: document)
		XCTAssertEqual(document.committed, "染")
		XCTAssertNil(document.marked)
		composition.update(code: "hello", commit: "", proxy: document)
		composition.update(code: "", commit: "hello", proxy: document)
		XCTAssertEqual(document.committed, "染hello")
		XCTAssertNil(document.marked)
	}

	func testDeleteAndCommitWithNextComposition() {
		let document = CompositionDocument()
		let composition = KeyboardComposition()
		composition.update(code: "i", commit: "", proxy: document)
		composition.update(code: "", commit: "", proxy: document)
		XCTAssertEqual(document.committed, "")
		XCTAssertNil(document.marked)
		composition.update(code: "imde", commit: "", proxy: document)
		composition.update(code: "a", commit: "染", proxy: document)
		XCTAssertEqual(document.committed, "染")
		XCTAssertEqual(document.marked, "a")
		composition.finish(proxy: document)
		XCTAssertEqual(document.committed, "染a")
		XCTAssertNil(document.marked)
	}
}

@MainActor
final class ExternalCandidateTests: XCTestCase {
	private final class TestKeyboard: KeyboardViewController {
		let document = CompositionDocument()
		override var textDocumentProxy: UITextDocumentProxy { document }
		let path = URL.temporaryDirectory.appendingPathComponent(UUID().uuidString)
		override var externalIndex: URL? { path }
	}

	func testDelayedLookupAndDiscard() throws {
		let controller = TestKeyboard()
		defer { try? FileManager.default.removeItem(at: controller.path) }
		let root = controller.view!
		let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		let bar = try XCTUnwrap(content.subviews.compactMap { $0 as? UICollectionView }.first)
		let shortcut = try XCTUnwrap(keys.first { $0.currentTitle == "外词" })
		func tap(_ name: String) throws {
			let key = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == name })
			key.sendActions(for: .touchUpInside)
		}

		// One real word in its four-letter bucket, with no writes to the App Group.
		var data = Data("TSWB02\0\0\u{1}\0\0\0".utf8)
		let bucket = "imde".utf8.reduce(0) { $0 * 26 + Int($1) - 97 }
		let bucketCount = 26 * 26 * 26 * 26
		let start = UInt32(12 + 4 * (bucketCount + 1))
		let word = Data("尚有\0".utf16.flatMap { [UInt8(truncatingIfNeeded: $0), UInt8($0 >> 8)] })
		let table = (0...bucketCount).map { $0 <= bucket ? start : start + UInt32(word.count) }
		table.withUnsafeBytes { data.append(contentsOf: $0) }
		data.append(word)
		try data.write(to: controller.path)
		for letter in "imde" { try tap(String(letter)) }
		let local = bar.numberOfItems(inSection: 0)
		XCTAssertTrue(shortcut.isHidden)
		RunLoop.main.run(until: Date().addingTimeInterval(1))
		try tap("a")
		RunLoop.main.run(until: Date().addingTimeInterval(2.5))
		XCTAssertTrue(shortcut.isHidden)
		controller.textWillChange(nil)
		for letter in "imde" { try tap(String(letter)) }
		RunLoop.main.run(until: Date().addingTimeInterval(3.6))
		XCTAssertFalse(shortcut.isHidden)
		XCTAssertEqual(bar.numberOfItems(inSection: 0), local + 1)
		XCTAssertEqual(controller.document.marked, "imde")
		controller.viewWillDisappear(false)
		XCTAssertTrue(shortcut.isHidden)
	}
}
