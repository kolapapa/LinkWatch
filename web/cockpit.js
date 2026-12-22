const cockpit = (() => {
  let hours = 1, active, source, sampling = false, hover = null;
  let readings = [];
  const buttons = () => all("#cockpit [data-hours]");
  const visible = () => !document.hidden && !$("cockpit").hidden;
  const rate = mbps => `${(mbps / 8).toFixed(2)} MB/s`;

  const position = p => 1 - (readings.at(-1).at - p.at) / 60;

  function showTip() {
    const tip = $("flightTip");
    const point = hover == null ? null : readings.find(p => Math.abs(position(p) - hover) <= 1 / 120);
    tip.hidden = !point;
    if (!point) return;
    tip.style.left = `${100 * position(point)}%`;
    tip.classList.toggle("flip", hover > 0.5);
    tip.firstElementChild.textContent = `${when(point.at)}\n↓ ${rate(point.Down)}\n↑ ${rate(point.Up)}`;
  }

  function plot(points) {
    readings = points;
    const current = points.at(-1);
    const peak = Math.max(0, ...points.flatMap(p => [p.Down, p.Up]));
    $("flightEmpty").hidden = !!current;
    $("flightEmpty").textContent = active ? "正在采样…" : "默认出口不在监测线路中";
    $("flightPeak").textContent = current ? `收发峰值 ${rate(peak)}` : "";
    $("flightLines").innerHTML = ["Down", "Up"].map(key => {
      $("flight" + key).innerHTML = current ? `${(current[key] / 8).toFixed(2)} <small>MB/s</small>` : "—";
      if (!current) return "";
      const start = position(points[0]) * 600;
      let y, previous = start, path = "";
      points.forEach((p, i) => {
        const x = position(p) * 600, mid = (x + previous) / 2;
        previous = x;
        const next = 157 - p[key] / Math.max(peak, 0.01) * 148;
        path += i ? ` C${mid} ${y} ${mid} ${next} ${x} ${next}` : `M${x} ${next}`;
        y = next;
      });
      return `<g class="flight${key}"><path fill="url(#flightFill${key})" d="${path} L600 160 H${start}Z"/>
        <path d="${path}" fill="none" stroke="currentColor" stroke-width="2" vector-effect="non-scaling-stroke"/>
        <circle cx="600" cy="${y}" r="3" fill="currentColor"/></g>`;
    }).join("");
    showTip();
  }

  async function sample() {
    if (!visible() || !active || sampling) return;
    const start = source;
    sampling = true;
    try {
      const rates = await call("Rates");
      if (!visible() || source !== start) return;
      const now = Date.now() / 1000;
      if (!rates.OK) return plot([]);
      const last = readings.at(-1);
      const recent = last && now > last.at && now - last.at <= 2.2
        ? readings.slice(-59).filter(p => p.at >= now - 60) : [];
      plot([...recent, { ...rates[active], at: now }]);
    } catch {
      if (source === start) plot([]);
    } finally {
      sampling = false;
    }
  }

  function link(key) {
    const wifi = key === "WiFi", net = state.Net[key], check = state[key];
    const stale = check.At && (!state.Config.Monitor ||
      Date.now() / 1000 - check.At > Math.max(120, state.Config.Interval + 30));
    const status = !net.IP ? "未连接" : !check.State ? "尚未探测" :
      (stale ? "上次 · " : "") + (labels[check.State] || "待确认");
    const ms = net.IP ? latency(check) : null;
    const name = wifi ? "Wi-Fi" : esc(backupName());
    return `<div class="flightLink ${active === key ? "isRoute" : ""}">
      ${device(wifi ? "router" : "backup", "flightArt")}
      <div><strong title="${name}">${name}</strong><span>${status}</span></div>
      <b>${ms == null ? "—" : `${ms} ms`}</b></div>`;
  }

  function chart() {
    const end = Math.floor(Date.now() / 1000), start = end - hours * 3600;
    const samples = rows.filter(r => r.Kind === "巡检" && r.At > start && r.At <= end);
    const keys = singleLine(state) ? ["WiFi"] : ["WiFi", "USB"];
    const step = hours * 60;
    let peak = 0;
    const series = keys.map(key => {
      const bins = Array(60).fill(null);
      for (const row of samples) {
        const ms = latency(row[key]);
        if (ms == null) continue;
        const i = Math.ceil((row.At - start) / step) - 1;
        bins[i] = Math.max(bins[i] ?? 0, ms);
        peak = Math.max(peak, ms);
      }
      return { key, bins, median: medianLatency(samples, key) };
    });
    $("flightChart").innerHTML = series.map(({key, bins, median}) => {
      const scale = peak || 1;
      const bars = bins.map((ms, i) => ms == null ? "" :
        `<rect x="${i * 10 + 1}" y="${60 - 58 * ms / scale}" width="7" height="${2 + 58 * ms / scale}" rx="2"><title>${when(start + i * step)} 起 · ${ms} ms</title></rect>`).join("");
      return `<div class="flightSeries">${link(key)}
        ${bars ? `<svg role="img" aria-label="分段峰值，单位毫秒" viewBox="0 0 600 62" preserveAspectRatio="none">${bars}</svg>` : '<span>暂无主检测耗时样本</span>'}
        <div class="flightAxis"><span>${hours} 小时前</span><span>中位数 ${median == null ? "—" : median + " ms"}</span></div></div>`;
    }).join("");
    const limit = peak ? ` · 最高 ${peak} ms` : "";
    $("flightNote").textContent = `${samples.length} 轮定时巡检 · 每 ${hours} 分钟取峰值${limit} · 中位数仅计可用轮次`;
  }

  function render() {
    if ($("cockpit").hidden) {
      source = active = undefined;
      hover = null;
      readings = [];
      return;
    }
    const { Net, Config, Owned } = state;
    active = ["WiFi", "USB"].find(k => Net.Default && Net[k].Device === Net.Default);
    const network = Net[active];
    const next = network && JSON.stringify([active, network.Name, network.Device, network.IP]);
    if (!active || next !== source) plot([]);
    source = next;
    $("flightRoute").textContent = state.Route || "未知";
    $("flightRoute").title = Net.Default;
    $("flightMode").textContent = Owned ? (active === "USB" ? "备用接管中" : "持有恢复快照") :
      !Config.Monitor ? "监测暂停" : !Config.Auto ? "自动接管未开启" : Net.Guard ? "保护中" : "自动接管已开启";
    const name = active === "WiFi" ? "Wi-Fi" : esc(backupName());
    const node = (type, label) => `<div class="flightNode">${device(type, "flightArt")}<strong title="${label}">${label}</strong></div>`;
    const wire = '<div class="flightWire"></div>';
    $("flightMap").innerHTML = active ? node("mac", "本机") + wire +
      node(active === "WiFi" ? "router" : "backup", name) + wire + node("globe", "互联网") :
      `<span>${Net.Default ? "当前出口不属于 Wi-Fi 或备用线路" : "未检测到默认路由"}</span>`;
    chart();
  }

  document.addEventListener("DOMContentLoaded", () => {
    for (const button of buttons()) button.onclick = () => {
      hours = Number(button.dataset.hours);
      for (const b of buttons()) b.setAttribute("aria-pressed", b === button);
      if (state) chart();
    };
    $("flightPlot").onpointermove = e => {
      const box = e.currentTarget.getBoundingClientRect();
      hover = (e.clientX - box.left) / box.width;
      showTip();
    };
    $("flightPlot").onpointerleave = () => {
      hover = null;
      showTip();
    };
  });
  document.addEventListener("visibilitychange", () => {
    if (document.hidden && active) plot([]);
  });
  return { render, sample, plot };
})();
