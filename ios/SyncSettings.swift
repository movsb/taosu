import Darwin
import Foundation
import Security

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

enum SyncKeychain {
	static let settings = "settings"
	static let receipt = "receipt"

	static func report(_ id: UUID, _ message: String, success: Bool = false) {
		let last = try? read(receipt, as: SyncReceipt.self)
		let date = success ? Date() : (last?.revision == id ? last?.success : nil)
		let result = SyncReceipt(revision: id, message: message, success: date)
		if result != last { try? write(result, to: receipt) }
	}

	private static func query(_ account: String) throws -> [String: Any] {
		guard let group = Bundle.main.object(forInfoDictionaryKey: "TaosuSyncGroup") as? String,
			!group.isEmpty else { throw failure(errSecMissingEntitlement) }
		return [
			kSecClass as String: kSecClassGenericPassword,
			kSecAttrAccessGroup as String: group,
			kSecAttrService as String: "taosu.sync",
			kSecAttrAccount as String: account
		]
	}

	private static func failure(_ code: OSStatus) -> NSError {
		NSError(domain: NSOSStatusErrorDomain, code: Int(code),
			userInfo: [NSLocalizedDescriptionKey: "无法访问共享钥匙串（\(code)）"])
	}

	static func read<T: Decodable>(_ account: String, as type: T.Type) throws -> T? {
		var request = try query(account)
		request[kSecReturnData as String] = true
		var item: CFTypeRef?
		let code = SecItemCopyMatching(request as CFDictionary, &item)
		if code == errSecItemNotFound { return nil }
		guard code == errSecSuccess, let data = item as? Data else { throw failure(code) }
		return try JSONDecoder().decode(type, from: data)
	}

	static func write<T: Encodable>(_ value: T, to account: String, insertOnly: Bool = false) throws {
		var request = try query(account)
		let attrs: [String: Any] = [
			kSecValueData as String: try JSONEncoder().encode(value),
			kSecAttrAccessible as String: kSecAttrAccessibleWhenUnlockedThisDeviceOnly
		]
		var code = insertOnly ? errSecItemNotFound : SecItemUpdate(request as CFDictionary, attrs as CFDictionary)
		if code == errSecItemNotFound {
			request.merge(attrs) { _, new in new }
			code = SecItemAdd(request as CFDictionary, nil)
		}
		guard code == errSecSuccess else { throw failure(code) }
	}
}
