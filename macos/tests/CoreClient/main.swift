import Foundation

func check(_ condition: Bool, _ message: String) {
	if !condition { fatalError(message) }
}
let args = CommandLine.arguments
precondition(args.count == 5, "usage: core-client-test CORE RESOURCES USER QUERY")
let endpointURL = URL(fileURLWithPath: args[3]).appendingPathComponent("tmp/core.json")
let process = Process()
process.executableURL = URL(fileURLWithPath: args[1])
process.arguments = ["--resources", args[2], "--data", args[3], "--query", args[4]]
process.standardOutput = FileHandle.nullDevice
try process.run()
defer {
	if process.isRunning { process.terminate(); process.waitUntilExit() }
}
let deadline = Date().addingTimeInterval(10)
while !FileManager.default.fileExists(atPath: endpointURL.path) {
	guard process.isRunning, Date() < deadline else { fatalError("core startup failed") }
	Thread.sleep(forTimeInterval: 0.02)
}
let endpoint = try JSONDecoder().decode(CoreEndpoint.self, from: Data(contentsOf: endpointURL))
let client = try CoreClient(endpoint: endpoint)
let first = try client.request(.open).session
let second = try client.request(.open).session
func type(_ text: String, session: UInt64) throws -> CoreResponse {
	var result = try client.request(.poll, session: session)
	for c in text {
		let event = c == " " ? CoreEvent(key: .space) : CoreEvent(key: .text, text: String(c))
		result = try client.request(.handle, session: session, event: event)
	}
	return result
}
let composed = try type("wq", session: first)
check(composed.view?.rows.first?.text == "你", "candidate decoding")
check(composed.view?.composition == "wq", "composition decoding")
check(try client.request(.poll, session: second).view?.composition == "", "session isolation")
let committed = try client.request(.handle, session: first, event: CoreEvent(key: .space))
check(committed.commit == "你" && committed.handled, "commit decoding")
_ = try type("u+1F600", session: first)
check(try client.request(.handle, session: first, event: CoreEvent(key: .enter)).commit == "😀", "supplementary Unicode")
_ = try type("zmwq vbg ", session: first)
let reading = try client.request(.handle, session: first, event: CoreEvent(key: .enter))
check(reading.view?.phase == 2 && reading.view?.rows.first?.text == "ni hao", "phrase readings")
let saved = try client.request(.handle, session: first, event: CoreEvent(key: .space))
check(saved.commit.isEmpty && saved.view?.editingPhrase == false, "phrase saving")
// Unicode queries are async and return their current page on POLL.
_ = try type("u?grinning face", session: first)
var results = try client.request(.poll, session: first)
let queryDeadline = Date().addingTimeInterval(5)
while results.view?.busy == true {
	guard Date() < queryDeadline else { fatalError("Unicode query timeout") }
	Thread.sleep(forTimeInterval: 0.01)
	results = try client.request(.poll, session: first)
}
check(results.view?.rows.contains(where: { $0.text == "😀" }) == true, "Unicode query page")
_ = try client.request(.discard, session: first)
let dateCandidates = try type("zd", session: first)
check(dateCandidates.view?.phase == 8 && dateCandidates.view?.rows.count == 3, "date candidates use independent phase")
let dateTimeCandidates = try type("t", session: first)
check(dateTimeCandidates.view?.composition == "zdt" && dateTimeCandidates.view?.rows.first?.text.hasPrefix(dateCandidates.view!.rows[0].text) == true, "date extends to datetime")
let dateTimeText = dateTimeCandidates.view!.rows[0].text
check(try client.request(.handle, session: first, event: CoreEvent(key: .enter)).commit == dateTimeText, "datetime commit")
let calculation = try type("z=pow(2, 3)", session: first)
check(calculation.view?.phase == 6 && calculation.view?.rows.first?.text == "8", "live calculator function result")
check(calculation.view?.composition == "z= pow(2, 3)│", "calculator cursor decoding")
check(calculation.view?.markedText == "\u{200b}" && calculation.view?.deletionAllowed == false, "private calculator preedit")
_ = try client.request(.handle, session: first, event: CoreEvent(key: .left))
_ = try client.request(.handle, session: first, event: CoreEvent(key: .backspace))
let corrected = try type("4", session: first)
check(corrected.view?.composition == "z= pow(2, 4│)" && corrected.view?.rows.first?.text == "16", "calculator insertion before cursor")
_ = try client.request(.handle, session: first, event: CoreEvent(key: .tab))
check(try client.request(.handle, session: first, event: CoreEvent(key: .enter)).commit == "0x10", "calculator result selection and commit")
let answer = try type("z=ans*2", session: second)
check(answer.view?.rows.first?.text == "32", "ans is shared between input contexts")
check(try client.request(.handle, session: second, event: CoreEvent(key: .enter)).commit == "32", "ans continuation commit")
let beforeHistory = try type("z=", session: first)
check(beforeHistory.view?.rows.isEmpty == true, "history waits for Down")
let history = try client.request(.handle, session: first, event: CoreEvent(key: .down))
check(history.view?.rows.first?.text == "ans*2" && history.view?.composition == "z=", "history list is newest first")
_ = try client.request(.handle, session: first, event: CoreEvent(key: .down))
let recalled = try client.request(.handle, session: first, event: CoreEvent(key: .enter))
check(recalled.commit.isEmpty && recalled.view?.composition == "z= pow(2, 4)│" && recalled.view?.rows.first?.text == "16", "history Enter recalls without committing")
check(try client.request(.handle, session: first, event: CoreEvent(key: .enter)).commit == "16", "recalled expression commit")
var durations: [Double] = []
for _ in 0..<100 {
	let start = ProcessInfo.processInfo.systemUptime
	_ = try type("wq ", session: first)
	durations.append((ProcessInfo.processInfo.systemUptime - start) * 1000)
}
durations.sort()
print(String(format: "PASS: Swift ↔ Go binary protocol, sessions, composition, Unicode, phrase saving; three-key sequence p50 %.2f ms, p99 %.2f ms", durations[50], durations[99]))

// Closing a connection must not replay its last key, but persistent mode survives.
var recoveringConnection: CoreClient?
let recovering = RemoteEngine {
	let connected = try CoreClient(endpoint: endpoint)
	recoveringConnection = connected
	return connected
}
_ = recovering.handle(InputKey(code: 60, isModifierChange: true, rightShiftDown: true))
_ = recovering.handle(InputKey(code: 60, isModifierChange: true))
check(recovering.view.mode == 1, "recovery fixture starts in Pinyin")
recoveringConnection?.close()
let dropped = recovering.handle(InputKey(text: "n", code: 0))
check(!dropped.handled && recovering.code.isEmpty && recovering.view.mode == 1, "failed key clears composition and preserves mode")
_ = recovering.handle(InputKey(text: "i", code: 0))
check(recovering.view.mode == 1 && recovering.code == "i", "new session restores mode without replaying n")
_ = recovering.deactivate()

// Exercise the production native adapter, including physical modifier tracking.
var tracker = NativeKeyTracker()
check(tracker.normalize(InputKey(code: 56, isModifierChange: true, leftShiftDown: true)) == nil, "Shift down")
check(tracker.normalize(InputKey(code: 56, isModifierChange: true))?.key == .leftShift, "solitary Shift release")
check(tracker.normalize(InputKey(code: 56, isModifierChange: true)) == nil, "duplicate Shift release")
_ = tracker.normalize(InputKey(code: 56, isModifierChange: true, leftShiftDown: true))
_ = tracker.normalize(InputKey(text: "A", code: 0, leftShiftDown: true))
check(tracker.normalize(InputKey(code: 56, isModifierChange: true)) == nil, "Shift chord must not toggle")
let remote = RemoteEngine { try CoreClient(endpoint: endpoint) }
func nativeType(_ text: String) -> CoreInputResult {
	var result = CoreInputResult(handled: false, effects: [])
	for c in text { result = remote.handle(InputKey(text: String(c), code: c == " " ? 49 : 0)) }
	return result
}
_ = nativeType("wq")
check(remote.visibleCandidates.first?.text == "你", "production native adapter candidates")
let nativeCommit = nativeType(" ")
check(nativeCommit.effects.contains(where: { if case .insert("你") = $0 { return true }; return false }), "production native adapter commit")
_ = remote.handle(InputKey(code: 56, isModifierChange: true, leftShiftDown: true))
_ = remote.handle(InputKey(code: 56, isModifierChange: true))
check(remote.view.mode == 2 && !nativeType("a").handled, "production native English passthrough")
_ = remote.handle(InputKey(code: 56, isModifierChange: true, leftShiftDown: true))
_ = remote.handle(InputKey(code: 56, isModifierChange: true))
_ = nativeType("zm")
check(remote.editingManualPhrase && remote.markedText == "\u{200b}", "production native private composition")
_ = remote.handle(InputKey(code: 53))
check(remote.markedText.isEmpty && !remote.editingManualPhrase, "production native private cancellation")
_ = nativeType("z=1+2")
check(remote.calculating && remote.privateEditing && remote.code == "z= 1+2│", "production calculator mode")
_ = remote.handle(InputKey(code: 123))
_ = remote.handle(InputKey(code: 51))
check(remote.code == "z= 1│2" && remote.visibleCandidates.first?.text == "12", "production calculator left and backspace")
_ = remote.handle(InputKey(text: "+", code: 24))
_ = remote.handle(InputKey(code: 124))
check(remote.code == "z= 1+2│", "production calculator cursor recovery")
_ = remote.handle(InputKey(text: "\u{1}", code: 0, shortcut: true, controlOnly: true))
check(remote.code == "z= │1+2" && remote.calculating, "production calculator Ctrl A")
_ = remote.handle(InputKey(text: "3", code: 20))
_ = remote.handle(InputKey(text: "\u{5}", code: 14, shortcut: true, controlOnly: true))
check(remote.code == "z= 31+2│" && remote.calculating, "production calculator Ctrl E")
_ = remote.handle(InputKey(text: "\u{1}", code: 0, shortcut: true, controlOnly: true))
_ = remote.handle(InputKey(code: 117))
_ = remote.handle(InputKey(text: "\u{5}", code: 14, shortcut: true, controlOnly: true))
let calculationCommit = remote.handle(InputKey(code: 36))
check(calculationCommit.effects.contains(where: { if case .insert("3") = $0 { return true }; return false }), "production calculator Enter")
_ = nativeType("z=12+3")
_ = remote.handle(InputKey(text: "\u{2}", code: 11, shortcut: true, controlOnly: true))
check(remote.code == "z= 12+│3", "production calculator Ctrl B")
_ = remote.handle(InputKey(text: "\u{6}", code: 3, shortcut: true, controlOnly: true))
check(remote.code == "z= 12+3│", "production calculator Ctrl F")
_ = remote.handle(InputKey(code: 123))
_ = remote.handle(InputKey(code: 123))
_ = remote.handle(InputKey(text: "\u{15}", code: 32, shortcut: true, controlOnly: true))
check(remote.code == "z= │+3" && remote.visibleCandidates.first?.text == "3", "production calculator Ctrl U preserves text after cursor")
_ = remote.handle(InputKey(text: "\u{5}", code: 14, shortcut: true, controlOnly: true))
_ = remote.handle(InputKey(text: "\u{15}", code: 32, shortcut: true, controlOnly: true))
check(remote.code == "z= │" && remote.calculating && remote.visibleCandidates.isEmpty, "production calculator Ctrl U clears at end")
_ = remote.handle(InputKey(code: 53))
_ = nativeType("wq")
_ = try client.request(.shutdown)
process.waitUntilExit()
let failure = remote.poll()
check(remote.markedText.isEmpty && !failure.contains(where: { if case .insert = $0 { return true }; return false }), "disconnect must clear preedit without replay")
print("PASS: production native key tracker, thin adapter, mode switching, private composition and disconnect cleanup")
check(process.terminationStatus == 0, "core clean shutdown")
check(!FileManager.default.fileExists(atPath: endpointURL.path), "endpoint cleanup")
