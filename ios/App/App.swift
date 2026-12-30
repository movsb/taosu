import SwiftUI

@main
struct TaosuApp: App {
	var body: some Scene {
		WindowGroup {
			NavigationStack {
				Form {
					Section("启用桃酥") {
						Text("打开系统设置 → 通用 → 键盘 → 键盘 → 添加新键盘，选择桃酥。输入时长按地球键切换。")
						Text("本版本离线运行；输入和按键声音无需开启「允许完全访问」，开启后才会提供按键触感反馈（iOS 限制）。")
							.accessibilityIdentifier("dismiss-for-probe")
							.onTapGesture { UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil) }
					}
					Section("试一试") {
						TextField("试试五笔 imde；输入 hello 后按回车", text: $text, axis: .vertical)
							.accessibilityIdentifier("keyboard-test-input")
							.autocorrectionDisabled()
							.textInputAutocapitalization(.never)
					}
					Section("首版功能") {
						Text("五笔 86、候选翻页及数字符号。空格选首词，回车直接提交当前编码，例如输入 hello 后按回车即可上屏 hello。")
						Text("暂不支持手动造词、词频学习和扩展词库。个人签名到期后需通过 Xcode 重新部署。")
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
	@State private var text = ""
}
