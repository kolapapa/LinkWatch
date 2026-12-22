const $ = (id) => document.getElementById(id),
  all = (q) => [...document.querySelectorAll(q)],
  esc = (s) =>
    String(s ?? "").replace(
      /[&<>"']/g,
      (c) =>
        ({
          "&": "&amp;",
          "<": "&lt;",
          ">": "&gt;",
          '"': "&quot;",
          "'": "&#39;",
        })[c],
    );
const icons = {
  gauge: "M3 18a10 10 0 1 1 18 0H3Z M12 14l5-6 M6 12h1 M12 6v1",
  hold: "M7 5v14M17 5v14",
  back: "M3 10l5-5M3 10l5 5M3 10h12a5 5 0 0 1 0 10H9",
  flow: "M3 3h7v6H3z M14 15h7v6h-7z M10 6h7v9 M7 9v9h7",
  home: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  history: "M3 12a9 9 0 1 0 2-6L3 8M3 3v5h5 M12 7v5l4 2",
  settings:
    "M3 6h4m4 0h10M3 18h10m4 0h4M3 12h13m4 0h1 M7 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0 M16 12a2 2 0 1 0 4 0 2 2 0 1 0-4 0 M13 18a2 2 0 1 0 4 0 2 2 0 1 0-4 0",
  globe: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M3 12h18M12 3q-8 9 0 18 8-9 0-18",
  pulse: "M2 12h5l3-8 4 16 3-8h5",
  wifi: "M2 8a16 16 0 0 1 20 0M5.5 12a10.5 10.5 0 0 1 13 0M9 16a5 5 0 0 1 6 0M12 20h.01",
  usb: "M5 20v-3m5 3v-7m5 7V9m5 11V4",
};
const icon = (k) =>
  `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linejoin="round" stroke-linecap="round"><path d="${icons[k]}"/></svg>`;
all("[data-icon]").forEach((x) => (x.innerHTML = icon(x.dataset.icon)));
const call = (method, ...args) => window.mygo.call("Desk." + method, ...args);
// 3D device pictures. "mac" and "backup" follow this Mac's model and the
// backup line's chosen or guessed icon; any other name is a device id.
IsoDevices.install();
const iconKinds = ["f50pro", "f50", "u60pro", "v50", "phone", "dongle", "cpe"];
const devKind = (who) =>
  who === "mac"
    ? state?.Mac || "mini"
    : who === "backup"
      ? state?.Net?.Kind || "f50pro"
      : who;
const device = (who, cls = "dev") =>
  `<svg class="${cls}" data-dev="${who}" aria-hidden="true"><use href="#dev-${devKind(who)}" width="100%" height="100%"/></svg>`;
function refreshDevices() {
  all("svg[data-dev] use").forEach((u) =>
    u.setAttribute("href", "#dev-" + devKind(u.parentNode.dataset.dev)),
  );
}
// Icon choices for the backup line; the first button returns to the guess.
function iconPicker() {
  const n = state.Net,
    name = n.USB.Name,
    pick = state.Config.Icons?.[name] || "",
    guess = n.Guess || "f50pro";
  return `<div class="picker" role="group" aria-label="备用线路设备图标">${[
    "",
    ...iconKinds,
  ]
    .map(
      (k) =>
        `<button data-icon-kind="${k}" class="${k === pick ? "on" : ""}" aria-pressed="${k === pick}" title="${esc(k ? IsoDevices.label(k) : "自动识别：" + IsoDevices.label(guess))}" ${name ? "" : "disabled"}><svg aria-hidden="true"><use href="#dev-${k || guess}" width="100%" height="100%"/></svg>${k ? "" : "<i>A</i>"}</button>`,
    )
    .join("")}</div>`;
}
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-icon-kind]");
  if (b && !b.disabled && state?.Net?.USB?.Name)
    run("SetIcon", state.Net.USB.Name, b.dataset.iconKind);
});
const labels = {
  ok: "可用",
  partial: "部分可达",
  down: "故障",
  unknown: "待确认",
  absent: "未连接",
  empty: "暂无样本",
};
// The backup line is whatever service was picked or detected; old history
// recorded takeovers under the F50 Pro name.
const backupName = () =>
    state?.Net?.Label || state?.Net?.USB?.Name || "备用线路",
  alias = (name) => state?.Config?.Aliases?.[name] || name,
  takeover = (a) => a === "切至备用线路" || a === "切至 F50 Pro";
const when = (sec, date = false) => {
  if (!sec) return "—";
  const d = new Date(sec * 1000),
    pad = (n) => String(n).padStart(2, "0");
  return (
    (date ? `${pad(d.getMonth() + 1)}/${pad(d.getDate())} ` : "") +
    [d.getHours(), d.getMinutes(), d.getSeconds()].map(pad).join(":")
  );
};
const dot = (c) =>
  `<b class="dot ${labels[c?.State] ? c.State : "empty"}"></b>`;
let state,
  rows = [],
  period = 1,
  line = "WiFi",
  filter = "all",
  page = 0,
  update = 0,
  busy = false,
  toastTimer;
function toast(t) {
  $("toast").textContent = t;
  $("toast").hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => ($("toast").hidden = true), 4800);
}
function details(c) {
  return (
    (c?.Results || [])
      .map((x) => {
        const protocol = x.Protocol || "HTTPS";
        const status =
          x.Problem || `${x.Code ? "HTTP " + x.Code + " / " : ""}${x.MS} ms`;
        const extra =
          (protocol !== "DNS" && x.DNS ? ` · DNS ${x.DNS} ms` : "") +
          (x.Resolver > 1 ? ` · 已试 ${x.Resolver} 个解析器` : "") +
          (x.AddressTry > 1 ? " · 已试第二地址" : "") +
          (x.TLSProof ? " · TLS 复核通过" : "");
        const legacy = !x.Protocol
          ? x.Ping
            ? " · Ping " + x.Ping + " ms"
            : c.Diagnostics
              ? " · Ping 未响应"
              : ""
          : "";
        return `<p><b>${esc(protocol)} · ${esc(x.Site)}</b>${x.Aux ? "（仅诊断）" : ""} · ${esc(status + extra + legacy)}</p>`;
      })
      .join("") + (c?.Diagnostics ? `<p>${esc(c.Diagnostics)}</p>` : "")
  );
}
function panel(k, name) {
  const l = state.Net[k],
    c = state[k],
    active = !!l.Device && l.Device === state.Net.Default,
    lat = latency(c),
    open = $("d" + k)?.open;
  const detail = probeDetails(c);
  const stale =
    c.At &&
    c.State !== "absent" &&
    (!state.Config.Monitor ||
      Date.now() / 1000 - c.At > Math.max(120, state.Config.Interval + 30));
  return `<article class="panel ${active ? "active" : ""}"><div class="heading">${device(k === "WiFi" ? "router" : "backup")}<h2 title="${esc(name)}">${esc(name)}</h2><span class="dev" title="${esc(l.Name ? "macOS 服务：" + l.Name : "")}">${esc(l.Device)}</span><div class="space"></div><span class="badge">${active ? "默认出口" : k === "USB" ? "备用" : "首选"}</span></div>
<div class="signal">${dot(c)}${stale ? "上次 · " : ""}${labels[c.State] || (l.IP ? "已连接" : "未连接")}<small>${lat ? lat + " ms · 主检测均值" : !c.State && l.IP ? "尚未探测" : ""}</small></div><small>${l.IP ? `网关 ${esc(l.Gateway || "—")} · DNS ${esc(l.DNS || "—")}` : k === "USB" ? (l.Name ? "等待该网络服务获得 IPv4 地址" : "未找到可用的备用线路，可在偏好设置中指定") : "等待 Wi-Fi 分配 IPv4 地址"}</small>
${detail ? `<details id="d${k}" ${open ? "open" : ""}><summary>${when(c.At, true)} · 探测详情</summary>${detail}</details>` : `<p>${l.IP ? "点击「立即诊断」检测网络" : "未发送探测请求"}</p>`}</article>`;
}
function trend() {
  const now = Math.floor(Date.now() / 1000),
    begin = now - period * 3600,
    samples = rows.filter(
      (r) => r.At > begin && r[line].State && r.Kind === "巡检",
    ),
    valid = samples.filter((r) => r[line].State !== "unknown"),
    good = valid.filter((r) => r[line].State === "ok");
  const median = medianLatency(samples, line);
  const count = rows.filter((r) => r.At > begin && takeover(r.Action)).length;
  const metrics = [
    [
      valid.length ? ((100 * good.length) / valid.length).toFixed(1) : "—",
      "%",
      "可用样本占比",
    ],
    [median ?? "—", "ms", "主检测中位耗时"],
    [samples.length, "次", "定时巡检"],
    [count, "次", "自动接管"],
  ];
  $("metrics").innerHTML = metrics
    .map(
      ([v, u, n]) =>
        `<div><strong>${v}<em>${u}</em></strong><small>${n}</small></div>`,
    )
    .join("");
  const buckets = Array.from({ length: 60 }, () => []),
    step = period * 60;
  for (const r of samples)
    buckets[Math.min(59, Math.floor((r.At - begin) / step))].push(r);
  // With a 1-hour view each bucket is as wide as the check interval, so timer
  // jitter can leave one empty. A sample stays valid until its next check is due.
  let last = rows.find(
    (r) => r.At <= begin && r.Kind === "巡检" && r[line].State,
  );
  $("strip").innerHTML = buckets
    .map((b, i) => {
      const start = begin + i * step;
      let held = false;
      if (b.length) last = b[0];
      else if (last && last.At + (last.Interval || 60) + 20 >= start) {
        b = [last];
        held = true;
      }
      const worst =
        ["down", "absent", "unknown", "partial", "ok"].find((k) =>
          b.some((x) => x[line].State === k),
        ) || "empty";
      const note = held
        ? `沿用 ${when(last.At)} 的巡检 · ${labels[worst]}`
        : `${b.length} 次 · ${labels[worst]}（最差状态）`;
      return `<b class="${worst}" title="${when(start, true)} 起 · ${note}"></b>`;
    })
    .join("");
  $("from").textContent = when(begin, period >= 24).slice(0, -3);
}
function compact(r) {
  return `<div class="logrow"><small>${when(r.At)}</small><span>${dot(r.WiFi)}　${esc(r.Action || r.Kind)} · ${esc(r.Note)}</span><small>${esc(r.Route)}</small></div>`;
}
function checkCell(c) {
  const lag = latency(c);
  return c.State ? dot(c) + (lag ? lag + " ms" : labels[c.State] || "—") : "—";
}
function sessions() {
  const result = [];
  for (const r of rows) {
    if (r.Kind !== "巡检") continue;
    const last = result.at(-1);
    if (
      !last ||
      last.Route !== r.Route ||
      last.WiFi.State !== r.WiFi.State ||
      last.start - r.At > (r.Interval || 60) + 35
    ) {
      result.push({ ...r, start: r.At, n: 1 });
    } else {
      last.start = r.At;
      last.n++;
    }
  }
  return result;
}
function history() {
  const grouped = filter === "sessions";
  $("sessionNote").hidden = !grouped;
  $("columnNames").hidden = grouped;
  let selected = grouped
    ? sessions()
    : rows.filter((r, i) => {
        switch (filter) {
          case "bad":
            return (
              [r.WiFi, r.USB].some((c) =>
                ["partial", "down", "unknown"].includes(c.State),
              ) || r.WiFi.State === "absent"
            );
          case "event":
            return !!r.Action;
          case "route":
            return (
              (i + 1 < rows.length &&
                r.Route !== rows[i + 1].Route &&
                r.Route &&
                rows[i + 1].Route) ||
              takeover(r.Action) ||
              r.Action === "恢复原顺序"
            );
          default:
            return true;
        }
      });
  const size = 25,
    pages = Math.max(1, Math.ceil(selected.length / size));
  page = Math.min(page, pages - 1);
  $("total").textContent =
    selected.length + (grouped ? " 个时段" : " 条 · 点击记录查看诊断");
  $("page").textContent = `${page + 1} / ${pages}`;
  $("prev").disabled = !page;
  $("next").disabled = page + 1 >= pages;
  const opened = new Set(all(".entry[open]").map((x) => x.dataset.id));
  $("entries").innerHTML =
    selected
      .slice(page * size, (page + 1) * size)
      .map((r) => {
        if (grouped) {
          const mins = Math.floor((r.At - r.start) / 60);
          return `<div class="logrow" style="grid-template-columns:1.65fr 1fr auto"><span>${when(r.start, true)} → ${when(r.At, true)}</span><span>${dot(r.WiFi)}　${esc(r.Route)} · Wi-Fi ${labels[r.WiFi.State]}</span><small>${r.n === 1 ? "单次采样" : mins < 1 ? "不足 1 分钟" : mins + " 分钟"} · ${r.n} 次</small></div>`;
        }
        const key = r.At + r.Kind;
        return `<details class="entry" data-id="${esc(key)}" ${opened.has(key) ? "open" : ""}><summary class="line"><span>${when(r.At, true)}</span><span>${esc(r.Route || "—")}</span><span>${checkCell(r.WiFi)}</span><span>${checkCell(r.USB)}</span><span>${esc(r.Action || r.Kind)} · ${esc(r.Note)}</span></summary><div class="detail"><strong>${esc(r.Kind)} · ${esc(r.Note)}</strong>${[
          "WiFi",
          "USB",
        ]
          .filter((k) => r[k].State)
          .map(
            (k) =>
              `<strong>${k === "WiFi" ? "Wi-Fi" : "备用线路"} · ${labels[r[k].State] || "—"}</strong>${probeDetails(r[k],r)}`,
          )
          .join("")}</div></details>`;
      })
      .join("") || '<div class="emptyrow">这段时间没有符合条件的记录</div>';
}
function tick() {
  if (!state) return;
  overview.tick();
  const left = state.Next - Math.floor(Date.now() / 1000);
  $("countdown").textContent = state.Busy
    ? "正在检测…"
    : !state.Config.Monitor
      ? "仅手动诊断"
      : left > 0
        ? `${left} 秒后巡检`
        : "等待下次巡检";
}
$("muteReminder").onclick = async () => {
  try { await call("MuteReminder"); await refresh(); } catch (err) { toast(String(err)); }
};
function renderAssurance(s) {
  const r = s.Verify, t = r.Tunnel, now = Math.floor(Date.now() / 1000);
  $("assurance").hidden = !s.Config.Monitor || !(s.Owned || s.Config.TunnelWatch || r.Web || r.Busy);
  $("assurance").dataset.warn = String(r.WebFailed || t.Degraded || s.Owned);
  $("verifyTitle").textContent = s.Owned && s.BackupSince
    ? `${s.Route} · 已接管 ${Math.max(0, Math.floor((now-s.BackupSince)/60))} 分钟`
    : `${s.Route} · 连接复查`;
  $("verifyTime").textContent = r.Busy ? "正在复查…" : r.At ? when(r.At, true) : "等待检测";
  const web = $("verifyWeb");
  web.textContent = r.Web;
  web.hidden = !r.Web;
  const ratio = /^HTTPS (\d+)\/(\d+)$/.exec(r.Web);
  web.dataset.level = r.WebFailed ? "bad" : ratio && ratio[1] !== ratio[2] ? "partial" : "ok";
  $("muteReminder").hidden = !s.Owned || !s.Config.Notify;
  $("muteReminder").disabled = s.MutedUntil > now;
  $("muteReminder").textContent = s.MutedUntil > now ? "提醒已静默" : "静默 1 小时";
  $("tunnelStatus").innerHTML = s.Config.TunnelWatch
    ? `<b>Tailscale</b><span>${esc(t.State || "等待检测")}</span>${t.Relays ? `<small>DERP ${esc(t.Relays)}</small>` : ""}${r.Repair ? `<small>${esc(r.Repair)}</small>` : ""}` : "";
  $("peerResults").innerHTML = s.Config.TunnelWatch ? (t.Peers || []).map(p => {
    const [path, time] = p.Path.split(" · ");
    const ms = time?.match(/^([\d.]+)ms$/);
    const band = ms ? latencyBand(Math.round(Number(ms[1]))) : "";
    return `<div class="verifyPeer ${p.OK ? "" : "failed"}"><b title="${esc(p.Name)}">${esc(p.Name)}</b><small>${esc(path)}</small>${time ? `<strong class="pingTime ${band}">${esc(ms ? ms[1]+" ms" : time)}</strong>` : ""}</div>`;
  }).join("") : "";
}
function render() {
  const s = state,
    c = s.Config;
  applyTheme(c.Theme);
  for (const button of all("[data-choice]")) {
    button.setAttribute("aria-pressed", Number(button.dataset.choice) === c.Theme);
    button.disabled = !!busy;
  }
  $("version").textContent = s.Version;
  $("currentVersion").textContent = s.Version;
  $("mode").textContent = !c.Monitor
    ? "已暂停"
    : s.Owned
      ? "备用接管中"
      : c.Auto
        ? s.Net.Guard
          ? "自动 · 保护中"
          : "自动切换"
        : "仅观察";
  tick();
  document.querySelector('nav [data-tab="tunnel"]').hidden = !!c.HideTunnel;
  if (!$('health').hidden && !$('services').hidden) $('check').hidden = true;
  $("updated").textContent = $("services").hidden || $("health").hidden
    ? s.Message + (s.Updated ? " · " + when(s.Updated, true) : "")
    : "HTTPS 响应耗时 · 包含 DNS 解析与 TLS 握手";
  // Scheduled rounds run in the background; only a manual check owns the button.
  const diagnosing = busy === "Check" || (s.Busy && s.Manual);
  $("check").disabled = diagnosing;
  $("check").lastElementChild.textContent = diagnosing ? "检测中…" : $("health").hidden ? "立即诊断" : "一键体检";
  $("installNotice").hidden = !s.NeedsInstall;
  renderAssurance(s);
  $("warning").hidden = !(s.Warning || s.NoticeError);
  $("warning").textContent = s.Warning || s.NoticeError;
  const single = singleLine(s);
  $("guard").hidden = !showGuard(s);
  $("guard").textContent = "保护条件  ·  " + s.Net.Guard + "。不会主动接管。";
  $("links").classList.toggle("single", single);
  $("links").innerHTML = panel("WiFi", "Wi-Fi") + (single ? "" : panel("USB", backupName()));
  const usbTab = document.querySelector('[data-line="USB"]');
  usbTab.parentElement.hidden = single;
  if (single && line === "USB") document.querySelector('[data-line="WiFi"]').click();
  $("trayMode").value = String(c.TrayMode || 0);
  overview.render(single);
  cockpit.render();
  all(".backupName").forEach((x) => (x.textContent = backupName()));
  if (!$("prefs").hidden) {
    backupChoices();
    $("iconChoice").innerHTML = iconPicker();
  }
  refreshDevices();
  window.policyEditor?.sync();
  $("environment").textContent =
    `最近检查：${s.Route || "未知"}（${s.Net.Default || "无默认接口"}）${s.Net.VPN ? " · " + s.Net.VPN + " 已连接" : ""}${s.Net.LocalProxy ? " · 本机代理已启用" : ""}。${s.Net.Guard || (s.Net.Default ? "抽查的公网路由与默认出口一致。" : "")}`;
  all("[data-setting]").forEach((b) => {
    const k = b.dataset.setting;
    const on =
      k === "login"
        ? s.Login
        : k === "auto"
          ? s.Owned || c.Auto
          : c[k[0].toUpperCase() + k.slice(1)];
    b.setAttribute("aria-checked", String(on));
    const locked = s.Preview && ["auto", "login", "autoUpdate", "tunnelRepair"].includes(k);
    if (locked) b.title = "Preview 仅用于监测和模拟";
    b.disabled =
      locked || busy || (s.Owned && ["allowSplitVPN", "allowLocalProxy"].includes(k));
  });
  $("recent").innerHTML =
    rows.filter(r => r.Action || r.Kind === "手动").slice(0, 4).map(compact).join("") ||
    '<div class="emptyrow">近期没有切换或异常事件</div>';
  trend();
  history();
}
async function refresh() {
  const id = ++update;
  try {
    const s = await call("State");
    if (id !== update) return;
    state = s;
    render();
    updateStatus();
    if (!s.Busy) {
      const since = s.Count >= rows.length ? rows[0]?.At || 0 : 0;
      const data = await call("History", since);
      if (id !== update) return;
      const cutoff = Date.now() / 1000 - 604800;
      rows = (data || [])
        .reverse()
        .concat(rows.filter((r) => r.At < since && r.At >= cutoff));
      render();
      healthCenter.refresh();
      networkView.refresh();
    }
  } catch (err) {
    toast(String(err));
  }
}
async function run(method, ...args) {
  if (busy) return;
  busy = method;
  try {
    if (state) render();
    await call(method, ...args);
  } catch (err) {
    toast(String(err));
  } finally {
    busy = false;
    await refresh();
  }
}
all("[data-tab]").forEach(
  (b) =>
    (b.onclick = () => {
      const t = b.dataset.tab;
      if(t !== "health") insights.pause();
      all("main section").forEach((s) => (s.hidden = s.id !== t));
      all("nav button").forEach((s) =>
        s.classList.toggle("selected", s.dataset.tab === t),
      );
      $("pageTitle").textContent =
        document.querySelector("nav .selected").textContent;
      document.querySelector("main").scrollTop = 0;
      $("ruleTools").hidden = t !== "settings";
      $("check").hidden = t === "settings" || t === "tunnel";
      if (t === "health" && healthCenter.replaying()) healthCenter.show("exam");
      if (t === "tunnel") networkView.load();
      if (t === "log") networkView.refresh();
      if (state) render();
      if (t === "health") healthCenter.refresh();
    }),
);
let choicesAt = 0;
// Reads the service list at most every 10 s while preferences are open.
async function backupChoices(force = false) {
  if (!force && Date.now() - choicesAt < 10000) return;
  choicesAt = Date.now();
  try {
    const list = (await call("Backups")) || [];
    const pin = state.Config.Backup || "",
      found = state.Net.USB.Name;
    const items = [
      ["", `自动识别${!pin && found ? "（当前：" + alias(found) + "）" : ""}`],
    ];
    for (const l of list)
      items.push([
        l.Name,
        `${alias(l.Name)}${alias(l.Name) !== l.Name ? "（" + l.Name + "）" : ""} · ${l.Device}${l.IP ? " · " + l.IP : " · 未连接"}`,
      ]);
    if (pin && !list.some((l) => l.Name === pin))
      items.push([pin, `${alias(pin)} · 已不存在`]);
    $("backup").innerHTML = items
      .map(([v, t]) => `<option value="${esc(v)}">${esc(t)}</option>`)
      .join("");
    $("backup").value = pin;
    $("backup").disabled = state.Owned;
    showAlias();
  } catch (err) {
    toast(String(err));
  }
}
// The alias field always edits the backup line currently in use.
function showAlias() {
  const name = state.Net.USB.Name || "";
  $("aliasTarget").textContent = name || "未找到备用线路";
  $("alias").disabled = !name;
  if (document.activeElement !== $("alias"))
    $("alias").value = state.Config.Aliases?.[name] || "";
}
$("alias").onchange = async (e) => {
  const name = state.Net.USB.Name;
  if (!name) return;
  await run("SetAlias", name, e.target.value);
  showAlias();
  backupChoices(true);
};
$("alias").onkeydown = (e) => {
  if (e.key === "Enter") e.target.blur();
  if (e.key === "Escape") {
    e.target.value = state.Config.Aliases?.[state.Net.USB.Name] || "";
    e.target.blur();
  }
};
$("backup").onchange = async (e) => {
  await run("SetBackup", e.target.value);
  backupChoices(true);
};
all("[data-setting]").forEach(
  (b) =>
    (b.onclick = () =>
      run(
        "Change",
        b.dataset.setting,
        b.getAttribute("aria-checked") === "true" ? 0 : 1,
      )),
);
for (const key of ["period", "filter", "line"])
  all(`[data-${key}]`).forEach(
    (b) =>
      (b.onclick = () => {
        all(`[data-${key}]`).forEach((v) =>
          v.classList.toggle("selected", v === b),
        );
        if (key === "line") {
          line = b.dataset.line;
          trend();
        } else if (key === "period") {
          period = Number(b.dataset.period);
          trend();
        } else {
          filter = b.dataset.filter;
          page = 0;
          history();
        }
      }),
  );
$("prev").onclick = () => {
  page--;
  history();
};
$("next").onclick = () => {
  page++;
  history();
};
for (const button of all("[data-choice]")) {
  button.onclick = () => run("Change", "theme", Number(button.dataset.choice));
}
$("trayMode").onchange = (e) => run("Change", "trayMode", Number(e.target.value));
$("check").onclick = () => {
  if (!$("health").hidden) healthCenter.show("exam");
  run("Check");
};
$("export").onclick = () => run("Export");
$("clear").onclick = () => run("Clear");

function renderUpdate(u) {
  const button = $("updateAction");
  const bar = $("updateProgress");
  const transfer = u.Phase === "busy" && u.Total > 0;
  bar.hidden = !transfer;
  let message = u.Message;
  let action = { ready: "重启并安装", available: "下载更新", busy: "检查中…" }[u.Phase];
  if (transfer) {
    bar.max = u.Total;
    bar.value = u.Downloaded;
    const mb = (bytes) => (bytes / 1e6).toFixed(2);
    message += ` · ${mb(bar.value)} / ${mb(bar.max)} MB`;
    action = `${Math.floor((bar.value * 100) / bar.max)}%`;
  } else if (u.Phase === "busy" && u.Version) {
    action = "连接中…";
  }
  $("updateMessage").textContent = message;
  button.textContent = action || "检查更新";
  button.disabled = ["disabled", "busy"].includes(u.Phase) || state?.Owned;
  document.querySelector('[data-setting="autoUpdate"]').disabled =
    u.Phase === "disabled";
}
let updateRequest = 0;
async function updateStatus() {
  const id = ++updateRequest;
  try {
    const u = await window.mygo.call("Updates.Status");
    if (id === updateRequest) renderUpdate(u);
  } catch (err) {
    toast(String(err));
  }
}
$("updateAction").onclick = async () => {
  $("updateAction").disabled = true;
  try {
    await window.mygo.call("Updates.Action");
  } catch (err) {
    toast(String(err));
  } finally {
    updateStatus();
  }
};
window.mygo.on("navigate", (page) => {
  const tab = page === "updates" ? "prefs" : page;
  document.querySelector(`nav [data-tab="${tab}"]`)?.click();
  if (page === "updates") $("updates").scrollIntoView({ block: "center" });
  refresh();
});
window.mygo.on("changed", (reason) => {
  if (document.hidden) return;
  if (reason === "update" || reason === "download") updateStatus();
  else refresh();
});
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) refresh();
});
window.addEventListener("DOMContentLoaded", () => {
  window.addEventListener("focus", refresh);
  setInterval(tick, 1000);
  refresh();
});
