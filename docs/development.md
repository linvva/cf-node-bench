# 开发指南

[返回项目首页](../README.md)

## 开发与构建

桌面界面使用 Go 和 MyGo。Linux 运行原生界面需要 GTK4，macOS 发布打包使用系统的签名和归档工具。Go 工具链和 MyGo 版本见 [go.mod](../go.mod)。

```bash
go run -tags mygo_nowebview .
go test -tags mygo_nowebview ./...
```

独立的 Telegram 中继测试使用 Node.js 24。

```bash
node --test deploy/telegram-relay/worker.test.mjs
```

MyGo CLI 由项目固定。可以用同一命令选择系统和架构，产物位于 `build/bin/<系统>-<架构>`。

```bash
GOFLAGS='-tags=mygo_nowebview' go tool mygo build -skip-installer -skip-dmg -skip-notarize -platform windows/amd64
```

`mygo_nowebview` 会在 Windows 构建中排除 WebView2。发布流程注入应用版本及更新公钥，并保留既有下载文件名。打包规则见 [mygo.json](../mygo.json) 和 [发布 Workflow](../.github/workflows/release.yml)。

自动化测试使用本地服务与演示数据，不以公网节点可用性作为固定断言。实际网络验收可显式运行 H3 检查，候选通过环境变量传入：

```bash
CF_NODE_H3_SMOKE_WORKER=worker.example.com \
CF_NODE_H3_SMOKE_CANDIDATES='203.0.113.1:443 edge.example.com:8443' \
go test -v ./internal/run -run '^TestH3NetworkSmoke$' -count=1
```

`CF_NODE_H3_SMOKE_WORKER` 可省略以使用公共验证目标；`CF_NODE_H3_SMOKE_FULL=1` 启用完整下载测量。`CF_NODE_H3_SMOKE_EXPECT` 与 `CF_NODE_H3_SMOKE_REJECT` 可分别指定应通过和应淘汰的候选。

## 界面测试与截图

`desktop_test.go` 使用 MyGo 测试器覆盖工作台操作、结果表选择与排序、固定节点和阶段重测面板。原生窗口绘制、桌面文件对话框和滚轮手感可用对应系统的构建验证。

README 和使用指南的截图位于 `docs/images/`，来自 Windows 上运行的原生构建。截图使用演示配置及节点数据。[界面预览](../README.md#界面预览)

## GitHub Release 自更新

应用启动后检查一次稳定版，仅在用户点击后下载；SHA-256 和 Ed25519 签名验证通过后，等待用户重启安装。测速和发布任务进行时禁止更新重启。自更新沿用原有的配置、历史目录和签名清单。更新要求程序所在目录可写；应用不会自动提权。

首次启用发布流程前，在受控环境生成密钥：

```bash
go run ./cmd/updatemanifest -keygen .update-keys
```

将 `.update-keys/private.key` 内容存为仓库 Actions Secret `UPDATE_SIGNING_KEY`，将 `public.key` 内容存为 Actions Variable `UPDATE_PUBLIC_KEY`。私钥离线备份，不提交或输出到日志；公钥会编入应用。两者不匹配或应用文件缺失时，发布流程失败。`.update-keys` 已被 Git 忽略。后续版本沿用同一密钥，轮换前需先设计旧版客户端的信任迁移。

Tag Workflow 为 Windows、Linux、macOS 各发布 `amd64` 和 `arm64` 两种架构，共 6 个应用文件。文件前缀为 `CF-Node-Bench-<tag>-`，后缀分别为 `windows-amd64.exe`、`windows-arm64.exe`、`linux-amd64`、`linux-arm64`、`macos-amd64.zip`、`macos-arm64.zip`。Windows 和 Linux 发布原始可执行文件，macOS ZIP 顶层仅包含对应架构的 `CF-Node-Bench.app`。

手动下载与自更新使用同一文件。Release 另附 `update-manifest.json` 和 `SHA256SUMS.txt`，合计 8 个附件。清单包含各应用文件的 SHA-256 和 Ed25519 签名；客户端从 GitHub 的 latest Release 获取清单，再下载清单中指定版本和架构的文件。预发布不进入稳定版更新通道。可在「应用与更新」中离线查看许可证。

Release 更新说明由 Workflow 自动整理当前 Tag 与上一个可达的 `v*` Tag 之间的提交标题和正文，并附上下载指南及版本对比链接；首次发布使用当前版本的完整提交历史。正常维护中文 commit message 即可，无需另写 Release 正文。

开发构建或未嵌入公钥时，更新界面显示不可用。不含自更新功能的旧版需要先手动下载安装。更新签名与 Windows Authenticode / Apple Developer ID 签名是独立机制。

## 项目结构

```text
desktop*.go         MyGo 原生界面
app.go              测速、设置、历史和发布入口
internal/source     数据源获取、本地文件读取与解析
internal/probe      连接、HTTP、QUIC 与下载测量
internal/ranking    门槛、归一化与评分
internal/run        分阶段测速、取消与续测
internal/storage    配置、历史和检查点
internal/publish    结果格式与发布渠道
cmd/updatemanifest  签名更新清单生成
```
