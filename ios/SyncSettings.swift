import Darwin
import Foundation

struct SyncSettings: Codable, Equatable {
	var enabled = false
	var server = ""
	var token = ""
	var revision = UUID()
	var reset: String?

	private func localHost(_ host: String) -> Bool {
		if host.lowercased() == "localhost" { return true }
		var address = in_addr()
		if inet_pton(AF_INET, host, &address) == 1 {
			let ip = UInt32(bigEndian: address.s_addr)
			return ip >> 24 == 10 || ip >> 24 == 127 ||
				ip >> 20 == 0xac1 || ip >> 16 == 0xc0a8
		}
		guard host.hasPrefix("["), host.hasSuffix("]") else { return false }
		var v6 = in6_addr()
		guard inet_pton(AF_INET6, String(host.dropFirst().dropLast()), &v6) == 1 else { return false }
		return withUnsafeBytes(of: v6) { bytes in
			bytes[0] & 0xfe == 0xfc || (bytes.prefix(15).allSatisfy { $0 == 0 } && bytes[15] == 1)
		}
	}

	var serverEndpoint: URL? {
		guard let parts = URLComponents(string: server), let scheme = parts.scheme?.lowercased(),
			let host = parts.host, !host.isEmpty,
			scheme == "https" || (scheme == "http" && localHost(host)),
			parts.user == nil, parts.password == nil,
			parts.query == nil, parts.fragment == nil
		else { return nil }
		return parts.url?.appendingPathComponent("api/v1/sync")
	}

	var validationMessage: String {
		if serverEndpoint == nil && server.lowercased().hasPrefix("http://") { return "HTTP 仅限内网 IP 或本机地址，公网请使用 HTTPS。" }
		if serverEndpoint == nil { return "请填写有效的服务器根地址。" }
		return "令牌格式不正确，请粘贴完整令牌。"
	}

	var endpoint: URL? {
		guard token.split(separator: ".", omittingEmptySubsequences: false).map(\.count) == [26, 52],
			token.allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber || $0 == ".") })
		else { return nil }
		return serverEndpoint
	}
}

struct SyncReceipt: Codable, Equatable {
	var revision: UUID
	var message: String
	var success: Date?
}

struct SyncStore {
	let directory: URL
	static let settings = "config.json"
	static let receipt = "status.json"

	#if os(iOS)
	static func shared() throws -> SyncStore {
		guard let root = SharedDictionary.root else { throw CocoaError(.fileNoSuchFile) }
		return SyncStore(directory: root.appendingPathComponent("Sync", isDirectory: true))
	}
	#endif

	func read<T: Decodable>(_ name: String, as type: T.Type) throws -> T? {
		do {
			return try JSONDecoder().decode(type, from: Data(contentsOf: directory.appendingPathComponent(name)))
		} catch CocoaError.fileReadNoSuchFile { return nil }
	}

	func write<T: Encodable>(_ value: T, to name: String) throws {
		var folder = directory
		try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
		var flags = URLResourceValues()
		flags.isExcludedFromBackup = true
		try folder.setResourceValues(flags)
		let file = folder.appendingPathComponent(name)
		let data = try JSONEncoder().encode(value)
		var options: Data.WritingOptions = [.atomic]
		#if os(iOS)
		options.insert(.completeFileProtection)
		#endif
		try data.write(to: file, options: options)
	}

	#if os(iOS)
	static func report(_ id: UUID, _ message: String, success: Bool = false) {
		guard let store = try? shared(), let config = try? store.read(settings, as: SyncSettings.self),
			config.revision == id else { return }
		let last = try? store.read(receipt, as: SyncReceipt.self)
		let date = success ? Date() : (last?.revision == id ? last?.success : nil)
		let result = SyncReceipt(revision: id, message: message, success: date)
		if result != last { try? store.write(result, to: receipt) }
	}
	#endif
}

#if os(iOS)
enum SharedDictionary {
	static var root: URL? {
		guard let group = Bundle.main.object(forInfoDictionaryKey: "TaosuAppGroup") as? String,
			let root = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: group)
		else { return nil }
		return root
	}
	static var index: URL? {
		root?.appendingPathComponent("wanxiang-wubi.idx")
	}
}
#endif
