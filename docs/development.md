# 开发说明

[返回 README](../README.md)

本文面向开发者；安装后的输入操作和个人词库管理见[使用说明](../README.md)。

[构建与运行](#构建与运行) · [词库下载与维护](#词库下载与维护) · [架构](#架构) · [测试与更新](#测试与更新) · [分发与来源声明](#分发与来源声明)

## 构建与运行

macOS 构建需要 macOS 13 或更新版本、Go 1.26 或更新版本、Xcode Command Line Tools 和 Python 3。安装工具：

```bash
xcode-select --install
```

在项目目录选择需要的操作：

```bash
# 仅测试、构建
./scripts/build/build-macos.sh

# 首次构建并安装
./scripts/deploy/install-macos.sh

# 更新已安装的输入法
./scripts/deploy/reload-macos.sh
```

产物为 `build/桃酥.app`，默认目标为当前 Mac 架构，使用本地临时签名。Go 发布产物统一使用 `-trimpath -ldflags="-s -w"` 去除构建路径、符号表和 DWARF 调试信息；Swift 使用 `-O`，Windows C++ 默认使用 Release。Windows 原生构建选择 Debug 时保留 Go 调试信息。安装位置为 `~/Library/Input Methods/桃酥.app`。添加输入源见 [README](../README.md#安装)。更新脚本先验证新包，再替换并重启，失败时尝试回退；不提供输入法菜单构建入口。

Windows 构建、安装及验证见 [Windows 说明](../windows/README.md)。包名为 `taosu-windows-x64-preview.zip` 或 `taosu-windows-arm64-preview.zip`。Go 共享核心负责业务逻辑，原生宿主只负责平台集成；运行时无需安装 Go、Python、Visual Studio 或 CMake。

## 词库下载与维护

### 内部词库

| 位置 | 内容 |
| --- | --- |
| `dicts/wubi86/` | 86 五笔单字编码、简码及补充字 |
| `dicts/words/words_N.tsv` | 《现代汉语常用词表（草案）》按字数拆分的词目、拼音和频序 |
| `dicts/metadata/hanzi.tsv` | 单字规范等级：1=一级，2=二级，3=三级，9=规范表外 |

内部词表仅保留 1—4 字词目，格式与来源见[词表说明](../dicts/words/README.md)。加载时转换带调拼音，生成汉字词语的五笔码；默认按 `frequency_rank` 的倒数作为权重，个人词频优先。它不受用户设置 `mergePinyinIntoWubi` 控制。

内嵌词库修改后必须重新构建部署。用户目录中的文本词库仍可以手动重新加载。

### 外部词库

安装包不再嵌入或复制外部词库。共享核心启动后异步检查用户词库目录的 `dicts/`，下载缺失的预设词库。macOS 默认位置为 `~/Library/Application Support/桃酥/dicts/`，Windows 为 `%APPDATA%\Taosu\dicts\`，与安装目录无关，升级后继续使用。

默认来源仅为 [rime-wanxiang-data](https://github.com/amzxyz/rime-wanxiang-data) 的中文全拼数据，作者为 amzxyz 及项目贡献者，按 CC BY 4.0 使用；不集成其原创程序代码。

| 分表 | 内容 |
| --- | --- |
| `zi`、`jichu`、`duoyin` | 单字、基础词汇及兼容多读音 |
| `diming`、`yiren`、`mingren` | 地名、艺人和名人姓名 |
| `shici`、`wuzhong`、`huaxue`、`yaopin`、`yixue`、`fangyan`、`taifeng` | 诗词与分类扩展 |

不下载或合并 `abbrev`、`t9_abbrev`、`en`、`mixed`、`cuoyin`，避免将简拼、英文、混输或错音错字兼容数据作为正式中文全拼读音。

代码按职责与来源分目录：

```text
core/externaldicts/
├── update.go       统一注册、调度各词库，按最早重试时间唤醒
├── engine/         通用下载、缓存状态及定时循环
└── wanxiang/       万象分表选择、Rime 转换、合并去重、发布及迁移
```

每个来源实现 `externaldicts.Provider` 的 `Name()` 和 `Check(...)`，自行决定分表选择、转换、合并、去重、发布和迁移规则。通用 `engine.Downloader` 只处理 HTTP、条件更新、下载校验、缓存状态及文件保护，转换通过来源提供的回调执行；引擎不解释词条，也不决定合并策略。调度器统一运行各来源，按最早检查时间唤醒，一个来源失败不会阻止其他来源更新。新增词库时创建同级来源目录并注册 `Provider`，可以复用下载器，而无需套用万象的合并规则。每层各保留一个实现文件和一个测试文件。

下载、拼音规范化、去重、合并和更新均由 Go Core 的 `core/externaldicts` 完成，没有独立的外部词库下载转换脚本，也不依赖 Python。Go 更新器只提取词条和拼音，去除声调、ü 转为 v，移除权重与重复行。不同读音分别保留，跨分表按“词＋拼音”组合去重。发布文件为用户目录的 `dicts/wanxiang.tsv`，无表头，每行为 `词条<Tab>拼音`；`dicts/wanxiang.md` 保留来源、作者署名、转换说明、完整许可及免责声明。

分表 TXT、说明和更新状态缓存在用户 `tmp/wanxiang/`，不参与查询；每份分表分别保存上游 URL、ETag、Last-Modified、内容摘要及检查时间，每周条件检查，失败一小时后重试。所有分表完整且校验通过后才原子发布合并文件；下载失败时保留此前的完整 `wanxiang.tsv`。合并文件的托管摘要与分表指纹保存在 `dicts/.updates.json`；分表未变化时不重复合并。删除分表缓存后会重新获取，删除合并文件后会从缓存重新生成。

更新在后台进行，不阻塞普通输入。更新器持有文件锁，拒绝异常下载及异常缩小的分表，保留用户改动过的托管文件和未托管的同名文件。成功发布万象后，清理旧极点、袖珍拼音和雾凇下载器所拥有且摘要未变的 TXT 与配套说明；用户修改过的旧文件不自动删除。`external/` 中的自备词库不由更新器修改。可设置 `TAOSU_DISABLE_DICT_UPDATES=1` 禁用自动联网；集成测试和 Windows smoke 使用此开关保持离线。

查询程序只扫描用户 `dicts/` 及 `external/` 的 TXT/TSV，不读取安装目录外部词库或更新缓存。更新成功后下次按 `*` 查询即生效，不加入普通候选。源码 `dicts/` 仅保留内嵌的 `wubi86/`、`words/`、`metadata/`，不再包含 `internal/`、`external/` 或开发下载副本。

## 架构

| 程序 | 职责 |
| --- | --- |
| macOS `Taosu` | InputMethodKit、原生按键归一化、候选窗、预编辑与上屏 |
| Windows `Taosu.dll` | TSF、原生按键归一化、候选窗、预编辑与上屏 |
| `TaosuCore` / `TaosuCore.exe` | 当前用户共享的 Go 词库、输入会话、造词、调频与后台任务 |
| `TaosuQuery` / `.exe` | Go 离线扩展与 Unicode 查询子进程，由核心负责启动和取消 |

Go 代码按运行模块集中在 `core/`，命令入口保留在 `cmd/`，内嵌词库资源及其 `embed.go` 保留在 `dicts/`：

```text
core/                  输入状态机、词库加载、候选排序及用户数据
├── calculator/        表达式计算
├── clipboard/         系统剪贴板
├── datetime/          日期、时间与日历
├── externaldicts/     外部词库调度、下载及各来源规则
├── filelock/          跨进程文件锁
├── protocol/          二进制协议
├── service/           共享核心服务、连接及进程生命周期
└── unicodesearch/     Unicode 搜索
cmd/                   各命令的 main 入口
dicts/                内嵌词库与元数据
```

模块继续保留各自的 Go 包边界，测试跟随实现放置。构建脚本仍从 `cmd/` 编译各程序，`go test ./...` 自动覆盖迁移后的全部包，无需复制代码或资源到构建目录。

两端只保留系统集成和二进制客户端，业务规则及其测试集中在 `core`。命令入口位于 `cmd/taosu-core`、`cmd/taosu-query` 和 `cmd/taosu-profile`，`scripts` 仅存放构建与维护脚本。服务端位于 `core/service`，没有第三方依赖、代码生成器或 `protoc`。协议的字段、版本和失败语义见 [通信格式](core-protocol.md)。

客户端统一读取用户目录中的固定端点 `tmp/core.json`，固定运行锁为 `tmp/core.lock`，每个用户只运行一个共享核心。`CoreVersion.txt` 仅用于验证安装包摘要，不再决定服务身份。更新调用新核心的 `--activate`：通过 `tmp/core-start.lock` 串行启动，通知旧核心关闭、保存词频并释放运行锁后，才加载新词库并发布新端点；更新失败由安装流程恢复原安装。没有旧宿主转发或版本并存机制。连接数变化时才更新空闲退出的一次性定时器；有连接时不运行空闲退出定时器。未启用[自建同步](sync.md)时，词频记录仅在有待保存数据时安排最后输入十分钟后的一次性保存，空闲维护不做周期唤醒。服务只监听随机 loopback 端口，凭证保存在用户目录的私有 `tmp/core.json`，不能记录到公开日志或命令行。

后台启动不依赖控制台或标准输出。手工调试时可显式使用 `--print-endpoint` 将启动记录写入父进程私有管道。所有连接离开两分钟后服务保存词频并退出；正常关闭同样保存。每个输入上下文独享会话，断线后清理原生预编辑，下一次输入重新连接，不重放上次按键。

## 词库与持久化

常驻词库源文件为项目中的 `dicts/wubi86/*.txt`，并读取 `dicts/words/*.tsv` 的词条、拼音和频序；词语按内部单字最长可用编码生成五笔码，带调拼音转换为查询码，频序倒数作为默认权重，个人词频优先，再合并用户目录的可选 `wubi.txt`、`pinyin.txt` 和 `manual.txt`。内部词库和元数据通过 `dicts` Go 包内嵌，macOS、Windows 安装包不再复制独立的 `dicts/` 目录。元数据 `dicts/metadata/hanzi.tsv` 同步内嵌，加载为不可变快照中的单字等级映射。普通候选在精确/补全分组内先按默认权重排序、稳定重排单字规范等级，最后稳定应用个人词频，个人词频优先于规范等级；内嵌资源不可变，修改后需重新构建；用户文件参与加载前后的变更检查，手动重新加载生效。外部词库保存在用户 `dicts/` 和 `external/`，由查询程序读取，不参与默认加载；测试可注入文件系统夹具；`testdicts` 构建标签仅用于进程集成测试，省略生产内嵌词库。服务在内存中共享不可变词库快照；源文件按编码排序，前缀查询从二分定位开始。模式、编码、候选选择、标点和临时造词保存在独立会话中。

原始词库支持 UTF-8、Tab 分列和可选权重。五笔源编码可大写，权重可带百分号；用户手工拼音统一为小写音节。排除规则在拼音加载与自动补词前应用。不监听或定时扫描文件变化；手动编辑词库、词频或设置后，点击菜单“重新加载词库”构建并发布快照；输入法内部收词、排除词条会立即请求更新；失败保留旧快照，较旧的构建结果不能覆盖新修改。

五笔组词使用单字最长正常编码：两字各取前两码；三字取前两字首码、第三字前两码；四字及以上取第一、第二、第三及最后一字首码。用户词条缺少所需字根、含非汉字或五笔已经收录时不新增编码。

核心仅在启动加载成功后清理用户记录，索引基于合并用户文件和应用排除规则之前的内部词库：`manual.txt` 按词条存在性去掉已内置的词；`excluded.txt` 的整词记录按词条存在性保留，编码级记录按内部五笔行的完整“词＋编码”组合保留。拼音编码不参与五笔排除判断，其他词的相同编码也不构成匹配。文件锁、完整格式校验和原子写入保护清理过程；清理后重新加载快照，普通重载不清理。

`frequencies.txt` 按 `词语<Tab>使用次数` 存储，跳过无效记录，同词重复时取最大正整数次数。保存时重新读取排除规则并清理被排除词的记录；排除文件读取失败则取消该次保存，保留原文件。

排序规则（面向使用者的说明及示例见 [候选排序](../README.md#候选排序)）：

- 精确候选始终在补全之前，同词去重；后续排序不跨越精确/补全分组。
- 五笔一至四码均使用拼音行中的默认词频权重，不受 `mergePinyinIntoWubi` 控制；内部词表的权重为 `1 / frequency_rank`，因此频序越小越靠前。没有正默认词频权重时退回原行权重。
- 默认权重排序后，在精确/补全各组内，仅取单字所在的位置，按规范等级 1、2、3、9 稳定重排；此步骤不改变词语位置。
- 最后对五笔一至四码和拼音应用个人词频稳定排序，使用次数降序，未记录视为 0，五笔和拼音共享使用次数。因此单字的最终优先级为：个人使用次数降序 → 规范等级 → 默认频序升序；词语按个人使用次数、默认频序排序。个人词频可以跨越规范等级，也可以调整词语与单字的相对位置，但不能跨越精确/补全分组。
- 其余平局按原权重、编码及来源顺序等既有规则稳定处理；补全在同权重时优先总编码较短的候选。外部按需查询不使用普通候选的个人词频排序。
- 单字组词根优先最长正常编码，再比较原权重与来源顺序。

`manual.txt`、`excluded.txt`、`frequencies.txt` 和 `settings.json` 的格式与备份范围见 [个人词库](../README.md#个人词库)。写入使用原子替换；文件锁与重读合并保留其他进程的词频增量。后台 I/O 使用独立锁，输入计数不等待磁盘读写。报告位于 `tmp/`，运行时仅保留各类前 30 个例子。

## 测试与更新

测试按所属模块维护：Go 测试与包源码同目录，Swift 测试位于 `macos/tests/`，Windows C++ 测试及其跨进程驱动位于 `windows/tests/`，脚本测试位于 `scripts/tests/`。统一通过 `./scripts/tests/test.sh` 运行。

```bash
./scripts/tests/test.sh
GOCACHE="$PWD/build/go-cache" go test -race ./...
GOCACHE="$PWD/build/go-cache" go vet ./...
./scripts/deploy/reload-macos.sh
```

业务回归只维护 Go 版本，覆盖输入状态、候选排序、声调、Unicode、造词、惰性读音组合、词频合并、文件锁、重载失败与迟到结果。已有实际词库时，还逐组验证所有简码顺序和原词条保留。Swift/C++ 测试只保留按键适配、光标与进程生命周期、文本编码及真实客户端到服务的工作流。

TCP 测试需要本机监听权限。构建脚本自动执行测试；失败会在停止已安装输入法前中止。重载先验证完整替换包，失败时尝试恢复旧版本与输入源；在源码目录手动运行 `./scripts/deploy/reload-macos.sh`。

UI 仍需在 TextEdit、浏览器、Office 等实际应用中检查焦点、候选窗位置、外观和多屏 DPI。Windows 验证证据与缺口见 [验证清单](../windows/VERIFICATION.md)。

## 性能与内存

```bash
./scripts/profile/profile-memory.sh
./scripts/profile/profile-external-memory.sh
```

工具使用独立临时用户目录，测量共享 Go 运行时加载、前缀查询、重载，以及三次扩展、翻页和取消。输出 Go 的 `heap_alloc_mib`、`heap_sys_mib`、`heap_released_mib` 和 `runtime_ready_mib`（`Sys - HeapReleased`）；这些指标与系统 RSS、物理占用分别统计。`heap_sys_mib` 包含已归还系统的页，不能当作常驻占用。可通过 `--heap-profile PATH` 导出存活堆分析。旧 Swift 实现使用紧凑映射索引，当前核心使用堆中的行数据和索引，不能只按进程数量解释内存差异。

词库加载直接复用解析数组，省去临时基础索引和重复的词条集合；加载、手动重载结束后一次性回收构建临时内存，不运行周期 GC。输入会话仅保存快照修订号，避免空闲会话保留重载前的整份词库。

2026-12-17 本机样本：安装核心的物理占用约 70 MiB 降至 43 MiB，RSS 约 113 MiB 降至 99 MiB；原生宿主本轮测量约 9–15 MiB。隔离测试加载后的存活堆由约 30–34 MiB 降至约 25–30 MiB，三次扩展查询取消后均约 25.6 MiB。旧 Swift 映射索引测试进程 RSS 约 16–18 MiB、物理占用约 2–3 MiB（不含输入法 GUI 宿主），当前堆式结构尚未恢复旧版内存量级。RSS 仍包含可回收的驻留页，不能与存活堆或物理占用混用。

Windows 的 `taosu_benchmark.exe INSTALLATION_DIRECTORY USER_DIRECTORY` 测量服务启动/新上下文及按键预判加处理的往返耗时。应使用临时用户目录；冷态结果取决于该版本服务是否已在运行。

## 扩展查询程序

```text
TaosuQuery wubi [--resources DIRECTORY] [--data DIRECTORY] [--index-dir DIRECTORY] CODE
TaosuQuery pinyin [--resources DIRECTORY] [--data DIRECTORY] [--index-dir DIRECTORY] CODE
TaosuQuery unicode QUERY
```

外部词库统一仅存词条和可选拼音，来源说明单独存储；Go Core 下载器转换并去重，合并为 `dicts/wanxiang.tsv`，不保留原始权重。查询程序从内嵌资源按需读取内部单字全码与读音，流式扫描用户 `dicts/` 及 `external/` 下的规范化词库；未标注拼音的词条以已有单字读音推导，内部缺字仅跳过五笔查询，不影响已标注拼音的查询。程序默认向 stdout 返回 `{"words": [...], "readings": {...}}`。`pinyin` 子命令按拼音查询，支持音节分隔和前缀；五笔支持一至四个小写字母。Unicode 查询返回字符、码位和名称。错误写 stderr，以非零状态退出。程序不写用户词库。

核心异步启动查询进程，过滤已收录、已保存和已排除词；原生客户端只收到当前页。选中后由核心合并单字读音，按索引生成组合，确认后保存并触发后台重载。取消、改码或离开会话时终止子进程并丢弃旧结果。

资源目录默认根据可执行文件位置定位：macOS 应用使用 `Contents/Resources`，Windows 使用程序旁的 `resources/`，其他独立程序使用所在目录。用户目录默认使用系统配置目录下的 `桃酥`（macOS）或 `Taosu`（Windows）。测试和调试可用 `--resources`、`--data` 覆盖，无需创建用户目录即可查询。

例如 `TaosuQuery pinyin nihao`、`TaosuQuery wubi wq`。使用 `wubi`、`pinyin`、`unicode` 子命令明确查询类型；选项放在子命令之后、位置参数之前。`--help` 查看用法。

外部查询自动维护用户目录 `tmp/external.index` 二进制索引，同时包含五笔、连续拼音和带音节分隔符的拼音编码。首次查询生成，后续按排序后的编码二分定位，直接读取匹配记录，不再逐行解析外部词库。每次查询用 SHA-256 校验全部外部 TXT/TSV、内部五笔单字表和 `hanzi.tsv` 的内容，并纳入索引格式版本；增删文件、修改内容或升级相关索引规则后自动重建。此校验仍会顺序读取源文件，但不会重复规范化拼音或生成五笔编码。个人排除记录查询时过滤，不参与指纹；普通候选仍不加载外部词库。索引使用进程锁和临时文件原子替换，源数据构建期间变化则停止发布并提示重试；删除缓存或索引头损坏后下次查询自动重建。索引不常驻 Core，也不随安装包分发。

`--index-dir` 保留为可选数据导出接口，格式为 `TAOSIDX1`；当前宿主不加载该索引。查询程序的测试也由 Go 统一运行。

## 分发与来源声明

### 自动发布

推送严格符合 `vx.y.z` 的版本标签后，`.github/workflows/release.yml` 自动构建 macOS ARM64 和 Windows x64，全部测试与打包成功后创建 GitHub Release，上传两个 ZIP。例如：

```bash
git tag v0.1.0
git push origin v0.1.0
```

发布流程不下载、不打包外部查询词库；它们在应用首次启动后下载到用户目录，并在后台每周检查更新。macOS 构建会将 tag 版本写入应用版本并重新临时签名；Windows 运行原生测试及包内 smoke 检查。Release 正文自动列出上一个可达正式版本 tag 到当前 tag 之间的提交，并提供完整比较链接；首次发布列出截至当前 tag 的提交。上一个版本按版本号选择，只考虑当前提交历史中更低的 `vx.y.z` 标签。重跑同一 tag 会更新已有 Release 的同名附件及更新记录。流程使用内置 `GITHUB_TOKEN`，仅发布作业具有 `contents: write` 权限，无需配置额外密钥。

### 签名与许可

macOS 面向其他用户分发时，需要另行处理 Developer ID 签名和公证；本地临时签名用于开发安装。Windows 测试包的兼容性状态及尚未验收的内容见 [Windows 说明](../windows/README.md)与[验证清单](../windows/VERIFICATION.md)。

源码中只维护[精简来源清单](../licenses/sources.json)，记录第三方来源、许可地址和摘要。完整许可缓存于忽略提交的 `build/license-cache/`。首次构建若无缓存需要联网获取；后续可复用缓存，摘要不符时停止生成并要求核对来源。

构建脚本使用 `scripts/build/build-third-party-notices.py` 合并应用内嵌资源的来源和完整许可，生成单个 `ThirdPartyNotices.txt`：macOS 位于应用的 `Contents/Resources/`，Windows 位于包根目录。安装目录不再附带独立的 `licenses/` 文件夹，也不附带外部词库。外部词库在下载时单独保存来源和许可。修改下载或分发内容时需同步核对清单与声明。

单字拼音与规范等级统一保存在 `dicts/metadata/hanzi.tsv`（`hanzi`、`standard_level`、`pinyin` 三列），保留多音字不同的无声调读音，供拼音输入、手动造词和外部查询共用。使用 `python3 scripts/dicts/generate-hanzi-pinyin.py /path/to/pinyin-data/pinyin.txt` 重新生成。拼音以逗号分隔并去重，缺少可靠读音的行留空，不单独维护缺失清单，也不推测读音；常用词的逐词拼音继续保留，不用单字多音组合替代。

内部单字拼音、常用词表、手动造词和自动五笔组词均独立于外部词库。外部词库及查询程序只作为按需扩展；删除外部词库不会影响这些基础功能。

维护脚本按功能分组：`scripts/build/` 构建和打包，`scripts/deploy/` 安装、注册和更新，`scripts/dicts/` 词库下载及生成，`scripts/tests/` 测试和交叉检查，`scripts/profile/` 性能诊断。Windows 安装包内的安装脚本仍平铺在包根目录，便于直接执行。
