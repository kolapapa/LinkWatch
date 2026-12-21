function probeDetails(c, pair = state) {
  const items = c.Results || [],
    main = items.filter((x) => !x.Aux),
    aux = items.filter((x) => x.Aux);
  if (!main.length || items.some((x) => !x.Protocol)) return details(c);
  const passed = (list) => list.filter((x) => !x.Problem && !x.Unsafe).length;
  const scale = Math.max(
    1,
    ...[pair.WiFi, pair.USB].flatMap((line) =>
      (line?.Results || []).filter((x) => !x.Aux).map((x) => x.MS || 0),
    ),
  );
  const ms = (n) => (n < 1 ? "<1" : String(Math.round(n)));
  const timing = (x) => [
    ["DNS", x.DNS],
    ["TCP", x.TCPus / 1000],
    ["TLS", x.TLSus / 1000],
    ["等首字节", x.WaitUs / 1000],
  ];
  const row = (x) => {
    const stages = x.Protocol === "ICMP" ? [] : timing(x);
    const sum = stages.reduce((s, [, v]) => s + (v || 0), 0);
    const measured =
      x.TCPus || x.TLSus || x.WaitUs || (x.Protocol === "DNS" && x.DNS);
    const failed = x.Problem || x.Unsafe;
    const status =
      x.Problem ||
      (x.Unsafe ? "待确认" : x.Code ? `${x.Protocol} · ${x.Code}` : x.Protocol);
    const bar = measured
      ? stages
          .map(([, v], i) =>
            v
              ? `<i class="ph${i}" style="width:${(100 * v) / Math.max(sum, scale)}%"></i>`
              : "",
          )
          .join("")
      : `<i class="phTotal" style="width:${(100 * (x.MS || 0)) / scale}%"></i>`;
    const notes = stages
      .map(([k, v], i) =>
        v ? `<span><i class="ph${i}"></i>${k} ${ms(v)} ms</span>` : "",
      )
      .join("");
    const extra = [
      x.Protocol === "HTTPS" && !measured && x.Code && "未记录连接分段",
      x.Resolver > 1 && `已试 ${x.Resolver} 个解析器`,
      x.AddressTry > 1 && "已重试，分段显示最后一次连接",
      x.TLSProof && "TLS 复核通过",
    ].filter(Boolean);
    return `<div class="phaseRow"><div class="phaseTop"><strong>${esc(x.Site)}</strong><small data-failed="${!!failed}">${esc(status)}</small><b>${x.MS ? x.MS + " ms" : "—"}</b></div>${x.MS || measured ? `<div class="phaseBar">${bar}</div>` : ""}<div class="phaseLabels">${notes}</div>${extra.length ? `<small>${esc(extra.join(" · "))}</small>` : ""}</div>`;
  };
  const dns = aux.filter((x) => x.Protocol === "DNS"),
    ping = aux.filter((x) => x.Protocol === "ICMP" && x.Site !== "当前网关"),
    gateway = aux.find((x) => x.Site === "当前网关");
  const group = (name, list) =>
    list.length
      ? `<details class="probeGroup"><summary>${name}<span>${passed(list)}/${list.length} 响应</span></summary>${list.map((x) => `<div><span>${esc(x.Site)}</span><b>${esc(x.Problem || x.MS + " ms")}</b></div>`).join("")}</details>`
      : "";
  const summary =
    passed(main) === main.length && main.every((x) => x.Protocol === "HTTPS")
      ? "HTTPS 目标均可达"
      : labels[c.State] || "主检测";
  return `<div class="probeDetail"><div class="phaseTop"><strong>${summary}</strong><b>${passed(main)} / ${main.length}</b></div>${main.map(row).join("")}${c.Diagnostics ? `<p>${esc(c.Diagnostics)}</p>` : ""}${c.TCPState ? `<p>关键 TCP · ${esc(c.TCPTarget)} · ${esc(labels[c.TCPState])}</p>` : ""}${aux.length ? '<div class="auxCaption">辅助诊断 · 不参与投票</div>' : ""}${gateway ? `<div class="phaseTop">本地网关<b>${esc(gateway.Problem || gateway.MS + " ms")}</b></div>` : ""}${group("独立 DNS", dns)}${group("公网 Ping", ping)}${group(
    "其他诊断",
    aux.filter((x) => !["ICMP", "DNS"].includes(x.Protocol)),
  )}${ping.some((x) => x.Problem === "Ping 无响应") ? "<small>部分目标未回复 Ping，可能限制 ICMP。请结合网页检测判断。</small>" : ""}</div>`;
}

const networkView = (() => {
  let panel,
    view = "map",
    peerID = "",
    regionCode = "",
    worldZoom = 1,
    pending = false,
    filter = "all",
    limit = 20,
    list = [],
    rev = 0;
  const pings = new Map(),
    tests = new Map();
  let diag = null;
  const pinned = (type, key) =>
    (
      state.Config[type === "peer" ? "PinnedPeers" : "PinnedRegions"] || []
    ).includes(key);
  const star = (type, key) =>
    `<button class="tsStar" data-pin="${type}" data-key="${esc(key)}" aria-label="${pinned(type, key) ? "取消收藏" : "收藏"} ${esc(key)}" aria-pressed="${pinned(type, key)}">${pinned(type, key) ? "★" : "☆"}</button>`;
  const metric = (k, v) =>
    `<div><small>${k}</small><strong>${esc(v)}</strong></div>`;
  function draw() {
    if (!panel || $("tunnel").hidden) return;
    const devices = panel.Devices || [],
      regions = panel.Regions || [],
      on = devices.filter((p) => p.Online),
      active = on.filter((p) => p.Active);
    const count = active.filter((p) => p.Path === "直连").length,
      relay = active.filter((p) => p.Path.includes("中继")).length;
    const running = panel.State === "Running";
    $("tsSummary").innerHTML =
      `<div class="heading"><h2>${running ? "客户端运行中" : esc(panel.State)}</h2><div class="space"></div><small>${esc(state.Route)} · ${when(panel.At, true)}</small></div><div class="tsNumbers">${metric("在线设备", `${on.length} / ${devices.length}`)}${metric("活跃直连", count)}${metric("活跃中继", relay)}${metric("首选 DERP", panel.Home || "—")}</div><div class="tsHint">${state.Config.TunnelWatch ? "定时监测已开启" : "定时监测已关闭"} · ${state.Config.TunnelRepair ? "允许限次重绑" : "仅检测"} <button class="text" data-pref>管理设置</button></div>`;
    const checks = state.Verify?.Tunnel || {};
    const monitored = (checks.Peers || [])
      .map((p) => `<span>${esc(p.Name)} · ${esc(p.Path)}</span>`)
      .join("");
    if (state.Config.TunnelWatch && checks.State)
      $("tsSummary").insertAdjacentHTML(
        "beforeend",
        `<div class="tsMonitored"><small>上次复查 ${when(state.Verify.At, true)} · ${esc(checks.Relays)}</small><div>${monitored}</div></div>`,
      );
    const empty = (text) => `<div class="emptyrow">${esc(text)}</div>`;
    const sort = (type, key) => (a, b) =>
      Number(pinned(type, b[key])) - Number(pinned(type, a[key]));
    let html = "";
    if (view === "devices" || view === "map") {
      const sorted = [...devices].sort(
        (a, b) =>
          Number(b.Online) - Number(a.Online) ||
          sort("peer", "ID")(a, b) ||
          Number(b.Active) - Number(a.Active),
      );
      html = devices.length
        ? constellation.peersView(
            sorted,
            peerID,
            view === "devices",
            star,
            pings,
          )
        : empty(running ? "没有可见设备" : "请打开 Tailscale 并确认已登录");
      if (view === "devices")
        html +=
          "<p>开启定时监测后仅检测收藏设备，最多 5 台。未收藏时抽查最近活跃的设备。</p>";
    } else if (view === "regions") {
      html =
        (regions.length
          ? relayWorld.render(
              [...regions].sort(sort("region", "Code")),
              regionCode,
              panel.Home,
              tests,
              star,
              worldZoom,
            )
          : "") +
        "<h2>DERP 中继节点</h2><p>从客户端地图读取。TCP 探测不代表设备已连通。双线对比绑定两个出口，会使用少量备用流量。</p>";
      html +=
        [...regions]
          .sort(sort("region", "Code"))
          .map(
            (r) =>
              `<div class="tsRow">${star("region", r.Code)}<div><button class="regionName" data-region="${esc(r.Code)}">${esc(relayWorld.locate(r).name)} · ${esc(r.Code)}</button><small>${esc(r.Source)} · ${r.Nodes.length} 个地址${r.Code === panel.Home ? " · 首选" : ""}</small></div><div>${esc(tests.get(r.Code) || "未检测")}</div><div class="tsActions"><button class="text" data-test="${esc(r.Code)}">检测</button><button class="outline" data-compare="${esc(r.Code)}">双线对比</button></div></div>`,
          )
          .join("") || empty(panel.MapError || "没有可用的中继地图");
    } else {
      const keys = {
        UDP: "UDP",
        IPv4: "IPv4",
        IPv6: "IPv6",
        MappingVariesByDestIP: "NAT 映射随目标变化",
        "Nearest DERP": "最近中继",
      };
      html = `<div class="heading"><h2>网络诊断</h2><div class="space"></div><button class="outline" data-rebind>手动重绑</button><button class="primary" data-netcheck>运行 netcheck</button></div><p>检测当前出口的 UDP、IP 协议和 NAT 特征。设备使用中继也能正常通信。</p><p>MagicDNS 域后缀 · ${esc(panel.MagicDNS || "未报告")}</p>${(panel.Health || []).map((x) => `<p class="tsWarning">${esc(x)}</p>`).join("")}${Object.entries(
        keys,
      )
        .map(
          ([k, name]) =>
            `<div class="tsFact"><span>${name}</span><b>${esc(!diag ? "等待检测" : { true: "是", false: "否", yes: "是", no: "否" }[diag[k]] || diag[k] || "未报告")}</b></div>`,
        )
        .join("")}`;
      html = constellation.diagnostic(html);
    }
    if (view !== "diagnostics" && running) {
      const type = view === "regions" ? "region" : "peer";
      const missing = (
        state.Config[type === "peer" ? "PinnedPeers" : "PinnedRegions"] || []
      ).filter(
        (key) =>
          !(type === "peer" ? devices : regions).some(
            (x) => (type === "peer" ? x.ID : x.Code) === key,
          ),
      );
      html += missing
        .map(
          (key) =>
            `<div class="tsFact">${star(type, key)}<span>当前网络中未找到 · ${esc(key)}</span></div>`,
        )
        .join("");
    }
    const scroll = $("tsBody").querySelector(".catalog")?.scrollTop;
    $("tsBody").innerHTML = html;
    const dots = $("tsBody").querySelector(".skySurface canvas");
    if (dots) constellation.paintDots(dots);
    if (scroll && view === "devices" && $("tsBody").querySelector(".catalog"))
      $("tsBody").querySelector(".catalog").scrollTop = scroll;
    all("#tunnel button").forEach((b) => {
      if (pending) b.disabled = true;
    });
    $("reloadTunnel").disabled = pending;
    all("#tunnelTabs button").forEach((b) => {
      b.disabled = pending;
      b.classList.toggle("selected", b.dataset.view === view);
    });
  }
  async function act(fn) {
    if (pending) return;
    pending = true;
    $("tsFeedback").textContent = "检测中…";
    draw();
    try {
      await fn();
      $("tsFeedback").textContent = "";
    } catch (e) {
      $("tsFeedback").textContent = String(e);
      toast(String(e));
    } finally {
      pending = false;
      draw();
    }
  }
  function load() {
    return act(async () => {
      panel = await call("TunnelPanel");
      pings.clear();
      tests.clear();
      diag = null;
    });
  }
  $("reloadTunnel").onclick = load;
  $("tunnel").onclick = async (e) => {
    const b = e.target.closest("button");
    if (!b || b.disabled) return;
    const d = b.dataset;
    if (d.worldZoom) {
      worldZoom = Number(d.worldZoom);
      draw();
      return;
    }
    if (d.peer || d.region) {
      if (d.peer) peerID = d.peer;
      else {
        regionCode = d.region;
        if (
          !relayWorld.locate(panel.Regions.find((r) => r.Code === regionCode))
            .known
        )
          worldZoom = 1;
      }
      draw();
      if (d.region && !b.classList.contains("mapPin"))
        document
          .querySelector(".worldPanel")
          .scrollIntoView({ block: "start" });
      return;
    }
    if (d.view) {
      if (pending) return;
      view = d.view;
      draw();
      return;
    }
    if (d.pref !== undefined) {
      document.querySelector("nav [data-tab=prefs]").click();
      document
        .querySelector("[data-setting=tunnelWatch]")
        .scrollIntoView({ block: "center" });
      return;
    }
    if (d.copy) {
      try {
        await navigator.clipboard.writeText(d.copy);
        toast("已复制");
      } catch {
        const input = document.createElement("textarea");
        input.value = d.copy;
        document.body.append(input);
        input.select();
        const ok = document.execCommand("copy");
        input.remove();
        toast(ok ? "已复制" : "无法写入剪贴板");
      }
      return;
    }
    if (d.pin)
      return act(async () => {
        await call("PinTunnel", d.pin, d.key, !pinned(d.pin, d.key));
        await refresh();
      });
    if (d.ping)
      return act(async () => {
        const result = await call("PingDevice", d.ping);
        panel = await call("TunnelPanel");
        pings.set(
          d.ping,
          result.Path + " · " + when(Math.floor(Date.now() / 1000)),
        );
      });
    if (d.test || d.compare)
      return act(async () => {
        const key = d.test || d.compare;
        const values = await call("ProbeRegion", key, !!d.compare);
        regionCode = key;
        tests.set(
          key,
          d.compare
            ? `Wi-Fi ${values[0]} / ${backupName()} ${values[1]}`
            : `TCP ${values[0]}`,
        );
      });
    if (d.rebind !== undefined)
      return act(async () => {
        const message = await call("RebindTunnel");
        toast(message);
        panel = await call("TunnelPanel");
        pings.clear();
      });
    if (d.netcheck !== undefined)
      return act(async () => {
        diag = await call("TunnelDiagnostics");
        if (!Object.keys(diag || {}).length)
          throw Error("未取得 netcheck 结果，请确认客户端正在运行。");
      });
  };
  function events() {
    const shown = list.filter((v) => filter === "all" || v.Kind === filter);
    const opened = new Set(
      all("#eventStream details[open]").map((x) => x.dataset.event),
    );
    $("eventStream").innerHTML =
      `<div class="heading"><h2>近 90 天</h2><small>${shown.length} 条事件 · 重复异常已合并</small></div>` +
      (shown
        .slice(0, limit)
        .map((x, i) => {
          const key = x.At + "-" + x.Kind,
            span = x.End - x.At;
          return `<details data-event="${key}" class="eventItem" data-type="${x.Kind}" ${opened.has(key) ? "open" : ""}><summary><small>${when(x.At, true)}</small><b>${esc(x.Title)}</b><span>${esc(x.Route)}</span></summary><div><p>${esc(x.Detail)}</p>${span ? `<small>采样至 ${when(x.End, true)} · ${x.Rounds} 轮 · ${Math.floor(span / 60)} 分钟</small>` : ""}${(x.Fault || x.Kind === "switch") && x.At > Date.now() / 1000 - 604800 ? `<button class="text" data-replay="${x.At}">查看故障复盘 →</button>` : ""}</div></details>`;
        })
        .join("") || '<div class="emptyrow">没有符合条件的事件</div>') +
      (shown.length > limit
        ? '<button class="text" data-more-events>显示更多</button>'
        : "");
  }
  $("eventFilters").onclick = (e) => {
    if (!e.target.dataset.kind) return;
    filter = e.target.dataset.kind;
    limit = 20;
    all("#eventFilters button").forEach((b) =>
      b.classList.toggle("selected", b === e.target),
    );
    events();
  };
  $("eventStream").onclick = (e) => {
    if (e.target.dataset.replay)
      healthCenter.replay(Number(e.target.dataset.replay));
    if (e.target.dataset.moreEvents !== undefined) {
      limit += 20;
      events();
    }
  };
  $("replayEvents").onclick = () => healthCenter.replay();
  document.addEventListener("visibilitychange", () =>
    $("tunnel").classList.toggle("sleeping", document.hidden),
  );
  async function sync() {
    if (!$("tunnel").hidden) {
      if (
        (panel?.At < Date.now() / 1000 - 60 || panel?.At < state.Verify?.At) &&
        !pending
      )
        load();
      else draw();
    }
    if ($("log").hidden) return;
    const id = ++rev;
    try {
      const next = await call("Events");
      if (id === rev) {
        list = next || [];
        events();
      }
    } catch (err) {
      toast(String(err));
    }
  }
  return { refresh: sync, load };
})();
