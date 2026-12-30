# iOS 试验版

包含 SwiftUI 宿主 App 和 UIKit 键盘扩展，最低 iOS 16。键盘通过 C ABI 在进程内调用 Go 输入核心，使用仓库自带的五笔及词表数据；不运行桌面后台服务，不使用 App Groups，默认离线，个人词频保存在键盘私有目录。输入和系统按键声音无需「允许完全访问」；可选的「允许完全访问」用于按键触感和[自建同步](sync.md)。在桃酥 App 的「数据同步」中配置和测试连接，保存后重新调出键盘生效。未配置时不上传数据。

当前已通过 Mac 上的 Swift → C → Go 联动测试、Xcode 的模拟器 Debug 构建和 iPhone arm64 Release 构建，宿主已在 iOS 18.6 和 iOS 27.3 模拟器安装并启动。已在模拟器启用并通过真实键盘切换及原码提交测试；已在 iPhone 17 Pro Max 验证签名安装、启动和 App 与键盘之间的共享钥匙串双向读写。

## 准备工程

1. 安装完整 Xcode，启动一次，确认许可协议并完成 iOS 平台组件安装。
2. 确认终端中能运行 Go 及 Python 3。
3. 在仓库根目录运行：

```bash
./ios/scripts/prepare-ios.sh
open ios/Taosu.xcodeproj
```

脚本使用 Go 标准工具生成 iPhone arm64 和arm64/x86_64 通用模拟器静态库，打包为本地的 `ios/Frameworks/TaosuCore.xcframework`；Xcode 工程 `ios/Taosu.xcodeproj`、共享的 Taosu scheme 和 `Info.plist` 直接保存在仓库中维护。无需下载词库或额外安装工程生成工具；第三方许可会随包附带，首次准备时如缺少许可缓存，脚本会下载并校验许可文本。Go 代码或内置词库修改后应重新执行脚本；生成的二进制不提交 Git。

如果 Xcode 尚未成为默认开发目录，可指定：

```bash
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer ./ios/scripts/prepare-ios.sh
```

## 安装到自己的 iPhone

1. 在 Xcode → Settings → Accounts 登录自己的 Apple 账号。
2. 在 **Taosu 和 TaosuKeyboard 两个 target** 的 Signing & Capabilities 中选择自己的 Team。
3. 若默认 Bundle Identifier 无法注册，修改为唯一标识；扩展须以宿主标识为前缀，例如 `com.yourname.taosu` 和 `com.yourname.taosu.keyboard`。两个 target 使用同一 Team、相同的 `TAOSU_SYNC_GROUP` 和 `Sync.entitlements`。无需添加 App Groups 能力。
4. 连接 iPhone，按系统提示启用开发者模式、信任设备。选择 Taosu scheme 和 iPhone，运行。
5. 手机打开「设置 → 通用 → 键盘 → 键盘 → 添加新键盘」，选择桃酥。
6. 在桃酥 App 的测试输入框中长按地球键，切换到桃酥。

个人签名到期后需重新通过 Xcode 部署，以 Xcode 显示的签名有效期为准。签名和 Bundle Identifier 可以在 Xcode 工程中直接修改并提交。

## 手动造词

输入 `zm`，键盘顶部会增加一行。与普通输入一样，点击候选或按空格确认后才会追加到草稿。四码只有一个候选时也需确认。退格先删编码，再逐字删除草稿。草稿和编码不会上屏。

至少组出两个汉字且没有待选编码时，候选栏显示生成的五笔码。点「保存」或按右下角的保存键，新词即可使用。重复或保存失败时保留草稿。点「取消」、切换输入框或离开键盘会放弃草稿。

新词保存在键盘私有目录的 `frequencies.txt`，初始词频为 1，可随个人词频同步。不生成拼音，也不写入 `manual.txt`。单独输入 `z` 时前缀只显示在键盘上，按回车仍可提交。

## 键盘验收

- 五笔输入 `imde`，点击「没有」上屏；四码唯一候选仍需确认。
- 输入 `imde` 后按回车，应直接上屏 `imde`，即使有「没有」候选；输入 `hello` 后按回车，上屏 `hello`。
- 五笔输入 `a`，在候选栏左右拖动，检查候选词连续跟手移动，松手后自然减速且不吸附，点击候选或空格确认当前页首词。空闲时滑动候选栏不产生输入。
- 在「没有」待选时切换数字符号，点击 `3`，应上屏「没有3」，不能选择第三候选；点击逗号应上屏中文逗号，不能翻页。
- 编码中退格删除编码，无编码时删除宿主文字；长按退格连续删除，松手停止。回车有编码时提交原码，无编码时执行宿主回车。
- 键盘不提供拼音、英文模式或大小写切换；检查顶部和空格左侧没有模式切换键。「123」打开数字页，「符」打开符号页，「五笔」返回编码键盘。
- 长按地球键应显示系统键盘菜单；检查浅色/深色、横竖屏、切换输入框和移动光标。离开键盘或切换文档时结束预编辑，保留已显示的原码并清空待选状态。
- 按键、候选词和长按退格重复时应按系统设置播放系统按键音（静音模式或关闭「声音」后停止）；开启「允许完全访问」后同时产生轻触震动，并受系统触感和振动设置控制。
- 在 Safari、备忘录等 App 中验证；密码框切回系统键盘属于平台行为。
- 在真机观察连续输入时的启动耗时、内存峰值及系统是否终止扩展。

## 实现范围

支持内置五笔 86、触摸选词及连续横向滚动、两页数字符号和连续退格。按键按下时播放系统按键音（跟随系统声音与静音设置）并触发轻触震动（跟随系统触感和振动设置，需允许完全访问）。字母区采用系统键盘式四排布局：第二、三行错位，第三行左侧为符号入口、右侧为退格，底部为数字入口、逗号、空格和回车；采用与系统键盘相近的不透明底色、统一的白色大圆角按键及无阴影外观，随深色外观切换。空格右下角显示淡色「五」，默认回车使用箭头图标。手机端每次最多保留前 30 个候选，候选栏只显示候选词，不显示剩余编码提示或翻页箭头；候选词跟手连续横向滚动，松手后自然减速，不分页、不吸附；点击任意位置的候选词上屏。键盘使用普通 UIInputView 底板，避免叠加系统键盘材质导致顶部多出一截；iOS 26 及之后由键盘自身裁剪顶部圆角，保持首次显示和切换后的外形一致。没有拼音或英文直输模式；需要英文字母时输入编码后按回车原样提交。编码通过 iOS 预编辑接口显示在宿主文本框的光标处；选词替换为汉字，回车确认原码，候选栏仅显示候选词。键盘视图只构建一次，按键更新候选及状态，避免每次输入重建全部按钮。

输入状态和提交规则复用 `core.Engine`；`ios/mobile` 适配触摸选词、翻页、字面符号和候选页数据，并禁止桌面端 Shift 模式切换及分号临时拼音入口。基础词库每个扩展进程加载一次，会话独立，C 返回的 JSON 缓冲区由 Swift 释放。Go GC 使用 24 MiB 软内存目标；这不限制整个键盘的内存。Mac 联动测试（含反复创建/释放 200 个会话）测得最大 RSS 约 44 MiB、峰值 memory footprint 约 36 MiB；不含 UIKit，不能替代真机测量。

暂不包含桌面端 Session 层的外部查询、计算器、日历和滑行输入。App 与键盘通过共享钥匙串交换同步配置和状态，待选状态仅保存在当前扩展会话。与桌面端的完整功能对比见[平台差异](platforms.md)。

## 本机验证

仅有 Command Line Tools 时也能验证原生桥接、词库和输入状态，无需 iOS SDK：

```bash
./ios/scripts/test-ios-core.sh
```

它会生成 macOS 静态库，将实际的 Swift 适配器与 C 接口链接后运行，验证五笔、回车原码提交、触摸选词、数字不误选、翻页、会话隔离和反复释放。此测试不编译 UIKit，也不替代模拟器或真机测试。

完整 Xcode 就绪后：

```bash
./ios/scripts/prepare-ios.sh
xcodebuild -project ios/Taosu.xcodeproj -scheme Taosu \
	-destination 'generic/platform=iOS Simulator' \
	-derivedDataPath build/ios-derived \
	-configuration Debug CODE_SIGNING_ALLOWED=NO build
```

键盘只设置自身的一条内容高度约束，不修改宿主约束，也不把系统分配的临时窗口高度反馈给尺寸计算。当前 Face ID 竖屏参数依据 iOS 27.3、iPhone 18 Pro（402 点宽）的实测：扩展内容高 236 点、候选栏上方通常缩进 17 点，因此扩展视图高 253 点；加上宿主底部区域 75 点，总高 328 点，与同一模拟器的系统键盘一致。iOS 26/27 在切换输入法后会在扩展视图之外由宿主额外加一条 17 点顶栏（Apple Developer Forums 843093 / FB24460699）；为此扩展会识别这种模式，去掉自身的 17 点缩进并把扩展视图降为 236 点，使宿主总高仍为 328 点，同时候选栏（6, 563, 40, 33）和首排按键（y=599）保持在原生键盘的位置。识别依据是宿主未缓存时的首轮布局高度（正常 216 点、从系统键盘切入 226 点）以及重新呈现时 `documentIdentifier` 是否保持不变（焦点未离开文本域说明发生了输入法切换）；扩展进程内的私有 API（`_UIHostedWindow`、`_UIViewServiceViewControllerOperator`、`UIKeyboardSceneDelegate` 等）实测在两种模式下取值完全相同，读不到宿主顶栏。若某些宿主在切换时不保持 `documentIdentifier`，或在同一控制器实例内切到后台再返回，仍可能回退到宿主多出 17 点顶栏的情况；其他设备尺寸和系统版本仍需分别验证。背景使用系统的圆角材质，避免不透明矩形在上下间距处形成色带。仅把候选栏移出扩展内容视图会导致裁字，不能作为修复。首次测量前初始化输入视图的宽高；宽度未就绪时使用屏幕宽度，避免首轮按零宽度选中另一套高度。Face ID 手机在连接宿主前即使用系统底栏，不根据未连接时的 needsInputModeSwitchKey 临时增加自己的底栏。工程的 TaosuKeyboardTests 检查首次测量、显示、切回及宿主反复分配尺寸时内容高度保持稳定。TaosuKeyboardUITests 先在模拟器系统设置中启用桃酥，再在真实扩展宿主中切到其他键盘再返回桃酥五次，先测量同一模拟器的系统键盘高度，并检查宿主总高、候选栏、首排按键和底部间距的稳定性，并保存各呈现方式的截图。可在 Xcode 选择模拟器后按 Command-U 运行，或使用：

```bash
xcodebuild -project ios/Taosu.xcodeproj -scheme Taosu \
	-destination 'platform=iOS Simulator,id=DEVICE_ID' \
	-derivedDataPath build/ios-derived \
	CODE_SIGNING_ALLOWED=NO test
```

将 DEVICE_ID 替换为 `xcrun simctl list devices available` 显示的模拟器编号。内部尺寸测试模拟宿主尺寸变化；界面测试通过系统地球键菜单操作实际键盘切换。真机仍应手工验收。

然后在 Xcode 选择真机，完成签名和上面的键盘验收。
