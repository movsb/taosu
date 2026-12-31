import Foundation

func type(_ text: String, into engine: MobileEngine) {
	for character in text {
		let result = engine.request("key", key: .text, text: String(character))
		precondition(result.error.isEmpty, result.error)
	}
}
let engine = MobileEngine()
precondition(engine.view.error.isEmpty, engine.view.error)
type("imde", into: engine)
let index = engine.view.rows!.firstIndex { $0.text == "没有" }!
precondition(engine.request("select", index: index).commit == "没有")
precondition(engine.view.code.isEmpty)
type("imde", into: engine)
precondition(engine.request("key", key: .enter).commit == "imde")
type("hello", into: engine)
precondition(engine.request("key", key: .enter).commit == "hello")
precondition(engine.view.code.isEmpty)
type("imde", into: engine)
precondition(engine.request("literal", text: "3").commit == "没有3")
precondition(engine.request("literal", text: "ā").commit == "ā")
precondition(engine.request("literal", text: "A").commit == "A")
type("imde", into: engine)
precondition(engine.request("literal", text: "ǚ").commit == "没有ǚ")
type("imde", into: engine)
precondition(engine.request("literal", text: "A").commit == "没有A")
precondition(engine.view.code.isEmpty)
precondition(engine.request("key", key: .text, text: ";").commit == "；")
let other = MobileEngine()
precondition(other.view.code.isEmpty)
type("a", into: other)
precondition(other.view.total > 5)
other.request("next")
precondition(other.view.page == 1)
other.request("previous")
precondition(other.view.page == 0)
other.request("discard")
precondition(other.view.code.isEmpty)
precondition(!other.request("key", key: .backspace).handled)
precondition(!other.request("select", index: 0).error.isEmpty)
for _ in 0..<200 {
	let temporary = MobileEngine()
	type("imde", into: temporary)
	precondition(temporary.request("commit").commit == "没有")
}
print("PASS: Swift → C → Go，五笔、回车提交编码、触摸选词、符号、大写与声调提交、翻页、会话隔离及释放")

var settings = SyncSettings()
settings.token = String(repeating: "a", count: 26) + "." + String(repeating: "b", count: 52)
for host in ["localhost", "127.0.0.1", "[::1]", "10.1.2.3", "172.16.0.1", "172.31.255.254", "192.168.1.2", "[fd12::1]"] {
	settings.server = "http://\(host):8080"
	precondition(settings.endpoint != nil, host)
}
for host in ["172.15.255.255", "172.32.0.1", "192.168.1.2.example.com", "10.0.0.1@localhost", "8.8.8.8", "[2001:db8::1]"] {
	settings.server = "http://\(host):8080"
	precondition(settings.endpoint == nil, host)
}
settings.server = "https://example.com"
precondition(settings.endpoint != nil)

type("z", into: engine)
precondition(engine.view.hostCode.isEmpty)
type("m", into: engine)
precondition(engine.view.composing && !engine.view.canSave)
type("imde", into: engine)
precondition(engine.view.hostCode.isEmpty)
precondition(engine.view.code == "imde" && engine.view.phrase.isEmpty && !engine.view.canSave)
engine.request("key", key: .space)
precondition(engine.view.phrase == "没有" && engine.view.canSave && engine.view.commit.isEmpty)
precondition(!engine.request("save").error.isEmpty && engine.view.phrase == "没有")
engine.request("discard")
precondition(!engine.view.composing && engine.view.phrase.isEmpty)
let unicodeEngine = MobileEngine()
precondition(!unicodeEngine.view.unicode)
unicodeEngine.request("unicode")
precondition(unicodeEngine.view.unicode && unicodeEngine.view.hostCode.isEmpty)
type("command", into: unicodeEngine)
precondition(unicodeEngine.view.query == "command" && unicodeEngine.view.hostCode.isEmpty)
unicodeEngine.request("key", key: .space)
precondition(unicodeEngine.view.query == "command ")
unicodeEngine.request("key", key: .backspace)
precondition(unicodeEngine.view.query == "command")
precondition(MobileEngine.unicodeResults(query: unicodeEngine.view.query).first?.text == "⌘")
precondition(unicodeEngine.request("unicode-commit", text: "⌘").commit == "⌘")
precondition(!unicodeEngine.view.unicode && unicodeEngine.view.hostCode.isEmpty)
unicodeEngine.request("unicode")
type("1F600", into: unicodeEngine)
precondition(unicodeEngine.view.query == "1F600" && unicodeEngine.view.hostCode.isEmpty)
precondition(MobileEngine.unicodeResults(query: unicodeEngine.view.query).first?.text == "😀")
precondition(unicodeEngine.request("unicode-commit", text: "😀").commit == "😀")
precondition(MobileEngine.unicodeResults(query: "U+1F600").first?.text == "😀")
precondition(MobileEngine.unicodeResults(query: "+1F600").first?.text == "😀")
precondition(MobileEngine.unicodeResults(query: "u?").isEmpty)
let faceResults = MobileEngine.unicodeResults(query: "face")
precondition(faceResults.count > 1 && faceResults.contains { $0.name.lowercased().contains("face") })
let emojiGroups = MobileEngine.emojiGroups()
precondition(emojiGroups.count >= 8 && emojiGroups[0].emojis.first == "😀")
precondition(emojiGroups.flatMap(\.emojis).contains("👩‍💻"))
let emojiEngine = MobileEngine()
precondition(emojiEngine.request("emoji", text: "👩‍💻").commit == "👩‍💻")
print("PASS: Unicode 搜索查询、码位输入、结果提交及退出")
print("PASS: 表情分组读取及多码位表情提交")

print("PASS: zm 造词、隐藏预编辑、保存失败保留草稿及退格退出")

func testSyncStore() throws {
	let store = SyncStore(directory: FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString))
	defer { try? FileManager.default.removeItem(at: store.directory) }
	var original = settings
	original.enabled = true
	original.reset = UUID().uuidString
	let status = SyncReceipt(revision: original.revision, message: "同步成功", success: Date(timeIntervalSince1970: 1234567890))
	try store.write(original, to: SyncStore.settings)
	try store.write(status, to: SyncStore.receipt)
	let saved = try store.read(SyncStore.settings, as: SyncSettings.self)
	let receipt = try store.read(SyncStore.receipt, as: SyncReceipt.self)
	precondition(saved == original && receipt == status)
	try store.write(settings, to: SyncStore.settings)
	let newer = try store.read(SyncStore.settings, as: SyncSettings.self)
	precondition(newer == settings)
}
try testSyncStore()
print("PASS: 读写同步配置、令牌与状态，验证设置更新")

let pinyinEngine = MobileEngine()
type("zp", into: pinyinEngine)
precondition(pinyinEngine.view.pinyin && pinyinEngine.view.hostCode.isEmpty)
type("shi", into: pinyinEngine)
precondition(pinyinEngine.view.total > 30 && pinyinEngine.view.hostCode.isEmpty)
precondition(pinyinEngine.view.details?.count == pinyinEngine.view.total)
let lastPinyinIndex = pinyinEngine.view.total - 1
let lastPinyinWord = pinyinEngine.view.candidates![lastPinyinIndex]
precondition(pinyinEngine.request("select-candidate", text: String(lastPinyinIndex)).commit == lastPinyinWord)
precondition(!pinyinEngine.view.pinyin && pinyinEngine.view.query.isEmpty)
type("imde", into: pinyinEngine)
precondition(pinyinEngine.request("commit").commit == "没有")
type("zp", into: pinyinEngine)
precondition(pinyinEngine.request("key", key: .backspace).handled && !pinyinEngine.view.pinyin)
print("PASS: zp 单字拼音、全部同音字及五笔码、末尾候选提交后恢复五笔")
