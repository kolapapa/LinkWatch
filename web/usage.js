const usageView = (() => {
  let report,
    revision = 0,
    points = [],
    last = 0,
    device = "",
    reading = false;
  const visible = () =>
    !document.hidden && !$("health").hidden && !$("usage").hidden;
  const bytes = (n) =>
    n >= 1e9
      ? `${(n / 1e9).toFixed(2)} GB`
      : n >= 1e6
        ? `${(n / 1e6).toFixed(1)} MB`
        : n >= 1000
          ? `${(n / 1000).toFixed(1)} KB`
          : `${n} B`;
  function card(name, n, mb) {
    const cap = mb * 1e6,
      p = cap ? (n / cap) * 100 : 0;
    return `<article class="quota" data-stage="${p >= 100 ? "over" : p >= 80 ? "near" : "ok"}"><div class="heading"><h2>${name}</h2><div class="space"></div><small>${cap ? `预算 ${bytes(cap)}` : "未设预算"}</small></div><div class="quotaAmount">${bytes(n)}<span>${cap ? `${(Math.floor(p * 10) / 10).toFixed(1)}%` : ""}</span></div><div class="quotaTrack"><div style="width:${Math.min(100, p)}%"></div></div><small>${!cap ? "上传与下载合计" : n > cap ? `超出 ${bytes(n - cap)}` : n === cap ? "已用完" : `剩余 ${bytes(cap - n)}`}</small></article>`;
  }
  function paint(r) {
    $("usageCards").innerHTML =
      card("今日用量", r.Today, r.Budget.DailyMB) +
      card("本月用量", r.Month, r.Budget.MonthlyMB);
    const now = new Date(),
      days = Array.from({ length: 14 }, (_, i) => {
        let d = new Date(now);
        d.setDate(now.getDate() + i - 13);
        const key = [
          d.getFullYear(),
          String(d.getMonth() + 1).padStart(2, "0"),
          String(d.getDate()).padStart(2, "0"),
        ].join("-");
        return { key, n: r.Days[key] || 0 };
      });
    const peak = Math.max(1, ...days.map((d) => d.n));
    $("usageSum").textContent =
      `14 天 · ${bytes(days.reduce((sum, d) => sum + d.n, 0))}`;
    $("usageBars").innerHTML = days
      .map(
        (d) =>
          `<div title="${d.key} · ${bytes(d.n)}" style="height:${Math.max(2, (d.n / peak) * 100)}%"></div>`,
      )
      .join("");
    $("barDates").innerHTML = days
      .map((d) => `<span>${Number(d.key.slice(-2))}</span>`)
      .join("");
    const list = r.Sessions || [];
    $("usageSessions").innerHTML =
      `<div class="heading"><h2>接管期间用量</h2><div class="space"></div><small>最近 ${list.length} 次</small></div><div class="usageList">${list.map((s, i) => `<div class="heading"><span>${when(s.Start, true)} → ${i === 0 && r.Taking ? "接管中" : when(s.Last, true)}</span><div class="space"></div><b>${bytes(s.Bytes)}</b></div>`).join("") || "<small>暂无接管记录。仅统计接管期间备用线路作为默认出口的用量。</small>"}</div>`;
    $("usageFoot").textContent =
      (r.Warning ||
        (!state.Config.Monitor
          ? "监测已暂停"
          : r.Ready
            ? "每 15 秒采样"
            : "等待备用网卡计数")) +
      " · 汇总所有已选备用网卡，含局域网流量。仅统计运行期间的增量，以运营商账单为准。";
  }
  async function refresh() {
    if (!visible()) return;
    const id = ++revision;
    try {
      const r = await call("Usage");
      if (id !== revision) return;
      report = r;
      paint(r);
    } catch (e) {
      toast(String(e));
    }
  }
  function edit(open) {
    if (!report) return;
    $("budgetForm").hidden = !open;
    $("budgetEdit").setAttribute("aria-expanded", open);
    if (open) {
      $("dailyMB").value = report.Budget.DailyMB;
      $("monthlyMB").value = report.Budget.MonthlyMB;
      $("dailyMB").focus();
    }
  }
  $("budgetEdit").onclick = () => edit($("budgetForm").hidden);
  $("budgetCancel").onclick = () => edit(false);
  $("budgetForm").onsubmit = async (e) => {
    e.preventDefault();
    try {
      await call("SetBudget", {
        DailyMB: $("dailyMB").valueAsNumber,
        MonthlyMB: $("monthlyMB").valueAsNumber,
      });
      edit(false);
      await refresh();
      toast("备用流量预算已保存");
    } catch (e) {
      toast(String(e));
    }
  };
  function chart(points) {
    const peak = Math.max(0.1, ...points.flatMap((p) => [p.Down, p.Up]));
    const current = points.at(-1);
    $("usageRates").innerHTML = current
      ? `<b>↓ ${current.Down.toFixed(2)}</b> <b>↑ ${current.Up.toFixed(2)}</b> Mbps`
      : "等待备用线路采样";
    $("usageChart").innerHTML = ["Down", "Up"]
      .map(
        (k) =>
          `<polyline points="${points.map((p, i) => `${((60 - points.length + i) * 360) / 59},${86 - (p[k] / peak) * 80}`).join(" ")}"/>`,
      )
      .join("");
  }
  async function poll() {
    if (!visible() || reading) return;
    reading = true;
    try {
      const link = state.Net.USB,
        key = [link.Name, link.Device, link.IP].join("/");
      const r = link.IP && state.Config.Monitor ? await call("Rates") : null;
      const now = Date.now();
      if (!r?.OK || key !== device || now - last > 2200) points = [];
      if (r?.OK) {
        points.push(r.USB);
        points = points.slice(-60);
      }
      device = key;
      last = now;
      chart(points);
    } catch {
      points = [];
      chart(points);
    } finally {
      reading = false;
    }
  }
  setInterval(poll, 1000);
  setInterval(refresh, 15000);
  document.addEventListener("visibilitychange", refresh);
  return { refresh, chart };
})();
