# Go 共享输入核心迁移

目标是让 macOS / Windows 只承担系统按键适配、焦点与输入上下文、预编辑、上屏和界面渲染；业务规则由当前用户的 Go 后台服务统一处理。

## 已实现

- `internal/core`：独立于 UI 和网络的输入状态机，统一规范化按键、输入模式、候选选择、翻页、临时拼音、中文标点、小数点、Unicode 码位和数字声调。
- 基础词库：UTF-8 解析、权重、精确候选优先、前缀查询、拼音音节边界和五笔反查。
- `internal/protocol/core.proto`：版本化 Protobuf 协议；TCP 帧使用四字节大端长度，最大 1 MiB；结果包含上屏文本和当前页视图。
- `internal/coreservice`：loopback TCP、随机凭证认证、连接内独立会话、严格递增请求序号；连接丢失后不重试按键。
- `cmd/taosu-core`：加载基础词库并监听随机本机端口。启动记录包含地址和凭证，只应经父进程私有管道传递，不能写入公共日志。

## 尚待迁移

- 用户词库、排除规则、个人词频、自动补词和合并报告。
- 临时造词、读音组合、扩展收词、异步 Unicode 名称搜索。
- 当前用户服务的单实例管理、发现、版本更新和退出清理。
- Swift / C++ 客户端，以及两端原生宿主和打包脚本的正式切换。
- 用共享行为用例替换重复业务测试；保留系统接口与 UI 的集成测试。

现阶段两端仍使用原实现，不能把独立服务视为可替换正式输入法的完整版本。迁移完成前不删除原功能。

## 验证

```bash
GOCACHE="$PWD/build/go-cache" go test -race ./...
GOCACHE="$PWD/build/go-cache" go vet ./...
GOCACHE="$PWD/build/go-cache" go build -o build/TaosuCore ./cmd/taosu-core
```

服务集成测试真实监听 `127.0.0.1`，验证认证、不同连接及会话之间的状态隔离、提交结果、非法按键、协议版本、重复请求拒绝和取消时退出。受限沙箱需要允许本机端口才能运行这些测试。

手工开发启动：

```bash
./build/TaosuCore --resources "$PWD"
```

启动后通过标准输出返回一行 JSON 记录。凭证每次启动重新生成；所有会话都属于连接，断开即丢弃。`CLOSE` 丢弃未完成输入，`DEACTIVATE` 返回失焦时应上屏的文本。宿主收到 `handled=false` 时仍须先处理 `commit`，再透传原按键。宿主遇到通信错误应清理本地预编辑，不可重放上一次请求。

修改协议后，使用 `protoc` 和 `protoc-gen-go` 重新生成：

```bash
protoc --go_out=. --go_opt=module=wubi internal/protocol/core.proto
```
