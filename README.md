<p align="center">
  <img src="docs/images/linkwatch-aurora.webp" width="100%" alt="LinkWatch · 双网守望。Wi-Fi 优先，断网时切到备用线路。适用于 macOS 13 及以上的 Apple Silicon Mac。">
</p>

<p align="center">
  <a href="https://github.com/kolapapa/LinkWatch/releases/latest"><strong>下载最新版</strong></a> · <a href="#安装与初次体验">快速上手</a> · <a href="#什么时候会切换">切换规则</a> · <a href="docs/guide.md">使用指南</a>
</p>

**Wi-Fi 信号满格，网页却打不开？** LinkWatch 常驻 Mac 菜单栏，默认**仅观察**。开启自动切换后，如果 Wi-Fi 持续异常，LinkWatch 会先验证备用线路，确认可用后再切换。Wi-Fi 稳定恢复后自动切回。

![极夜绿网络概览，Wi-Fi 是当前出口，5G 备用线路已就绪，下方显示最近一小时的连接质量](docs/images/overview.webp)

## 安装与初次体验

适用于 **Apple Silicon Mac**，需要 **macOS 13 或更高版本**。只有 Wi-Fi 也能看延迟和故障记录。可用手机 USB 热点、随身 Wi-Fi 的 USB 网卡或有线网络作为备用线路。

1. **安装**　从 [GitHub Releases](https://github.com/kolapapa/LinkWatch/releases/latest) 下载 `.dmg`，把 `LinkWatch.app` 拖进「应用程序」。推出磁盘映像，再从「应用程序」启动。
2. **先看一次切换**　在「网络概览」点 **体验断网 · 15 秒**。无需拔网线或连接备用设备。演示本身不发请求、不改网络、不写历史。
3. **确认备用线路**　在「偏好设置 → 备用线路」选好设备，点「立即诊断」检查两条线路。准备好后，再打开窗口顶部的「自动切换」。

> [!IMPORTANT]
> 应用使用 macOS 临时签名，尚未经过 Apple 公证。请确认下载来源并[核对 SHA-256](docs/releasing.md#校验下载文件)。如果系统拦截，确认信任后可在「系统设置 → 隐私与安全性」选择「仍要打开」。

<details>
<summary><strong>在菜单栏看网速、当前出口和延迟</strong></summary>

点菜单栏的脉冲图标展开面板。点击设备看线路详情，点击延迟柱状图进入事件中心。在「偏好设置 → 菜单栏显示」可以换成实时速率、当前出口或备用剩余预算。

<p align="center"><img src="docs/images/menu.webp" width="348" alt="快捷面板显示当前出口、上下行速率和最近一小时的 Wi-Fi 质量"></p>

找不到图标时，先确认打开的是 `/Applications/LinkWatch.app`，再检查菜单栏管理器的隐藏分区。[菜单栏设置](docs/guide.md#菜单栏显示) · [软件更新](docs/guide.md#软件更新) · [三种界面主题](docs/guide.md#界面主题)

</details>

## 什么时候会切换

默认每 60 秒巡检一次 Wi-Fi。即使连续两轮全失败，备用线路也要能访问 **3 个检测网站中的至少 2 个**，才会考虑切换。

| 巡检结果 | Mac 使用哪条线路 |
| --- | --- |
| Wi-Fi 第一次全失败 | 继续用 Wi-Fi，约 30 秒后复查 |
| Wi-Fi 再次全失败，备用只能访问 1 个网站 | 继续用 Wi-Fi，等待备用线路达标 |
| Wi-Fi 仍全失败，备用至少能访问 2 个网站，保护检查通过 | **切到备用线路**，再用当前出口复查 HTTPS |
| Wi-Fi 首次恢复 | 继续用备用线路，约 30 秒后再确认 |
| Wi-Fi 连续两轮都能访问至少 2 个网站 | **恢复原来的网络优先级** |

想试试这个门槛？打开 **切换策略 → 模拟推演**，选择「断网 → 接管 → 恢复」，把第 3 轮的备用线路改成只有 1 个目标可达。判断路径会从「切至备用」变成「先等等」。查真实的切换原因，点 **最近巡检**。

<details>
<summary><strong>查看模拟推演和策略预设</strong></summary>

![模拟推演中 Wi-Fi 连续两轮故障，备用线路验证通过，橙色路径指向接管节点](docs/images/strategy.webp)

「快速响应」「均衡」「稳健」只修改草稿，保存后才生效。推演和真实巡检使用[同一套判断规则](rules.go)。[各预设的轮数](docs/guide.md#策略预设)

</details>

<details>
<summary><strong>网页能打开，但工作需要的 TCP 服务连不上</strong></summary>

可单独开启[关键服务保护](docs/guide.md#关键服务保护)。Wi-Fi 连不上指定端口时，LinkWatch 会用备用线路复核。备用端口可达且常规检测也达标，才会按策略接管或延后切回。默认关闭，开启后可能消耗备用流量。

![检测目标与协议中的关键服务保护设置](docs/images/critical.webp)

</details>

## 网络驾驶舱

海盐青、极夜绿和杏橘都使用左侧导航，切换配色时菜单和监测开关位置保持一致。打开 **网络驾驶舱**，查看默认出口、最近 60 秒的收发速率曲线和接管状态。切换 1、6、24 小时，对比 Wi-Fi 和备用线路的主检测耗时。[查看统计口径](docs/guide.md#网络驾驶舱)

![极夜绿网络驾驶舱，模拟曲线展示最近 60 秒的下载和上传速率，右侧对比双线主检测耗时](docs/images/cockpit.webp)

## 怎样看出网络慢在哪一步

这次实测中，**备用线路的公网 Ping 全部超时，三个 HTTPS 请求却都成功了**。看第一行，Wi-Fi 用了 103 毫秒，备用线路用了 382 毫秒。再看紫色的 TLS 握手，分别用了 54 和 339 毫秒。两条线路的差距主要出在握手阶段。

![双线探测实测。第一行 HTTPS 总耗时分别为 103 和 382 毫秒，紫色为 TLS 握手，右下角公网 Ping 为 0/4](docs/images/probe-phases.webp)

在 **网络概览 → 探测详情** 展开同一目标，按同一时间尺度对比 DNS、TCP、TLS 和等待首字节的耗时。默认策略只把 Ping 用于诊断。[计时口径与限制](docs/v0.17.md)

<details>
<summary><strong>所有网站都打不开，怎么排查 DNS？</strong></summary>

打开 **健康中心 → 网络体检**，对照网关响应、网卡 DNS、独立 DNS 和实际发出的网页请求。如果请求停在解析阶段，可以先检查 DNS 设置。[如何判断解析和连接异常](docs/guide.md#如何判断解析和连接异常)

![网络体检实测，逐项对比两条线路的网关、解析和网页请求结果](docs/images/evidence.webp)

</details>

<details>
<summary><strong>只有某个网站慢，换线路有用吗？</strong></summary>

在 **健康中心 → 服务监控 → 服务与代理** 中选择站点和访问方式。可以沿用系统代理，或自己填写 HTTP、SOCKS5 代理地址和端口。检测页直接显示当前配置。遇到 Cloudflare 网页验证时会提示「需浏览器验证」。代理不可用时不会回退直连。默认网卡直连模式支持「双线对比」，会使用少量备用流量。定时检测默认关闭，结果不参与切换判断。[服务监控说明](docs/guide.md#服务监控)

![在服务监控中设置自定义 HTTP 代理，地址与端口为示例](docs/images/service-proxy.webp)

![服务监控演示，按站点对比 Wi-Fi 和备用线路的 HTTPS 响应](docs/images/services.webp)

</details>

## Tailscale

切网后连不上家里的 Mac？在 **Tailscale → 网络星图** 点选设备，发一次 Ping，查看当前路径和最近 60 次有效样本。**直连和中继收到回复都算成功**。点阵背景上，实线表示活跃直连，紫色虚线表示活跃中继，灰蓝点线表示在线但路径待检测。设备页按行列出设备、路径、趋势和最近一次 Ping，窄窗口会隐藏行内趋势。列表和星图共用延迟分级，100 ms 以内显示绿色。点名称选中设备，点图标编辑别名和插图。修改后点「保存」，别名只在本机显示。

![网络星图演示，选中工作站后显示连接路径、延迟趋势、抖动和超时率](docs/images/tailscale.webp)

![在本机给模拟设备设置别名和图标](docs/images/peer-appearance.webp)

LinkWatch 从本机 Tailscale 客户端读取设备和中继信息。定时检查默认关闭。单台设备或单个中继故障不会触发整机切换。[设备详情](docs/guide.md#网络星图与设备详情) · [切网后复查](docs/guide.md#切网后复查与提醒)

<details>
<summary><strong>查看全球 DERP 中继地图，比较两条线路到中继的连通性</strong></summary>

「中继节点」默认聚焦首选、活跃及已收藏的区域。选择「全部」可拖动点阵地球或按方向键旋转，点选城市不会改变首选中继。默认出口检测跟随系统路由，双线对比分别绑定 Wi-Fi 和备用网卡。两种手动检测都分开显示建连和 TLS 握手时间，设备是否可达请看 Ping 回复。

![点阵地球聚焦首选的北京中继，右侧可检测默认出口或对比两条线路](docs/images/derp-world.webp)

</details>

## 故障记录与备用流量

<details>
<summary><strong>刚才断了多久？有没有切到备用？</strong></summary>

打开 **事件中心 → 故障复盘**，拖动时间轴查看每轮的检测结果和实际出口。需要原始数据时，在「高级诊断」筛选并导出近 7 天的 CSV。

![故障回放演示，时间轴选中 Wi-Fi 故障后切至备用线路的一轮](docs/images/replay.webp)

</details>

<details>
<summary><strong>最近一周，哪个时段最容易断网？</strong></summary>

打开 **健康中心 → 网络周报**，按小时查看近 7 天的异常分布。想看更长时间的趋势，可以在「健康日历」查看近 90 天的记录。鼠标悬停某个小时可看该时段的异常轮次与失败目标，点击小时展开逐轮检测证据。[统计口径](docs/guide.md#故障回放与网络周报)

![网络周报演示，按小时汇总异常时段，并列出双线同轮对比](docs/images/week.webp)

</details>

<details>
<summary><strong>这次接管用了多少流量？能设预算吗？</strong></summary>

在 **健康中心 → 备用流量** 查看每次接管的时长和用量。设置日预算、月预算并开启系统通知后，用到 80% 和 100% 时会提醒。超额不会自动断网。统计包含局域网流量，计费以运营商账单为准。[用量与预算](docs/guide.md#备用流量)

![备用流量演示，展示日月预算、实时速率和最近两次接管的用量](docs/images/usage.webp)

</details>

## 网络权限与隐私

- **切换影响整台 Mac。** LinkWatch 临时调整网络服务顺序，可能需要管理员权限。接管期间，所有应用都可能消耗备用流量，会议、SSH 或 VPN 会话可能需要重连。公网已由 VPN 接管时会阻止主动切换。Wi-Fi 完全断开时由 macOS 自行选路。
- **检测走指定网卡。** 默认通过百度、QQ 和网易检查公网，绕过 macOS 系统代理。可自定义检测目标，使用代理的应用可能得到不同结果。[判断与保护](docs/guide.md#判断与保护)
- **记录保存在本机。** 配置、近 7 天巡检明细、近 90 天事件与小时统计保存在 `~/Library/Application Support/LinkWatch/`。自定义地址请避开令牌和敏感路径。

<details>
<summary><strong>从源码构建</strong></summary>

在 macOS 安装 Apple Command Line Tools 和 [go.mod](go.mod) 指定的 Go 工具链。界面使用 [MyGo](https://github.com/egoist/mygo) 和系统 WKWebView。

```sh
go mod verify
go vet ./...
go test -tags mygo_updates -race -count=1 ./...
./build.sh
./scripts/package.sh
```

`./build.sh` 默认生成紫色图标的 `~/Applications/LinkWatch Preview.app`，和正式版并行运行。预览版独立保存设置和历史，不改系统网络顺序、不登录启动、不重绑 Tailscale，也不安装正式版更新。正式安装包和校验文件由 `scripts/package.sh` 生成到 `dist/`。[构建工作流](.github/workflows/macos.yml) · [发版与校验](docs/releasing.md)

</details>

---

截图使用极夜绿主题。探测详情和网络体检来自隔离环境的真实直连检测，设备、趋势、事件、服务和用量含模拟数据。
