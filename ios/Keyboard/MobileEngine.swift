import Foundation

struct MobileView: Decodable {
	struct Row: Decodable {
		var text: String
		var hint: String
	}
	var composing = false
	var phrase = ""
	var phraseCode = ""
	var saved = false
	var unicode = false
	var pinyin = false
	var details: [String]? = []
	var query = ""
	var canSave: Bool { composing && code.isEmpty && phrase.count >= 2 }
	// Keep the command prefix local so entering zm cannot replace a host selection.
	// Unicode search shows its preedit on the keyboard, not in the host document.
	var hostCode: String { unicode || pinyin || composing || code == "z" ? "" : code }
	var handled = false
	var commit = ""
	var code = ""
	var rows: [Row]? = []
	var candidates: [String]? = []
	var page = 0
	var total = 0
	var error = ""
}

struct UnicodeResult: Decodable {
	let text: String
	let codePoints: [String]
	let name: String
}

struct EmojiGroup: Decodable {
	let name: String
	let emojis: [String]
}

final class MobileEngine {
	enum Key: Int32 {
		case other, text, space, tab, enter, escape, backspace, up, down
	}
	private let handle: UInt64
	private(set) var view = MobileView()
	init() {
		#if os(iOS)
		let path = URL.applicationSupportDirectory.appendingPathComponent("Taosu").path
		handle = TaosuCreate(path)
		#else
		handle = TaosuCreate("")
		#endif
		_ = request("view")
	}
	deinit { TaosuDestroy(handle) }

	@discardableResult
	func request(_ action: String, key: Key = .other, text: String = "", index: Int? = nil) -> MobileView {
		guard handle != 0 else {
			view.error = "词库加载失败，请重新构建安装"
			return view
		}
		guard let pointer = TaosuRequest(handle, action, index.map { Int32($0) } ?? key.rawValue, text) else {
			view.error = "输入核心未返回结果"
			return view
		}
		defer { TaosuFree(pointer) }
		do {
			view = try JSONDecoder().decode(MobileView.self, from: Data(String(cString: pointer).utf8))
		} catch {
			view = MobileView()
			view.error = "输入结果读取失败"
		}
		return view
	}
}

extension MobileEngine {
	static func unicodeResults(query: String) -> [UnicodeResult] {
		guard let pointer = TaosuSearchUnicode(query) else { return [] }
		defer { TaosuFree(pointer) }
		guard let data = String(cString: pointer).data(using: .utf8),
			let reply = try? JSONDecoder().decode(UnicodeReply.self, from: data) else { return [] }
		return reply.results ?? []
	}

	static func emojiGroups() -> [EmojiGroup] {
		guard let pointer = TaosuEmojiGroups() else { return [] }
		defer { TaosuFree(pointer) }
		guard let data = String(cString: pointer).data(using: .utf8),
			let reply = try? JSONDecoder().decode(EmojiReply.self, from: data) else { return [] }
		return reply.groups ?? []
	}
}

private struct UnicodeReply: Decodable {
	let results: [UnicodeResult]?
	let error: String?
}

private struct EmojiReply: Decodable {
	let groups: [EmojiGroup]?
	let error: String?
}

#if os(iOS)
extension MobileEngine {
	static func externalWords(code: String, index: URL) -> [String] {
		guard let result = TaosuLookupIndex(index.path, code) else { return [] }
		defer { TaosuFree(result) }
		return (try? JSONDecoder().decode([String].self, from: Data(String(cString: result).utf8))) ?? []
	}
}
#endif
