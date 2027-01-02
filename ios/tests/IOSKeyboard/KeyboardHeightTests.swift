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

	func testPhraseRowAndBackspace() throws {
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
		let label = try XCTUnwrap(content.subviews.compactMap { $0 as? UILabel }.first { $0.text?.hasPrefix("造词：") == true })
		XCTAssertEqual(label.text, "造词：")
		XCTAssertEqual(label.textAlignment, .left)
		XCTAssertFalse(keys.contains { !$0.isHidden && $0.currentTitle == "取消" })
		let saves = keys.filter { $0.currentTitle == "保存" && !$0.isHidden }
		XCTAssertEqual(saves.count, 2)
		XCTAssertTrue(saves.allSatisfy { !$0.isEnabled })
		for letter in "imde" { try tap(String(letter)) }
		XCTAssertTrue(saves.allSatisfy { !$0.isEnabled })
		let space = try XCTUnwrap(keys.first { $0.subviews.contains { ($0 as? UILabel)?.text == "五" } })
		space.sendActions(for: .touchUpInside)
		XCTAssertTrue(saves.allSatisfy { $0.isEnabled })
		XCTAssertEqual(label.text, "造词：没有")
		XCTAssertNil(controller.document.marked)
		let delete = try XCTUnwrap(keys.first { $0.accessibilityLabel == "退格" })
		for _ in 0..<3 {
			delete.sendActions(for: .touchUpInside)
			controller.viewWillLayoutSubviews()
		}
		XCTAssertEqual(controller.document.committed, "原文")
		XCTAssertNil(controller.document.marked)
		XCTAssertEqual(height.constant, initial)
		XCTAssertFalse(keys.contains { !$0.isHidden && $0.currentTitle == "保存" })
	}

	func testSpecialModesKeepDisabledEnglishKeyAndBottomRowWidths() throws {
		for mode in ["unicode", "zp", "zm", "123", "#+="] {
			let controller = KeyboardViewController()
			controller.loadViewIfNeeded()
			controller.view.frame = CGRect(x: 0, y: 0, width: 440, height: 328)
			controller.viewWillLayoutSubviews()
			let content = try XCTUnwrap(controller.view.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
			let keys = content.subviews.compactMap { $0 as? UIButton }
			let english = try XCTUnwrap(keys.first { $0.currentTitle == "英" })
			let space = try XCTUnwrap(keys.first { $0.accessibilityIdentifier == "taosu-space" })
			let returnKey = try XCTUnwrap(keys.first { $0.accessibilityLabel == "换行" })
			let frames = [english, space, returnKey].map(\.frame)
			if mode == "unicode" {
				controller.beginUnicodeSearch()
			} else if mode == "123" || mode == "#+=" {
				let symbols = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "123" })
				symbols.sendActions(for: .touchUpInside)
				if mode == "#+=" {
					let page = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "#+=" })
					page.sendActions(for: .touchUpInside)
				}
			} else {
				for letter in mode {
					let key = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == String(letter) })
					key.sendActions(for: .touchUpInside)
				}
			}
			controller.viewWillLayoutSubviews()
			XCTAssertFalse(english.isHidden, mode)
			XCTAssertFalse(english.isEnabled, mode)
			for (key, frame) in zip([english, space, returnKey], frames) {
				XCTAssertEqual(key.frame.minX, frame.minX, accuracy: 0.01, mode)
				XCTAssertEqual(key.frame.width, frame.width, accuracy: 0.01, mode)
			}
		}
	}

	func testTemporaryPinyinShowsAllCandidatesAndReturnsToWubi() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.document.committed = "原文"
		controller.loadViewIfNeeded()
		let root = controller.view!
		root.frame = CGRect(x: 0, y: 0, width: 440, height: 328)
		let height = try XCTUnwrap(root.constraints.first { $0.identifier == "TaosuKeyboardContentHeight" })
		let initial = height.constant
		let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		func tap(_ title: String) throws {
			let key = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == title })
			key.sendActions(for: .touchUpInside)
			controller.viewWillLayoutSubviews()
			controller.viewDidLayoutSubviews()
		}
		try tap("z")
		try tap("p")
		XCTAssertEqual(height.constant, initial + 40)
		let label = try XCTUnwrap(content.subviews.compactMap { $0 as? UILabel }.first { $0.text?.hasPrefix("临时拼音：") == true })
		XCTAssertEqual(label.text, "临时拼音：")
		for letter in "shi" { try tap(String(letter)) }
		XCTAssertEqual(label.text, "临时拼音：shi")
		XCTAssertNil(controller.document.marked)
		XCTAssertEqual(controller.document.committed, "原文")
		let candidates = try XCTUnwrap(content.subviews.compactMap { $0 as? UICollectionView }.first)
		let count = candidates.numberOfItems(inSection: 0)
		XCTAssertGreaterThan(count, 30)
		let last = IndexPath(item: count - 1, section: 0)
		candidates.scrollToItem(at: last, at: .right, animated: false)
		candidates.layoutIfNeeded()
		let cell = try XCTUnwrap(candidates.cellForItem(at: last))
		let texts = cell.contentView.subviews.compactMap { ($0 as? UILabel)?.text }
		XCTAssertEqual(texts.count, 2, "候选需同时显示汉字和五笔码")
		let word = try XCTUnwrap(texts.first { $0.count == 1 })
		candidates.delegate?.collectionView?(candidates, didSelectItemAt: last)
		controller.viewWillLayoutSubviews()
		XCTAssertEqual(controller.document.committed, "原文" + word)
		XCTAssertEqual(height.constant, initial)
		for letter in "imde" { try tap(String(letter)) }
		let space = try XCTUnwrap(keys.first { $0.accessibilityIdentifier == "taosu-space" })
		space.sendActions(for: .touchUpInside)
		XCTAssertEqual(controller.document.committed, "原文" + word + "没有")
	}

	func testUnicodeSearchEntryAndCommit() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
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
		controller.beginUnicodeSearch()
		controller.viewWillLayoutSubviews()
		XCTAssertEqual(height.constant, initial + 40)
		let label = try XCTUnwrap(content.subviews.compactMap { $0 as? UILabel }.first { $0.text?.hasPrefix("搜索 Unicode 字符：") == true })
		XCTAssertNil(keys.first { !$0.isHidden && $0.currentTitle == "取消" })
		XCTAssertNil(controller.document.marked)
		XCTAssertEqual(label.text, "搜索 Unicode 字符：")
		for letter in "command" { try tap(String(letter)) }
		let deadline = Date().addingTimeInterval(3)
		while controller.unicodeResults.isEmpty && Date() < deadline {
			RunLoop.main.run(until: Date().addingTimeInterval(0.05))
		}
		XCTAssertEqual(controller.unicodeResults.first?.text, "⌘")
		XCTAssertEqual(label.text, "搜索 Unicode 字符：command")
		XCTAssertNil(controller.document.marked)
		let confirm = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "确认" })
		XCTAssertTrue(confirm.isEnabled)
		try tap("确认")
		XCTAssertEqual(controller.document.committed, "⌘")
		XCTAssertNil(controller.document.marked)
		XCTAssertEqual(height.constant, initial)
		XCTAssertNotNil(keys.first { $0.accessibilityIdentifier == "taosu-emoji" })
	}

	func testEmojiKeyOpensPaletteAndReturnsToWubi() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.loadViewIfNeeded()
		let root = controller.view!
		root.frame = CGRect(x: 0, y: 0, width: 440, height: 328)
		controller.viewWillLayoutSubviews()
		controller.viewDidLayoutSubviews()
		root.layoutIfNeeded()
		let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		let emojiKey = try XCTUnwrap(keys.first { $0.accessibilityIdentifier == "taosu-emoji" })
		XCTAssertEqual(emojiKey.accessibilityLabel, "表情符号")
		XCTAssertNil(emojiKey.currentTitle)
		emojiKey.sendActions(for: .touchUpInside)
		controller.viewWillLayoutSubviews()
		controller.viewDidLayoutSubviews()
		let panel = try XCTUnwrap(content.subviews.first { $0.accessibilityIdentifier == "taosu-emoji-panel" })
		panel.layoutIfNeeded()
		XCTAssertFalse(panel.isHidden)
		let groupsScroll = try XCTUnwrap(panel.subviews.compactMap { $0 as? UIScrollView }.first)
		let grids = groupsScroll.subviews.compactMap { $0 as? UICollectionView }
		XCTAssertGreaterThan(grids.count, 5)
		let grid = try XCTUnwrap(grids.first)
		XCTAssertGreaterThan(grid.numberOfItems(inSection: 0), 100)
		XCTAssertGreaterThan(grid.collectionViewLayout.collectionViewContentSize.height, grid.bounds.height)
		XCTAssertEqual(panel.accessibilityValue, "笑脸")
		let buttons = panel.subviews.compactMap { $0 as? UIButton }
		let returnKey = try XCTUnwrap(buttons.first { $0.accessibilityIdentifier == "taosu-emoji-return" })
		let deleteKey = try XCTUnwrap(buttons.first { $0.accessibilityIdentifier == "taosu-emoji-delete" })
		XCTAssertEqual(returnKey.currentTitle, "五笔")
		XCTAssertLessThan(returnKey.frame.minX, deleteKey.frame.minX, "返回键应在左下角")
		XCTAssertGreaterThan(buttons.filter { $0.accessibilityIdentifier?.hasPrefix("taosu-emoji-category-") == true }.count, 5)
		XCTAssertNotNil(keys.first { !$0.isHidden && $0.currentTitle == "q" } == nil ? keys.first { $0.currentTitle == "q" } : nil)
		grid.delegate?.collectionView?(grid, didSelectItemAt: IndexPath(item: 0, section: 0))
		controller.viewWillLayoutSubviews()
		controller.viewDidLayoutSubviews()
		XCTAssertEqual(controller.document.committed, "😀")
		XCTAssertFalse(panel.isHidden, "选择表情后应留在表情键盘")
		deleteKey.sendActions(for: .touchUpInside)
		XCTAssertEqual(controller.document.committed, "")
		XCTAssertFalse(panel.isHidden)
		returnKey.sendActions(for: .touchUpInside)
		controller.viewWillLayoutSubviews()
		XCTAssertTrue(panel.isHidden)
		XCTAssertNotNil(keys.first { !$0.isHidden && $0.currentTitle == "q" })
	}

	func testEmojiKeyAlwaysShownWithoutHintOrCommaFallback() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.loadViewIfNeeded()
		let content = try XCTUnwrap(controller.view.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		let emoji = try XCTUnwrap(keys.first { !$0.isHidden && $0.accessibilityIdentifier == "taosu-emoji" })
		XCTAssertEqual(emoji.accessibilityLabel, "表情符号")
		XCTAssertNil(emoji.currentTitle)
		XCTAssertNil(keys.first { !$0.isHidden && $0.currentTitle == "，" })
		XCTAssertFalse(emoji.subviews.compactMap { $0 as? UILabel }.contains { $0.text == "u" })
	}

	func testEnglishModeCommitsLettersAndASCIISymbols() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.loadViewIfNeeded()
		let content = try XCTUnwrap(controller.view.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		func tap(_ title: String) throws {
			let key = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == title })
			XCTAssertTrue(key.isEnabled)
			key.sendActions(for: .touchUpInside)
		}
		let shift = try XCTUnwrap(keys.first { $0.accessibilityIdentifier == "taosu-shift" })
		try tap("英")
		for letter in "hello" { try tap(String(letter)) }
		XCTAssertEqual(controller.document.committed, "hello")
		XCTAssertNil(controller.document.marked)
		shift.sendActions(for: .touchUpInside)
		try tap("A")
		try tap("b")
		XCTAssertEqual(controller.document.committed, "helloAb")
		shift.sendActions(for: .touchUpInside)
		shift.sendActions(for: .touchUpInside)
		try tap("C")
		try tap("D")
		XCTAssertEqual(controller.document.committed, "helloAbCD")
		XCTAssertEqual(shift.accessibilityValue, "已锁定")
		try tap("123")
		let quote = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "\"" })
		XCTAssertEqual(keys.filter { !$0.isHidden && $0.currentTitle == "/" }.count, 1)
		XCTAssertEqual(keys.filter { !$0.isHidden && $0.currentTitle == "`" }.count, 1)
		XCTAssertEqual(keys.filter { !$0.isHidden && $0.currentTitle == "\"" }.count, 1)
		let at = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "@" })
		let ampersand = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "&" })
		let period = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "." })
		let apostrophe = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "'" })
		controller.view.frame = CGRect(x: 0, y: 0, width: 440, height: 328)
		controller.view.layoutIfNeeded()
		controller.viewWillLayoutSubviews()
		controller.viewDidLayoutSubviews()
		XCTAssertLessThan(ampersand.frame.midX, at.frame.midX)
		XCTAssertLessThan(at.frame.midX, quote.frame.midX)
		XCTAssertEqual(keys.filter { !$0.isHidden && $0.currentTitle == "." }.count, 1)
		XCTAssertLessThan(period.frame.midX, apostrophe.frame.midX)
		let english = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "五" })
		XCTAssertFalse(english.isEnabled)
		XCTAssertFalse(keys.filter { !$0.isHidden && $0 !== english }.compactMap(\.currentTitle).filter { $0 != "英语" }.contains { $0.unicodeScalars.contains { !$0.isASCII } })
		try tap("1")
		try tap(".")
		XCTAssertFalse(quote.isHidden)
		XCTAssertTrue(keys.first { $0.currentTitle == "q" }?.isHidden == true)
		try tap("#+=")
		XCTAssertFalse(english.isHidden)
		XCTAssertFalse(english.isEnabled)
		XCTAssertEqual(keys.filter { !$0.isHidden && $0.currentTitle == "`" }.count, 1)
		XCTAssertFalse(keys.contains { !$0.isHidden && $0.currentTitle == "^_^" })
		XCTAssertFalse(keys.filter { !$0.isHidden && $0 !== english }.compactMap(\.currentTitle).filter { $0 != "英语" }.contains { $0.unicodeScalars.contains { !$0.isASCII } })
		try tap("[")
		XCTAssertNotNil(keys.first { !$0.isHidden && $0.currentTitle == "[" })
		XCTAssertEqual(controller.document.committed, "helloAbCD1.[")
		XCTAssertNil(controller.document.marked)
		let space = try XCTUnwrap(keys.first { $0.accessibilityIdentifier == "taosu-space" })
		space.sendActions(for: .touchUpInside)
		XCTAssertEqual(controller.document.committed, "helloAbCD1.[ ")
		XCTAssertNotNil(keys.first { !$0.isHidden && $0.currentTitle == "q" })
		try tap("五")
		try tap("a")
		XCTAssertEqual(controller.document.marked, "a")
		try tap("英")
		XCTAssertEqual(controller.document.committed, "helloAbCD1.[ a")
		XCTAssertNil(controller.document.marked)
		try tap("b")
		XCTAssertEqual(controller.document.committed, "helloAbCD1.[ ab")
		XCTAssertNil(controller.document.marked)
		try tap("123")
		space.sendActions(for: .touchUpInside)
		XCTAssertEqual(controller.document.committed, "helloAbCD1.[ ab ")
		XCTAssertNotNil(keys.first { !$0.isHidden && $0.currentTitle == "q" })
		let emoji = try XCTUnwrap(keys.first { $0.accessibilityIdentifier == "taosu-emoji" })
		emoji.sendActions(for: .touchUpInside)
		let panel = try XCTUnwrap(content.subviews.first { $0.accessibilityIdentifier == "taosu-emoji-panel" })
		let returnKey = try XCTUnwrap(panel.subviews.compactMap { $0 as? UIButton }.first { $0.accessibilityIdentifier == "taosu-emoji-return" })
		XCTAssertEqual(returnKey.currentTitle, "英语")
		XCTAssertEqual(returnKey.accessibilityLabel, "返回英文")
		returnKey.sendActions(for: .touchUpInside)
		try tap("c")
		XCTAssertEqual(controller.document.committed, "helloAbCD1.[ ab c")
		try tap("五")
		emoji.sendActions(for: .touchUpInside)
		XCTAssertEqual(returnKey.currentTitle, "五笔")
		XCTAssertEqual(returnKey.accessibilityLabel, "返回五笔")
	}

	func testShiftInputsUppercaseOnceAndDoubleTapLocks() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.loadViewIfNeeded()
		let root = controller.view!
		let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		let shift = try XCTUnwrap(keys.first { $0.accessibilityIdentifier == "taosu-shift" })
		XCTAssertEqual(shift.accessibilityLabel, "大写")
		XCTAssertNil(shift.currentTitle)
		func tap(_ title: String) throws {
			let key = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == title })
			key.sendActions(for: .touchUpInside)
		}
		shift.sendActions(for: .touchUpInside)
		XCTAssertEqual(shift.accessibilityValue, "单次")
		XCTAssertNotNil(keys.first { !$0.isHidden && $0.currentTitle == "A" })
		XCTAssertNil(keys.first { !$0.isHidden && $0.currentTitle == "a" })
		try tap("A")
		XCTAssertEqual(controller.document.committed, "A")
		XCTAssertNil(controller.document.marked)
		XCTAssertNil(shift.accessibilityValue)
		XCTAssertNotNil(keys.first { !$0.isHidden && $0.currentTitle == "a" })
		try tap("b")
		XCTAssertEqual(controller.document.marked, "b")
		controller.textWillChange(nil)
		XCTAssertEqual(controller.document.committed, "Ab")

		shift.sendActions(for: .touchUpInside)
		shift.sendActions(for: .touchUpInside)
		XCTAssertEqual(shift.accessibilityValue, "已锁定")
		XCTAssertTrue(shift.isSelected)
		XCTAssertNotNil(keys.first { !$0.isHidden && $0.currentTitle == "H" })
		try tap("H")
		try tap("I")
		XCTAssertEqual(controller.document.committed, "AbHI")
		XCTAssertNil(controller.document.marked)
		shift.sendActions(for: .touchUpInside)
		XCTAssertNil(shift.accessibilityValue)
		XCTAssertFalse(shift.isSelected)
		XCTAssertNotNil(keys.first { !$0.isHidden && $0.currentTitle == "c" })
		try tap("c")
		XCTAssertEqual(controller.document.marked, "c")
		controller.textWillChange(nil)
		XCTAssertEqual(controller.document.committed, "AbHIc")

		// Entering the symbol page clears a pending one-shot shift; the same key
		// still toggles between digits and the extra symbol page there.
		shift.sendActions(for: .touchUpInside)
		try tap("123")
		XCTAssertEqual(shift.currentTitle, "#+=")
		XCTAssertNil(shift.image(for: .normal))
		shift.sendActions(for: .touchUpInside)
		XCTAssertEqual(shift.currentTitle, "123")
		try tap("五笔")
		XCTAssertEqual(shift.accessibilityLabel, "大写")
		try tap("d")
		XCTAssertEqual(controller.document.marked, "d")
	}

	func testLongPressDeleteKeepsPressedAppearance() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.document.committed = "abcd"
		controller.loadViewIfNeeded()
		let content = try XCTUnwrap(controller.view.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		let delete = try XCTUnwrap(keys.first { $0.accessibilityLabel == "退格" })
		let cap = try XCTUnwrap(delete.subviews.first { $0.layer.cornerRadius == 10 })
		let normal = cap.backgroundColor
		defer { controller.endRepeatingDelete() }
		controller.beginRepeatingDelete()
		XCTAssertEqual(controller.document.committed, "abc")
		XCTAssertNotEqual(cap.backgroundColor, normal, "长按删除期间应保持按下效果")
		controller.endRepeatingDelete()
		XCTAssertEqual(cap.backgroundColor, normal, "松手后应恢复普通外观")

		// Self-caused text changes must not stop the repeating timer.
		controller.document.committed = "abcdefghij"
		controller.document.onDelete = { [weak controller] in controller?.textWillChange(nil) }
		controller.beginRepeatingDelete()
		RunLoop.main.run(until: Date().addingTimeInterval(0.4))
		XCTAssertLessThanOrEqual(controller.document.committed.count, 7, "长按删除应持续触发")
		controller.endRepeatingDelete()
		let remaining = controller.document.committed
		RunLoop.main.run(until: Date().addingTimeInterval(0.2))
		XCTAssertEqual(controller.document.committed, remaining, "松手后应停止重复删除")
		controller.document.onDelete = nil
	}

	func testEdgeGesturesDoNotDelayKeyboardTouches() throws {
		let controller = KeyboardViewController()
		controller.loadViewIfNeeded()
		XCTAssertTrue(controller.preferredScreenEdgesDeferringSystemGestures.contains(.left))
		XCTAssertTrue(controller.preferredScreenEdgesDeferringSystemGestures.contains(.right))

		let parent = UIView()
		let edge = UIScreenEdgePanGestureRecognizer(target: nil, action: nil)
		edge.edges = .left
		parent.addGestureRecognizer(edge)
		let pan = UIPanGestureRecognizer(target: nil, action: nil)
		pan.delaysTouchesBegan = true
		pan.delaysTouchesEnded = true
		pan.cancelsTouchesInView = true
		parent.addGestureRecognizer(pan)
		parent.addSubview(controller.view)

		// Own keyboard gestures must keep their cancellation behavior.
		let content = try XCTUnwrap(controller.view.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let ownGesture = try XCTUnwrap(content.subviews.compactMap { $0 as? UIButton }
			.flatMap { $0.gestureRecognizers ?? [] }
			.compactMap { $0 as? UILongPressGestureRecognizer }.first)
		XCTAssertTrue(ownGesture.cancelsTouchesInView)

		controller.disableEdgeGestureDelays()
		XCTAssertFalse(edge.isEnabled)
		XCTAssertFalse(pan.delaysTouchesBegan)
		XCTAssertFalse(pan.delaysTouchesEnded)
		XCTAssertFalse(pan.cancelsTouchesInView)
		XCTAssertTrue(ownGesture.cancelsTouchesInView)
	}

	func testSymbolPagesMatchSystemWubi() throws {
		XCTAssertEqual(KeyboardViewController.symbolPages.count, 2)
		XCTAssertEqual(KeyboardViewController.symbolPages[0].map { $0.joined() },
			["1234567890", "-/：；（）¥@“”", "。，、？！."])
		XCTAssertEqual(KeyboardViewController.symbolPages[1].map { $0.joined() },
			["【】｛｝#%^*+=", "_—\\｜～《》$&·", "…，、？！'"])
		XCTAssertEqual(KeyboardViewController.symbolPages.map { $0.map(\.count) }, [[10, 10, 6], [10, 10, 6]])
		// Full-width punctuation maps to ASCII for Unicode search queries.
		let ascii = ["：": ":", "；": ";", "（": "(", "）": ")", "¥": "$", "“": "\"", "”": "\"",
			"。": ".", "，": ",", "、": "/", "？": "?", "！": "!", "【": "[", "】": "]",
			"｛": "{", "｝": "}", "｜": "|", "～": "~", "《": "<", "》": ">", "—": "-", "·": ".", "…": "."]
		for (symbol, expected) in ascii {
			XCTAssertEqual(KeyboardViewController.unicodeSymbolValue(for: symbol), expected, symbol)
		}
		XCTAssertEqual(KeyboardViewController.unicodeSymbolValue(for: "&"), "&")

		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.loadViewIfNeeded()
		let root = controller.view!
		root.frame = CGRect(x: 0, y: 0, width: 440, height: 328)
		controller.viewWillLayoutSubviews()
		root.layoutIfNeeded()
		let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		func tap(_ title: String) throws {
			let key = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == title })
			key.sendActions(for: .touchUpInside)
			controller.viewWillLayoutSubviews()
			controller.viewDidLayoutSubviews()
		}
		func visibleTitles() -> Set<String> {
			Set(keys.filter { !$0.isHidden }.compactMap { $0.currentTitle })
		}

		try tap("123")
		let digits = visibleTitles()
		for title in ["1", "2", "3", "4", "5", "6", "7", "8", "9", "0",
			"-", "/", "：", "；", "（", "）", "¥", "@", "“", "”",
			"。", "，", "、", "？", "！", ".", "#+="] {
			XCTAssertTrue(digits.contains(title), "数字页缺少 \(title)")
		}
		for title in [":", ";", "(", ")", "\"", "[", "]", "{", "}", "|", "~"] {
			XCTAssertFalse(digits.contains(title), "数字页不应出现半角 \(title)")
		}
		let row3Y = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "。" }).frame.minY
		let digitsRow3 = keys.filter {
			!$0.isHidden && abs($0.frame.minY - row3Y) < 1
				&& ["。", "，", "、", "？", "！", "."].contains($0.currentTitle ?? "")
		}
		XCTAssertEqual(digitsRow3.count, 6)
		let row3Frames = digitsRow3.map(\.frame).sorted { $0.minX < $1.minX }
		for (index, frame) in row3Frames.enumerated() {
			if index > 0 && index < row3Frames.count - 1 {
				XCTAssertEqual(frame.width, 52.08, accuracy: 0.5, "第三行符号键宽度应对齐系统")
			}
			XCTAssertEqual(frame.height, row3Frames[0].height, accuracy: 0.01)
			if index > 0 {
				XCTAssertEqual(frame.minX, row3Frames[index - 1].maxX, accuracy: 0.01)
			}
		}
		XCTAssertGreaterThan(row3Frames[0].width, row3Frames[1].width)
		XCTAssertGreaterThan(row3Frames[5].width, row3Frames[4].width)

		try tap("#+=")
		let symbols = visibleTitles()
		for title in ["【", "】", "｛", "｝", "#", "%", "^", "*", "+", "=",
			"_", "—", "\\", "｜", "～", "《", "》", "$", "&", "·",
			"…", "，", "、", "？", "！", "'", "123"] {
			XCTAssertTrue(symbols.contains(title), "符号页缺少 \(title)")
		}
		for title in ["[", "]", "{", "}", "|", "~", "<", ">", "€", "£", "1"] {
			XCTAssertFalse(symbols.contains(title), "符号页不应出现 \(title)")
		}
		XCTAssertFalse(symbols.contains("^_^"))
		XCTAssertFalse(keys.contains { !$0.isHidden && $0.accessibilityIdentifier == "颜文字" })
		let amp = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "&" })
		XCTAssertEqual(amp.accessibilityIdentifier, "“与”符号")

		try tap("【")
		XCTAssertEqual(controller.document.committed, "【")
		XCTAssertTrue(visibleTitles().contains("q"), "输入符号后应回到五笔编码键盘")
		try tap("123")
		try tap("#+=")
		try tap("、")
		XCTAssertEqual(controller.document.committed, "【、")
		XCTAssertTrue(visibleTitles().contains("q"))
	}

	func testDoubleSpaceInsertsPeriodWhenEnabled() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.document.committed = "你好"
		controller.loadViewIfNeeded()
		let content = try XCTUnwrap(controller.view.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		let space = try XCTUnwrap(keys.first { $0.subviews.contains { ($0 as? UILabel)?.text == "五" } })
		space.sendActions(for: .touchUpInside)
		XCTAssertEqual(controller.document.committed, "你好 ")
		space.sendActions(for: .touchUpInside)
		XCTAssertEqual(controller.document.committed, "你好。")
		space.sendActions(for: .touchUpInside)
		XCTAssertEqual(controller.document.committed, "你好。 ")
		for _ in 0..<5 { space.sendActions(for: .touchUpInside) }
		XCTAssertEqual(controller.document.committed, "你好。      ")
		controller.document.insertText("再见")
		space.sendActions(for: .touchUpInside)
		space.sendActions(for: .touchUpInside)
		XCTAssertEqual(controller.document.committed, "你好。      再见。")
		controller.periodShortcutEnabled = false
		space.sendActions(for: .touchUpInside)
		space.sendActions(for: .touchUpInside)
		XCTAssertEqual(controller.document.committed, "你好。      再见。  ")
	}

	func testDoubleSpaceRequiresTextBeforeFirstSpace() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		for prefix in ["", " ", "\n", "你好。", "Hello.", "你好，", "Hello!"] {
			let controller = TestKeyboard()
			controller.document.committed = prefix
			controller.loadViewIfNeeded()
			let content = try XCTUnwrap(controller.view.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
			let keys = content.subviews.compactMap { $0 as? UIButton }
			let space = try XCTUnwrap(keys.first { $0.subviews.contains { ($0 as? UILabel)?.text == "五" } })
			for _ in 0..<4 { space.sendActions(for: .touchUpInside) }
			XCTAssertEqual(controller.document.committed, prefix + "    ")
		}
	}

	func testSpaceLongPressDragsCursorWithoutInsertingSpace() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.document.committed = "你好世界"
		controller.loadViewIfNeeded()
		let content = try XCTUnwrap(controller.view.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		let space = try XCTUnwrap(keys.first { $0.subviews.contains { ($0 as? UILabel)?.text == "五" } })
		let gesture = try XCTUnwrap(space.gestureRecognizers?.compactMap { $0 as? UILongPressGestureRecognizer }.first)
		XCTAssertEqual(gesture.minimumPressDuration, 0.45)
		XCTAssertTrue(controller.gestureRecognizerShouldBegin(gesture))

		controller.beginCursorTracking(at: CGPoint(x: 200, y: 0))
		XCTAssertEqual(space.accessibilityValue, "光标拖动")
		XCTAssertEqual(controller.document.adjustments, [])
		// Moving less than one character step does not move the caret yet.
		controller.updateCursorTracking(to: CGPoint(x: 207, y: 0))
		XCTAssertEqual(controller.document.adjustments, [])
		controller.updateCursorTracking(to: CGPoint(x: 212, y: 0))
		XCTAssertEqual(controller.document.adjustments, [1])
		// Drag left past the starting point moves the caret backward.
		controller.updateCursorTracking(to: CGPoint(x: 188, y: 0))
		XCTAssertEqual(controller.document.adjustments, [1, -2])
		// A large single move is split into multiple character offsets.
		controller.updateCursorTracking(to: CGPoint(x: 236, y: 0))
		XCTAssertEqual(controller.document.adjustments, [1, -2, 4])
		controller.endCursorTracking()
		XCTAssertNil(space.accessibilityValue)
		XCTAssertEqual(controller.document.committed, "你好世界")
		XCTAssertNil(controller.document.marked)

		// A pending code uses long-press space for candidate selection, not cursor drag.
		let compose = try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == "z" })
		compose.sendActions(for: .touchUpInside)
		XCTAssertFalse(controller.gestureRecognizerShouldBegin(gesture))
	}

	func testToneOptionsCoverVowelsAndUmlaut() {
		XCTAssertEqual(KeyboardViewController.toneOptions["a"], ["ā", "á", "ǎ", "à"])
		XCTAssertEqual(KeyboardViewController.toneOptions["e"], ["ē", "é", "ě", "è"])
		XCTAssertEqual(KeyboardViewController.toneOptions["i"], ["ī", "í", "ǐ", "ì"])
		XCTAssertEqual(KeyboardViewController.toneOptions["o"], ["ō", "ó", "ǒ", "ò"])
		XCTAssertEqual(KeyboardViewController.toneOptions["u"], ["ū", "ú", "ǔ", "ù"])
		XCTAssertEqual(KeyboardViewController.toneOptions["v"], ["ü", "ǖ", "ǘ", "ǚ", "ǜ"])
		XCTAssertNil(KeyboardViewController.toneOptions["b"])
	}

	func testTonePopupDefaultsAndHorizontalSelection() throws {
		XCTAssertEqual(TonePopupView.defaultSelectedIndex(for: "a", count: 4), 0)
		XCTAssertEqual(TonePopupView.defaultSelectedIndex(for: "e", count: 4), 0)
		XCTAssertEqual(TonePopupView.defaultSelectedIndex(for: "v", count: 5), 0)
		XCTAssertEqual(TonePopupView.defaultSelectedIndex(for: "u", count: 4), 3)
		XCTAssertEqual(TonePopupView.defaultSelectedIndex(for: "i", count: 4), 3)
		XCTAssertEqual(TonePopupView.defaultSelectedIndex(for: "o", count: 4), 3)
		XCTAssertEqual(TonePopupView.defaultSelectedIndex(for: "s", count: 4), 0)
		XCTAssertEqual(TonePopupView.defaultSelectedIndex(for: "a", count: 0), -1)

		// Larger padding and rounded selection cells matching system proportions.
		XCTAssertEqual(TonePopupView.padding, 10)
		XCTAssertGreaterThan(TonePopupView.cellWidth, 40)
		XCTAssertEqual(TonePopupView.width(count: 4), 4 * TonePopupView.cellWidth + 2 * TonePopupView.padding)

		for (letter, options) in KeyboardViewController.toneOptions {
			let popup = TonePopupView(options: options)
			popup.frame = CGRect(x: 40, y: -10, width: TonePopupView.width(count: options.count), height: TonePopupView.bodyHeight)
			popup.selectedIndex = TonePopupView.defaultSelectedIndex(for: String(letter), count: options.count)
			popup.layoutIfNeeded()

			// Finger stays on the original key row well below the popup: y is ignored.
			let keyRowLocalY = popup.bounds.height + 40
			for index in options.indices {
				let centerX = TonePopupView.padding + (CGFloat(index) + 0.5) * TonePopupView.cellWidth
				XCTAssertEqual(popup.optionIndex(at: CGPoint(x: centerX, y: keyRowLocalY)), index)
				XCTAssertEqual(popup.optionIndex(at: CGPoint(x: centerX - TonePopupView.cellWidth * 0.49, y: keyRowLocalY)), index)
				XCTAssertEqual(popup.optionIndex(at: CGPoint(x: centerX + TonePopupView.cellWidth * 0.49, y: keyRowLocalY)), index)
				XCTAssertEqual(popup.optionIndex(at: CGPoint(x: centerX - TonePopupView.cellWidth * 0.51, y: -200)), max(0, index - 1))
				XCTAssertEqual(popup.optionIndex(at: CGPoint(x: centerX + TonePopupView.cellWidth * 0.51, y: 500)), min(options.count - 1, index + 1))
			}
			// Sliding past the ends clamps instead of losing the highlight.
			XCTAssertEqual(popup.optionIndex(at: CGPoint(x: -500, y: keyRowLocalY)), 0)
			XCTAssertEqual(popup.optionIndex(at: CGPoint(x: 5000, y: keyRowLocalY)), options.count - 1)
			// Default highlight is preselected before any movement.
			let defaultIndex = TonePopupView.defaultSelectedIndex(for: String(letter), count: options.count)
			let defaultCenterX = TonePopupView.padding + (CGFloat(defaultIndex) + 0.5) * TonePopupView.cellWidth
			XCTAssertEqual(popup.optionIndex(at: CGPoint(x: defaultCenterX, y: keyRowLocalY)), popup.selectedIndex)

			// The default highlighted cell center lines up with the key center and
			// the bar sits entirely above the pressed key.
			let frame = KeyboardViewController.tonePopupFrame(keyMidX: 220, keyMinY: 300,
				defaultIndex: defaultIndex, count: options.count, containerWidth: 440)
			let selectedCenterX = frame.minX + TonePopupView.padding + (CGFloat(defaultIndex) + 0.5) * TonePopupView.cellWidth
			XCTAssertEqual(selectedCenterX, 220, accuracy: 0.01)
			XCTAssertLessThanOrEqual(frame.maxY, 300)
			if options.count == 4 {
				if letter == "a" || letter == "e" {
					XCTAssertGreaterThan(frame.maxX - 220, 220 - frame.minX)
				} else {
					XCTAssertGreaterThan(220 - frame.minX, frame.maxX - 220)
				}
			}
			// Selected cell's label carries the selected accessibility trait.
			let label = try XCTUnwrap(popup.subviews.compactMap { $0 as? UILabel }.first { $0.accessibilityIdentifier == "taosu-tone-option-\(defaultIndex)" })
			XCTAssertTrue(label.accessibilityTraits.contains(.selected))
		}
		// Every row uses the same fixed height and padding; no row is special.
		XCTAssertEqual(TonePopupView.bodyHeight, 46.5, accuracy: 0.01)
		XCTAssertEqual(TonePopupView.verticalPadding, 6)
		XCTAssertEqual(TonePopupView.cellHeight, 34.5, accuracy: 0.01)
		XCTAssertEqual(TonePopupView.boxCornerRadius, 8)
		let topRowFrame = KeyboardViewController.tonePopupFrame(keyMidX: 220, keyMinY: 53,
			defaultIndex: 0, count: 4, containerWidth: 440)
		let lowerFrame = KeyboardViewController.tonePopupFrame(keyMidX: 220, keyMinY: 300,
			defaultIndex: 0, count: 4, containerWidth: 440)
		XCTAssertEqual(topRowFrame.minY, 4, accuracy: 0.01)
		XCTAssertEqual(topRowFrame.maxY, 50.5, accuracy: 0.01)
		XCTAssertEqual(lowerFrame.maxY, 297.5, accuracy: 0.01)
		XCTAssertEqual(topRowFrame.height, lowerFrame.height)
		XCTAssertEqual(topRowFrame.height, TonePopupView.bodyHeight)
		XCTAssertEqual(topRowFrame.width, TonePopupView.width(count: 4))
		// Compensated hosts only leave 36pt above the first row: the bar keeps
		// the same height, sits at y = 0 and stays above all key glyphs.
		let compactFrame = KeyboardViewController.tonePopupFrame(keyMidX: 220, keyMinY: 36,
			defaultIndex: 0, count: 4, containerWidth: 440)
		XCTAssertEqual(compactFrame.minY, 0)
		XCTAssertEqual(compactFrame.maxY, 46.5, accuracy: 0.01)
		XCTAssertEqual(compactFrame.height, lowerFrame.height)
		XCTAssertLessThan(compactFrame.maxY, 49.67, "底边应高于首排字母最高点 i 的 674.67 - 625")
		// Screen-edge clamping keeps the whole bar on screen.
		let edgeFrame = KeyboardViewController.tonePopupFrame(keyMidX: 8, keyMinY: 300, defaultIndex: 0, count: 4, containerWidth: 440)
		XCTAssertGreaterThanOrEqual(edgeFrame.minX, 4)
		XCTAssertLessThanOrEqual(edgeFrame.maxX, 436)
	}

	func testKeyHitAreasFillAdjacentGaps() throws {
		let controller = KeyboardViewController()
		controller.loadViewIfNeeded()
		let root = controller.view!
		root.frame = CGRect(x: 0, y: 0, width: 402, height: 328)
		controller.viewWillLayoutSubviews()
		root.layoutIfNeeded()
		let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		func key(_ title: String) throws -> UIButton {
			try XCTUnwrap(keys.first { !$0.isHidden && $0.currentTitle == title })
		}
		let q = try key("q")
		let w = try key("w")
		let a = try key("a")
		let m = try key("m")
		let delete = try XCTUnwrap(keys.first { !$0.isHidden && $0.accessibilityLabel == "退格" })
		let l = try key("l")
		// The blank margins beside row 2's a and l belong to those keys.
		XCTAssertEqual(a.frame.minX, 0, accuracy: 0.01)
		XCTAssertEqual(l.frame.maxX, 402, accuracy: 0.01)
		XCTAssertTrue(content.hitTest(CGPoint(x: 1, y: a.frame.midY), with: nil) === a)
		XCTAssertTrue(content.hitTest(CGPoint(x: 401, y: l.frame.midY), with: nil) === l)
		// Adjacent keys now abut with zero spacing; the invisible margin is
		// inside each button, so real touches stay inside the button bounds.
		XCTAssertEqual(w.frame.minX, q.frame.maxX, accuracy: 0.01)
		XCTAssertTrue(content.hitTest(CGPoint(x: q.frame.maxX - 1, y: q.frame.midY), with: nil) === q)
		XCTAssertTrue(content.hitTest(CGPoint(x: w.frame.minX + 1, y: w.frame.midY), with: nil) === w)
		// Wider gaps (e.g. m next to backspace) split at their midpoint too.
		XCTAssertEqual(delete.frame.minX, m.frame.maxX, accuracy: 0.01)
		XCTAssertTrue(content.hitTest(CGPoint(x: m.frame.maxX - 1, y: m.frame.midY), with: nil) === m)
		XCTAssertTrue(content.hitTest(CGPoint(x: delete.frame.minX + 1, y: delete.frame.midY), with: nil) === delete)
		// Row gaps are filled from both sides.
		XCTAssertEqual(q.frame.maxY, a.frame.minY, accuracy: 0.01)
		let sharedX = (max(q.frame.minX, a.frame.minX) + min(q.frame.maxX, a.frame.maxX)) / 2
		XCTAssertTrue(content.hitTest(CGPoint(x: sharedX, y: q.frame.maxY - 1), with: nil) === q)
		XCTAssertTrue(content.hitTest(CGPoint(x: sharedX, y: a.frame.minY + 1), with: nil) === a)
		// The top row does not extend up into the candidate strip.
		let above = CGPoint(x: q.frame.midX, y: q.frame.minY - 1)
		XCTAssertFalse(q.point(inside: q.convert(above, from: content), with: nil))
		// The visible cap stays inset inside the enlarged button.
		XCTAssertGreaterThan(q.bounds.width, q.titleLabel?.frame.width ?? 0)
		XCTAssertGreaterThan(m.bounds.width, m.titleLabel?.frame.width ?? 0)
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
			let strip = try XCTUnwrap(content.subviews.first { $0.accessibilityIdentifier == "taosu-candidates" } as? UICollectionView)
			XCTAssertEqual(height.constant, 273)
			let layout = try XCTUnwrap(strip.collectionViewLayout as? UICollectionViewFlowLayout)
			XCTAssertEqual(strip.frame.minY, 0)
			XCTAssertEqual(strip.frame.height, 46)
			XCTAssertEqual(layout.sectionInset.top, 8)
		}
	}

	func testTopInsetIsFixedForEveryPresentation() throws {
		guard #available(iOS 26.0, *),
			KeyboardViewController.hasSystemFooter(idiom: UIDevice.current.userInterfaceIdiom, screenSize: UIScreen.main.bounds.size)
		else { throw XCTSkip("Requires a phone with the system keyboard footer") }
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		let root = controller.view!
		let height = try XCTUnwrap(root.constraints.first { $0.identifier == "TaosuKeyboardContentHeight" })
		let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let strip = try XCTUnwrap(content.subviews.first { $0.accessibilityIdentifier == "taosu-candidates" } as? UICollectionView)
		let layout = try XCTUnwrap(strip.collectionViewLayout as? UICollectionViewFlowLayout)
		// Keep the same controller and document across dismissal. Host height
		// changes must never remove the candidate padding or shorten our request.
		for allocated: CGFloat in [256, 273, 273, 256, 273] {
			controller.beginAppearanceTransition(true, animated: false)
			XCTAssertEqual(height.constant, KeyboardViewController.totalHeight(width: root.bounds.width, showsGlobe: false))
			root.frame = CGRect(x: 0, y: 0, width: 440, height: allocated)
			controller.endAppearanceTransition()
			root.layoutIfNeeded()
			XCTAssertEqual(height.constant, 273)
			XCTAssertEqual(layout.sectionInset.top, 8)
			XCTAssertEqual(strip.frame.height - layout.sectionInset.top - layout.sectionInset.bottom, 30)
			controller.beginAppearanceTransition(false, animated: false)
			controller.endAppearanceTransition()
		}
	}

	func testTopInsetIsFixedAcrossControllersForTheSameDocument() throws {
		guard #available(iOS 26.0, *),
			KeyboardViewController.hasSystemFooter(idiom: UIDevice.current.userInterfaceIdiom, screenSize: UIScreen.main.bounds.size)
		else { throw XCTSkip("Requires a phone with the system keyboard footer") }
		final class TestKeyboard: KeyboardViewController {
			let document: CompositionDocument
			init(document: CompositionDocument) {
				self.document = document
				super.init(nibName: nil, bundle: nil)
			}
			required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let document = CompositionDocument()
		for _ in 0..<3 {
			let controller = TestKeyboard(document: document)
			let root = controller.view!
			controller.beginAppearanceTransition(true, animated: false)
			root.frame = CGRect(x: 0, y: 0, width: 440, height: 273)
			controller.endAppearanceTransition()
			root.layoutIfNeeded()
			XCTAssertEqual(root.constraints.first { $0.identifier == "TaosuKeyboardContentHeight" }?.constant, 273)
			let content = try XCTUnwrap(root.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
			let strip = try XCTUnwrap(content.subviews.first { $0.accessibilityIdentifier == "taosu-candidates" } as? UICollectionView)
			let layout = try XCTUnwrap(strip.collectionViewLayout as? UICollectionViewFlowLayout)
			XCTAssertEqual(layout.sectionInset.top, 8)
			controller.beginAppearanceTransition(false, animated: false)
			controller.endAppearanceTransition()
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


	func testKeyboardIconsUseTemplateRendering() throws {
		final class TestKeyboard: KeyboardViewController {
			let document = CompositionDocument()
			override var textDocumentProxy: UITextDocumentProxy { document }
		}
		let controller = TestKeyboard()
		controller.loadViewIfNeeded()
		let content = try XCTUnwrap(controller.view.subviews.first { $0.accessibilityIdentifier == "taosu-keyboard-content" })
		let keys = content.subviews.compactMap { $0 as? UIButton }
		let icons = [
			try XCTUnwrap(keys.first { $0.accessibilityLabel == "大写" }),
			try XCTUnwrap(keys.first { $0.accessibilityIdentifier == "taosu-emoji" }),
			try XCTUnwrap(keys.first { $0.accessibilityLabel == "退格" }),
			try XCTUnwrap(keys.first { $0.accessibilityLabel == "换行" })
		]
		for key in icons {
			let image = try XCTUnwrap(key.image(for: .normal))
			XCTAssertEqual(image.renderingMode, .alwaysTemplate, key.accessibilityLabel ?? "")
			XCTAssertEqual(key.imageView?.tintColor, key.tintColor, key.accessibilityLabel ?? "")
			XCTAssertEqual(key.imageView?.alpha, 1)
			let cap = try XCTUnwrap(key.subviews.first { $0.layer.cornerRadius == 10 })
			let imageView = try XCTUnwrap(key.imageView)
			let capIndex = try XCTUnwrap(key.subviews.firstIndex(of: cap))
			let imageIndex = try XCTUnwrap(key.subviews.firstIndex(of: imageView))
			XCTAssertGreaterThan(imageIndex, capIndex, "\(key.accessibilityLabel ?? "") 图标不应被按键底色盖住")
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
	var adjustments: [Int] = []
	var onDelete: (() -> Void)?
	func insertText(_ text: String) { marked = nil; committed += text }
	func deleteBackward() {
		if !committed.isEmpty { committed.removeLast() }
		onDelete?()
	}
	func adjustTextPosition(byCharacterOffset offset: Int) { adjustments.append(offset) }
	func setMarkedText(_ markedText: String, selectedRange: NSRange) {
		marked = markedText
	}
	func unmarkText() { committed += marked ?? ""; marked = nil }
}

@MainActor
final class KeyboardCompositionTests: XCTestCase {
	private final class UIKitDocument: NSObject, UITextDocumentProxy {
		let editor = UITextView()
		let documentIdentifier = UUID()
		var documentContextBeforeInput: String? { (editor.text as NSString).substring(to: editor.selectedRange.location) }
		var documentContextAfterInput: String? { (editor.text as NSString).substring(from: NSMaxRange(editor.selectedRange)) }
		var selectedText: String? { editor.selectedRange.length == 0 ? nil : (editor.text as NSString).substring(with: editor.selectedRange) }
		var documentInputMode: UITextInputMode? { nil }
		var hasText: Bool { editor.hasText }
		var emptyMarkedCalls = 0
		var unmarkCalls = 0
		func insertText(_ text: String) { editor.insertText(text) }
		func deleteBackward() { editor.deleteBackward() }
		func adjustTextPosition(byCharacterOffset offset: Int) { editor.selectedRange.location += offset }
		func setMarkedText(_ markedText: String, selectedRange: NSRange) {
			if markedText.isEmpty { emptyMarkedCalls += 1 }
			editor.setMarkedText(markedText, selectedRange: selectedRange)
		}
		func unmarkText() { unmarkCalls += 1; editor.unmarkText() }
	}

	func testUIKitReplacementAndCancellationKeepSurroundingTextAndCaret() {
		let document = UIKitDocument()
		let composition = KeyboardComposition()
		document.editor.text = "前😀后"
		document.editor.selectedRange = NSRange(location: 3, length: 0)
		composition.update(code: "i", commit: "", proxy: document)
		composition.update(code: "imde", commit: "", proxy: document)
		composition.update(code: "", commit: "没有", proxy: document)
		XCTAssertEqual(document.editor.text, "前😀没有后")
		XCTAssertEqual(document.editor.selectedRange, NSRange(location: 5, length: 0))
		XCTAssertNil(document.editor.markedTextRange)
		composition.update(code: "i", commit: "", proxy: document)
		composition.update(code: "", commit: "", proxy: document)
		XCTAssertEqual(document.editor.text, "前😀没有后")
		XCTAssertEqual(document.editor.selectedRange, NSRange(location: 5, length: 0))
		XCTAssertNil(document.editor.markedTextRange)
		composition.update(code: "hello", commit: "", proxy: document)
		composition.update(code: "", commit: "hello", proxy: document)
		XCTAssertEqual(document.editor.text, "前😀没有hello后")
		XCTAssertEqual(document.editor.selectedRange, NSRange(location: 10, length: 0))
		XCTAssertEqual(document.emptyMarkedCalls, 1, "只有取消编码才清空预编辑")
		XCTAssertEqual(document.unmarkCalls, 3)
	}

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
		RunLoop.main.run(until: Date().addingTimeInterval(1))
		try tap("a")
		RunLoop.main.run(until: Date().addingTimeInterval(2.5))
		controller.textWillChange(nil)
		for letter in "imde" { try tap(String(letter)) }
		RunLoop.main.run(until: Date().addingTimeInterval(3.6))
		XCTAssertEqual(bar.numberOfItems(inSection: 0), local + 1)
		XCTAssertEqual(controller.document.marked, "imde")
		controller.viewWillDisappear(false)
	}

}
