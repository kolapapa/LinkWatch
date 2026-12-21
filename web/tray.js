const paths = {
  pulse: "M2 13h5l3-8 4 15 3-9h5",
  down: "M12 3v17m-7-7 7 7 7-7",
  up: "M12 21V4m-7 7 7-7 7 7",
  next: "M9.5 5l7 7-7 7",
  home: "M3 4h18v16H3zM3 9h18M9 9v11",
  clock: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M12 7v5l3 2",
  swap: "M3 7h17l-4-4M21 17H4l4 4",
  history: "M3 11a9 9 0 1 1 2.5 7.5M3 5v6h6M12 7v5l3 2",
  route:
    "M6 8v8m0-8a2.7 2.7 0 1 1 0-5.4A2.7 2.7 0 1 1 6 8Zm0 8a2.7 2.7 0 1 0 0 5.4A2.7 2.7 0 1 0 6 16ZM6 12h7q5 0 5-4m0 0a2.7 2.7 0 1 1 0-5.4A2.7 2.7 0 1 1 18 8Z",
  gear: "M9.5 3 10 1.8h4L14.5 4l2 1.2 2.2-.5 2 3.4-1.6 1.7V13l1.6 1.9-2 3.5-2.3-.5-1.9 1.3L14 22h-4l-.5-2.8-2-1.3-2.2.5-2-3.5L5 13V10L3.3 8.1l2-3.4 2.3.5L9.5 4Z M15.5 12a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0",
  power: "M12 2v10M6 5a9 9 0 1 0 12 0",
};
const $ = (id) => document.getElementById(id);
const action = (key) => document.querySelector(`[data-act="${key}"]`);
const call = (method, ...args) => window.mygo.call(method, ...args);
const labels = {
  ok: "正常",
  partial: "部分可达",
  down: "异常",
  unknown: "待确认",
  absent: "未连接",
};
let state,
  active = "",
  revision = 0,
  pending = "",
  detail = "",
  liveRates = null;
IsoDevices.install();
for (const el of document.querySelectorAll("[data-icon]"))
  el.innerHTML = `<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="${paths[el.dataset.icon]}"/></svg>`;

function node(id, kind, w, h, name, role = "") {
  const el = $(id);
  if (el.dataset.kind !== kind) {
    el.innerHTML = `<svg class="art" width="${w}" height="${h}" aria-hidden="true"><use width="100%" height="100%"/></svg><span></span>`;
    el.querySelector("use").setAttribute("href", "#dev-" + kind);
    el.dataset.kind = kind;
  }
  el.title = name;
  el.lastElementChild.textContent = name;
  el.className = role;
}
function lineSummary(key) {
  const net = state.Net,
    check = state[key],
    link = net[key];
  const label = key === "WiFi" ? "Wi-Fi" : net.Label || link.Name || "备用线路";
  if (!link.IP) return `${label} 未连接`;
  const value = latency(check);
  return [
    label,
    link.Device,
    labels[check.State] || "尚未探测",
    value == null ? "" : value + " ms",
    check.At
      ? new Date(check.At * 1000).toLocaleTimeString("zh-CN", { hour12: false })
      : "",
  ]
    .filter(Boolean)
    .join(" · ");
}
function notice(message) {
  $("notice").hidden = !message;
  $("notice").textContent = message;
}
const wifiFork = $("wifiWire").getAttribute("d");
function render(s) {
  applyTheme(s.Config.Theme);
  const single = singleLine(s);
  $("usb").style.display = single ? "none" : "";
  $("wifi").style.top = single ? "51%" : "23.5%";
  $("wifiWire").setAttribute("d", single ? "M62 71H123M182 71H245" : wifiFork);
  const n = s.Net,
    c = s.Config;
  const usb = n.Label || n.USB.Name || "备用线路";
  active =
    ["WiFi", "USB"].find((k) => n.Default && n.Default === n[k].Device) || "";
  const vpn =
    /^(utun|ppp)/.test(n.Default) ||
    n.Guard.includes("公网路由与默认出口不一致");
  const route = vpn ? "" : active;
  const name = route === "USB" ? usb : route === "WiFi" ? "Wi-Fi" : s.Route;
  const current = s[route];
  const stale =
    !current?.At ||
    Date.now() / 1000 - current.At > (s.Last.Delay || c.Interval) + 65;
  const bad = ["absent", "down"].includes(current?.State);
  const status = !c.Monitor
    ? "监测已暂停"
    : vpn
      ? "VPN 保护"
      : !route
        ? name || "读取中"
        : stale
          ? `${name} 待确认`
          : s.Owned && route === "USB" && current.State === "ok"
            ? `${name} 接管中`
            : `${name} ${labels[current.State] || "待确认"}`;
  $("version").textContent = s.Version;
  $("status").textContent = status;
  action("home").title = status;
  document
    .querySelector(".hero")
    .style.setProperty(
      "--route",
      !c.Monitor
        ? "var(--muted)"
        : vpn
          ? "var(--violet)"
          : bad
            ? "var(--red)"
            : stale
              ? "var(--muted)"
              : route === "USB" || current?.State !== "ok"
                ? "var(--gold)"
                : "var(--green)",
    );
  const role = (k) =>
    !n[k].IP || s[k].State === "down"
      ? "lost"
      : k === route
        ? "live"
        : "standby";
  node("mac", s.Mac || "mini", 63, 63, "我的 Mac");
  node("wifi", "router", 56, 52, "Wi-Fi", role("WiFi"));
  node("usb", n.Kind || "dongle", 60, 46, usb, role("USB"));
  node(
    "globe",
    "globe",
    59,
    63,
    vpn ? "VPN" : !n.Default ? "无出口" : "互联网",
  );
  const wire = vpn
    ? "otherWire"
    : route === "WiFi"
      ? "wifiWire"
      : route === "USB"
        ? "usbWire"
        : "";
  for (const id of ["wifiWire", "usbWire", "otherWire"]) {
    const selected =
      id === wire &&
      c.Monitor &&
      (vpn || (!bad && !stale && current.State === "ok"));
    $(id).setAttribute(
      "class",
      "wire " +
        (selected
          ? "on"
          : id === "otherWire"
            ? ""
            : role(id === "wifiWire" ? "WiFi" : "USB")),
    );
    const hidden = id === "otherWire" ? !vpn : single && id === "usbWire";
    $(id).style.display = hidden ? "none" : "";
  }
  $("flow").setAttribute(
    "d",
    wire && $(wire).classList.contains("on") ? $(wire).getAttribute("d") : "",
  );
  if (vpn) active = "";
  $("latency").textContent =
    c.Monitor && !stale ? (latency(current) ?? "—") : "—";
  paintRates();
  $("interval").textContent = c.Monitor
    ? `每 ${s.Last.Delay || c.Interval} 秒`
    : "已暂停";
  $("mode").textContent = s.Owned
    ? "等待 Wi-Fi 恢复"
    : !c.Auto
      ? "仅观察"
      : n.Guard
        ? "保护中"
        : "Wi-Fi 优先";
  action("monitor").setAttribute("aria-checked", String(c.Monitor));
  action("auto").setAttribute("aria-checked", String(s.Owned || c.Auto));
  action("check").disabled = pending === "check" || s.Manual;
  $("check").textContent = action("check").disabled ? "诊断中…" : "立即诊断";
  for (const key of ["monitor", "auto"]) action(key).disabled = !!pending;
  const tunnel = s.Verify.Tunnel;
  const summary = s.Config.TunnelWatch && tunnel.State ? `Tailscale ${tunnel.State} · ${tunnel.Relays || "—"}` : "";
  const alert = s.Warning || s.NoticeError || detail || (c.Monitor && showGuard(s) && n.Guard) || (s.Verify.WebFailed && "当前出口 HTTPS 复查失败");
  notice(alert || summary);
  const shortcut = !alert && !!summary && !s.Config.HideTunnel;
  $("notice").style.cursor = shortcut ? 'pointer' : '';
  $("notice").title = shortcut ? '打开 Tailscale' : '';
  if (shortcut) $("notice").dataset.act = 'tunnel'; else delete $("notice").dataset.act;
}
function latencyBand(ms) {
  if (ms > 500) return "severe";
  if (ms > 200) return "slow";
  if (ms > 100) return "elevated";
  return "normal";
}

const metrics = document.querySelector(".metrics");
$("spark").onpointerover = (event) => {
  if (event.target.dataset.tip)
    metrics.dataset.detail = event.target.dataset.tip;
};
$("spark").onpointerleave = () => delete metrics.dataset.detail;

function trend(rows, key, begin) {
  delete metrics.dataset.detail;
  const samples = rows.filter(
    (r) =>
      r.Kind === "巡检" &&
      r.At > begin &&
      r[key].State &&
      r[key].State !== "unknown",
  );
  const good = samples.filter((r) => r[key].State === "ok").length;
  const percent = samples.length
    ? +((good * 100) / samples.length).toFixed(1)
    : null;
  $("percent").textContent = percent == null ? "—" : `${percent}%`;
  $("percent").style.color =
    percent === null
      ? "var(--muted)"
      : percent < 95
        ? "var(--amber)"
        : "var(--green)";
  $("quality").textContent = key === "USB" ? "备用线路质量" : "Wi-Fi 质量";
  const baseline = medianLatency(samples, key);
  const reference = baseline == null ? "基准 —" : `基准 ${baseline} ms`;
  $("baseline").textContent = reference;
  $("spark").classList.toggle("withBaseline", baseline != null);
  document
    .querySelector(".quality")
    .setAttribute(
      "aria-label",
      `${$("quality").textContent}，${reference}（近 1 小时正常巡检中位数），每柱 2 分钟最高延迟，${good} / ${samples.length} 次正常，点击查看历史`,
    );
  const bars = Array.from({ length: 30 }, () => ({ peak: 0, state: "empty" }));
  const severity = ["empty", "ok", "partial", "absent", "down"];
  for (const r of samples) {
    const bar = bars[Math.min(29, Math.floor((r.At - begin) / 120))];
    const check = r[key];
    bar.peak = Math.max(bar.peak, latency(check) ?? 0);
    if (severity.indexOf(check.State) > severity.indexOf(bar.state))
      bar.state = check.State;
  }
  // Keep the median at mid-height. Compress higher peaks so a timeout-sized
  // spike cannot flatten the rest of the hour.
  const scale = baseline ?? Math.max(1, ...bars.map((b) => b.peak));
  const heightFor = (ms) =>
    ms <= scale ? 2 + (11 * ms) / scale : 24 - (11 * scale) / ms;
  const time = (i) =>
    new Date((begin + 120 * i) * 1000).toTimeString().slice(0, 5);
  $("spark").innerHTML = bars
    .map(({ peak, state }, i) => {
      const failed = state === "down" || state === "absent";
      const height = failed ? 24 : heightFor(peak);
      const note = labels[state] || "无有效样本";
      const value = peak ? `最高 ${peak} ms` : "";
      const delta =
        peak && baseline != null
          ? `（${peak > baseline ? "+" : ""}${peak - baseline} ms）`
          : "";
      const tip = [
        `${time(i)}–${time(i + 1)}`,
        state === "ok" ? "" : note,
        value,
        reference + delta,
      ]
        .filter(Boolean)
        .join(" · ");
      const band = state === "ok" ? latencyBand(peak) : state;
      return `<i class="${band}" style="--height:${height.toFixed(1)}px" data-tip="${tip}"></i>`;
    })
    .join("");
}
function paintRates() {
  const speed = liveRates?.OK && active ? liveRates[active] : null;
  for (const k of ["Down", "Up"])
    $(k.toLowerCase()).textContent = speed
      ? speed[k].toFixed(speed[k] >= 100 ? 0 : 1)
      : "—";
}
async function sample() {
  try {
    liveRates = await call("Panel.Rates");
    paintRates();
  } catch {
    liveRates = null;
    paintRates();
  } finally {
    setTimeout(sample, 1000);
  }
}
async function refresh() {
  const id = ++revision;
  try {
    const [s, u] = await Promise.all([
      call("Desk.State"),
      call("Updates.Status"),
    ]);
    if (id !== revision) return;
    state = s;
    render(s);
    const updateButton = document.querySelector('.tools [data-act="updates"]');
    updateButton.classList.toggle(
      "ready",
      ["ready", "available"].includes(u.Phase),
    );
    updateButton.title = u.Message;
    const begin = Math.floor(Date.now() / 1000) - 3600;
    const rows = await call("Desk.History", begin);
    if (id === revision) trend(rows || [], active || "WiFi", begin);
  } catch (err) {
    notice(String(err));
  }
}
document.addEventListener("click", async (e) => {
  const button = e.target.closest("[data-act]");
  if (!button || !state) return;
  const key = button.dataset.act;
  if (pending && ["check", "monitor", "auto"].includes(key)) return;
  detail = "";
  try {
    if (key === "wifi" || key === "usb") {
      detail = lineSummary(key === "wifi" ? "WiFi" : "USB");
      notice(detail);
      return;
    }
    if (key === "quit") {
      await call("Panel.Quit");
      return;
    }
    if (key === "check") {
      pending = key;
      render(state);
      await call("Desk.Check");
      state = await call("Desk.State");
      detail = singleLine(state) ? lineSummary("WiFi") : lineSummary("WiFi") + "\n" + lineSummary("USB");
    } else if (key === "monitor" || key === "auto") {
      pending = key;
      render(state);
      await call(
        "Desk.Change",
        key,
        button.getAttribute("aria-checked") === "true" ? 0 : 1,
      );
    } else await call("Panel.Open", key);
  } catch (err) {
    detail = String(err);
  } finally {
    if (key === "monitor" || key === "auto" || key === "check") pending = "";
    if (key === "monitor" || key === "auto" || key === "check" || detail)
      refresh();
  }
});
window.mygo.on("changed", refresh);
refresh();
sample();
