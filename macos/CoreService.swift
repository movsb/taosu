import Foundation

enum CoreService {
	static var dataDirectory: URL {
		FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
			.appendingPathComponent("Wubi", isDirectory: true)
	}
	static func connect() throws -> CoreClient {
		guard let executable = Bundle.main.url(forAuxiliaryExecutable: "TaosuCore"),
			let resources = Bundle.main.resourceURL,
			let versionURL = Bundle.main.url(forResource: "CoreVersion", withExtension: "txt") else {
			throw CoreError(message: "安装包缺少共享输入核心")
		}
		let instance = try String(contentsOf: versionURL, encoding: .utf8).trimmingCharacters(in: .whitespacesAndNewlines)
		guard instance.count == 64, instance.utf8.allSatisfy({ (48...57).contains($0) || (97...102).contains($0) }) else {
			throw CoreError(message: "核心版本标识无效")
		}
		let endpoint = dataDirectory.appendingPathComponent("tmp/core-v2-" + instance + ".json")
		func existing() throws -> CoreClient {
			let record = try JSONDecoder().decode(CoreEndpoint.self, from: Data(contentsOf: endpoint))
			return try CoreClient(endpoint: record)
		}
		if let client = try? existing() { return client }
		let process = Process()
		process.executableURL = executable
		process.arguments = ["--resources", resources.path, "--data", dataDirectory.path, "--endpoint", endpoint.path]
		process.standardInput = FileHandle.nullDevice
		process.standardOutput = FileHandle.nullDevice
		process.standardError = FileHandle.standardError
		try process.run()
		let deadline = ProcessInfo.processInfo.systemUptime + 10
		while ProcessInfo.processInfo.systemUptime < deadline {
			if let client = try? existing() { return client }
			if !process.isRunning && process.terminationStatus != 0 { break }
			Thread.sleep(forTimeInterval: 0.02)
		}
		throw CoreError(message: "共享输入核心启动失败")
	}
	static func prewarm() {
		do { try connect().close() }
		catch { NSLog("启动输入核心失败：%@", error.localizedDescription) }
	}
}
