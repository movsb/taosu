import Foundation
import Darwin

enum CoreOperation: UInt8 {
	case authenticate, open, handle, deactivate, close, poll, reload, exclude, restoreMode, discard, shutdown, commit, testKey
}
enum CoreKey: UInt8 {
	case other, text, space, tab, enter, escape, backspace, up, down, leftShift, rightShift, left, right, delete
}
struct CoreEvent {
	var key: CoreKey
	var text = ""
	var shortcut = false
	var capsLock = false
}
struct CoreRow: Equatable {
	var text: String
	var hint: String
	var selected: Bool
}
struct CoreView: Equatable {
	var mode: UInt8 = 0
	var composition = ""
	var markedText = ""
	var rows: [CoreRow] = []
	var page: UInt64 = 0
	var total: UInt64 = 0
	var notice = ""
	var busy = false
	var phrase = ""
	var editingPhrase = false
	var deletionAllowed = false
	var phase: UInt8 = 0
	var persistentMode: UInt8 = 0
	var previousMode: UInt8 = 0
}
struct CoreResponse {
	var error: String
	var session: UInt64
	var handled: Bool
	var commit: String
	var beep: Bool
	var view: CoreView?
}
struct CoreEndpoint: Decodable {
	let version: UInt32
	let address: String
	let token: String
}
struct CoreError: LocalizedError {
	let message: String
	var errorDescription: String? { message }
}
struct CoreRequestError: LocalizedError {
	let message: String
	var errorDescription: String? { message }
}
private struct CoreWriter {
	var data = Data()
	mutating func byte(_ value: UInt8) { data.append(value) }
	mutating func bool(_ value: Bool) { byte(value ? 1 : 0) }
	mutating func integer<T: FixedWidthInteger>(_ value: T) {
		var encoded = value.bigEndian
		withUnsafeBytes(of: &encoded) { data.append(contentsOf: $0) }
	}
	mutating func text(_ text: String) throws {
		let bytes = Data(text.utf8)
		guard bytes.count <= CoreClient.maxFrame else { throw CoreError(message: "核心消息字符串过长") }
		integer(UInt32(bytes.count)); data.append(bytes)
	}
}
private struct CoreReader {
	let bytes: [UInt8]
	var offset = 0
	mutating func integer<T: FixedWidthInteger>(_ type: T.Type) throws -> T {
		let count = MemoryLayout<T>.size
		guard count <= bytes.count - offset else { throw CoreError(message: "核心响应被截断") }
		var value: T = 0
		for _ in 0..<count { value = (value << 8) | T(bytes[offset]); offset += 1 }
		return value
	}
	mutating func byte() throws -> UInt8 { try integer(UInt8.self) }
	mutating func bool() throws -> Bool {
		let value = try byte()
		guard value <= 1 else { throw CoreError(message: "核心响应布尔值无效") }
		return value == 1
	}
	mutating func text() throws -> String {
		let count = Int(try integer(UInt32.self))
		guard count <= bytes.count - offset,
			let value = String(bytes: bytes[offset..<(offset + count)], encoding: .utf8) else {
			throw CoreError(message: "核心响应字符串无效")
		}
		offset += count
		return value
	}
}

// A connection is ordered and never retries requests. Native hosts discard their
// marked text on failure and open a fresh session for the next input event.
final class CoreClient {
	static let version: UInt32 = 3
	static let maxFrame = 1024 * 1024
	private var descriptor: Int32 = -1
	private var sequence: UInt64 = 0
	private let lock = NSLock()

	init(endpoint: CoreEndpoint) throws {
		guard endpoint.version == Self.version, endpoint.token.utf8.count >= 32 else {
			throw CoreError(message: "核心服务版本或凭证无效")
		}
		let parts = endpoint.address.split(separator: ":")
		guard parts.count == 2, parts[0] == "127.0.0.1", let port = UInt16(parts[1]), port != 0 else {
			throw CoreError(message: "核心服务必须使用本机地址")
		}
		descriptor = Darwin.socket(AF_INET, SOCK_STREAM, 0)
		guard descriptor >= 0 else { throw CoreError(message: "无法创建核心连接") }
		do {
			var enabled: Int32 = 1
			guard setsockopt(descriptor, SOL_SOCKET, SO_NOSIGPIPE, &enabled, socklen_t(MemoryLayout<Int32>.size)) == 0,
				setsockopt(descriptor, IPPROTO_TCP, TCP_NODELAY, &enabled, socklen_t(MemoryLayout<Int32>.size)) == 0,
				fcntl(descriptor, F_SETFL, O_NONBLOCK) == 0,
				fcntl(descriptor, F_SETFD, FD_CLOEXEC) == 0 else { throw CoreError(message: "无法配置核心连接") }
			var address = sockaddr_in()
			address.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
			address.sin_family = sa_family_t(AF_INET)
			address.sin_port = port.bigEndian
			inet_pton(AF_INET, "127.0.0.1", &address.sin_addr)
			let status = withUnsafePointer(to: &address) { pointer in
				pointer.withMemoryRebound(to: sockaddr.self, capacity: 1) {
					Darwin.connect(descriptor, $0, socklen_t(MemoryLayout<sockaddr_in>.size))
				}
			}
			if status != 0 {
				guard errno == EINPROGRESS else { throw CoreError(message: "核心服务尚未就绪") }
				try wait(Int16(POLLOUT), until: ProcessInfo.processInfo.systemUptime + 0.25)
				var error: Int32 = 0
				var size = socklen_t(MemoryLayout<Int32>.size)
				guard getsockopt(descriptor, SOL_SOCKET, SO_ERROR, &error, &size) == 0, error == 0 else {
					throw CoreError(message: "无法连接核心服务")
				}
			}
			_ = try request(.authenticate, token: endpoint.token)
		} catch { close(); throw error }
	}
	deinit { close() }
	func close() {
		if descriptor >= 0 { Darwin.close(descriptor); descriptor = -1 }
	}
	private func wait(_ events: Int16, until deadline: Double) throws {
		while true {
			let remaining = deadline - ProcessInfo.processInfo.systemUptime
			guard remaining > 0 else { throw CoreError(message: "核心服务响应超时") }
			var item = pollfd(fd: descriptor, events: events, revents: 0)
			let count = Darwin.poll(&item, 1, Int32(ceil(remaining * 1000)))
			if count < 0 && errno == EINTR { continue }
			guard count > 0, item.revents & events != 0 else { throw CoreError(message: "核心连接已中断或超时") }
			return
		}
	}
	private func send(_ data: Data, until deadline: Double) throws {
		var offset = 0
		while offset < data.count {
			try wait(Int16(POLLOUT), until: deadline)
			let count = data.withUnsafeBytes { Darwin.send(descriptor, $0.baseAddress!.advanced(by: offset), data.count - offset, 0) }
			if count < 0 && (errno == EAGAIN || errno == EINTR) { continue }
			guard count > 0 else { throw CoreError(message: "发送核心请求失败") }
			offset += count
		}
	}
	private func receive(_ count: Int, until deadline: Double) throws -> Data {
		var bytes = [UInt8](repeating: 0, count: count)
		var offset = 0
		while offset < count {
			try wait(Int16(POLLIN), until: deadline)
			let received = bytes.withUnsafeMutableBytes { Darwin.recv(descriptor, $0.baseAddress!.advanced(by: offset), count - offset, 0) }
			if received < 0 && (errno == EAGAIN || errno == EINTR) { continue }
			guard received > 0 else { throw CoreError(message: "核心响应连接已关闭") }
			offset += received
		}
		return Data(bytes)
	}
	func request(_ operation: CoreOperation, session: UInt64 = 0, event: CoreEvent? = nil,
		token: String = "", word: String = "", code: String = "", mode: UInt8 = 0, previousMode: UInt8 = 0) throws -> CoreResponse {
		lock.lock(); defer { lock.unlock() }
		guard descriptor >= 0 else { throw CoreError(message: "核心连接已关闭") }
		do {
			guard sequence < UInt64.max else { throw CoreError(message: "核心请求序号已耗尽") }
			sequence += 1
			var body = CoreWriter()
			body.byte(1); body.integer(Self.version); body.integer(sequence); body.integer(session)
			body.byte(operation.rawValue); try body.text(token); body.bool(event != nil)
			if let event {
				body.byte(event.key.rawValue); try body.text(event.text); body.bool(event.shortcut); body.bool(event.capsLock)
			}
			try body.text(word); try body.text(code); body.byte(mode); body.byte(previousMode)
			guard body.data.count <= Self.maxFrame else { throw CoreError(message: "核心请求过大") }
			var frame = CoreWriter(); frame.integer(UInt32(body.data.count)); frame.data.append(body.data)
			let deadline = ProcessInfo.processInfo.systemUptime + 0.25
			try send(frame.data, until: deadline)
			var header = CoreReader(bytes: Array(try receive(4, until: deadline)))
			let size = Int(try header.integer(UInt32.self))
			guard size > 0, size <= Self.maxFrame else { throw CoreError(message: "核心响应长度无效") }
			let result = try Self.decode(try receive(size, until: deadline), sequence: sequence)
			guard operation == .open || result.session == session else { throw CoreError(message: "核心响应会话不匹配") }
			if !result.error.isEmpty { throw CoreRequestError(message: result.error) }
			return result
		} catch let error as CoreRequestError { throw error } catch { close(); throw error }
	}
	static func decode(_ data: Data, sequence: UInt64) throws -> CoreResponse {
		var reader = CoreReader(bytes: Array(data))
		guard try reader.byte() == 2, try reader.integer(UInt32.self) == version,
			try reader.integer(UInt64.self) == sequence else { throw CoreError(message: "核心响应版本或序号不匹配") }
		let session = try reader.integer(UInt64.self)
		let error = try reader.text()
		let handled = try reader.bool(), commit = try reader.text(), beep = try reader.bool()
		var view: CoreView?
		if try reader.bool() {
			var v = CoreView()
			v.mode = try reader.byte(); v.composition = try reader.text(); v.markedText = try reader.text()
			let count = try reader.integer(UInt32.self)
			guard count <= 5 else { throw CoreError(message: "核心候选数量无效") }
			for _ in 0..<count { v.rows.append(CoreRow(text: try reader.text(), hint: try reader.text(), selected: try reader.bool())) }
			v.page = try reader.integer(UInt64.self); v.total = try reader.integer(UInt64.self)
			v.notice = try reader.text(); v.busy = try reader.bool(); v.phrase = try reader.text()
			v.editingPhrase = try reader.bool(); v.deletionAllowed = try reader.bool()
			v.phase = try reader.byte(); v.persistentMode = try reader.byte(); v.previousMode = try reader.byte()
			guard v.mode <= 2, v.phase <= 7, v.persistentMode <= 2, v.previousMode <= 1,
				v.page <= UInt64(Int.max / 5), v.total <= UInt64(Int.max) else { throw CoreError(message: "核心视图字段无效") }
			view = v
		}
		guard reader.offset == reader.bytes.count else { throw CoreError(message: "核心响应包含未知字段") }
		return CoreResponse(error: error, session: session, handled: handled, commit: commit, beep: beep, view: view)
	}
}
