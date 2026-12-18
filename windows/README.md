# Windows 版本

Windows 版本使用 C++17 TSF 薄宿主和当前用户共享的 Go 核心，与 macOS 共用输入规则、词库、造词、调频和后台查询。C++ 负责系统按键、预编辑、上屏、候选窗和菜单。支持 Windows 10/11 x64 及 Windows 11 ARM64，仍为实验性版本。

2026-12-16 已在 Windows 11 ARM64 虚拟机通过新核心的 DLL/语言栏检查、服务启动、造词收词、Unicode、CLI 和 Go 核心/服务测试。新版本 x64 完成交叉构建与包架构检查。更广泛的实际应用兼容性仍待验收，见 [验证清单](VERIFICATION.md)。

按键、用户词库和所有功能见[主 README](../README.md)，共享架构见[开发说明](../docs/development.md)。

## 安装测试包

选择与 **Windows 系统架构** 一致的 `taosu-windows-x64-preview.zip` 或 `taosu-windows-arm64-preview.zip`。

测试包包含 `Taosu.dll`、`TaosuCore.exe`、查询程序、内嵌内部词库、版本摘要、CLI、性能与接口测试、安装脚本和许可。使用测试包无需安装 Go、Visual Studio、Python 或 CMake。外部词库不随包提供，首次启动后后台下载到 `%APPDATA%\Taosu\dicts\`，之后每周检查更新；自备词库放在 `%APPDATA%\Taosu\external\`。安装目录不保存外部词库。

解压到 Windows 本地目录，在包目录运行：

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\smoke-windows.ps1
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\install-windows.ps1
```

smoke 使用独立临时数据验证原生适配、DLL、语言栏、服务发现与启动、C++/Go 完整工作流及真实 Unicode 查询，不注册输入法。安装后按 Win+空格选择「桃酥」，在记事本输入 `wq` 后按空格，检查上屏「你」。输入源列表未刷新时可注销并重新登录。

程序安装在 `%LOCALAPPDATA%\Programs\Taosu\<架构>\version-<标识>\`，用户数据在 `%APPDATA%\Taosu\`。注册和安装记录失败时尝试恢复原版本；标准用户权限与全部失败回退场景仍待验证。

## 更新与卸载

新包再次运行 `install-windows.ps1`，会创建版本目录，保留已被应用加载的旧 DLL。请保存输入内容后完全退出相关应用并重开；浏览器后台进程也可能持有旧 DLL，注销可确保重新加载。

不同核心版本通过摘要区分，各自仅运行一个当前用户服务；跨版本文件锁保护个人数据。所有连接退出两分钟后服务保存并结束，正常关闭同样保存。

包内有 `uninstall-windows.ps1`；完整卸载仍待验收。若未找到安装记录，可根据 `installation.json` 定位版本目录，运行其中的 `unregister-windows.ps1`，退出应用并注销后再删除程序目录。保留 `%APPDATA%\Taosu\` 即保留个人数据。

## 构建与测试

### 在 Mac 上验证

```bash
./scripts/tests/test.sh
cmake -S windows -B build/windows-core -DCMAKE_BUILD_TYPE=Release \
	-DCMAKE_CXX_FLAGS="-isystem $(xcrun --show-sdk-path)/usr/include/c++/v1"
cmake --build build/windows-core
ctest --test-dir build/windows-core --output-on-failure
```

默认测试运行 Go 业务规则、Swift/C++ 原生适配以及真实 TCP 联动，不需要安装输入法。词库未下载时使用测试数据；下载后增加真实词库检查。

### 在 Mac 上生成 Windows 测试包

需要 Zig、Go 和公开的微软 TSF 头文件。已使用 Zig 0.15.1 验证：

```bash
mkdir -p build/windows-sdk-headers
curl -fL -o build/windows-sdk-headers/msctf.h https://raw.githubusercontent.com/microsoft/win32metadata/main/generation/WinSDK/RecompiledIdlHeaders/um/msctf.h
curl -fL -o build/windows-sdk-headers/ctfutb.h https://raw.githubusercontent.com/microsoft/win32metadata/main/generation/WinSDK/RecompiledIdlHeaders/um/ctfutb.h
python3 scripts/tests/check-windows-cross.py --arch x64 --package
python3 scripts/tests/check-windows-cross.py --arch arm64 --package
```

输出为 `build/taosu-windows-<架构>-preview.zip`。脚本检查 PE 架构和 SHA-256，Mac 上不执行或注册 Windows 程序。`build-windows.sh amd64|arm64` 仅生成 Go 核心、查询程序和资源，不含 TSF DLL。

### 在 Windows 上原生构建

需要 Visual Studio 的 C++ 桌面开发、目标 MSVC/SDK、CMake 和 Go：

```powershell
./scripts/build/build-windows.ps1 -Architecture x64
./scripts/build/build-windows.ps1 -Architecture ARM64
```

默认 Release，运行原生适配与接口测试后打包。无 Go 时可复用同架构 Go 产物：

```powershell
./scripts/build/build-windows.ps1 -Architecture ARM64 -CoreExecutable C:\Taosu\TaosuCore.exe -QueryExecutable C:\Taosu\TaosuQuery.exe
```

脚本核对两个 Go 程序的 PE 架构。打包后运行 `smoke-windows.ps1` 验证实际服务联动。新版完整 MSVC 构建、安装回退及手动更新流程仍需端到端验收；旧 C++ 核心的 MSVC 测试结果不能代替新版验证。

在源码目录手动执行 `./scripts/deploy/reload-windows.ps1 -Architecture x64`（ARM64 使用 `-Architecture ARM64`）重新构建并安装；语言栏不提供构建入口。日志在 `%LOCALAPPDATA%\Taosu\logs\reload.log`，同架构使用命名互斥锁避免并行更新。

## 调试与性能

```powershell
./taosu_cli.exe . C:\Temp\taosu-cli-user
./taosu_benchmark.exe . C:\Temp\taosu-benchmark-user
```

CLI 按行输入编码，以 `:space`、`:enter`、`:escape`、`:backspace`、`:up`、`:down`、`:left-shift`、`:right-shift` 模拟按键，只显示提交结果，不向应用注入文字。性能工具测量上下文创建及按键预判加处理的完整 RPC。

原生 `OnTestKeyDown` 使用 Go 的无副作用预判；处理结果即使 `handled=false` 也须先提交文字再透传。断线清理 TSF 预编辑，不重试请求。服务负责个人文件监测、后台重载和词频保存。

## 候选窗与限制

候选窗不抢焦点，支持浅色/深色和 DPI 缩放。词语 12 DIP，序号和编码 10 DIP 等宽，编码右对齐；以文字明暗表示选中项，无整行蓝色背景或阴影。Unicode 分列显示字符、码位与名称。无候选或提示时隐藏，`zm` 空编辑器仍显示标题。

光标跟随保留 TSF 布局通知与有限重试：同上下文有效位置最多保留 200 毫秒，500 毫秒内重试；明确不可见时隐藏。Edge 闪烁修复仍待实际反馈。

尚无正式签名发行安装器；UI-less 游戏接口、跨应用进程模式同步、系统任务栏菜单、Office、多屏与复杂编辑器仍待完善或验收。

安装更新时为新包创建独立的 `version-<随机ID>` 目录，将 COM/TSF 注册路径指向新目录的 `Taosu.dll`，并串行切换到新的共享核心。已经加载 DLL 的应用保留原映射，重开应用后使用新 DLL；安装流程不原地覆盖正在使用的 DLL，旧目录暂时保留。新版 DLL 检测到与核心协议不一致时会提示重启当前应用，不做旧协议适配。
