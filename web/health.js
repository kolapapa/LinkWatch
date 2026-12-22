const healthCenter = (() => {
  let page = "exam",
    report,
    selected = 0,
    selectedDay = "",
    selectedHour = -1,
    hourInfo = [],
    revision = 0,
    limit = 30,
    eventPage = 0;
  const dayKey = (d) =>
    [
      d.getFullYear(),
      String(d.getMonth() + 1).padStart(2, "0"),
      String(d.getDate()).padStart(2, "0"),
    ].join("-");
  const metric = (label, value) =>
    `<div><small>${label}</small><strong>${esc(value)}</strong></div>`;
  const muted = (text) => `<div class="healthBlank">${text}</div>`;
  const fact = (name, value) =>
    `<div class="healthFact"><span>${name}</span><b>${esc(value)}</b></div>`;
  const fmt = (s) =>
    new Date(s * 1000).toLocaleString("zh-CN", { hour12: false });
  function exam() {
    const x = report.Exam;
    if (!x)
      return `<article class="healthIntro"><small>两条线路 · 独立检测</small><h2>检查网关、DNS 与公网连接</h2><p>体检会检测所有已启用的目标，可能消耗少量备用流量。结果写入本地历史，不计入自动切换轮次。</p><button class="primary" data-examine>开始体检</button></article>`;
    const sample = rows.find((r) => r.Kind === "手动" && r.At === x.At);
    const t = x.Trace;
    const card = (key, title) => {
      const f = x[key],
        items = sample?.[key]?.Results;
      const color = f.Tested
        ? f.Passed === f.Tested
          ? "var(--green)"
          : f.Passed
            ? "var(--gold)"
            : "var(--red)"
        : "var(--muted)";
      const ratio = f.Tested ? f.Passed / f.Tested : 0;
      return `<article class="healthCard"><div class="heading"><h2>${title}</h2><div class="space"></div>${dot(sample?.[key])}<small>${esc(f.Tested && f.Tested === items?.filter((r) => !r.Aux && r.Problem?.startsWith("DNS ")).length ? "解析异常" : labels[sample?.[key]?.State] || "未测")}</small></div>
      <div class="healthFinding"><div class="healthRatio" style="--pass:${ratio}turn;--tone:${color}"><div><b>${f.Tested ? `${f.Passed}/${f.Tested}` : "—"}</b><small>主检测</small></div></div>
      <div><h3>${esc(f.Title)}</h3><p>${esc(f.Advice)}</p></div></div>
      ${fact("网关响应", f.Gateway)}${fact("主检测平均耗时", f.Latency ? f.Latency + " ms" : "—")}${fact("网页主项 DNS", f.Resolution)}${fact("独立 DNS 对照", f.Control)}${fact("HTTP(S) 已尝试", f.Web)}
      ${f.Transport ? `<p class="probeEvidence">${esc(f.Transport)}</p>` : ""}
      ${items?.length ? `<details data-proof="${key}-${x.At}"><summary>查看 ${items.length} 项检测结果</summary>${details(sample[key])}</details>` : ""}</article>`;
    };
    return `<div class="healthStamp">最近一次手动体检 · ${fmt(x.At)}　${Date.now() / 1000 - x.At > 900 ? "历史结果，请重新检测以确认当前状态" : ""}</div>
      <div class="examGrid">${card("WiFi", "Wi-Fi")}${card("USB", "备用线路")}</div>
      <article><h2>体检时的网络环境</h2>${t ? `<div class="healthMetrics">${metric("默认出口", t.Before)}${metric("VPN", t.VPN ? "已连接" : "未检出")}${metric("本机代理", t.Proxy ? "已启用" : "未检出")}${metric("自动切换", t.Auto ? "开启" : "关闭")}</div><p>${esc(t.Guard || "本轮未发现网络保护条件。")}</p>` : "<p>旧记录未保存网络环境。</p>"}<small>仅测网卡 IPv4 直连，${t?.Proxy ? "本机代理已开启，应用体验可能不同" : "不代表应用实际体验"}。解析失败不计入已尝试的网页请求。独立 DNS 对照和网关 Ping 仅供诊断。</small></article>`;
  }
  const pathNames = {
    probe: "检测",
    fail: "故障确认",
    hold: "等待",
    verify: "验证备用",
    usb: "备用",
    recover: "恢复确认",
    release: "释放接管",
    wifi: "Wi-Fi",
  };
  function step(r, start) {
    const t = r.Trace;
    const path = t?.Path?.map((k) => pathNames[k] || k).join(" → ");
    const before = r.At < start;
    return `<li class="${before ? "prior" : ""}"><div class="heading">${dot(r.WiFi)}<small>${when(r.At, true)}</small><b>${esc(before ? "异常前一轮" : r.Action || labels[r.WiFi.State])}</b></div>
    <p>${esc(r.Note)}</p><small>Wi-Fi ${labels[r.WiFi.State] || "未测"} · 备用 ${labels[r.USB.State] || "未测"}${t ? ` · ${esc(t.Before)} → ${esc(t.After)}` : ""}</small>
    <details data-proof="round-${r.At}"><summary>判断与检测证据</summary>${t ? `<p>${esc(path || "无路径")} · ${t.Auto ? "自动切换" : "仅观察"}${t.Failed ? " · 操作失败" : ""}</p><p>VPN ${t.VPN ? "已连接" : "未检出"} · 本机代理${t.Proxy ? "已开启" : "未检出"} · ${t.Voters} 个投票目标</p><p>${esc(t.Guard || "未触发保护条件")}</p>` : "<p>旧记录未保存判断路径。</p>"}<b>Wi-Fi</b>${details(r.WiFi) || " · 无检测项"}<b>备用线路</b>${details(r.USB) || " · 无检测项"}</details></li>`;
  }
  function events() {
    const list = report.Events || [];
    if (!list.length)
      return muted("最近 7 天没有记录到 Wi-Fi 异常事件。手动体检不计入事件。 ");
    const event = list.find((e) => e.Start === selected) || list[0];
    selected = event.Start;
    const samples = rows
      .filter(
        (r) =>
          r.Kind === "巡检" &&
          (r.At === event.Previous ||
            (r.At >= event.Start && r.At <= event.End)),
      )
      .reverse();
    const secs = event.End - event.Start;
    const span =
      secs > 0 ? `${Math.floor(secs / 60)} 分 ${secs % 60} 秒` : "单轮样本";
    const pages = Math.ceil(list.length / 12);
    eventPage = Math.floor(list.indexOf(event) / 12);
    return `<div class="healthStamp">近 7 天 · ${list.length} 起 Wi-Fi 事件　仅合并连续定时样本，采样跨度不等于实际断网时长。</div>
    <div class="eventGrid"><article class="eventList">${list
      .slice(eventPage * 12, eventPage * 12 + 12)
      .map(
        (e) =>
          `<button data-event="${e.Start}" aria-pressed="${e.Start === selected}"><small>${when(e.Start, true)} · ${e.Status}</small><b>${esc(e.Title)}</b><small>${e.Rounds} 轮 · ${e.Takes} 次接管</small></button>`,
      )
      .join("")}
    ${pages > 1 ? `<div class="heading"><button class="text" data-skip="-1" ${eventPage ? "" : "disabled"}>上一页</button><small>${eventPage + 1}/${pages}</small><button class="text" data-skip="1" ${eventPage + 1 < pages ? "" : "disabled"}>下一页</button></div>` : ""}</article>
    <article><div class="heading"><h2>${esc(event.Title)}</h2><div class="space"></div><strong>${event.Status}</strong></div>
    <div class="healthMetrics">${metric("采样跨度", span)}${metric("巡检轮数", event.Rounds)}${metric("成功接管", event.Takes + " 次")}</div>
    ${insights.mount(event, samples)}
    <ol class="timeline">${samples
      .slice(0, limit)
      .map((r) => step(r, selected))
      .join(
        "",
      )}</ol>${samples.length > limit ? `<button class="text" data-more>继续查看后续轮次（剩余 ${samples.length - limit}）</button>` : ""}</article></div>`;
  }
  function total(hours) {
    const stat = {
      Good: 0,
      Partial: 0,
      Down: 0,
      Absent: 0,
      Unknown: 0,
      Takes: 0,
    };
    for (const h of hours) for (const k in stat) stat[k] += h?.[k] || 0;
    stat.valid = stat.Good + stat.Down + stat.Partial + stat.Absent;
    stat.pct = stat.valid
      ? ((100 * stat.Good) / stat.valid).toFixed(1) + "%"
      : "—";
    stat.level =
      stat.Down || stat.Absent
        ? "error"
        : stat.Partial
          ? "warn"
          : stat.Good
            ? "fine"
            : stat.Unknown
              ? "uncertain"
              : "none";
    return stat;
  }
  // Raw rounds survive only 7 days; older hours keep counts alone.
  function hourDetails(day, hours) {
    const [y, m, d] = day.split("-").map(Number),
      cutoff = Date.now() / 1000 - 604800,
      info = hours.map((h, i) => ({
        stats: total([h]),
        bad: [],
        kept: new Date(y, m - 1, d, i + 1) / 1000 > cutoff,
      })),
      start = new Date(y, m - 1, d) / 1000,
      end = new Date(y, m - 1, d + 1) / 1000;
    for (const r of rows)
      if (r.Kind === "巡检" && r.At >= start && r.At < end && r.WiFi?.State !== "ok")
        info[new Date(r.At * 1000).getHours()].bad.push(r);
    return info;
  }
  // Groups failed voters by problem so one round fits on one line: "超时 baidu.com、qq.com".
  function reason(r) {
    const bad = (r.WiFi?.Results || []).filter((x) => !x.Aux && x.Problem);
    if (!bad.length) return r.Note || r.WiFi?.Diagnostics || "无失败目标记录";
    const groups = Map.groupBy(bad, (x) => x.Problem);
    return [...groups]
      .map(([p, list]) => `${p} ${list.map((x) => x.Site.replace(/^www\./, "")).join("、")}`)
      .join("；");
  }
  const span = (i) => `${String(i).padStart(2, "0")}:00–${String(i).padStart(2, "0")}:59`;
  function hourTip(b) {
    const tip = $("hourTip");
    if (!tip) return;
    const i = Number(b?.dataset.hour),
      h = hourInfo[i];
    if (!h) return (tip.hidden = true);
    const s = h.stats,
      list = h.bad.slice(0, 10),
      problems = new Map();
    for (const r of h.bad)
      for (const x of r.WiFi?.Results || [])
        if (!x.Aux && x.Problem) problems.set(x.Problem, (problems.get(x.Problem) || 0) + 1);
    const top = [...problems]
      .sort((a, b) => b[1] - a[1])
      .map(([p, n]) => `${p} ×${n}`)
      .join(" · ");
    const counts = [["正常", s.Good], ["部分可达", s.Partial], ["故障", s.Down], ["未连接", s.Absent], ["未知", s.Unknown]]
      .filter(([, n]) => n)
      .map(([k, n]) => `${k} ${n}`)
      .join(" · ");
    tip.innerHTML = `<div class="heading"><b>${span(i)}</b><div class="space"></div><small>可用率 ${s.pct}${counts ? ` · ${counts}` : " · 无样本"}</small></div>
      ${top ? `<small>失败目标次数 · ${esc(top)}</small>` : ""}
      ${list.length ? `<div class="tipRows">${list.map((r) => `<p>${dot(r.WiFi)}<time>${when(r.At)}</time><b>${esc(labels[r.WiFi?.State] || "未测")}</b><span>${esc(reason(r))}</span><em>备用 ${esc(labels[r.USB?.State] || "未测")}${r.Action ? ` · ${esc(r.Action)}` : ""}</em></p>`).join("")}</div>` : ""}
      <small>${
        !h.kept
          ? "超过 7 天，仅保留小时计数，逐轮明细已清理"
          : h.bad.length
            ? `${h.bad.length > list.length ? `另有 ${h.bad.length - list.length} 轮 · ` : ""}点击查看逐轮检测证据`
            : s.valid - s.Good || s.Unknown
              ? "明细已不在本地记录中"
              : "本小时没有异常轮次"
      }</small>`;
    tip.hidden = false;
    const box = tip.offsetParent.getBoundingClientRect(),
      cell = b.getBoundingClientRect(),
      left = cell.left - box.left + cell.width / 2 - tip.offsetWidth / 2;
    tip.style.left = `${Math.max(8, Math.min(left, box.width - tip.offsetWidth - 8))}px`;
    tip.style.top = `${cell.top - box.top - tip.offsetHeight - 8}px`;
  }
  function hourPanel(i) {
    const h = hourInfo[i];
    if (!h) return "";
    const head = (text) =>
      `<div class="heading"><h3>${span(i)} · ${text}</h3><div class="space"></div>${
        h.bad.some((r) => report.Events?.some((x) => r.At >= x.Start && r.At <= x.End))
          ? `<button class="text" data-replay="${h.bad.at(-1).At}">故障复盘</button>`
          : ""
      }</div>`;
    if (!h.kept)
      return `<section class="hourDetail">${head("仅有计数")}<p>超过 7 天的巡检只保留小时计数，逐轮明细已清理。</p></section>`;
    const s = h.stats;
    if (!h.bad.length)
      return `<section class="hourDetail">${head(s.valid - s.Good || s.Unknown ? "明细缺失" : s.valid ? "无异常" : "无样本")}<p>${s.valid - s.Good || s.Unknown ? "小时计数中有异常，但对应的逐轮记录已不在本地。" : s.valid ? "本小时定时巡检均正常。" : "本小时没有定时巡检样本。"}</p></section>`;
    return `<section class="hourDetail">${head(`${h.bad.length} 轮异常`)}<ol class="timeline">${h.bad.map((r) => step(r, 0)).join("")}</ol></section>`;
  }
  function calendar() {
    const now = new Date(),
      days = [];
    for (let i = 89; i >= 0; i--) {
      const d = new Date(now);
      d.setDate(now.getDate() - i);
      const key = dayKey(d);
      days.push({ key, d, stats: total(report.Days?.[key] || []) });
    }
    if (!days.some((d) => d.key === selectedDay)) selectedDay = days.at(-1).key;
    const first = (days[0].d.getDay() + 6) % 7;
    const hrs = report.Days?.[selectedDay] || Array(24).fill(null),
      day = total(hrs);
    hourInfo = hourDetails(selectedDay, hrs);
    const latest = hourInfo.findLastIndex((h) => h.kept && h.bad.length),
      hour = selectedHour >= 0 ? selectedHour : latest;
    const label = (key, s) =>
      `${key} · ${s.valid} 个有效样本 · 可用率 ${s.pct} · ${s.Unknown} 个未知样本`;
    const dataDays = days.filter((d) => d.stats.valid).length;
    return `<article><div class="heading"><h2>Wi-Fi · 最近 90 天</h2><div class="space"></div><small>${dataDays} 天有有效记录</small></div>
    <div class="calendarGrid" style="--weeks:${Math.ceil((90 + first) / 7)}">${["一", "二", "三", "四", "五", "六", "日"].map((d) => `<small>周${d}</small>`).join("")}${"<i></i>".repeat(first)}${days.map(({ key, d, stats: s }) => `<button data-day="${key}" aria-pressed="${key === selectedDay}" data-level="${s.level}" title="${label(key, s)}" aria-label="${label(key, s)}">${d.getDate() === 1 ? `${d.getMonth() + 1}月` : d.getDate()}</button>`).join("")}</div>
    <div class="healthLegend"><span data-level="fine">可用</span><span data-level="warn">部分可达</span><span data-level="error">故障或未连接</span><span data-level="uncertain">仅未知</span><span data-level="none">无样本</span></div></article>
    <article class="dayInfo"><h2>${selectedDay} · 每小时状态</h2><div class="healthMetrics">${metric("可用率", day.pct)}${metric("有效样本", day.valid)}${metric("异常样本", day.valid - day.Good)}${metric("成功接管", day.Takes + " 次")}</div>
    <div class="hours">${hourInfo
      .map(
        ({ stats: s }, i) =>
          `<button data-hour="${i}" data-level="${s.level}" aria-pressed="${i === hour}" aria-label="${label(span(i), s)}">${String(i).padStart(2, "0")}</button>`,
      )
      .join("")}</div><div id="hourTip" class="hourTip" role="tooltip" hidden></div>
    <small>正常 ${day.Good} · 部分可达 ${day.Partial} · 故障 ${day.Down} · 未连接 ${day.Absent} · 未知 ${day.Unknown}</small><p>颜色取时段内最差的有效状态。可用率按正常巡检占有效样本的比例计算，排除未知和手动体检。暂停或休眠时不填补数据。悬停小时查看异常摘要，点击查看逐轮检测证据；逐轮明细保留 7 天。</p>
    ${hour >= 0 ? hourPanel(hour) : ""}</article>`;
  }
  function paint() {
    const usage = page === "usage";
    $("usage").hidden = $("budgetEdit").hidden = !usage;
    const service = page === "services";
    $("services").hidden = !service;
    $("check").hidden = service || page === "events";
    $("returnEvents").hidden = page !== "events";
    document.querySelector(".healthNav .segment").hidden = page === "events";
    $("healthContent").hidden = usage || service;
    $("exportHealth").hidden = usage || service || page === "calendar" || page === "week";
    if (service) { insights.pause(); return serviceView.refresh(); }
    if (usage) {
      insights.pause();
      return usageView.refresh();
    }
    if (!report) return;
    const open = new Set(
      all("#health details[open]").map((d) => d.dataset.proof),
    );
    $("healthContent").innerHTML = {
      exam,
      events,
      calendar,
      week: () => insights.week(report),
    }[page]();
    insights.bind();
    for (const d of all("#health details")) d.open = open.has(d.dataset.proof);
    $("exportHealth").disabled =
      page === "exam" ? !report.Exam : !report.Events?.length;
  }
  function show(key) {
    page = key;
    for (const b of all("[data-health]")) {
      b.classList.toggle("selected", b.dataset.health === page);
      b.setAttribute("aria-pressed", b.dataset.health === page);
    }
    paint();
  }
  async function refresh() {
    if ($("health").hidden) return;
    if (page === "usage") return usageView.refresh();
    if (page === "services") return serviceView.refresh();
    const id = ++revision;
    try {
      const result = await call("Health");
      if (id !== revision) return;
      report = result;
      paint();
    } catch (err) {
      if (id === revision) toast(String(err));
    }
  }
  document.addEventListener("DOMContentLoaded", () => {
    $("health").onclick = (e) => {
      const b = e.target.closest("button");
      if (!b) return;
      const d = b.dataset;
      if (d.jump === 'events') return replay();
      if (d.replay) return replay(Number(d.replay));
      if (d.hour) {
        selectedHour = Number(d.hour);
        paint();
        document
          .querySelector(`[data-hour="${selectedHour}"]`)
          .focus({ preventScroll: true });
      }
      if (d.health || d.jump) show(d.health || d.jump);
      if (d.examine !== undefined) $("check").click();
      if (d.day) {
        selectedDay = d.day;
        selectedHour = -1;
        paint();
        document
          .querySelector(`[data-day="${selectedDay}"]`)
          .focus({ preventScroll: true });
      }
      if (d.event) {
        selected = Number(d.event);
        limit = 30;
        paint();
      }
      if (d.skip) {
        eventPage += Number(d.skip);
        selected = report.Events[eventPage * 12].Start;
        limit = 30;
        paint();
      }
      if (d.more !== undefined) {
        limit += 30;
        paint();
      }
      if (b.id === "exportHealth")
        run(
          "ExportHealth",
          page === "events" ? selected : report.Exam.At,
          page === "events",
        );
    };
    const over = (e) => hourTip(e.target.closest?.("[data-hour]"));
    const out = (e) => {
      if (!e.relatedTarget?.closest?.("[data-hour]") && $("hourTip"))
        $("hourTip").hidden = true;
    };
    $("health").addEventListener("mouseover", over);
    $("health").addEventListener("focusin", over);
    $("health").addEventListener("mouseout", out);
    $("health").addEventListener("focusout", out);
  });
  async function replay(at) {
    document.querySelector('nav [data-tab=health]').click();
    all('nav button').forEach(b => b.classList.toggle('selected', b.dataset.tab === 'log'));
    $('pageTitle').textContent = '事件中心 · 故障复盘';
    selected = 0; limit = 30; show('events');
    await refresh();
    if (at && page === 'events') {
      const match = report?.Events?.find(x => at >= x.Start && at <= x.End);
      if (match) { selected = match.Start; paint(); }
      else toast('该轮没有对应的故障复盘');
    }
  }
  return { refresh, show, replay, replaying: () => page === 'events' };
})();
