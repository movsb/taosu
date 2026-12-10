# Windows 版本

桃酥的实验性 Windows 移植使用 C++17 输入核心、TSF 进程内 DLL 和 Go 离线查询程序。
优先支持 Windows 10/11 x64，同时提供 Windows 11 ARM64 构建。
目前已通过 x64 MSVC 原生构建与八项测试；ARM64 测试包已在 Windows 11 虚拟机安装，
用户确认基本输入可用，性能优化后切换和打字明显改善。尚不是经过完整兼容性验收的正式发行版。

## 当前功能

- 五笔、全拼、音节分隔、前缀补全、精确候选优先、权重及五笔反查。
- 每页五项，数字选词、方向键选择、逗号句号翻页；四码和第五码不自动提交。
- 左右 Shift 模式切换、分号临时拼音、中文标点、小数点、`z` + Tab。
- `u+` Unicode 码位、`p?` 数字声调、`u?` 离线名称搜索。
- `zm` 临时造词、读音组合选择、重复检查及保存；编码后 `*` 扩展收词。
- 用户词库、按词或编码排除、自动补词、个人词频、后台查询与词库刷新。
- TSF 预编辑与提交、候选窗、右键菜单，以及注册、版本目录安装和更新脚本。

核心功能有回归测试，但不代表每项功能都已在所有 Windows 应用中验证。
按键和词库格式见[主 README](../README.md)，具体证据与缺口见[验证清单](VERIFICATION.md)。

## 安装测试包

选择与 **Windows 系统架构** 一致的包：

| 系统 | 测试包 |
| --- | --- |
| Intel/AMD x64 Windows | `taosu-windows-x64-preview.zip` |
| Windows 11 ARM64 | `taosu-windows-arm64-preview.zip` |

测试包由本仓库构建生成，包含 DLL、查询程序、词库、CLI、性能工具、两个 Windows 接口测试程序、
安装脚本、许可和 SHA-256 清单。使用现成测试包无需安装 Visual Studio、Go 或 CMake。

解压到 Windows 本地磁盘，在包目录打开 PowerShell：

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\smoke-windows.ps1
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\install-windows.ps1
```

`smoke-windows.ps1` 先检查 DLL 加载与卸载、语言栏接口、真实 Unicode 查询及 CLI 提交，
只创建临时测试数据，不注册输入法。检查通过后再运行安装脚本。
安装脚本检查系统架构，调用 DLL 注册 COM 与 TSF 中文输入配置，然后记录安装版本。

安装后按 Win+空格选择「桃酥」，在记事本输入 `wq` 后按空格，检查能否上屏「你」。
若输入源列表未刷新，注销并重新登录 Windows 后重试。

程序位于 `%LOCALAPPDATA%\Programs\Taosu\<架构>\version-<标识>\`，
安装记录为同级 `installation.json`；用户文件位于 `%APPDATA%\Taosu\`。
注册脚本需要能够写入相关 COM/TSF 注册项，当前已在测试虚拟机成功执行，标准用户权限场景仍待验证。

## 更新与卸载

更新时，解压新包并再次运行其中的 `install-windows.ps1`。
它创建新的版本目录，不覆盖应用已加载的 DLL；注册或记录更新失败时尝试恢复原版本。
旧版本暂时保留。新版本安装成功，不代表已有应用已经切换：请保存输入内容并完全退出应用后重开；
浏览器后台进程可能仍持有旧 DLL，注销 Windows 后重新登录可以确保重新加载。

自动卸载入口为包内的 `uninstall-windows.ps1`。完整卸载流程和 ARM64 架构识别仍待验收。
若脚本提示找不到安装记录，可从 `installation.json` 确认当前版本，进入对应的版本目录执行：

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\unregister-windows.ps1
```

注销后关闭应用并注销登录，再手动清理不再使用的程序版本目录。保留 `%APPDATA%\Taosu\` 即可保留个人数据。
若曾直接运行 `register-windows.ps1` 注册构建目录，应从原构建目录运行 `unregister-windows.ps1`，
不要提前删除被注册的目录。

## 候选窗与菜单

候选窗不抢焦点，支持浅色与深色外观。选中词用主文字色，其他词、序号和编码用次文字色，
不使用蓝色整行背景或窗口阴影。词语使用 12 DIP 的微软雅黑 UI，序号和编码使用 10 DIP 等宽字体，
随 DPI 缩放；词语左对齐、编码右对齐，Unicode 搜索分列显示字符、码位和名称。

普通输入没有候选或提示时隐藏窗口；输入 `zm` 后，即使临时词语仍为空，也会立即显示造词标题。
右键候选窗可重新加载词库和打开个人词库目录，普通词条上还可删除词条或指定五笔编码。
系统语言栏菜单已有实现和接口测试，但任务栏中的实际显示尚未完整验证。

候选窗订阅 TSF 布局通知以跟随光标。布局暂不可用时，最多保留同一输入上下文的有效位置 200 毫秒，
并在 500 毫秒内有限重试；明确不可见时隐藏。绘制使用双缓冲。
这项针对 Edge 地址栏和搜索框闪烁的修复已部署并通过检查，实际交互效果尚待用户确认。

## 构建与测试

### 在 Mac 上测试核心

需要 C++17 编译器和 CMake。运行查询联动测试时还需要 Go。
先按主 README 下载 `wubi86_jidian.txt` 和 `pinyin_simp.txt`，再运行：

```bash
cmake -S windows -B build/windows-core -DCMAKE_BUILD_TYPE=Release
cmake --build build/windows-core
ctest --test-dir build/windows-core --output-on-failure
build/windows-core/taosu_dictionary_tests wubi86_jidian.txt pinyin_simp.txt
./scripts/build-external-query.sh "$PWD/build/WubiQueryTest"
build/windows-core/taosu_cli wubi86_jidian.txt pinyin_simp.txt /tmp/taosu-user build/WubiQueryTest
```

若 Command Line Tools 的 C++ 头文件仅位于 SDK，配置时额外传入：

```bash
-DCMAKE_CXX_FLAGS="-isystem $(xcrun --show-sdk-path)/usr/include/c++/v1"
```

CLI 按行输入编码，使用 `:space`、`:enter`、`:escape`、`:backspace`、`:up`、`:down`、
`:left-shift`、`:right-shift` 模拟按键。只显示提交结果，不向其他应用注入文字。

### 在 Mac 上生成 Windows 测试包

使用 Zig 交叉编译 DLL，Go 交叉编译查询程序。已验证 Zig 0.15.1。
Zig 自带的 MinGW TSF 声明不完整，需要微软公开的接口头文件：

```bash
mkdir -p build/windows-sdk-headers
curl -fL -o build/windows-sdk-headers/msctf.h https://raw.githubusercontent.com/microsoft/win32metadata/main/generation/WinSDK/RecompiledIdlHeaders/um/msctf.h
curl -fL -o build/windows-sdk-headers/ctfutb.h https://raw.githubusercontent.com/microsoft/win32metadata/main/generation/WinSDK/RecompiledIdlHeaders/um/ctfutb.h
python3 scripts/check-windows-cross.py --arch x64 --package
python3 scripts/check-windows-cross.py --arch arm64 --package
```

输出为 `build/taosu-windows-<架构>-preview.zip`。
脚本启用 `-O2`，检查 PE 架构并生成 SHA-256 清单；不在 Mac 上执行、注册或安装 Windows 程序。
省略 `--package` 时，只生成 `build/windows-zig-<架构>/` 中的编译产物。
本地生成的 MinGW UUID 适配文件仅供交叉编译，不进入安装包，也不替代 MSVC 的接口定义。

以下脚本只生成查询程序和资源，**不包含 TSF DLL**：

```bash
./scripts/build-windows.sh amd64
./scripts/build-windows.sh arm64
```

### 在 Windows 上原生构建

安装 Visual Studio 的「使用 C++ 的桌面开发」、目标架构 MSVC、Windows SDK 和 CMake 工具。
在可以调用 `cmake`、`ctest` 的开发者 PowerShell 中执行：

```powershell
./scripts/build-windows.ps1 -Architecture x64
./scripts/build-windows.ps1 -Architecture ARM64
```

默认使用 Release，构建并运行测试，再生成 `build/windows-x64/` 或 `build/windows-arm64/` 安装包。
自行编译查询程序需要 Go；也可复用 Mac 生成的同架构查询程序，Windows 无需安装 Go：

```powershell
./scripts/build-windows.ps1 -Architecture ARM64 -QueryExecutable C:\TaosuPreview\WubiExternalQuery.exe
```

x64 曾直接使用 MSVC 的 `cl/link` 完成 DLL 构建及八项测试；完整 CMake 构建、打包与菜单重建流程仍需端到端验收。
开发包记录源码目录后，语言栏可提供「重新构建并加载输入法」，调用 `reload-windows.ps1`。
日志位于 `%LOCALAPPDATA%\Taosu\logs\reload.log`，同架构重建使用命名互斥锁避免并行更新。

## 用户数据与核心接口

用户文件沿用 macOS 格式：`manual.txt`、`excluded.txt`、`frequencies.txt`、`settings.json`；
外部词库可放入 `external/`、`cn_dicts/`。备份这些个人文件即可，`tmp/` 中的锁、报告和日志无需备份。

宿主使用 `Session::handle(Event)`，即使 `handled=false` 也先处理返回的 `commit`，再传递未处理按键。
`Session::view()` 提供预编辑、造词状态、当前页候选、选中项、提示及后台状态。
Session 不可复制或移动；Session 与共享 UserData 的操作必须在同一宿主线程进行，后台线程只操作独立快照。

后台查询支持主动取消和迟到结果丢弃。个人文件每秒检查元数据，变化后后台重载，失败时保留旧字典。
同进程上下文复用只读词库快照，源词库或个人文件变化后失效；用户词频独立排序。
词频通过进程间文件锁重读并合并增量，连续十分钟没有选词后保存；跨应用实际保存行为仍需长期验证。
合并报告写入 `tmp/dictionary-merge-report.md` 和 `.json`，运行时仅保留各类前 30 个示例。

### 性能测量

```powershell
./taosu_benchmark.exe ./resources/wubi86_jidian.txt ./resources/pinyin_simp.txt C:\Temp\taosu-benchmark-user
```

使用独立临时用户目录测量首次加载、同进程新上下文及首字母查询。
此前 ARM64 虚拟机核心测量：首次加载约 1.5 秒、后续上下文约 0.75 毫秒、首字母查询中位约 2 毫秒。
用户已确认性能优化后切换和打字明显变快；这些数字不能代替应用完整输入延迟测量，首次加载仍待优化。

## 已知限制

- 尚无正式发行安装器，签名及发行流程未完成。
- UI-less 候选接口尚未实现，不能保证游戏或全屏应用可用。
- 跨应用进程的输入模式同步尚未完成。
- 系统语言栏菜单、Office、多屏与高 DPI、复杂编辑器及多架构应用兼容性尚需验收。
- Edge 闪烁修复仍待实际反馈；首次进入新应用仍有词库加载延迟。
- 安装更新已在虚拟机执行，完整卸载、权限、失败回退和长期使用仍需进一步验证。

TSF 接口参考：[架构](https://learn.microsoft.com/en-us/windows/win32/tsf/architecture)、
[注册](https://learn.microsoft.com/en-us/windows/win32/tsf/text-service-registration)、
[布局位置](https://learn.microsoft.com/en-us/windows/win32/api/msctf/nf-msctf-itfcontextview-gettextext)。
