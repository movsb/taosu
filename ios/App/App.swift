import SwiftUI

@main
struct TaosuApp: App {
	var body: some Scene {
		WindowGroup {
			NavigationStack {
				Form {
					Section("启用桃酥") {
						Text("打开系统设置 → 通用 → 键盘 → 键盘 → 添加新键盘，选择桃酥。输入时长按地球键切换。")
						Text("本地词频学习无需联网。按键触感和可选的自建服务器同步需要「允许完全访问」。")
							.accessibilityIdentifier("dismiss-for-probe")
							.onTapGesture { UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil) }
					}
					Section("试一试") {
						KeyboardTestInput()
					}
					Section {
						NavigationLink("数据同步") { SyncSettingsView() }
						NavigationLink("外部词库") { DictionariesView() }
					}
					Section("功能说明") {
						Text("五笔 86、候选翻页及数字符号。空格选首词，回车直接提交当前编码，例如输入 hello 后按回车即可上屏 hello。左侧上箭头单按输入一个大写英文字母，双击锁定连续大写输入。")
						Text("长按 a、e、i、o、u、v 弹出拼音声调选择，默认高亮首项（u、i、o 为末项），原地左右滑动切换、松开上屏。空闲时长按空格进入光标拖动，左右滑动移动光标。123 旁的表情符号键可打开键盘内表情符号面板，底栏最左侧「五笔」返回。长按底部表情符号键进入 Unicode 搜索，字母键输入名称，数字键可直接输入码位；点击候选或按确认上屏。输入 zm 进入造词，选字后点保存或按回车。安装外部词库后，停输 3 秒可查看外部候选。个人签名到期后需通过 Xcode 重新部署。")
					}
					Section("关于") {
						NavigationLink("第三方许可") {
							ScrollView {
								Text(notices)
									.font(.footnote)
									.textSelection(.enabled)
									.frame(maxWidth: .infinity, alignment: .leading)
									.padding()
							}.navigationTitle("第三方许可")
						}
					}
				}.navigationTitle("桃酥")
			}
		}
	}
	private var notices: String {
		guard let url = Bundle.main.url(forResource: "ThirdPartyNotices", withExtension: "txt"),
			let text = try? String(contentsOf: url, encoding: .utf8) else {
			return "许可文件缺失，请重新运行准备脚本并安装。"
		}
		return text
	}
}

// Keep the marked range in UIKit. The demo has no model that needs to
// write the text back while the keyboard is composing its first word.
private struct KeyboardTestInput: UIViewRepresentable {
	final class Editor: UITextView, UITextViewDelegate {
		let prompt = UILabel()

		func textViewDidChange(_ textView: UITextView) {
			prompt.isHidden = hasText
			invalidateIntrinsicContentSize()
		}
	}

	func makeUIView(context: Context) -> Editor {
		let editor = Editor()
		editor.accessibilityIdentifier = "keyboard-test-input"
		editor.autocorrectionType = .no
		editor.autocapitalizationType = .none
		editor.backgroundColor = .clear
		editor.isScrollEnabled = false
		editor.textContainerInset = .zero
		editor.textContainer.lineFragmentPadding = 0
		editor.font = .preferredFont(forTextStyle: .body)
		editor.adjustsFontForContentSizeCategory = true
		editor.delegate = editor

		let prompt = editor.prompt
		prompt.text = "试试五笔 imde；输入 hello 后按回车"
		prompt.font = editor.font
		prompt.adjustsFontForContentSizeCategory = true
		prompt.textColor = .placeholderText
		prompt.translatesAutoresizingMaskIntoConstraints = false
		editor.addSubview(prompt)
		NSLayoutConstraint.activate([
			prompt.topAnchor.constraint(equalTo: editor.frameLayoutGuide.topAnchor),
			prompt.leadingAnchor.constraint(equalTo: editor.frameLayoutGuide.leadingAnchor),
			prompt.trailingAnchor.constraint(equalTo: editor.frameLayoutGuide.trailingAnchor)
		])
		editor.accessibilityHint = prompt.text
		return editor
	}

	func updateUIView(_ editor: Editor, context: Context) {}

	func sizeThatFits(_ proposal: ProposedViewSize, uiView: Editor, context: Context) -> CGSize? {
		guard let width = proposal.width else { return nil }
		let size = uiView.sizeThatFits(CGSize(width: width, height: .greatestFiniteMagnitude))
		return CGSize(width: width, height: size.height)
	}
}

private final class NoRedirect: NSObject, URLSessionTaskDelegate {
	func urlSession(_ session: URLSession, task: URLSessionTask,
		willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest,
		completionHandler: @escaping (URLRequest?) -> Void) {
		completionHandler(nil)
	}
}

private struct SyncSettingsView: View {
	@State private var draft = SyncSettings()
	@State private var saved: SyncSettings?
	@State private var receipt: SyncReceipt?
	@State private var notice = ""
	@State private var testing = false
	@State private var testResult = ""
	@State private var showTestResult = false
	@State private var confirmReset = false
	@State private var loaded = false
	@Environment(\.scenePhase) private var phase

	var body: some View {
		Form {
			Section {
				Toggle("启用同步", isOn: $draft.enabled)
				Label("未开启「允许完全访问」时，桃酥键盘无法同步。", systemImage: "info.circle")
					.font(.footnote)
				Text("设置 → 通用 → 键盘 → 键盘 → 桃酥 → 允许完全访问")
					.font(.footnote).foregroundStyle(.secondary)
				TextField("服务器地址", text: $draft.server, prompt: Text("https://sync.example.com"))
					.keyboardType(.URL)
					.textInputAutocapitalization(.never)
					.autocorrectionDisabled()
					.accessibilityLabel("服务器地址")
				SecureField("访问令牌", text: $draft.token)
					.textInputAutocapitalization(.never)
					.autocorrectionDisabled()
			} header: {
				Text("自建服务器")
			} footer: {
				Text("请填写服务器根地址和本设备的令牌。内网 IP 可用 HTTP，令牌和数据会明文传输，仅限可信网络。启用后，键盘会向此服务器同步选词、次数及排除规则。")
			}
			Section {
				Button(testing ? "正在测试…" : "测试连接") {
					UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
					Task { await testConnection() }
				}
				.alert("测试连接", isPresented: $showTestResult) {
					Button("好", role: .cancel) {}
				} message: {
					Text(testResult)
				}
				Button("保存配置") { save(reset: false) }
					.disabled(!loaded)
				if !notice.isEmpty { Text(notice).font(.footnote) }
			}
			Section {
				LabeledContent("同步状态", value: saved?.enabled == true ? receipt?.message ?? "等待键盘启动" : "已关闭")
				LabeledContent("上次成功", value: receipt?.success?.formatted() ?? "暂无记录")
				Button("刷新状态") { refresh() }
			} footer: {
				Text("保存后重新打开桃酥键盘生效。测试连接仅检查服务器和令牌，不上传个人数据。")
			}
			Section {
				Button("重置同步状态", role: .destructive) { confirmReset = true }
					.disabled(!loaded || !draft.enabled || draft != saved)
			}
		}
		.disabled(testing)
		.navigationTitle("数据同步")
		.onAppear { refresh() }
		.onChange(of: phase) { state in if state == .active { refresh() } }
		.alert("重置同步状态？", isPresented: $confirmReset) {
			Button("取消", role: .cancel) {}
			Button("重置并重新上传", role: .destructive) { save(reset: true) }
		} message: {
			Text("下次打开键盘会备份旧状态，并把本机全部词频和排除规则上传到 \(draft.server)。已有数据可能重复累计。仅在迁移到空租户时使用。")
		}
	}

	private func refresh() {
		do {
			let store = try SyncStore.shared()
			let current = try store.read(SyncStore.settings, as: SyncSettings.self)
			if !loaded || draft == saved { draft = current ?? SyncSettings() }
			saved = current
			let result = try store.read(SyncStore.receipt, as: SyncReceipt.self)
			receipt = result?.revision == current?.revision ? result : nil
			loaded = true
		} catch {
			notice = error.localizedDescription
			loaded = false
		}
	}

	private func normalize() {
		draft.server = draft.server.trimmingCharacters(in: .whitespacesAndNewlines)
		draft.token = draft.token.trimmingCharacters(in: .whitespacesAndNewlines)
	}

	private func save(reset: Bool) {
		UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
		normalize()
		guard !draft.enabled || draft.endpoint != nil else {
			notice = draft.validationMessage
			return
		}
		var next = draft
		next.revision = UUID()
		next.reset = reset ? UUID().uuidString.replacingOccurrences(of: "-", with: "") : nil
		do {
			try SyncStore.shared().write(next, to: SyncStore.settings)
			saved = next
			draft = next
			receipt = nil
			notice = reset ? "已请求重置，请重新打开桃酥键盘" : "配置已保存，请重新打开桃酥键盘"
		} catch { notice = error.localizedDescription }
	}

	@MainActor private func testConnection() async {
		guard !testing else { return }
		defer { showTestResult = true }
		normalize()
		guard let endpoint = draft.endpoint else {
			testResult = draft.validationMessage
			return
		}
		testing = true
		defer { testing = false }
		let session = URLSession(configuration: .ephemeral, delegate: NoRedirect(), delegateQueue: nil)
		defer { session.invalidateAndCancel() }
		var request = URLRequest(url: endpoint, timeoutInterval: 12)
		request.httpMethod = "POST"
		request.setValue("Bearer " + draft.token, forHTTPHeaderField: "Authorization")
		request.setValue("application/json", forHTTPHeaderField: "Content-Type")
		do {
			request.httpBody = try JSONSerialization.data(withJSONObject: ["batch_id": UUID().uuidString, "version": 0])
			let (data, response) = try await session.data(for: request)
			let code = (response as? HTTPURLResponse)?.statusCode ?? 0
			guard code == 200 else {
				testResult = code == 401 ? "令牌无效或已撤销" : "连接失败（HTTP \(code)）"
				return
			}
			let result = try JSONSerialization.jsonObject(with: data) as? [String: Any]
			testResult = result?["version"] is Int && result?["frequencies"] is [String: Any] ? "连接成功，令牌有效" : "服务器响应格式不匹配"
		} catch let error as URLError {
			testResult = "连接失败，" + error.localizedDescription
		} catch { testResult = "服务器响应格式不匹配" }
	}
}
