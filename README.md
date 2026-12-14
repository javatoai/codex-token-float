<img src="assets/icon.png" width="96" alt="Codex Token 计数">

# Codex Token Float

在桌面随时查看 Codex 今天用了多少 Token、缓存命中率，以及按模型单价估算的美元金额。浮窗始终置顶，可以拖动并记住位置。

## 下载

| 系统 | 下载 | 打开方式 |
| --- | --- | --- |
| Windows x64 | [便携版 EXE](https://github.com/javatoai/codex-token-float/releases/download/v0.4.0/Codex-Token-Float-0.4.0-windows-x64.exe) | 双击运行。 |
| macOS 13 或更新版本 | [通用版 DMG](https://github.com/javatoai/codex-token-float/releases/download/v0.4.0/Codex-Token-Float-0.4.0-macos-universal.dmg) | 打开 DMG 后将应用拖到「应用程序」，支持 Apple 芯片与 Intel。 |

历史版本可在 [Releases](https://github.com/javatoai/codex-token-float/releases) 查看。

## 使用浮窗

- 启动默认打开「卡片视图」，显示今日总量、缓存命中率和输入、输出明细。在「设置」的「卡片统计方式」中切换「合计」或「按模型」。「按模型」以表格列出当天各模型的 Token 明细，无法识别模型的用量计入「未知模型」。开启金额时，估算值显示在对应的 Token 数下方。
- 「弹框视图」在今日 Token 总量下方显示最近 10 秒的平均输出速率，包含推理输出。开启数字滚动动画时，速率会在每次刷新后平滑过渡。系统支持透明底色时，桌面可直接透过计数条的背景。「弹框文字颜色」可以选跟随系统、深色或浅色。
- 在浮窗或托盘右键打开「设置」，可以开关弹框速率、数字滚动动画和金额显示，并设置卡片统计方式和每 1、2 或 5 秒刷新。保存后即时应用，重启后保留。默认每 2 秒刷新。
- 默认以美元显示估算金额。开启「启用人民币换算」并填写每美元折合的人民币后，可以切换显示币种。换算在本机完成。
- 右键选择「模型单价」可查看估算所用的价目表，单位为美元／百万 Token。关闭金额显示后仍可打开价目表。
- 在浮窗或系统托盘右键选择「历史 Token 用量」，可按日、周、月查看本机记录的用量趋势。默认显示全部历史，也可筛选近 3、7、14、30、90 天或近 12 个月。按天筛选含今天，从起始日的北京时间 00:00 开始统计。
- 右键选择「打开仓库源码」可在默认浏览器中打开项目的 GitHub 仓库。
- 使用 Windows 托盘或 macOS 菜单栏图标显示、隐藏、刷新或退出。程序只保留一个运行实例。

合计和按模型表格里的 Token 数字随新增用量递增。选择每 5 秒刷新时，一批新增量会在 15 秒内逐步显示。动画中再次读到新增用量时，数字可以先短暂提速，再继续用 15 秒追平。

## 统计和计价

应用在本机读取 `~/.codex/sessions` 和 `~/.codex/archived_sessions` 内的 `.jsonl` 和 `.jsonl.zst` 会话记录，按北京时间统计用量。设置了 `CODEX_HOME` 时，从该目录下读取。Token 数字按四位分组显示，例如 `1,2345,6789`。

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
