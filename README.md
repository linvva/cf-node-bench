<div align="center">
  <img src="build/appicon.png" width="112" height="112" alt="CF Node Bench 图标" />
  <h1>CF Node Bench</h1>
  <p>在你的设备上筛选低延迟、高带宽的 Cloudflare 节点。</p>
  <p>
    <a href="https://github.com/linvva/cf-node-bench/releases">下载应用</a> ·
    <a href="docs/usage.md">使用指南</a> ·
    <a href="docs/development.md">开发指南</a> ·
    <a href="https://github.com/linvva/cf-node-bench/issues">反馈问题</a>
  </p>
</div>

## 项目简介

CF Node Bench 是面向 Windows、macOS 和 Linux 的 Cloudflare 节点测速工具。应用在本机检测连通性和 HTTP 请求延迟，测量实际下载带宽，再按结果筛选和评分。

- 支持 TCP / HTTPS 和 HTTP/3 两种测速模式。两种模式均支持 IPv4，HTTP/3 还支持域名入口。
- 节点可从在线数据源读取，也可选择或拖入本地 CSV、TXT 和 JSON 文件。
- 带宽测试可暂停和继续。也可复检上轮节点，从指定阶段重测，或固定希望持续复检的节点。
- 测速看板实时显示在测节点、延迟采样和下载速率，也可查看阶段耗时、失败原因和入选结果。
- 优选结果支持筛选、排序、单节点重测、复制和 CSV 导出，可发布到 Cloudflare DNS、GitHub 仓库、Gist 和 Telegram。
- 应用可从 GitHub Release 检查和下载新版本，验证更新签名后重启安装。

## 界面预览

![Windows 上的 CF Node Bench 测速工作台，显示优选结果表和固定节点](docs/images/测速工作台.png)

*截图展示 Windows 原生界面，使用演示数据。*

## 如何使用

1. 根据系统和 CPU 架构下载对应文件。Linux 首次运行需添加执行权限，macOS 解压后打开应用。[下载页面](https://github.com/linvva/cf-node-bench/releases) · [安装步骤](docs/usage.md#下载与运行)
2. 在「测速设置」的「常用」页选择协议并设置带宽门槛和保留数量，然后点击「保存测速设置」。
3. 在「节点测速」点「开始在线测速」，也可以点「选择本地文件」或将文件拖入窗口。在线测速使用「在线数据源」中已启用的源。
4. 测速时点「打开测速看板」查看实时测量。结束后可在「优选结果」筛选、排序、重测、复制或导出节点。点表格最右侧的图钉可固定节点。

安装要求、节点格式、测速规则和发布配置见[使用指南](docs/usage.md)。Telegram 专属中继见[部署说明](deploy/telegram-relay/README.md)。

## 开发说明

桌面应用使用 Go、MyGo 和 quic-go。Windows 发行包使用 MyGo 原生界面。

```bash
go run -tags mygo_nowebview .
```

构建、测试和签名更新流程见 [开发指南](docs/development.md)。

---

项目思路参考 [xinyitang3/cfnb](https://github.com/xinyitang3/cfnb)。项目遵循 [GNU GPL 许可](LICENSE)，应用内可离线查看许可证。第三方数据许可见 [相关声明](internal/region/第三方许可.md)。
