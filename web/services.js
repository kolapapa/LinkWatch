const serviceView = (() => {
  const presets = {
    "github.com": "GitHub",
    "openai.com": "OpenAI",
    "claude.ai": "Claude",
    "www.google.com": "Google",
  };
  let report,
    revision = 0,
    draft = [],
    pending = false;
  const pathName = () =>
    ({ system: "系统代理", http: "HTTP 代理", socks5: "SOCKS5 代理" })[
      report.Proxy.Mode
    ] || "Wi-Fi";
  const hosts = () => (report?.Rows || []).map((r) => r.Host);
  const ok = (s) => ["正常", "重定向"].includes(s.Status);
  function line(label, s) {
    const tone = ok(s)
      ? "good"
      : !s.At || s.Status === "未连接"
        ? "none"
        : ["访问受限", "需浏览器验证"].includes(s.Status)
          ? "limited"
          : "bad";
    const challenge = s.Status === "需浏览器验证";
    return `<div class="svcLine" data-tone="${tone}"><small>${label}</small><strong>${s.MS || "—"}${s.MS ? "<small> ms</small>" : ""}</strong><span>${esc(s.Status || (label !== "备用线路" ? "待检测" : "本轮未测"))}${s.Code ? " · " + s.Code : ""}</span>${challenge ? '<small class="svcChallenge">已收到 Cloudflare 响应。检测不会执行网页验证或使用浏览器登录状态。</small>' : ""}</div>`;
  }
  function card(r) {
    const a = r.Primary,
      b = r.Backup,
      diff = Math.abs(a.MS - b.MS);
    let note = "";
    if (report.Compared && ok(a) && ok(b) && a.MS && b.MS)
      note = diff
        ? `${a.MS < b.MS ? "Wi-Fi" : "备用"} 快 ${diff} ms`
        : "耗时相同";
    else if (report.Compared) note = "无法比较耗时";
    const history = r.Trend || [];
    return `<article class="panel svcCard"><div class="heading"><b>${esc(presets[r.Host] || r.Host)}</b><div class="space"></div><small>${note}</small></div><small>${esc(r.Host)}</small><div class="svcLines">${line(pathName(), a)}${report.Proxy.Mode ? "" : line("备用线路", b)}</div><div class="svcBars" aria-label="最近 ${history.length} 轮 ${pathName()}">${Array.from({ length: 24 }, (_, i) => `<i data-tone="${history[i - 24 + history.length] || "none"}"></i>`).join("")}</div></article>`;
  }
  function paint() {
    const list = report.Rows || [],
      at = list[0]?.Primary.At;
    const proxy = !!report.Proxy.Mode;
    $("svcBoth").hidden = proxy;
    $("svcSingle").textContent = proxy ? "检测代理" : "检测 Wi-Fi";
    const { Mode, Host, Port } = report.Proxy;
    const route = !proxy
      ? "网卡直连 · 未使用代理"
      : Mode === "system"
        ? "系统代理 · 按域名匹配"
        : `自定义 ${pathName()} · ${Host.includes(":") ? `[${Host}]` : Host}:${Port}`;
    $("svcRoute").innerHTML =
      `<small>当前配置</small><b>${esc(route)}</b><small>${proxy ? "仅在 Wi-Fi 为默认出口时检测，代理不可用时不直连" : "双线对比会使用少量备用流量"}</small>`;
    const challenges = list.filter(
      (r) => r.Primary.Status === "需浏览器验证",
    ).length;
    $("svcSchedule").textContent = report.Enabled
      ? state.Config.Monitor
        ? report.Paused
          ? "网络保护中 · 已暂停"
          : `约 5 分钟 · ${pathName()}`
        : "随监测暂停"
      : "定时检测已关闭";
    $("svcAuto").setAttribute("aria-checked", report.Enabled);
    for (const id of ["svcAuto", "svcBoth", "svcSingle"])
      $(id).disabled =
        pending || report.Busy || !list.length || !$("svcEditor").hidden;
    $("svcEdit").disabled = pending || report.Busy;
    $("svcResults").hidden = !$("svcEditor").hidden && !list.length;
    $("svcResults").innerHTML = list.length
      ? `<div class="heading svcSummary"><b>${report.Busy ? "正在检测…" : at ? `${list.filter((r) => ok(r.Primary)).length}/${list.length} 正常或重定向${challenges ? ` · ${challenges} 需浏览器验证` : ""}` : "等待首次检测"}</b><div class="space"></div><small>${at ? when(at, true) : ""}</small></div><div class="svcGrid">${list.map(card).join("")}</div>`
      : `<div class="healthBlank">尚未添加服务。选择「服务与代理」添加要检测的域名。</div>`;
  }
  async function refresh() {
    if ($("services").hidden) return;
    const id = ++revision;
    try {
      const data = await call("Services");
      if (id !== revision) return;
      report = data;
      paint();
      if (!report.Rows?.length && $("svcEditor").hidden) edit(true);
    } catch (e) {
      toast(String(e));
    }
  }
  function choices() {
    $("svcChoices").innerHTML = [
      ...new Set([...Object.keys(presets), ...hosts(), ...draft]),
    ]
      .map(
        (h) =>
          `<button class="outline" data-host="${esc(h)}" aria-pressed="${draft.includes(h)}">${draft.includes(h) ? "✓ " : "＋ "}${esc(presets[h] || h)}${presets[h] ? ` <small>${esc(h)}</small>` : ""}</button>`,
      )
      .join("");
  }
  function proxyFields() {
    const mode = $("svcMode").value;
    $("svcEndpoint").hidden = mode !== "custom";
    $("svcHint").textContent = mode
      ? "仅用于服务监控，域名会交给代理。未匹配代理时不直连。更换访问方式将重置趋势。"
      : "绕过系统代理，可分别验证 Wi-Fi 和备用线路。更换访问方式将重置趋势。";
  }
  $("svcMode").onchange = proxyFields;
  function edit(open) {
    $("svcEditor").hidden = !open;
    $("svcEdit").setAttribute("aria-expanded", open);
    draft = hosts();
    const p = report.Proxy;
    $("svcMode").value = p.Host ? "custom" : p.Mode;
    $("svcProtocol").value = p.Host ? p.Mode : "http";
    $("svcAddress").value = p.Host || "127.0.0.1";
    $("svcPort").value = p.Port || 7890;
    proxyFields();
    $("svcHost").value = "";
    $("svcError").textContent = "";
    choices();
    paint();
  }
  $("svcEdit").onclick = () => {
    if (report) edit($("svcEditor").hidden);
  };
  $("svcCancel").onclick = () => edit(false);
  $("svcChoices").onclick = (e) => {
    const h = e.target.closest("[data-host]")?.dataset.host;
    if (!h) return;
    draft = draft.includes(h) ? draft.filter((x) => x !== h) : [...draft, h];
    choices();
  };
  function add() {
    let h = $("svcHost").value.trim().toLowerCase();
    if (!h) return true;
    if (
      h.length > 253 ||
      !/^([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*$/.test(h) ||
      h.endsWith(".local")
    ) {
      $("svcError").textContent = "请填公网域名，不含协议、端口或路径";
      return false;
    }
    if (!draft.includes(h)) draft.push(h);
    $("svcHost").value = "";
    $("svcError").textContent = "";
    choices();
    return true;
  }
  $("svcForm").onsubmit = (e) => {
    e.preventDefault();
    add();
  };
  async function act(method, arg) {
    if (pending) return;
    pending = true;
    paint();
    try {
      await call(method, arg);
      if (method === "SaveServices") edit(false);
    } catch (e) {
      if ($("svcEditor").hidden) toast(String(e));
      else $("svcError").textContent = String(e);
    } finally {
      pending = false;
      await refresh();
    }
  }
  $("svcSave").onclick = () => {
    const mode = $("svcMode").value;
    const Proxy =
      mode === "custom"
        ? {
            Mode: $("svcProtocol").value,
            Host: $("svcAddress").value.trim(),
            Port: Number($("svcPort").value),
          }
        : { Mode: mode };
    if (
      mode === "custom" &&
      (!Proxy.Host ||
        !Number.isInteger(Proxy.Port) ||
        Proxy.Port < 1 ||
        Proxy.Port > 65535)
    ) {
      $("svcError").textContent = "请填写代理地址和 1–65535 之间的端口";
      return;
    }
    if (add())
      act("SaveServices", {
        Proxy,
        Hosts: draft,
        Enabled: !!draft.length && report.Enabled,
      });
  };
  $("svcAuto").onclick = () =>
    act("SaveServices", {
      Hosts: hosts(),
      Proxy: report.Proxy,
      Enabled: !report.Enabled,
    });
  $("svcSingle").onclick = () => act("CheckServices", false);
  $("svcBoth").onclick = () => act("CheckServices", true);
  return { refresh };
})();
