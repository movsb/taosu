import XCTest

final class KeyboardWindowTests: XCTestCase {
	func testCompositionCommitAcrossKeyboardSwitches() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		if !app.otherElements["taosu-keyboard"].waitForExistence(timeout: 2) { selectTaosu(in: app) }
		for cycle in 1...3 {
			for letter in "imde" { app.buttons[String(letter)].tap() }
			app.buttons["taosu-space"].tap()
			XCTAssertTrue(app.buttons["原码"].waitForNonExistence(timeout: 3))
			XCTAssertEqual(field.value as? String, String(repeating: "没有", count: cycle))
			globe(in: app).tap()
			selectTaosu(in: app)
		}
		capture("切换键盘后连续选词上屏", app: app)
	}

	private func globe(in app: XCUIApplication) -> XCUIElement {
		app.buttons.matching(NSPredicate(format: "label MATCHES[c] %@", "Next keyboard|下一个键盘|下一键盘|切换系统键盘")).firstMatch
	}

	private func selectTaosu(in app: XCUIApplication) {
		let switcher = globe(in: app)
		XCTAssertTrue(switcher.waitForExistence(timeout: 5), app.debugDescription)
		let choice = app.tables.staticTexts["桃酥"]
		// A long press during the system keyboard's transition can be lost.
		for _ in 0..<2 {
			switcher.press(forDuration: 1)
			if choice.waitForExistence(timeout: 3) { break }
		}
		XCTAssertTrue(choice.exists, app.debugDescription)
		choice.tap()
		XCTAssertTrue(app.otherElements["taosu-keyboard"].waitForExistence(timeout: 5), app.debugDescription)
	}

	private func hostHeight(in app: XCUIApplication) -> CGFloat {
		let switcher = globe(in: app)
		let frames = app.otherElements.containing(.button, identifier: switcher.label)
			.allElementsBoundByIndex.map { $0.frame }.filter {
				$0.minY > 100 && abs($0.maxY - app.frame.maxY) < 2 && abs($0.width - app.frame.width) < 2
			}
		XCTAssertFalse(frames.isEmpty, app.debugDescription)
		return frames.map { $0.height }.max() ?? 0
	}

	private func capture(_ name: String, app: XCUIApplication) {
		let screenshot = XCTAttachment(screenshot: app.screenshot())
		screenshot.name = name
		screenshot.lifetime = .keepAlways
		add(screenshot)
	}

	// Fresh simulator runtimes have no third-party keyboards enabled.
	func test00EnableKeyboardInSimulatorSettings() {
		continueAfterFailure = false
		let settings = XCUIApplication(bundleIdentifier: "com.apple.Preferences")
		settings.launch()
		for _ in 0..<5 {
			let back = settings.navigationBars.buttons.matching(NSPredicate(format: "label IN %@", ["Settings", "General", "Keyboard", "设置", "通用", "键盘"])).firstMatch
			if !back.exists { break }
			back.tap()
		}
		func open(_ names: [String]) {
			let rowNames = NSCompoundPredicate(orPredicateWithSubpredicates: names.map { NSPredicate(format: "label BEGINSWITH %@", $0) })
			let cell = settings.cells.matching(rowNames).firstMatch
			let item = cell.exists ? cell : settings.staticTexts.matching(NSPredicate(format: "label IN %@", names)).firstMatch
			for _ in 0..<6 {
				if item.exists {
					let frame = item.frame
					if frame.width > 0 && frame.height > 0 && frame.midY > 130 && frame.midY < settings.frame.maxY - 40 { break }
					if frame.midY < 130 {
						settings.swipeDown()
						continue
					}
				}
				settings.swipeUp()
			}
			XCTAssertTrue(item.waitForExistence(timeout: 5), settings.debugDescription)
			let frame = item.frame
			print("Settings row: \(names), frame: \(frame)")
			settings.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: frame.midX, dy: frame.midY)).tap()
		}
		open(["General", "通用"])
		open(["Keyboard", "键盘"])
		open(["Keyboards", "键盘"])
		if !settings.staticTexts["桃酥"].exists {
			open(["Add New Keyboard", "Add New Keyboard…", "Add New Keyboard...", "添加新键盘…", "添加新键盘..."])
			open(["桃酥"])
		}
		XCTAssertTrue(settings.staticTexts["桃酥"].waitForExistence(timeout: 5), settings.debugDescription)
	}

	func testExtensionWindowHeightAcrossKeyboardSwitches() throws {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		let keyboard = app.otherElements["taosu-keyboard"]
		if !keyboard.waitForExistence(timeout: 2) { selectTaosu(in: app) }
		globe(in: app).tap()
		XCTAssertTrue(app.keyboards.firstMatch.waitForExistence(timeout: 5))
		let nativeHostHeight = hostHeight(in: app)
		let nativeFirstKeyTop = app.keys["q"].frame.minY
		capture("系统自带键盘的参考高度", app: app)
		selectTaosu(in: app)
		let initialHeight = keyboard.frame.height
		let initialHostHeight = hostHeight(in: app)
		XCTAssertEqual(app.buttons["q"].frame.minY, nativeFirstKeyTop - 7, accuracy: 3, "普通模式首排按键位置")
		XCTAssertTrue(abs(initialHostHeight - nativeHostHeight) <= 1 || abs(initialHostHeight - nativeHostHeight - 17) <= 1, "宿主可能额外添加 17 点顶栏")
		let enter = app.buttons["换行"]
		XCTAssertTrue(enter.exists)
		capture("首次显示的真实扩展窗口", app: app)
		XCTAssertLessThanOrEqual(initialHeight, 310, "扩展内容窗口不应额外保留系统底栏的高度")
		XCTAssertLessThanOrEqual(keyboard.frame.maxY - enter.frame.maxY, 12, "空格行下方不应留下大片空白")
		for cycle in 0..<5 {
			globe(in: app).tap()
			selectTaosu(in: app)
			let hostDifference = hostHeight(in: app) - nativeHostHeight
			XCTAssertTrue(abs(hostDifference) <= 1 || abs(hostDifference - 17) <= 1, "宿主可能额外添加 17 点顶栏")
			XCTAssertEqual(keyboard.frame.height, initialHeight, accuracy: 2, "第 \(cycle + 1) 次切换后窗口高度改变")
			XCTAssertLessThanOrEqual(keyboard.frame.maxY - enter.frame.maxY, 12)
		}
		capture("连续切换五次后的真实扩展窗口", app: app)
	}
	private struct LayoutSample {
		let candidate: CGRect
		let root: CGRect
		let host: CGFloat
		let firstKeyTop: CGFloat
	}

	private func candidateSpacing(_ app: XCUIApplication, _ name: String) throws -> LayoutSample {
		let candidate = app.descendants(matching: .any).matching(identifier: "taosu-candidate-0").firstMatch
		XCTAssertTrue(candidate.waitForExistence(timeout: 5))
		let box = candidate.frame
		capture(name, app: app)
		let host = hostHeight(in: app)
		let spacing = box.minY - (app.frame.maxY - host)
		let keyboard = app.otherElements["taosu-keyboard"]
		let root = keyboard.frame
		let firstKeyTop = app.buttons["q"].frame.minY
		print("CANDIDATE \(name) \(box) gap \(spacing) host \(host) root \(root) firstKey \(firstKeyTop) \(keyboard.value ?? "-")")
		return LayoutSample(candidate: box, root: root, host: host, firstKeyTop: firstKeyTop)
	}

	func testNativeEntry() {
		let app = XCUIApplication()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		app.launch()
		field.tap()
		if app.otherElements["taosu-keyboard"].waitForExistence(timeout: 2) {
			globe(in: app).tap()
			app.launch()
			field.tap()
		}
		selectTaosu(in: app)
		app.buttons["i"].tap()
		print("ENTRY", app.otherElements["taosu-keyboard"].value ?? "-")
	}

	func testCandidateTopAcrossKeyboardSwitch() throws {
		continueAfterFailure = false
		let app = XCUIApplication()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		let keyboard = app.otherElements["taosu-keyboard"]
		var baseline: LayoutSample?
		func showKeyboard() {
			app.launch()
			XCTAssertTrue(field.waitForExistence(timeout: 10))
			field.tap()
		}
		func sample(_ name: String) throws {
			XCTAssertTrue(keyboard.waitForExistence(timeout: 5))
			for letter in "imya" { app.buttons[String(letter)].tap() }
			let measured = try candidateSpacing(app, name)
			if #available(iOS 26.0, *) {
				XCTAssertEqual(measured.candidate.minY - measured.root.minY, 8, accuracy: 1, "\(name) 顶部留白")
				XCTAssertEqual(measured.candidate.height, 30, accuracy: 1, "\(name) 候选行高度")
				XCTAssertEqual(measured.firstKeyTop, measured.root.minY + 46, accuracy: 1, "\(name) 首排按键位置")
			}
			if let baseline {
				XCTAssertEqual(measured.candidate.height, baseline.candidate.height, accuracy: 1, "\(name) 候选词框高度变化")
				XCTAssertEqual(measured.root.maxY, baseline.root.maxY, accuracy: 1, "\(name) 扩展窗口底边位置变化")
				XCTAssertEqual(measured.root.height, baseline.root.height, accuracy: 1, "\(name) 扩展内容高度变化")
			} else {
				baseline = measured
			}
			app.buttons["原码"].tap()
		}
		showKeyboard()
		if !keyboard.waitForExistence(timeout: 3) {
			selectTaosu(in: app)
			try sample("从系统切入")
			showKeyboard()
		}
		try sample("直接显示")
		func reopen() {
			app.staticTexts["dismiss-for-probe"].tap()
			XCTAssertTrue(keyboard.waitForNonExistence(timeout: 4))
			field.tap()
		}
		reopen()
		try sample("收起后直接显示")
		globe(in: app).tap()
		selectTaosu(in: app)
		try sample("切换返回")
		reopen()
		try sample("切换后收起再弹出")
		showKeyboard()
		try sample("再次直接显示")
		globe(in: app).tap()
		selectTaosu(in: app)
		try sample("再次切换")
		globe(in: app).tap()
		showKeyboard()
		selectTaosu(in: app)
		try sample("从系统切入")

	}

	func testCandidateRendering() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		if !app.otherElements["taosu-keyboard"].waitForExistence(timeout: 2) { selectTaosu(in: app) }
		for letter in "im" { app.buttons[String(letter)].tap() }
		XCTAssertTrue(app.buttons["原码"].waitForExistence(timeout: 5))
		let strip = app.collectionViews["taosu-candidates"]
		XCTAssertTrue(strip.exists)
		let third = strip.descendants(matching: .any).matching(identifier: "taosu-candidate-2").firstMatch
		let originalX = third.frame.minX
		capture("连续候选首次显示", app: app)
		let start = strip.coordinate(withNormalizedOffset: CGVector(dx: 0.8, dy: 0.5))
		let end = strip.coordinate(withNormalizedOffset: CGVector(dx: 0.66, dy: 0.5))
		start.press(forDuration: 0.05, thenDragTo: end, withVelocity: .slow, thenHoldForDuration: 0.3)
		let movement = originalX - third.frame.minX
		XCTAssertGreaterThan(movement, 10, "短距离拖动也应移动候选词")
		XCTAssertLessThan(movement, strip.frame.width * 0.3, "不应吸附或跳转一整页")
		capture("松手后保持连续偏移", app: app)
		strip.swipeLeft()
		XCTAssertGreaterThan(strip.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH %@", "taosu-candidate-")).count, 0)
		strip.swipeRight()
		strip.descendants(matching: .any).matching(identifier: "taosu-candidate-1").firstMatch.tap()
		XCTAssertEqual(field.value as? String, "没有")
		globe(in: app).tap()
		selectTaosu(in: app)
		for letter in "im" { app.buttons[String(letter)].tap() }
		capture("切换输入法后的顶部圆角", app: app)
	}

	func testFirstKeyStaysInComposition() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		let keyboard = app.otherElements["taosu-keyboard"]
		if !keyboard.exists && !keyboard.waitForExistence(timeout: 2) { selectTaosu(in: app) }
		app.buttons["i"].tap()
		XCTAssertTrue(app.buttons["原码"].waitForExistence(timeout: 3))
		for letter in "mde" { app.buttons[String(letter)].tap() }
		let word = app.collectionViews["taosu-candidates"].descendants(matching: .any)
			.matching(NSPredicate(format: "label == %@", "没有")).firstMatch
		XCTAssertTrue(word.waitForExistence(timeout: 3))
		word.tap()
		XCTAssertEqual(field.value as? String, "没有")
		app.staticTexts["dismiss-for-probe"].tap()
		XCTAssertTrue(keyboard.waitForNonExistence(timeout: 4))
		field.tap()
		app.buttons["a"].tap()
		let first = app.descendants(matching: .any).matching(identifier: "taosu-candidate-0").firstMatch
		XCTAssertTrue(first.waitForExistence(timeout: 3))
		let candidate = first.label
		first.tap()
		// Tapping the field can put the caret on either side of the word.
		let text = field.value as? String
		XCTAssertTrue(text == "没有" + candidate || text == candidate + "没有", field.debugDescription)
	}

	func testWubiOnlyAndReturnCommitsCode() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		if !app.otherElements["taosu-keyboard"].waitForExistence(timeout: 2) { selectTaosu(in: app) }
		XCTAssertFalse(app.buttons["切换拼音"].exists)
		XCTAssertFalse(app.buttons["切换英文"].exists)
		for letter in "imde" { app.buttons[String(letter)].tap() }
		let rawReturn = app.buttons["原码"]
		XCTAssertTrue(rawReturn.waitForExistence(timeout: 5))
		rawReturn.tap()
		XCTAssertEqual(field.value as? String, "imde")
		for letter in "hello" { app.buttons[String(letter)].tap() }
		rawReturn.tap()
		XCTAssertEqual(field.value as? String, "imdehello")
		capture("五笔键盘回车提交原编码", app: app)
	}

	func testKeyGapTapsReachNeighboringKey() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		if !app.otherElements["taosu-keyboard"].waitForExistence(timeout: 2) { selectTaosu(in: app) }
		let m = app.buttons["m"]
		let delete = app.buttons["退格"]
		XCTAssertTrue(m.waitForExistence(timeout: 3))
		XCTAssertTrue(delete.exists)
		XCTAssertEqual(delete.frame.minX, m.frame.maxX, accuracy: 0.5)
		// A tap in the invisible margin right of m (still inside its button) types m.
		app.coordinate(withNormalizedOffset: .zero)
			.withOffset(CGVector(dx: m.frame.maxX - 2, dy: m.frame.midY)).tap()
		let rawReturn = app.buttons["原码"]
		XCTAssertTrue(rawReturn.waitForExistence(timeout: 3), "按 m 右侧空隙应输入 m")
		rawReturn.tap()
		XCTAssertEqual(field.value as? String, "m")
		// A tap in the invisible margin left of delete (still inside its button)
		// backspaces the committed character.
		app.coordinate(withNormalizedOffset: .zero)
			.withOffset(CGVector(dx: delete.frame.minX + 2, dy: delete.frame.midY)).tap()
		XCTAssertEqual(field.value as? String ?? "", "")
	}

	func testShiftInputsUppercaseAndLocks() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		if !app.otherElements["taosu-keyboard"].waitForExistence(timeout: 2) { selectTaosu(in: app) }
		XCTAssertFalse(app.buttons["符"].exists)
		let shift = app.buttons["大写"]
		XCTAssertTrue(shift.exists)
		XCTAssertEqual(shift.value as? String, nil)
		shift.tap()
		XCTAssertEqual(shift.value as? String, "单次")
		XCTAssertTrue(app.buttons["A"].waitForExistence(timeout: 2))
		XCTAssertFalse(app.buttons["a"].exists)
		app.buttons["A"].tap()
		XCTAssertEqual(field.value as? String, "A")
		XCTAssertEqual(shift.value as? String, nil)
		XCTAssertTrue(app.buttons["a"].waitForExistence(timeout: 2))
		shift.doubleTap()
		XCTAssertEqual(shift.value as? String, "已锁定")
		XCTAssertTrue(app.buttons["H"].waitForExistence(timeout: 2))
		app.buttons["H"].tap()
		app.buttons["I"].tap()
		XCTAssertEqual(field.value as? String, "AHI")
		shift.tap()
		XCTAssertEqual(shift.value as? String, nil)
		XCTAssertTrue(app.buttons["b"].waitForExistence(timeout: 2))
		app.buttons["b"].tap()
		let rawReturn = app.buttons["原码"]
		XCTAssertTrue(rawReturn.waitForExistence(timeout: 5))
		rawReturn.tap()
		XCTAssertEqual(field.value as? String, "AHIb")
		capture("上箭头大写输入，双击锁定", app: app)
	}

	func testSymbolReturnsToWubi() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		if !app.otherElements["taosu-keyboard"].waitForExistence(timeout: 2) { selectTaosu(in: app) }
		app.buttons["123"].tap()
		XCTAssertTrue(app.buttons["1"].waitForExistence(timeout: 3))
		app.buttons["1"].tap()
		XCTAssertFalse(app.buttons["q"].waitForExistence(timeout: 1), "数字后应留在数字符号页")
		XCTAssertTrue(app.buttons["#+="].exists)
		XCTAssertEqual(field.value as? String, "1")
		app.buttons["#+="].tap()
		XCTAssertTrue(app.buttons["【"].waitForExistence(timeout: 3))
		app.buttons["【"].tap()
		XCTAssertTrue(app.buttons["q"].waitForExistence(timeout: 3), "符号后应回到五笔编码键盘")
		XCTAssertTrue(app.buttons["123"].exists)
		XCTAssertEqual(field.value as? String, "1【")
		app.buttons["123"].tap()
		XCTAssertTrue(app.buttons["/"].waitForExistence(timeout: 3))
		app.buttons["/"].tap()
		XCTAssertTrue(app.buttons["q"].waitForExistence(timeout: 3), "普通符号后也应回到五笔编码键盘")
		XCTAssertEqual(field.value as? String, "1【/")
	}

	func testUnicodeSearchLongPress() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		let keyboard = app.otherElements["taosu-keyboard"]
		if !keyboard.waitForExistence(timeout: 2) { selectTaosu(in: app) }
		let searchKey = app.buttons["表情符号"]
		XCTAssertTrue(searchKey.waitForExistence(timeout: 2), app.debugDescription)
		searchKey.press(forDuration: 0.7)
		XCTAssertTrue(app.buttons["q"].waitForExistence(timeout: 2), app.debugDescription)
		XCTAssertFalse(app.buttons["取消"].exists)
		for letter in "command" { app.buttons[String(letter)].tap() }
		let result = app.descendants(matching: .any).matching(identifier: "taosu-candidate-0").firstMatch
		XCTAssertTrue(result.waitForExistence(timeout: 5), app.debugDescription)
		XCTAssertTrue(result.label.contains("⌘"), result.label)
		XCTAssertTrue(result.label.contains("U+2318"), result.label)
		result.tap()
		let predicate = NSPredicate(format: "value == %@", "⌘")
		expectation(for: predicate, evaluatedWith: field)
		waitForExpectations(timeout: 4)
		XCTAssertTrue(app.buttons["q"].waitForExistence(timeout: 2), app.debugDescription)
		capture("长按表情键搜索 Unicode 字符", app: app)
	}

	func testEmojiPaletteReturnsToWubi() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		if !app.otherElements["taosu-keyboard"].waitForExistence(timeout: 2) { selectTaosu(in: app) }
		let emojiKey = app.buttons["表情符号"]
		XCTAssertTrue(emojiKey.waitForExistence(timeout: 2), app.debugDescription)
		emojiKey.tap()
		let panel = app.otherElements["taosu-emoji-panel"]
		XCTAssertTrue(panel.waitForExistence(timeout: 3), app.debugDescription)
		let face = app.descendants(matching: .any).matching(identifier: "taosu-emoji-0-0").firstMatch
		XCTAssertTrue(face.waitForExistence(timeout: 3), app.debugDescription)
		XCTAssertEqual(face.label, "😀")
		let returnKey = app.buttons.matching(identifier: "taosu-emoji-return").firstMatch
		let deleteKey = app.buttons.matching(identifier: "taosu-emoji-delete").firstMatch
		XCTAssertTrue(returnKey.waitForExistence(timeout: 2), app.debugDescription)
		XCTAssertEqual(returnKey.label, "返回五笔")
		XCTAssertLessThan(returnKey.frame.minX, deleteKey.frame.minX, "返回键应是底栏最左侧的按键")
		XCTAssertEqual(panel.value as? String, "笑脸")
		// Swipe horizontally from a blank gap between emoji glyphs: switch group.
		let blankStart = panel.coordinate(withNormalizedOffset: CGVector(dx: 0.85, dy: 0.333))
		let blankEnd = panel.coordinate(withNormalizedOffset: CGVector(dx: 0.15, dy: 0.333))
		blankStart.press(forDuration: 0.05, thenDragTo: blankEnd, withVelocity: .fast, thenHoldForDuration: 0)
		expectation(for: NSPredicate(format: "value == %@", "人物"), evaluatedWith: panel)
		waitForExpectations(timeout: 3)
		let peopleGrid = app.collectionViews["taosu-emoji-grid-1"]
		expectation(for: NSPredicate(block: { _, _ in abs(peopleGrid.frame.minX) < 2 }), evaluatedWith: panel)
		waitForExpectations(timeout: 3)
		blankEnd.press(forDuration: 0.05, thenDragTo: blankStart, withVelocity: .fast, thenHoldForDuration: 0)
		expectation(for: NSPredicate(format: "value == %@", "笑脸"), evaluatedWith: panel)
		waitForExpectations(timeout: 3)
		let smileGrid = app.collectionViews["taosu-emoji-grid-0"]
		expectation(for: NSPredicate(block: { _, _ in abs(smileGrid.frame.minX) < 2 }), evaluatedWith: panel)
		waitForExpectations(timeout: 3)
		// Swipe vertically inside the current group without changing group.
		let faceY = face.frame.minY
		let verticalStart = panel.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
		let verticalEnd = panel.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.4))
		verticalStart.press(forDuration: 0.05, thenDragTo: verticalEnd, withVelocity: .slow, thenHoldForDuration: 0.1)
		XCTAssertEqual(panel.value as? String, "笑脸")
		XCTAssertTrue(!face.exists || face.frame.minY < faceY - 5, "组内表情应能上下滚动")
		let restoreStart = panel.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.25))
		let restoreEnd = panel.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.7))
		restoreStart.press(forDuration: 0.05, thenDragTo: restoreEnd, withVelocity: .slow, thenHoldForDuration: 0.1)
		XCTAssertTrue(face.waitForExistence(timeout: 2), app.debugDescription)
		capture("表情符号键盘", app: app)
		face.tap()
		XCTAssertEqual(field.value as? String, "😀")
		deleteKey.tap()
		XCTAssertEqual(field.value as? String ?? "", "")
		face.tap()
		XCTAssertEqual(field.value as? String, "😀")
		returnKey.tap()
		XCTAssertTrue(app.buttons["q"].waitForExistence(timeout: 3), app.debugDescription)
		XCTAssertFalse(panel.waitForExistence(timeout: 1))
		XCTAssertEqual(field.value as? String, "😀")
		capture("表情键盘返回五笔", app: app)
	}

	func testSpaceDragBeforeLongPressDoesNotInsertSpace() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		if !app.otherElements["taosu-keyboard"].waitForExistence(timeout: 2) { selectTaosu(in: app) }
		for letter in "abc" { app.buttons[String(letter)].tap() }
		app.buttons["原码"].tap()
		XCTAssertEqual(field.value as? String, "abc")
		let space = app.buttons["taosu-space"]
		let start = space.coordinate(withNormalizedOffset: CGVector(dx: 0.7, dy: 0.5))
		let end = start.withOffset(CGVector(dx: -60, dy: 0))
		// Move before the 0.45s long-press deadline, then hold and release inside.
		start.press(forDuration: 0.05, thenDragTo: end, withVelocity: .fast, thenHoldForDuration: 0.6)
		XCTAssertEqual(field.value as? String, "abc", "长按前先拖动，松手也不应插入空格")
		start.press(forDuration: 0.05, thenDragTo: end, withVelocity: .fast, thenHoldForDuration: 0)
		XCTAssertEqual(field.value as? String, "abc", "快速滑动空格键不应插入空格")
		space.tap()
		XCTAssertEqual(field.value as? String, "abc ", "滑动取消后，下一次正常点按应输入空格")
	}

	func testSpaceLongPressDragsCursor() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		let keyboard = app.otherElements["taosu-keyboard"]
		if !keyboard.waitForExistence(timeout: 2) { selectTaosu(in: app) }
		for letter in "abc" { app.buttons[String(letter)].tap() }
		app.buttons["原码"].tap()
		XCTAssertEqual(field.value as? String, "abc")
		let space = app.buttons["taosu-space"]
		XCTAssertTrue(space.waitForExistence(timeout: 2), app.debugDescription)
		let start = space.coordinate(withNormalizedOffset: CGVector(dx: 0.7, dy: 0.5))
		let end = start.withOffset(CGVector(dx: -80, dy: 0))
		start.press(forDuration: 0.7, thenDragTo: end, withVelocity: .slow, thenHoldForDuration: 0.2)
		XCTAssertEqual(field.value as? String, "abc", "长按拖动光标不应插入空格")
		app.buttons["x"].tap()
		app.buttons["原码"].tap()
		XCTAssertEqual(field.value as? String, "xabc", "拖动到开头后应在新光标处插入")
		capture("长按空格拖动光标", app: app)
	}

	func testVowelLongPressToneMarks() {
		continueAfterFailure = false
		let app = XCUIApplication()
		app.launch()
		let field = app.descendants(matching: .any).matching(identifier: "keyboard-test-input").firstMatch
		XCTAssertTrue(field.waitForExistence(timeout: 10))
		field.tap()
		let keyboard = app.otherElements["taosu-keyboard"]
		if !keyboard.waitForExistence(timeout: 2) { selectTaosu(in: app) }
		func expectValue(_ value: String, file: StaticString = #filePath, line: UInt = #line) {
			let predicate = NSPredicate(format: "value == %@", value)
			expectation(for: predicate, evaluatedWith: field)
			waitForExpectations(timeout: 4) { error in
				if let error { XCTFail("等待输入值 \(value)：\(error)", file: file, line: line) }
			}
		}
		let cellWidth: CGFloat = 124.0 / 3.0
		func center(_ letter: String) -> XCUICoordinate {
			app.buttons[letter].coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
		}
		func slideOnKeyRow(_ letter: String, steps: CGFloat, dy: CGFloat = 0) {
			let frame = app.buttons[letter].frame
			let start = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: frame.midX, dy: frame.midY))
			// Finger stays on the original key row (never moves up into the popup).
			let target = app.coordinate(withNormalizedOffset: .zero).withOffset(
				CGVector(dx: frame.midX + steps * cellWidth, dy: frame.midY + dy))
			start.press(forDuration: 0.75, thenDragTo: target, withVelocity: .slow, thenHoldForDuration: 0.25)
		}
		XCTAssertEqual(field.value as? String ?? "", "")
		var expected = ""

		// System parity: a/e/v highlight the first option, u/i/o highlight the last.
		let defaults = [("a", "ā"), ("e", "ē"), ("v", "ü"), ("u", "ù"), ("i", "ì"), ("o", "ò")]
		for (letter, tone) in defaults {
			center(letter).press(forDuration: 0.75)
			expected += tone
			expectValue(expected)
		}

		// Slide horizontally in place on the key row; release commits highlight.
		let slides: [(String, CGFloat, CGFloat, String)] = [
			("a", 1, 0, "á"),
			("a", 3, 0, "à"),
			("u", -1, 0, "ǔ"),
			("u", -3, 0, "ū"),
			("u", -6, 0, "ū"),
			("u", 3, 0, "ù"),
			("v", 1, 0, "ǖ"),
			("v", 3, 0, "ǚ"),
			("e", 2, 24, "ě"),
			("i", -2, -20, "í")
		]
		for (letter, steps, dy, tone) in slides {
			slideOnKeyRow(letter, steps: steps, dy: dy)
			expected += tone
			expectValue(expected)
		}

		// Short taps still type ordinary wubi codes.
		app.buttons["o"].tap()
		XCTAssertTrue(app.buttons["原码"].waitForExistence(timeout: 3))
		app.buttons["原码"].tap()
		expected += "o"
		expectValue(expected)
		capture("长按元音原地滑动选择声调", app: app)
	}
}
