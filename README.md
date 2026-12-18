<p align="center">
  <img src="docs/images/linkwatch.webp" width="100%" alt="LinkWatch 双网守望 · Mac 通过 Wi-Fi 和 5G 备用线路联网">
</p>

<p align="center">
  <a href="https://github.com/kolapapa/LinkWatch/releases/latest"><strong>下载最新版</strong></a>　·　
  <a href="docs/guide.md">使用指南</a>　·　
  <a href="#试一次断网推演">试一次断网推演</a>　·　
  <a href="https://github.com/kolapapa/LinkWatch/actions/workflows/macos.yml">构建记录</a>
</p>

# LinkWatch · 双网守望

**Wi-Fi 还连着，网页却打不开。Mac 旁边明明接着一台 5G 随身 Wi-Fi，什么时候该换过去？**

LinkWatch 常驻 macOS 菜单栏，分别通过两张网卡检查网络。主线路持续异常、备用线路验证通过后，它可以临时调整网络服务顺序。Wi-Fi 稳定恢复后，再把原来的顺序还给你。

首次启动默认**仅观察**。你可以先看看两条线路的表现，在流程图里试过故障和恢复，再决定是否启用自动切换。

![切换策略模拟界面。第 3 轮，Wi-Fi 三个目标均不可达，F50pro 通过验证，橙色路径指向接管节点。](docs/images/strategy.webp)

## 安装与首次使用

发布包面向 **Apple Silicon Mac**，系统最低版本为 macOS 13。运行应用无需安装 Go 或 Node.js，也无需提供路由器密码。

1. 从 [GitHub Releases](https://github.com/kolapapa/LinkWatch/releases/latest) 下载 `.dmg`，打开后将 **LinkWatch.app 拖入「应用程序」**。下载 ZIP 时，解压后同样拖入该目录。
2. 推出磁盘映像，从「应用程序」打开 LinkWatch。点击「立即诊断」，确认 Wi-Fi 和备用线路都能访问检测目标。
3. 在「偏好设置」确认备用设备。可以指定 USB 共享热点、随身 Wi-Fi 或有线网卡，并为它设置应用内别名和插图。
4. 想让 LinkWatch 接管时，再开启侧栏的「自动切换」。左键或右键点击菜单栏的脉冲图标，只会展开或收起快捷面板。点面板内的「打开主窗口」可回到网络概览。

> [!IMPORTANT]
> 安装包使用 macOS 临时签名，尚未经过 Apple 公证。请先确认下载来源并核对 [SHA-256](docs/releasing.md#校验下载文件)。如系统拦截，可在确认信任后使用「系统设置 → 隐私与安全性 → 仍要打开」。

> [!TIP]
> **菜单栏里找不到 LinkWatch？** 从下载目录或磁盘映像直接运行时，Dimble 等菜单栏管理器可能无法恢复被隐藏的图标。请先退出旧副本，再打开 `/Applications/LinkWatch.app`。如果仍被折叠，请检查菜单栏管理器的隐藏分区。

## 菜单栏与软件更新

<p align="center"><img src="docs/images/menu.webp" alt="LinkWatch 菜单。Wi-Fi 为当前出口，备用设备待命，定时监测开启，自动切换关闭。" width="348"></p>

展开菜单可查看当前出口、上下行速率、检测延迟和最近一小时的可用率。点设备看线路详情，点柱状图打开连接历史。菜单收起后停止采样速率，定时巡检继续运行。

虚线是当前线路近 1 小时正常巡检的延迟中位数。每根柱子表示 2 分钟内的最高主检测延迟，悬停可查看时间、峰值和相对基准的差值。蓝、黄、橙、红表示延迟逐级升高，深红标记故障或未连接，灰色表示没有有效样本。[分级和计算方式](docs/guide.md#菜单栏延迟基准)只影响显示。

从 **v0.7.0** 起，默认在 Wi-Fi 正常时从 GitHub Releases 自动获取稳定版。应用使用内置公钥验证更新签名，在退出时安装。点菜单里的「更新」可手动检查、重启安装或关闭自动更新。旧版本请先手动升级一次。

## 试一次断网推演

打开「切换策略 → 模拟推演」，选择「断网 → 接管 → 恢复」，点「从头看」。以下是默认策略的一次模拟，时间从首次采样开始，不含探测耗时。

| 时间 | 这一轮发生了什么 | LinkWatch 的决定 |
| --- | --- | --- |
| 开始 | Wi-Fi 正常 | 继续用 Wi-Fi |
| +60 秒 | 三个网站都打不开 | 先等 30 秒复查 |
| +90 秒 | Wi-Fi 再次全败，备用至少两站可达 | **换到备用线路** |
| +120 秒 | Wi-Fi 首次恢复 | 保持备用，等待确认 |
| +150 秒 | Wi-Fi 连续两轮至少两站可达 | **换回 Wi-Fi** |

回到第 3 轮，展开「修改本轮条件」，把备用线路改成 1/3 项可达。你会看到上图改走「先等等」。模拟和实际巡检使用[同一套判断规则](rules.go)，推演不发探测请求、不改网络、不写入历史。

## 日常使用

| 你想知道 | 在哪里看 |
| --- | --- |
| 两条线路各自能不能用？ | **网络概览** 可展开每个目标的耗时和失败原因。手动诊断不计入自动切换的轮次。 |
| 刚才为什么没切换？ | **切换策略 → 最近巡检** 高亮真实的判断路径。速率来自网卡字节计数，包含所有应用的流量。 |
| 最近一周断过几次？ | **连接历史** 按时段、异常、出口变化筛选，支持 CSV 导出。灰格表示没有可用样本。 |
| 备用线路会消耗套餐吗？ | 默认不定时探测闲置备用线路。可选约每 15 分钟巡检一次，接管后整台 Mac 都可能使用它。 |

支持自定义 HTTPS、HTTP、DNS 和 ICMP 目标，可分别设置故障与恢复门槛。关于投票、滑动窗口、接口绑定、分流 VPN 和本机代理，请看[完整使用指南](docs/guide.md)。

### 网络与隐私

- 探测直接绑定网卡，绕过 macOS 系统代理。默认通过百度、QQ 和网易判断公网可达性，DNS、Ping 辅助诊断。可在应用中更换目标。
- 自动切换会修改整台 Mac 的网络服务顺序，可能需要管理员权限。公网由 VPN 接管时会阻止主动切换。已有的会议、SSH 或 VPN 会话可能需要重连。
- 配置、近 7 天的历史和待恢复的服务顺序保存在 `~/Library/Application Support/LinkWatch/`。自定义检测地址会保存在本机，请勿填写敏感路径。

## 构建与发布

在 macOS 上安装命令行开发工具和 [go.mod](go.mod) 指定的 Go 工具链，即可在本地构建。前端使用 [MyGo](https://github.com/egoist/mygo) 和系统 WKWebView。

```sh
go vet ./...
go test -race -count=1 ./...
./build.sh
./scripts/package.sh
```

`build/LinkWatch.app` 用于开发，`dist/` 存放 DMG、ZIP、自动更新归档和校验文件。打包脚本使用临时目录，不会替换正在运行的应用。

[GitHub Actions](.github/workflows/macos.yml) 对发往 `main` 的拉取请求执行检查和测试。直接推送到 `main` 不触发工作流。推送与 `Info.plist` 版本一致的 `vX.Y.Z` 标签后，工作流会测试、打包、签名并创建 GitHub Release。也可手动构建测试包。详见[发版与校验](docs/releasing.md)。
