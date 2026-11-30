# Windows 功能对照与验证门槛

本清单用于源码移植验收，不代表 Windows 版本已完成。

| 功能 | 当前证据 | 仍需证明 |
| --- | --- | --- |
| 五笔、全拼、音节分隔、反查及补全 | C++ 词库测试、真实词库加载 | TSF 客户端内候选与提交正确 |
| 选词、翻页、英文混输、中文标点、小数点 | C++ 输入核心测试 | Windows 键盘布局与实际按键转换 |
| 左右 Shift、临时拼音、Tab | 核心和 KeyTracker 测试 | 修饰键消息时序、快捷键不误切换 |
| Unicode 码位、声调、名称搜索 | 核心测试及真实 Go helper 查询 | Windows 进程调用、应用中提交 |
| 造词、读音选择、扩展收词 | 会话端到端测试 | 原应用不泄漏临时文字、焦点切换正确 |
| 删除词条与编码 | 排除规则、后台刷新测试 | 右键菜单实际目标正确、菜单重入安全 |
| 个人词频 | 增量合并、锁竞争及重试测试 | Windows 多应用进程同时保存 |
| 用户文件自动刷新及合并报告 | 外部文件修改、失败恢复、JSON 报告测试 | Windows 文件共享、重命名与权限行为 |
| 预编辑标记、候选窗、语言栏 | 已有 TSF/Win32 源码及 Windows 专用测试 | SDK 编译、布局跟随、深浅色、DPI、DLL 卸载 |
| 注册、安装、更新、卸载 | 已有 PowerShell 与 COM 注册源码 | 注册权限、输入源可见、版本切换与回退 |
| 跨进程模式同步 | 同一服务内模式传递有核心测试 | 系统输入模式 compartment 的行为与接入 |
| 菜单内重新构建并加载 | 构建/版本安装脚本及语言栏入口已写 | PowerShell 启动、互斥、日志及实际更新回退 |

## 当前验证环境

当前主机为 macOS，没有可直接调用的 MSVC 或 PowerShell。后续发现已有 Zig 0.15.1，
可用其 Windows GNU 目标及微软公开 TSF 头文件进行交叉检查。
Windows 11 x64 虚拟机现已可通过 UTM guest agent 访问，Visual Studio C++ 工具已安装，
未安装 Go 或 CMake。查询程序使用 Mac 交叉编译产物。已通过 MSVC 原生 DLL 编译、链接及八项原生测试（直接使用 cl/link，尚未验证完整 CMake 打包流程）。

已通过六组 C++ 核心测试，以及 AddressSanitizer/UndefinedBehaviorSanitizer 检查。
现有 macOS/Go 回归此前通过 511 项断言。真实五笔词库去重后 89,255 条，自动补入
19,559 个词，与 Swift 合并结果一致。后续 x64 与 ARM64 TSF DLL、CLI 和两个 Windows 专用测试程序均已交叉编译成功，
两种 DLL 的四个 COM 导出函数已检查。
交叉产物已在 Windows 完成 smoke 脚本（DLL 接口、语言栏接口、查询程序及 CLI），
安装脚本已在登录用户 tao 下返回成功，并确认该用户 COM DLL 路径、TSF 中文语言配置
及系统 TSF 类别注册项存在。首轮发现 PowerShell 未等待 regsvr32 退出，
现已改用 Start-Process -Wait -PassThru；用户已确认输入源列表可见“桃酥”，应用输入仍待确认。

## Windows 就绪后的首轮步骤

1. 安装对应架构 MSVC、Windows SDK、CMake。Go 可选，可用 `-QueryExecutable` 复用 Mac 编译的查询程序。
2. 将完整仓库及词库放入 Windows 本地磁盘，运行 `scripts/build-windows.ps1`，ARM64 使用 `-Architecture ARM64`。
3. 首先修复 SDK 编译和链接错误，并通过 CTest 的核心测试、`taosu_tsf_dll`、`taosu_language_bar`。
4. 在终端运行构建产物中的 `taosu_cli.exe`，检查真实字典、Unicode 搜索、扩展查询及主动取消。
5. 在测试虚拟机注册，确认记事本中五笔/拼音、预编辑、选词、造词和焦点切换。
6. 扩展到浏览器、Office 和多应用同时输入；验证滚动、多屏/DPI、菜单关闭、进程退出和词频写入。
7. 验证重复安装、失败回退和卸载，确认个人数据保留，再考虑发行打包。

MSVC 首轮编译发现并移除了不需要的 `msctf.lib` 链接依赖，所有 TSF 调用均通过 COM 接口。
实际应用输入验收尚未完成，完整目标保持未完成。

2026-11-30：Visual Studio 2026 18.12.1，Windows 11 x64。原生八项测试全部退出成功：
process、workflow、input_engine、tsf_dll、dictionary、user_data、language_bar、async。
DLL 和验证日志保留在本机 `build/windows-msvc-x64/`。Windows 无需安装 Go。

2026-11-30 ARM64 首轮：新 Windows 11 ARM64 虚拟机通过 DLL、语言栏、真实 Unicode 查询及 CLI 提交 smoke 检查，登录用户 tao 下安装成功。
PowerShell/.NET Framework 的 RuntimeInformation 在此报告 X64，系统处理器与注册表架构均为 ARM64；
安装、注册、注销和 smoke 脚本改为检查系统架构，允许从兼容进程启动本机架构程序。修改后的脚本已通过 Windows PowerShell 语法检查并用于本次安装。
已保存 smoke 和安装日志至本机 `build/windows-arm64-validation/`，实际应用输入等待确认。

2026-11-30 性能修复首轮：交叉构建启用 `-O2`；候选排序在排序前计算权重，
避免比较器反复查询词频树；同进程的输入上下文共享只读词库快照，并根据源词库与用户文件元数据失效。
新增 `taosu_benchmark`，记录首次加载、缓存命中新上下文与 75 次首字母查询。
Mac 实测首次约 285ms、后续上下文约 0.2ms、首字母中位约 1ms；
Windows ARM64 实测首次 1474ms，后续上下文 0.75ms；首字母中位 1.8–2.8ms，
最高 28.2ms（冷态）/5.2ms（第二轮）。这些只覆盖核心，不能替代任务栏切换和 TSF 实际输入延迟验收。
六组常规、Release、ASan/UBSan 测试均通过，含快照缓存与源词库失效回归；ARM64 更新包 smoke 通过。
更新安装另发现 PowerShell 将 File.Replace 的 null 备份路径转为空字符串；改用实际临时备份路径。

性能修复包已成功覆盖安装到 ARM64 新版本目录，安装记录原子替换通过，已核对安装 DLL SHA-256 与新构建相同。
仍待用户重新打开应用确认实际交互，冷启动约 1.5 秒仍是已知性能问题。

2026-11-30 外观对齐：按 macOS 候选窗改为文字明暗选中，无整行蓝底；候选文字 13 DIP，序号/编码 11 DIP，编码独立右对齐，普通候选无多余标题。
预览已在 Windows 确认长短词左对齐、编码右对齐及选中色，随后将中文字体回退改为 Microsoft YaHei UI。
Unicode 名称采用独立列；菜单行定位同步使用新行高和内边距。六组核心测试、x64/ARM64 交叉编译均通过，Windows smoke 通过。

2026-11-30 外观微调：根据用户反馈移除 CS_DROPSHADOW，候选文字从 13 降为 12 DIP，序号/编码从 11 降为 10 DIP，行高随字体重新计算。x64/ARM64 交叉编译通过。
