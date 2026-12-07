<img src="assets/icon.png" width="96" alt="Codex Token 计数">

# Codex Token Float

在桌面随时查看 Codex 今天用了多少 Token、缓存命中率，以及按模型单价估算的美元金额。浮窗始终置顶，可以拖动并记住位置。

## 下载

| 系统 | 下载 | 打开方式 |
| --- | --- | --- |
| Windows x64 | [便携版 EXE](https://github.com/javatoai/codex-token-float/releases/download/v0.3.3/Codex-Token-Float-0.3.3-windows-x64.exe) | 双击运行。 |
| macOS 13 或更新版本 | [通用版 DMG](https://github.com/javatoai/codex-token-float/releases/download/v0.3.3/Codex-Token-Float-0.3.3-macos-universal.dmg) | 打开 DMG 后将应用拖到「应用程序」，支持 Apple 芯片与 Intel。 |

历史版本可在 [Releases](https://github.com/javatoai/codex-token-float/releases) 查看。

## 使用浮窗

- 启动默认打开「卡片视图」，显示今日总量、缓存命中率和输入、输出明细。
- 「弹框视图」只显示今日 Token 总量。系统支持透明底色时，桌面可直接透过计数条的背景。通过右键菜单切换到「卡片视图」查看明细。
- 右键菜单可以选择每 1、2 或 5 秒刷新，也可以立即刷新。用「显示美元金额」切换费用显示。默认每 2 秒刷新并显示美元金额，这两项设置会保留到下次启动。
- 右键选择「模型单价」可查看估算所用的价目表，单位为美元／百万 Token。关闭美元显示后仍可打开价目表。
- 右键选择「打开仓库源码」可在默认浏览器中打开项目的 GitHub 仓库。
- 使用 Windows 托盘或 macOS 菜单栏图标显示、隐藏、刷新或退出。程序只保留一个运行实例。

Token 数字随新增用量递增。选择每 5 秒刷新时，一批新增量会在 15 秒内逐步显示。动画中再次读到新增用量时，数字可以先短暂提速，再继续用 15 秒追平。

## 统计和计价

应用在本机读取 `~/.codex/sessions` 和 `~/.codex/archived_sessions` 内的 JSONL 会话记录，按北京时间统计当天用量。设置了 `CODEX_HOME` 时，从该目录下读取。Token 数字按四位分组显示，例如 `1,2345,6789`。

按每条记录对应的模型估算费用。未缓存输入、缓存命中和输出各自按「Token 数 ÷ 1,000,000 × 对应单价」计算，再汇总为美元金额。缓存写入计入未缓存输入，推理与非推理都计入输出。

订阅内的用量也参与 API 费用估算，实际扣费以账单为准。日志存在缺口时，明细会提示。只有部分记录可计价时，金额会标记为「部分」。

## 从源码运行

使用 `go.mod` 指定的 Go 版本，在仓库根目录运行。

```sh
go run ./cmd/codex-token-float
go test ./...
```

只查看今日统计的 JSON，可以运行 `go run ./cmd/codex-token-float --print-today`。

本地打包需要 Python 3.11 或更新版本。Windows 使用 `python scripts/package.py --target windows/amd64`，macOS 使用 `python3 scripts/package.py --target darwin/universal`。安装包和 SHA-256 校验文件生成在 `dist/` 下。

## 许可证

本项目采用 [MIT 许可证](LICENSE)。
