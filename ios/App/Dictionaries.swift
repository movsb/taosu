import SwiftUI

@MainActor
final class DictionaryManager: ObservableObject {
	static let shared = DictionaryManager()
	private let sources = URL.applicationSupportDirectory.appendingPathComponent("Wanxiang")
	private let index = SharedDictionary.index
	@Published private(set) var progress: String?
	@Published private(set) var message = ""
	@Published private(set) var count = 0
	@Published private(set) var sourceSize = 0
	@Published private(set) var indexSize = 0
	@Published private(set) var date: Date?
	var available: Bool { index != nil }

	private init() { refresh() }

	private func refresh() {
		let files = (try? FileManager.default.contentsOfDirectory(at: sources, includingPropertiesForKeys: [.fileSizeKey])) ?? []
		sourceSize = files.reduce(0) { $0 + ((try? $1.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0) }
		count = 0
		indexSize = 0
		date = nil
		guard let index, let file = try? FileHandle(forReadingFrom: index) else { return }
		defer { try? file.close() }
		let info = try? index.resourceValues(forKeys: [.fileSizeKey, .contentModificationDateKey])
		indexSize = info?.fileSize ?? 0
		date = info?.contentModificationDate
		guard let header = try? file.read(upToCount: 12), header.count == 12,
			header.prefix(8) == Data("TSWB02\0\0".utf8) else { return }
		count = Int(header.withUnsafeBytes { $0.loadUnaligned(fromByteOffset: 8, as: UInt32.self) })
	}

	func update(download: Bool) {
		guard progress == nil, let index else { return }
		message = ""
		progress = "正在准备"
		let directory = sources
		Task {
			let error = await Task.detached(priority: .utility) { () -> String? in
				guard let failure = TaosuBuildIndex(directory.path, index.path, download ? 1 : 0, { value in
					guard let value else { return }
					let stage = String(cString: value)
					DispatchQueue.main.async {
						if DictionaryManager.shared.progress != nil { DictionaryManager.shared.progress = stage }
					}
				}) else { return nil }
				defer { TaosuFree(failure) }
				return String(cString: failure)
			}.value
			var flags = URLResourceValues()
			flags.isExcludedFromBackup = true
			for var url in [directory, index] { try? url.setResourceValues(flags) }
			refresh()
			progress = nil
			if let error {
				message = (count > 0 ? "原索引仍可用。" : "") + error
			} else {
				message = "索引已就绪，下次输入时生效。"
			}
		}
	}

	func remove() {
		guard progress == nil, let index else { return }
		defer { refresh() }
		do {
			for url in [index, sources] where FileManager.default.fileExists(atPath: url.path) {
				try FileManager.default.removeItem(at: url)
			}
			message = "已删除外部词库。"
		} catch {
			message = error.localizedDescription
		}
	}
}

struct DictionariesView: View {
	@ObservedObject private var manager = DictionaryManager.shared
	@State private var confirmRemoval = false

	var body: some View {
		Form {
			Section {
				LabeledContent("万象词库", value: manager.count > 0 ? "已安装" : manager.sourceSize > 0 ? "待完成" : "未下载")
				if manager.count > 0 { LabeledContent("可查询词条", value: manager.count.formatted()) }
				if manager.sourceSize > 0 { LabeledContent("本地分表", value: bytes(manager.sourceSize)) }
				if manager.indexSize > 0 { LabeledContent("五笔索引", value: bytes(manager.indexSize)) }
				if let date = manager.date { LabeledContent("索引生成时间", value: date.formatted()) }
			} footer: {
				Text("输入五笔编码后停顿 3 秒，蓝色外部候选会追加在普通候选后。选中后自动收词并上屏。离线查词无需允许完全访问。")
			}
			Section {
				if !manager.available {
					Text("无法打开共享目录，请检查 App 和键盘的 App Groups 签名。")
				} else if let stage = manager.progress {
					HStack {
						ProgressView()
						Text(stage)
					}
					Text("请保持桃酥在前台直到完成。").foregroundStyle(.secondary)
				} else {
					Button(manager.count > 0 ? "检查更新" : "下载词库") { manager.update(download: true) }
					if manager.sourceSize > 0 {
						Button("用本地分表重建索引") { manager.update(download: false) }
					}
					if manager.indexSize > 0 || manager.sourceSize > 0 {
						Button("删除词库", role: .destructive) { confirmRemoval = true }
							.confirmationDialog("删除本地分表和共享索引？已收录的个人词语会保留。", isPresented: $confirmRemoval, titleVisibility: .visible) {
								Button("删除词库", role: .destructive) { manager.remove() }
							}
					}
				}
				if !manager.message.isEmpty { Text(manager.message).font(.footnote) }
			} footer: {
				Text("从 GitHub 下载，安装后约占 85 MB。仅在点下载或检查更新时联网。")
			}
			Section("来源与许可") {
				Link("amzxyz 与万象词库贡献者", destination: URL(string: "https://github.com/amzxyz/rime-wanxiang-data")!)
				Link("CC BY 4.0", destination: URL(string: "https://creativecommons.org/licenses/by/4.0/")!)
				Text("桃酥规范化读音，去重并过滤已收录词语，使用内置单字编码生成五笔索引。").font(.footnote)
			}
		}.navigationTitle("外部词库")
	}

	private func bytes(_ value: Int) -> String {
		ByteCountFormatter.string(fromByteCount: Int64(value), countStyle: .file)
	}
}
