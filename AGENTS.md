# LinkWatch Agent 指南

适用于整个仓库。LinkWatch 是 macOS 菜单栏双网监测应用。首次启动默认开启监测、关闭自动切换。接管会改变整台 Mac 的网络服务顺序。开发时优先用内存模拟验证切换和恢复。

## 开工与验证

在 macOS 上安装 Apple Command Line Tools，Go 工具链版本以 [go.mod](go.mod) 为准。根目录是一个 Go `main` 包，依赖 Darwin 系统接口。MyGo 用 WKWebView 加载 `main.go` 内嵌的 `web/`，无需 Node.js 或前端构建。修改页面后重新构建并启动新进程，已有实例会拦截第二次启动。

在仓库根目录运行与 [PR 工作流](.github/workflows/macos.yml) 一致的检查。CI 使用 Apple Silicon，常规测试应保持 `LINKWATCH_LIVE` 和 `LINKWATCH_UI_TEST` 未设置。

```sh
go mod verify
go vet ./...
go test -tags mygo_updates -race -count=1 ./...
```

- 只改文档时核对路径、命令和 `git diff --check`。改 Go 时对改动的文件运行 `gofmt`。
- `./build.sh` 默认生成临时签名的 `~/Applications/LinkWatch Preview.app`。手动测试只使用此包，打包脚本显式使用 `--release` 和 `.noindex` 暂存目录。它会运行 `tools/icon`，重写已跟踪的 `assets/tray.png`。构建前后检查 `git status --short`，避免夹带无关图标变更。
- Preview 只使用 `~/Library/Application Support/LinkWatch Preview/`，禁用系统改序、登录启动、Tailscale 重绑和正式更新。重启 Preview 时保留正在运行的正式版。需要隔离配置验证界面时，使用下方 UI 测试。

## 按任务找代码

| 任务 | 入口与关联测试 |
| --- | --- |
| 巡检调度、休眠唤醒、配置、历史与 CSV | `engine.go`、`store.go`、`main.go` 中的 `Desk`。看 `engine_test.go`、`scenarios_test.go` |
| 备用流量、预算提醒、接管用量、实时曲线 | `usage.go`、`meter_darwin.go`、`web/usage.js`、`web/usage.css`、`tray_status.go`。看 `usage_test.go`、`ui_test.go` |
| 服务监控、双线对比与连续异常提醒 | `services.go`、`web/services.js`、`web/services.css`。看 `services_test.go`、`ui_test.go` |
| 故障回放与网络周报 | `insights.go`、`web/insights.js`、`web/insights.css`、`web/health.js`。看 `insights_test.go`、`ui_test.go` |
| 健康中心、体检、事件、脱敏导出与 90 天日历 | `health.go`、`health_export.go`、`calendar.go`、`web/health.js`、`web/health.css`。看 `health_test.go`、`ui_test.go` |
| 目标校验、接口绑定、单轮结果 | `targets.go`、`probe_darwin.go`、`evidence.go`、`web/targets.js`。看 `targets_test.go`、`evidence_test.go` |
| 历史回测与轮次预设 | `backtest.go`、`web/policy.js`、`web/backtest.css`。看 `backtest_test.go`、`ui_test.go` |
| 轮次、接管与恢复条件、模拟推演 | `rules.go`、`web/policy.js`。看 `rules_test.go`、`scenarios_test.go` |
| 备用选择、VPN 和代理保护、系统改序与回滚 | `network_darwin.go`、`policy.go`。看 `backup_test.go`、`vpn_test.go`、`engine_test.go` |
| 网络拓扑、备用准备度、15 秒演示 | `web/overview.js`、`web/overview.css`、`readiness.go`。看 `overview_test.go`、`ui_test.go` |
| 主窗口、菜单栏样式、快捷面板、实时速率 | `main.go`、`tray.go`、`tray_status.go`、`meter_darwin.go`、`web/index.html`、`web/app.js`、`web/tray.*`。看 `ui_test.go`、`tray_test.go`、`meter_test.go` |
| 自动更新、签名与打包 | `updates.go`、`updates_test.go`、`build.sh`、`scripts/package.sh`、`tools/sign`。发版步骤见 [docs/releasing.md](docs/releasing.md) |

## 修改时保留的行为

### 巡检与策略

- `engine.cycle(false)` 才推进故障、备用验证和恢复计数。手动诊断 `cycle(true)` 会写历史，但不推进计数、不覆盖最近一次定时判断、不执行切换。`Desk.Simulate` 只推演，不探测、不写历史、不改网。
- `usageTracker` 由 `engine.op` 保护。网卡计量只读本机计数器，累计值落盘，原始读数只驻留内存。接管时段要求同时持有快照且默认出口为备用。预算只提醒，不参与改序。流量截图中的历史、接管和曲线使用模拟样本。
- 服务监控默认关闭，定时只走 Wi-Fi，双线对比需手动触发。`beginServices` 在 `op` 下启动，异步请求后重新加锁核对取消状态。结果仅驻留内存，不写巡检历史、不投票。界面截图中的服务结果由 `seedServiceSamples` 模拟。
- 回放只显示事件内已有的定时轮次及异常前一轮。默认出口看 `Trace.After`，缺失时不推断。周报仅比较同轮、同主检测目标且两线结果明确的样本，接管流量取近 7 天内开始的现存时段，最多 20 段。
- 健康中心复用手动检测。故障复盘和日历只统计定时巡检，长期统计只存小时计数。脱敏报告从固定分类生成，不能直接拼接目标、设备名、错误或原始备注。`LINKWATCH_THEME_DIR` 指向已创建的目录时，UI 测试会保存三种主题的截图，事件与日历包含内存模拟样本。
- 历史回测仅读取近 7 天定时记录，复用 `Rules.decide` 和 `switchHistory`。缺失的备用验证不能补成成功，不发探测，不写配置或历史。预设仅修改草稿，生效仍经 `saveRules`。
- 巡检和推演共用 `Rules.decide`。改判断时更新 `TestPreviewMatchesScheduledRounds`。改 `verdict.Path` 或 `Move` 时同步检查 `web/policy.js` 的节点、连线和说明文字。
- `engine.refs` 由 `engine.op` 保护。只在同一网卡配置和同一 HTTPS 主目标下复核 15 分钟内的已验证地址。地址只存内存，重新握手成功仅阻止将 DNS 失败当作整线故障，不能补成功票或触发恢复。回测需保留 `TLSProof`，诊断 DNS 不参与投票。
- 探测绑定网卡和 IPv4 源地址。绑定失败不能回退到系统默认出口。仅诊断项不投票，停用项不发请求。接管前需全测验证备用线路，不能用界面缓存的上轮结果替代。
- `engine.op` 串行化巡检、配置写入和恢复，`mu` 保护界面快照。通过 `state()` 读取、`publish()` 发布。快照是浅拷贝，更新共享 map 或切片时先复制，参考 `withEntry`。
- 策略草稿与生效配置分开。保留 `saveRules` 对旧版本草稿、自动模式确认和接管状态的检查。新增设置时同时验证首次启动和旧 `settings.json` 缺字段的行为，例如 `AllowSplitVPN` 的默认值不同。

### 网络改序与恢复

- `USB` 泛指备用线路，也可能是有线网卡。按系统服务名识别，别名只用于显示。不要硬编码 `en0` 等接口编号。`Owned` 表示持有恢复快照，当前出口由系统路由决定，两者可能不同。
- `switcher.take` 在探测后重新核对环境与保护条件，先写 `restore.json`，再调用 `apply` 改序，最后核验出口与服务顺序。失败时尝试恢复并暂停自动切换。保留公网被 VPN 接管时的保护。
- `restore` 只在当前顺序等于快照 `After` 时写回 `Before`。已是 `Before` 时释放快照，第三种顺序视为外部修改，不覆盖。无法读取顺序时保留快照。排障时不要直接删除数据目录或 `restore.json`。
- `openEngine` 在加载设置和历史前恢复快照。涉及启动恢复的测试传入 `fixture(t)` 的模拟 `switcher`，不要给 `newEngine` 传入真实用户目录。`switchHistory` 的冷却只限制再次接管，推演用模拟时钟复用同一逻辑。
- 新增切换场景可复用 `engine_test.go` 的 `fixture(t)` 和 `scenarios_test.go` 的 `scenario(t)`，替换 `measure`、`sw.current`、`sw.apply`。覆盖成功路径及探测中环境变化、拒绝写入、恢复冲突等相关失败路径。

### 界面与更新

- `main.go` 绑定 `Desk`、`Panel`、`Updates`。`web/app.js` 的 `call` 自动加 `Desk.` 前缀，`web/tray.js` 使用完整方法名。改导出字段或方法时检查两处调用和 `changed` 事件刷新。两页共享 `web/devices.js` 和 `web/latency.js`，注意 HTML 脚本加载顺序。
- 左右键都只切换快捷面板，关闭主窗口后继续监测。主窗口、面板和菜单栏实时速率模式分别采样，面板收起时停止自己的采样。菜单栏趋势复用定时巡检，不能为了动画额外发请求。延迟图的显示分级不参与切换判断。
- 更新下载受 `canDownload` 和实际默认路由检查约束，备用接管时应停止下载。普通构建和 PR 无需更新私钥。保留 `assets/update.pub` 的信任关系，推送版本标签会触发正式发布。

## 后续版本交付

用户已授权本项目完成版本后自动提交、推送并发布。按 [发版与校验](docs/releasing.md) 执行，先检查工作区、版本号、构建号、README 截图、更新日志和验收记录。仅提交本版相关文件，验证通过后快进 `main`，确认远端提交一致再推送对应的附注标签。不得覆盖既有标签或强推。跟踪 GitHub Actions 到结束，核对 Release 说明和五个附件，下载验证摘要、更新清单和签名。交付时分别说明本地开发、远端提交、正式发布状态，附上安装包、Release、构建记录和标出变化区域的新旧版本截图对比。发布失败时说明阻塞及已完成步骤。

## 可选的本机验证

日常 UI 验证和截图使用隐藏的 WKWebView，不启动或重启已安装的 Preview，不切换前台应用。仅用户明确要求前台交互验证时才设置 `LINKWATCH_UI_FOREGROUND=1` 或运行 `scripts/test-tray-focus.sh`。后台测试失败时保留后台模式排查。

以下两项都会发出真实探测。UI 模式由 `ui_test.go` 的 `TestMain` 单独运行，使用临时目录并禁止改序，不能替代常规测试。

```sh
LINKWATCH_LIVE=1 go test -run '^TestLiveReadOnly$' -count=1 -v .
LINKWATCH_UI_TEST=1 go test -count=1 -v .
```

验证焦点时，先让 LinkWatch Preview 的主窗口位于其他应用后方，收起快捷面板，再运行 `./scripts/test-tray-focus.sh`。脚本通过 macOS 辅助功能点击真实菜单栏图标。

用户可见行为变化时同步检查 [README.md](README.md) 和 [使用指南](docs/guide.md)。交付时说明实际运行的检查，区分模拟结果与实机验证。

每完成一个版本，主动在交付回复中附上该版实际运行的界面截图。优先展示本版改动，注明版本号、页面和模拟状态。可用 `LINKWATCH_SCREENSHOT` 和 `LINKWATCH_TRAY_SCREENSHOT` 为上述 UI 测试指定绝对路径的 PNG 文件，存入 `build/screenshots/<版本号>/`。分享前检查敏感信息。若无法截图，说明原因，不用旧版截图代替。

<!-- tone-ui:start -->
## Tone UI v1.3 Guardrails (SSOT: https://tonenote.chendahuang.com)

- **P0 (Veto)**: `P0-01` Cut non-essentials · `P0-02` 1 concern/screen · `P0-03` Work first; silent defaults · `P0-04` Space > borders; overlay glass · `P0-05` 1 CTA; 90/9/1 · `P0-06` Icons/form before prose · `P0-07` No filler/`01 ·`/`Acme`; `<Verb> <Obj>`.
- **P1 (Floor)**: `P1-08` `⌘K`/`Esc`/`Delete`≠`Remove` · `P1-09` `<=250ms` top-align `tabular-nums` · `P1-10` No `alert`/`confirm`, Undo · `P1-11` AA `>=12px` `.tone-focus` `44px` `16px` IME.
- **Context**: Run `node ~/.agents/skills/tone-ui/scripts/tone.mjs start` | `lite` | `principles` (caps: <=2 L1/8KB, <=4 APIs/10KB, 1 recipe). Never dump `tokens.css`/`docs/*`.
- **Redlines**: `--tone-*` only, `400/500/600`, `>=12px`, no `transition-all`/`@radix-ui/*`/`asChild`, no raw controls (`TONE-019`) or nested cards (`TONE-020`).
- **Gate**: `node ~/.agents/skills/tone-ui/scripts/tone.mjs audit web/ --align --receipt` (`MUST: 0`, `TONE-001`–`TONE-024`) + `verify --review-pack --motion`.
<!-- tone-ui:end -->
