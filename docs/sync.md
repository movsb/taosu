# 自建词频与排除规则同步

同步默认关闭。启用后，macOS、Windows 和 iOS 的 Go 核心向指定服务器发送已确认的词语、次数及整词或指定五笔码的排除规则。服务端能读到这些数据，请只使用信任的服务器。不会发送原始按键序列、输入框上下文、手动拼音或设置。

## 部署

从 GitHub Releases 下载对应架构的 `taosu-sync-<版本>-linux-<架构>.zip`，解压后在包含 `Dockerfile` 和 `taosu-sync` 的目录执行 `docker build -t taosu-sync:local .`，然后从下方的 `mkdir` 开始操作。

也可以在仓库根目录用 Go 1.26 或更高版本交叉编译 Linux 二进制，再由 Docker 打包。驱动使用 wasm2go 将 SQLite WASM 转换成 Go 代码，无需 CGO 或系统 SQLite。下例默认使用本机架构，部署到其他架构时将 `arch` 改为目标架构，例如 `amd64` 或 `arm64`。

```sh
arch=$(go env GOARCH)
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w" \
	-o build/sync/taosu-sync ./cmd/taosu-sync
docker build --platform "linux/$arch" -f cmd/taosu-sync/Dockerfile -t taosu-sync:local build/sync
mkdir -p "$PWD/data"
# 原生 Linux 上为新建的数据目录设置容器用户权限
# sudo chown 65532:65532 "$PWD/data"
docker run -d --name taosu-sync --restart unless-stopped \
	-p 127.0.0.1:8080:8080 -v "$PWD/data:/data" taosu-sync:local
docker exec taosu-sync /taosu-sync -data /data create tao
docker exec taosu-sync /taosu-sync -data /data token tao mac
docker exec taosu-sync /taosu-sync -data /data token tao iphone
docker exec taosu-sync /taosu-sync -data /data token tao windows
```

容器内的 `/data` 对应执行 `docker run` 时宿主机当前目录下的 `data/`。容器以 UID 65532 运行，请确保它能写入该目录。若之前使用命名卷 `taosu-sync-data`，请先停止旧服务，将卷内全部文件复制到 `./data/` 并检查权限，再用新挂载方式重建容器。已有租户无需重复创建。

将 HTTPS 反向代理指向 `http://127.0.0.1:8080`，保留 `POST /api/v1/sync` 和 Authorization 请求头，关闭请求体和认证头日志。服务端请求体上限为 16 MiB。客户端不跟随重定向。

可信局域网可使用 HTTP。将上面 Docker 命令的端口映射改为 `-p 192.168.1.20:8080:8080`，其中 IP 替换为宿主机的局域网地址。手机填写 `http://192.168.1.20:8080`，首次访问时允许本地网络权限。若还需本机回环访问，可同时保留原映射。只允许可信设备访问该端口，HTTP 会明文传输令牌、词频和排除规则。

HTTP 支持 `10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、IPv6 `fc00::/7`、回环地址和 `localhost`。其他地址和域名请使用 HTTPS。

每位用户创建一个租户。每台设备单独签发令牌，命令只在签发时显示完整令牌。撤销单台设备可执行以下命令。

```sh
docker exec taosu-sync /taosu-sync -data /data revoke tao iphone
```

也可使用 Go 1.26 或更高版本执行 `go build -o build/taosu-sync ./cmd/taosu-sync`。直接启动示例为 `build/taosu-sync -data ./build/sync-data -listen 127.0.0.1:8080 serve`。管理命令使用同一个 `-data` 目录。

## 首次连接

**每台设备首次连接都会把已有的本地次数作为增量上传。** 如果几台设备复制过同一份历史词频，只在一台保留这份历史。其他设备在停止核心并备份后移走重复的 `frequencies.txt`，由同步下载。各设备独立积累的数据可以直接合并。新设备无需复制旧设备的文件。

配置示例中请填入自己的服务器根地址和完整令牌。

```json
{
	"server": "https://sync.example.com",
	"token": "租户标识.随机密钥"
}
```

- macOS 在 `~/Library/Application Support/桃酥/sync.json` 保存配置。
- Windows 在 `%APPDATA%\Taosu\sync.json` 保存配置。
- 桌面端限制配置文件仅当前用户可读，点击「重新加载词库」立即同步。查看用户目录下的 `tmp/sync-status.txt` 检查上次结果。如要关闭，移走 `sync.json` 并重新加载。

### iPhone

1. 在桃酥 App 中打开「数据同步」，填写 iPhone 能访问的 HTTPS 根地址或可信内网 HTTP 根地址和该设备的完整令牌。手机上的 `localhost` 指向手机自身。
2. 点击「测试连接」检查地址与令牌。测试发送空增量，只读取服务器响应，不上传本地词频，不会保存配置。
3. 打开「启用同步」并点击「保存配置」。在系统设置中为桃酥键盘开启「允许完全访问」。重新调出桃酥键盘后，返回 App 的「数据同步」页面查看状态和上次成功时间。
4. 关闭同步时关掉开关并保存。如需移除令牌，清空令牌后保存。下次调出键盘时生效。关闭完全访问不影响本地学习。

App 与键盘通过 App Group 的 Sync 目录交换配置、令牌和同步结果。文件使用完整文件保护并排除备份。未开启「允许完全访问」时键盘无法同步。排除规则仍在桌面端编辑。

**重置同步状态仅适用于迁移至空租户。** 先保存目标地址和令牌，再点击「重置同步状态」并确认。键盘下次在允许完全访问时备份旧状态，保留本地词频和排除规则，重新上传完整数据。已有数据的租户可能重复累计。仅更换同一租户的令牌无需重置。

## 同步行为

桌面核心启动或键盘显示时发起同步，键盘连续显示间隔不足一分钟时延迟到上次成功后一分钟。选词暂停约 15 秒后同步，持续使用时约每 5 分钟同步一次。网络失败后按 15 秒到 5 分钟退避。iOS 离开键盘时停止网络任务，每次选词后异步保存本地计数，扩展被强制终止时尚未落盘的输入可能丢失。

- 词频只累加。降低本地次数或删除某行不会清空服务端计数。手动造词时，尚无次数的词初始化为 1。其他设备按本地单字编码为缺少五笔码的词生成五笔候选，不生成拼音，不改写 `manual.txt`。无法编码的词仍保留次数。
- 在桌面修改 `excluded.txt` 并重新加载即可同步新增或取消排除。删除整份文件代表取消当前已知的所有排除。整词规则与单码规则独立，整词排除生效时隐藏所有编码。同步期间保留被排除词的次数及本机缺少的规则。
- 请求按批次去重。服务端按租户维护递增版本号，词频上传差值、下载累计值。规则按词语和五笔码分别比较版本，过期修改以服务端为准。取消排除后保留带版本的停用记录，便于离线设备更新。
- 本地 `sync-state.json` 保存服务端基线、规则版本和待确认的批次。不要单独删除该文件、复制到新设备或把同一目录换绑到其他租户。更换同租户令牌可直接修改配置。恢复同一设备的备份时应一起恢复状态、词频与排除文件。
- 服务端 `tenants.db` 保存租户、设备标签和令牌摘要，`tenants/<随机标识>.db` 各自保存一位用户的数据。备份时停止服务并保存宿主机上的整个 `./data/` 目录。恢复旧备份可能使服务端版本落后于客户端，服务端会拒绝超前的客户端版本，避免静默覆盖。
