# Windows 移植

目标优先级为 Windows 10/11 x64，然后是 Windows 11 ARM64。
当前已实现 C++17 输入核心、会话交互和 Go 离线查询接入，并加入第一版 TSF DLL、
候选窗口和注册源码。TSF 前端已通过 MSVC/Windows SDK 编译及链接，实际应用输入仍待验证，不能视为可用发行版。

## 已实现的核心

- 五笔、全拼、音节分隔、前缀补全、精确候选优先、词库权重及五笔反查。
- 每页五项、数字选词、方向键选择、逗号句号翻页，四码和第五码不自动提交。
- 左右 Shift 单独敲击识别、英文与拼音切换、分号临时拼音、中文标点与引号配对。
- `z` + Tab、原码提交、取消、退格、快捷键与失焦处理。
- `u+` Unicode 码位、`p?` 数字声调、`u?` 名称搜索与候选选择。
- `zm` 临时造词、五笔/拼音编辑、汉字退格、读音组合选择、重复检查及保存。
- 编码后 `*` 扩展收词、已有词过滤、读音确认、保存并上屏、取消返回原编码。
- 用户词库、按词或五笔编码排除、自动补词、`settings.json` 补词开关。
- 共享个人词频、精确候选优先、五笔一至三码不调频，连续十分钟空闲后保存。
- 后台查询与词库刷新、迟到查询丢弃、失败保留旧字典、原子替换用户文件。

上述核心行为已在 Mac 上测试；原生 UI 与 TSF 的接入代码仍待 Windows 验证。

## 在 Mac 上构建和测试

需要 C++17 编译器、CMake 和 Go，词库下载方法见根目录 README。

```bash
cmake -S windows -B build/windows-core
cmake --build build/windows-core
ctest --test-dir build/windows-core --output-on-failure
build/windows-core/taosu_dictionary_tests wubi86_jidian.txt pinyin_simp.txt
./scripts/build-external-query.sh "$PWD/build/WubiQueryTest"
build/windows-core/taosu_cli wubi86_jidian.txt pinyin_simp.txt /tmp/taosu-user build/WubiQueryTest
```

如果 Command Line Tools 的 C++ 头文件仅安装于 SDK，配置时额外指定：

```bash
cmake -S windows -B build/windows-core \
  -DCMAKE_CXX_FLAGS="-isystem $(xcrun --show-sdk-path)/usr/include/c++/v1"
```

终端逐行输入编码；`:space`、`:enter`、`:escape`、`:backspace`、`:up`、`:down`、
`:left-shift`、`:right-shift` 代表对应按键。终端只显示提交结果，不注入其他应用。
可试 `u?command` + `:enter`、`u+1F600` + `:enter`、`p?ni3hao3` + `:enter`。

仅交叉构建 Go 查询程序及词库资源：

```bash
./scripts/build-windows.sh          # build/windows-amd64/
./scripts/build-windows.sh arm64    # build/windows-arm64/
```

## 在 Windows 上构建核心

安装 Visual Studio 的 C++ 桌面开发、对应架构 MSVC 工具、Windows SDK，另安装
CMake。如需在 Windows 编译查询程序，再安装 Go；也可复用 Mac 交叉编译的查询程序。在 PowerShell 中运行：

```powershell
./scripts/build-windows.ps1
./scripts/build-windows.ps1 -Architecture ARM64
# 复用 Mac 交叉编译的同架构查询程序，无需安装 Go：
./scripts/build-windows.ps1 -QueryExecutable C:\TaosuPreview\WubiExternalQuery.exe
```

脚本构建并测试 C++ 核心，构建 `Taosu.dll`，打包终端调试程序、Go 查询程序、词库和许可。
此脚本及 Win32 进程/文件替换分支尚未在 Windows 实机上验证。
Mac 的交叉构建成功不代表 TSF 或 Windows 应用兼容性通过。

## 宿主接口

`Session::handle(Event)` 是统一输入入口；不要绕过会话直接调用引擎处理用户按键。
宿主必须提交 `Result::commit`，即使 `handled=false`，然后再传递未处理按键。
`beep` 表示无效输入提示。`Session::view()` 返回预编辑、临时词语、当前页候选、
选中状态、说明文字和后台忙碌状态，供原生 UI 渲染。

用 `KeyTracker` 将真实 Shift 的按下/释放转换为单独敲击事件；组合输入、重复按键及
其他修饰键取消切换。失焦时重置 KeyTracker 并调用 `Session::deactivate()`，将其返回的 commit 提交给原输入客户端。普通候选会提交，未确认的特殊输入和临时造词会取消。

设置 `QueryService` 后，Unicode 和扩展查询通过后台工作线程运行，进程不经过 shell，
有超时及输出大小限制。宿主定时调用 `poll_queries()`、`poll_reload()` 刷新视图，
并调用 `save_if_due()` 落盘词频。`request_reload()` 异步刷新；`reload()` 同步刷新
供管理操作或测试使用。刷新失败通过 notice 或异常报告，旧字典保留。

同用户目录的会话共享词频；保存和重新加载通知其他会话更新词库。
Session 和共享 UserData 的所有操作必须在同一个宿主线程执行；后台线程只操作
独立快照。Session 不可复制或移动，所有会话应在宿主卸载前销毁。
读音组合按混合进制惰性枚举，不将所有组合一次性放入内存。

用户文件沿用 macOS 格式，目录由宿主指定：`manual.txt`、`excluded.txt`、
`frequencies.txt`、`settings.json`，外部词库可放 `external/`、`cn_dicts/`。
Windows 宿主使用 `%APPDATA%/Taosu/`；CLI 显式指定目录。

## 仍需完成与验证

完整对照、已知缺口和 Windows 首轮验证步骤见 [验证清单](VERIFICATION.md)。

- 第一版 TSF COM 服务、编辑会话、候选窗、右键删除及注册已写入，需 SDK 编译和运行验证。
- 预编辑显示属性已加入源码；滚动/布局变化时的候选窗跟随已加入源码；语言栏菜单及安装升级脚本已加入，但尚未在 Windows 实测。
- 注册/注销脚本可直接引用构建目录，另有独立版本目录的安装/更新脚本；尚无正式安装程序。
- Windows SDK/MSVC 编译验证及记事本、浏览器、Office 等真实输入测试。
- 与 macOS 回归用例继续对照，尤其是输入客户端切换和边界输入。

Windows API 参考：[CreateProcessW](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-createprocessw)。

## 当前验证记录

在 macOS 上通过六组 C++ 测试（严格编译警告、AddressSanitizer 和
UndefinedBehaviorSanitizer），覆盖输入、词库、持久化、完整造词与收词流程、
后台取消/多会话和子进程参数传递/大输出/失败/超时。
真实词库自动补入 19,559 个词，与现有 Swift 合并结果一致。
通过真实 Go 查询程序验证了 `u?command` 提交 ⌘ 和扩展收词查询。
原有 `scripts/test.sh` 的 Go/Swift 回归也通过。
这些结果不能替代 Windows 上的编译和系统输入验证。

## TSF 前端源码与注册草稿

`tsf/text_service.cpp` 实现 COM 输入服务、按键事件、独立上下文状态、
composition 写入/提交/结束、焦点切换及后台结果刷新。
按键先更新核心，再把文本快照交给 TSF 编辑会话，避免连续按键依赖尚未执行的文档锁。
造词阶段的文本不会写入原应用的 composition。

`tsf/candidate_window.cpp` 提供不抢焦点的五项候选窗、光标附近定位、深浅色、
右键删除词条/编码、重新加载和打开用户词库目录。
`module.cpp` 和 `register.cpp` 提供 COM 类工厂、DLL 生存期及语言 profile 注册。

Windows 构建后，在对应架构的 PowerShell 中可按下述步骤测试注册草稿：

```powershell
cd build/windows-x64
./register-windows.ps1
# 测试结束后注销；个人词库保留
./unregister-windows.ps1
```

注册会引用当前构建目录，请保留目录。脚本没有在本机执行过，注册权限、输入源显示、
编辑锁时序、应用兼容性和 DLL 卸载均需在 Windows 虚拟机验证。
ARM64 包使用 `build/windows-arm64`，应在 ARM64 PowerShell 中注册。

接口依据：[TSF compositions](https://learn.microsoft.com/en-us/windows/win32/tsf/compositions)、
[Microsoft IME sample](https://github.com/microsoft/Windows-classic-samples/tree/main/Samples/IME)。

`tsf/display_attribute.cpp` 实现预编辑下划线属性、属性枚举和 GUID 注册；
提交时清除属性，避免已上屏的文字继续带有输入标记。
Windows 构建还会运行 `taosu_tsf_dll` 测试，通过动态加载检查 COM 类工厂、
显示属性、枚举器和对象释放后的 DLL 可卸载状态。该测试不修改系统注册，
现已通过 Windows 11 x64 的 MSVC 原生构建及执行。

候选窗现订阅 `ITfTextLayoutSink`，布局或滚动变化后通过只读编辑会话重新查询光标位置。
同一上下文的重复通知会合并；切换输入框时取消订阅。光标区域明确不可见时隐藏窗口；浏览器暂未完成布局时，最多保留同一上下文的有效位置 200 毫秒，
并在 500 毫秒内有限重试，避免按键后隐藏再显示。候选绘制使用双缓冲。该路径已扩充 Windows DLL 接口测试，实际滚动行为仍待
Windows 应用验证。

## 版本目录安装与更新草稿

构建产物包含 `install-windows.ps1` 和 `uninstall-windows.ps1`。
在同架构 PowerShell 中运行安装脚本，会复制到
`%LOCALAPPDATA%/Programs/Taosu/<架构>/version-<唯一标识>/` 再注册。
重复安装创建新版本目录，不覆盖应用已加载的 DLL；注册失败尝试恢复原版本，
只有注册成功后才原子替换安装记录。旧目录保留，直到应用关闭后手动清理。

```powershell
cd build/windows-x64
./install-windows.ps1
# 卸载时从同架构包或安装目录运行
./uninstall-windows.ps1
```

卸载先注销 profile，成功后删除安装记录；保留版本文件和个人词库，避免强删已加载
DLL。上面脚本目前只完成源码审查，未在 Windows 上执行；注册权限、失败回退和
应用重启后的版本切换都需要实测。CMake 配置了静态 MSVC CRT，仍需 Windows
编译及依赖检查确认最终 DLL 的运行库依赖。

`tsf/language_bar.cpp` 提供系统语言栏菜单，显示五笔/拼音/英文模式，并提供重载词库和
打开个人词库目录入口；停用时移除菜单并断开回调及事件订阅。
Windows 专用 `taosu_language_bar` 测试覆盖菜单内容、模式通知、订阅释放和停用后的
回调失效。该测试已在 Windows 11 x64 通过，系统语言栏中的实际显示仍需验证。

收尾审查补充：读音选择阶段按右 Shift 会保留临时汉字并返回编辑；候选窗中的
引号/模式提示设置了短暂显示期限。菜单回调持有窗口生存期，停用时断开回调；
删除菜单捕获打开时的词条与编码快照，避免后台刷新后误删同一行的新候选。
这些核心状态变更有 Mac 回归覆盖，Win32 菜单重入和提示显示仍待 Windows 验证。

后台查询现在带有取消信号：更新关键词、Escape、切换上下文和销毁会话会取消旧任务，
进程读取循环终止子进程并回收句柄/进程状态，避免新请求或 DLL 停用等到旧查询超时。
子进程测试覆盖主动取消与旧查询被新请求替换；自定义 ProcessRunner 需要自行保证
返回时间（默认原生进程 runner 支持主动取消）。Windows 终止进程分支仍待实测。

词频保存改为在进程间锁内重读磁盘并合并本进程增量，防止多个应用分别保存时互相覆盖。
个人词条及排除规则写入也使用独立文件锁；锁竞争会保留未保存数据并报告/供定时器重试。
锁文件位于用户目录 `tmp/`，进程退出后操作系统释放锁，锁文件本身可保留。
Mac 测试覆盖两个独立词频快照的增量合并、写锁竞争后原文件不变以及重试保存。
Windows 使用 LockFileEx，仍需虚拟机验证实际跨应用行为。

同一 TSF 服务内创建新输入上下文时恢复持续输入模式和上次中文模式，临时拼音不会
传递过去。跨应用进程的系统模式同步尚需结合 Windows 输入模式 compartment 验证。

宿主定时器还调用 `poll_user_files()`，每秒比较个人词库、排除表、设置和词频的文件
状态；其他应用或文本编辑器修改后自动后台重载，保留当前编码与尚未保存的词频增量。
加载期间检测到文件再次变化时拒绝发布不一致快照，下一次检测继续刷新；读取失败保留
原字典并显示诊断。元数据轮询不扫描大型内置词库，也不监视可随查询即时读取的外部词库。

合并诊断还会生成 `tmp/dictionary-merge-report.md` 和 `.json`：记录原词条数量、
新增词语及单字取码、缺少编码的字符、简码组数量和全码首选变化。关闭自动补词后也会
重写报告，避免保留旧结果。报告写入失败只记录诊断，不阻止使用词库；发布的运行时
字典仅保留各类前 30 个示例，完整明细保留在磁盘。

开发构建的 `package.json` 记录 Windows 源码目录；源码中的重建脚本存在时，语言栏
提供「重新构建并加载输入法」。脚本串行执行构建和版本安装，同架构更新使用命名互斥锁，
日志位于 `%LOCALAPPDATA%/Taosu/logs/reload.log`。源码移动或缺失时不显示该入口。
此流程仍待 Windows 实测；已打开的应用需要退出重开或注销登录才能可靠切换已加载 DLL。

## Mac 上的 Windows 交叉检查

本机 Zig 0.15.1 可用于编译检查 Windows GNU 目标。其自带的 TSF 声明不完整，需另外
取得微软公开的 [Win32 metadata 接口头文件](https://github.com/microsoft/win32metadata/tree/main/generation/WinSDK/RecompiledIdlHeaders/um)：

```bash
mkdir -p build/windows-sdk-headers
curl -fL -o build/windows-sdk-headers/msctf.h https://raw.githubusercontent.com/microsoft/win32metadata/main/generation/WinSDK/RecompiledIdlHeaders/um/msctf.h
curl -fL -o build/windows-sdk-headers/ctfutb.h https://raw.githubusercontent.com/microsoft/win32metadata/main/generation/WinSDK/RecompiledIdlHeaders/um/ctfutb.h
python3 scripts/check-windows-cross.py --arch x64
python3 scripts/check-windows-cross.py --arch arm64
```

脚本只在 `build/` 中生成本地 MinGW UUID 兼容适配文件，不修改或替代 MSVC 构建的接口定义。
输出 DLL、CLI、DLL 加载测试和语言栏测试程序到 `build/windows-zig-<架构>/`，不会执行、
注册或安装这些产物。x64 与 ARM64 的 DLL、CLI、两个 Windows 专用测试程序均已交叉编译通过，
并检查了两种 DLL 的四个 COM 导出函数；交叉编译期间补上了语言栏缺失的头文件。
原生 Windows SDK/MSVC 构建与实际应用兼容性测试仍然是必需门槛。

### 可复制到虚拟机的交叉检查包

```bash
python3 scripts/check-windows-cross.py --arch arm64 --package
python3 scripts/check-windows-cross.py --arch x64 --package
```

生成 `build/taosu-windows-<架构>-preview.zip`，包含 DLL、查询程序、主词库、
两个 Windows 测试程序、PowerShell 冒烟检查、注册/安装脚本、许可及 SHA-256 清单。
打包时检查每个 PE 文件的架构，避免把 x64 与 ARM64 混装。兼容适配头文件和调试缓存
不会进入测试包。测试包还包含所用 Zig/MinGW/C++ 运行库许可。

解压到 Windows 本地磁盘，在同架构 PowerShell 中执行：

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\smoke-windows.ps1
```

该脚本不注册输入法，先检查 DLL 加载/卸载与语言栏接口，再检查真实查询和核心提交，
只在临时目录创建测试数据并在结束时清理。通过后仍需验证 MSVC 构建、输入源注册和
实际应用输入；不能把“测试包已生成”视为 Windows 功能已完成。

### 性能测量

交叉测试包启用 `-O2`，避免将无优化构建用于交互体验验收。
`taosu_benchmark <五笔词库> <拼音词库> <临时用户目录>` 输出冷启动、
同进程新上下文与首字母查询耗时。词库快照按文件元数据复用，修改词库后自动失效；
个人词频仍按会话共享用户数据进行排序。首次进入一个新应用仍需加载词库，冷启动延迟尚待继续降低。

候选窗外观按 macOS 规则绘制：选中词使用主文字色，其他词、序号及编码使用次文字色；
不绘制蓝色行背景。词语为 12 DIP，序号/编码为 10 DIP 等宽字体，编码独立右对齐；
Unicode 候选采用独立码位与名称列。普通候选不显示编码标题行，造词保留标题，尺寸随 DPI 缩放。

候选窗不使用窗口阴影。
