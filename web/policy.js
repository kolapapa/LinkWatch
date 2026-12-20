window.policyEditor = (() => {
  const fields = {
    Interval: ["正常巡检间隔", [60, 120, 300], "min"],
    Failures: ["故障命中次数", [2, 3, 4], "轮"],
    Retry: ["异常复查间隔", [15, 30, 60], "秒"],
    BackupVotes: ["备用至少可达", [], "项"],
    RecoveryInterval: ["接管后检查 Wi-Fi", [30, 60, 120], "秒"],
    Recoveries: ["恢复命中次数", [2, 3, 4], "轮"],
    RecoveryVotes: ["恢复至少可达", [], "项"],
  };
  const glyphs = {
    search: '<circle cx="10.5" cy="10.5" r="5.5"/><path d="M15 15l4.5 4.5"/>',
    question:
      '<path d="M9 9.2a3 3 0 1 1 4.3 2.7c-.8.4-1.3 1.1-1.3 2v.6"/><circle cx="12" cy="18.2" r=".8" fill="#fff"/>',
    shield:
      '<path d="M12 3.5l7 2.6v5.2c0 4.5-3 7.8-7 9.2-4-1.4-7-4.7-7-9.2V6.1z"/><path d="M8.8 12l2.3 2.3 4.2-4.5"/>',
    swap: '<path d="M5 9h13l-3.5-3.5M19 15H6l3.5 3.5"/>',
    clock: '<circle cx="12" cy="12" r="7.5"/><path d="M12 8v4.3l2.8 1.7"/>',
    check: '<path d="M6 12.5l4 4 8-8.5"/>',
    wait: '<path d="M7 4h10M7 20h10M8 4c0 4.5 4 6 4 8s-4 3.5-4 8M16 4c0 4.5-4 6-4 8s4 3.5 4 8"/>',
    back: '<path d="M9 7L4.5 11.5 9 16M5 11.5h9a5 5 0 0 1 0 10h-2"/>',
  };
  const rounds2 = (hits, window) =>
    window ? `${hits}/${window} 轮` : `连续 ${hits} 轮`;
  // [x, y, device, badge, colour, title, subtitle, description, inputs]
  const nodes = {
    probe: [
      93,
      50,
      "mac",
      "search",
      "--blue",
      () => "定时体检",
      (p) => `每 ${p.Interval / 60} 分钟 · ${voters(p)} 项`,
      (p) =>
        `${p.Full || fullRequired(p) ? "每轮检查全部目标" : "平时轮流查一个目标，失败再全查"}，单项超时 ${p.Timeout} 秒。两条线路各自绑定网卡检查。`,
      ["Interval"],
    ],
    fail: [
      300,
      50,
      "router",
      "question",
      "--amber",
      () => "真的断了吗？",
      (p) =>
        `${rounds2(p.Failures, p.FailWindow)}${p.MaxPass ? ` ≤${p.MaxPass} 项` : "打不开"}`,
      (p) =>
        `${roundLabel(p.Failures, p.FailWindow)}可达不超过 ${p.MaxPass} 项，并且这一轮也是，才去验证备用线路。`,
      ["Failures", "Retry"],
    ],
    verify: [
      507,
      50,
      "backup",
      "shield",
      "--orange",
      () => `${backupName()} 能用吗？`,
      (p) => `≥${p.BackupVotes}/${voters(p)} 项 · ${p.BackupRounds} 轮`,
      (p) =>
        `单独用备用线路检查同样的目标，连续 ${p.BackupRounds} 轮至少 ${p.BackupVotes} 项可达才允许切换。VPN 接管公网时不切换。`,
      ["BackupVotes"],
    ],
    wifi: [
      93,
      155,
      "router",
      "check",
      "--green",
      () => "继续用 Wi-Fi",
      () => "保持原优先级",
      "Wi-Fi 正常就什么都不改。macOS 自己改用其他出口时，不算作自动切换。",
      ["Interval"],
    ],
    hold: [
      300,
      155,
      "mac",
      "wait",
      "--gray",
      () => "先等等",
      (p) => `${p.Retry} 秒后复查`,
      "没达到条件、备用也不行或有保护条件时，不改网络顺序。只是 Ping 不通不会切换。",
      ["Retry"],
    ],
    usb: [
      507,
      155,
      "backup",
      "swap",
      "--orange",
      () => `换到 ${backupName()}`,
      (p) => `每 ${p.RecoveryInterval} 秒复查`,
      "仅自动模式会真的调整顺序：把备用线路临时排到 Wi-Fi 前面，之后继续单独检查 Wi-Fi。拔线或保护生效时恢复原顺序。",
      ["RecoveryInterval"],
    ],
    recover: [
      300,
      260,
      "router",
      "clock",
      "--green",
      () => "Wi-Fi 好了吗？",
      (p) =>
        `${rounds2(p.Recoveries, p.RecoveryWindow)} ≥${p.RecoveryVotes} 项`,
      (p) =>
        `${roundLabel(p.Recoveries, p.RecoveryWindow)}至少 ${p.RecoveryVotes} 项可达，并且这一轮也达标，才算恢复。手动诊断不计入。`,
      ["Recoveries", "RecoveryVotes"],
    ],
    release: [
      93,
      260,
      "router",
      "back",
      "--blue",
      () => "换回 Wi-Fi",
      () => "恢复原来顺序",
      "只撤销 LinkWatch 自己改的顺序；你手动改过，就保留你的设置。",
      ["Recoveries"],
    ],
  };
  const edges = [
    ["probe", "fail", "M171 50H218", "打不开", 196, 38],
    ["fail", "verify", "M378 50H425", "断了", 403, 38],
    ["probe", "wifi", "M93 82V119", "正常", 67, 101],
    ["fail", "hold", "M300 82V119", "再等等", 331, 101],
    ["verify", "usb", "M507 82V119", "能用", 534, 101],
    [
      "verify",
      "hold",
      "M454 82V94Q454 102 446 102H375Q367 102 367 110V119",
      "不行",
      411,
      102,
    ],
    [
      "probe",
      "hold",
      "M146 82V94Q146 102 154 102H225Q233 102 233 110V119",
      "不确定",
      184,
      102,
    ],
    ["usb", "recover", "M507 187V242Q507 260 489 260H382", "复查", 475, 242],
    [
      "recover",
      "usb",
      "M353 228V214Q353 206 361 206H443Q451 206 451 199V191",
      "还没好",
      401,
      206,
    ],
    ["recover", "release", "M222 260H175", "稳定了", 198, 248],
    ["release", "wifi", "M93 228V191", "", 0, 0],
    [
      "usb",
      "release",
      "M572 187V304Q572 316 560 316H102Q93 316 93 307V296",
      "拔线 / VPN 接管",
      300,
      316,
    ],
  ];
  const height = 326;
  const pos = (x, y) => `left:${x / 6}%;top:${(100 * y) / height}%`;
  const equal = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  function editOptions(rounds) {
    if (draft && !saving) optionsEditor(draft, rounds, replace);
  }
  $("editTargets").onclick = () => editOptions(false);
  $("editRounds").onclick = () => editOptions(true);
  let base,
    draft,
    factory,
    selected = "fail",
    actual = false,
    historical = false,
    comparisonId = 0,
    scene = "outage",
    custom = false,
    rounds = [],
    frames = [],
    cursor = 0,
    ticket = 0,
    saving = false,
    ready = false,
    trailKey = null,
    shown;
  const dirty = () => !!draft && !equal(base, draft);
  const badge = (g) =>
    `<span class="badge" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round">${glyphs[g]}</svg></span>`;
  function initDiagram() {
    const markers = ["arrow", "arrowActive"]
      .map(
        (id, i) =>
          `<marker id="${id}" markerUnits="userSpaceOnUse" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto"><path d="M0 0L8 4L0 8Z" fill="var(${i ? "--tone" : "--wire"})"/></marker>`,
      )
      .join("");
    $("flow").style.setProperty("--flow-height", height);
    $("flow").innerHTML =
      `<svg viewBox="0 0 600 ${height}" preserveAspectRatio="none" aria-hidden="true"><defs>${markers}</defs>${edges.map(([a, b, d]) => `<path id="e-${a}-${b}" data-edge="${a}-${b}" class="wire" d="${d}"/>`).join("")}<path id="trail" fill="none"/><g id="packets"></g></svg>` +
      edges
        .filter((e) => e[3])
        .map(
          ([a, b, , txt, x, y]) =>
            `<span class="wire-label" data-edge="${a}-${b}" style="${pos(x, y)}">${txt}</span>`,
        )
        .join("") +
      Object.entries(nodes)
        .map(
          ([id, [x, y, who, g, c]]) =>
            `<button class="node" data-node="${id}" style="${pos(x, y)};--c:var(${c})" aria-controls="inspector"><span class="pic">${device(who)}${badge(g)}</span><span class="copy"><strong class="title"></strong><small></small></span></button>`,
        )
        .join("");
    all("[data-node]").forEach(
      (b) =>
        (b.onclick = () => {
          selected = b.dataset.node;
          inspectNode();
          paint();
        }),
    );
  }
  const nodeTitle = (key) => nodes[key][5]();
  // The inspector shows names and pictures that change with the alias, icon and Mac.
  const look = () => [backupName(), state?.Net?.Kind, state?.Mac].join("|");
  function inspectNode() {
    shown = look();
    const [, , who, , c, , , info, inputs] = nodes[selected];
    const p = draft,
      fail = (p.Failures + p.BackupRounds - 2) * p.Retry,
      recover = (p.Recoveries - 1) * p.RecoveryInterval;
    const picker =
      who === "backup"
        ? `<div><label>设备图标 · <span id="iconMode"></span></label><div id="inspectIcons"></div></div>`
        : "";
    $("inspector").innerHTML =
      `<div><h2 style="--c:var(${c})">${device(who)}<span>${esc(nodeTitle(selected))}</span></h2><p>${typeof info === "function" ? info(p) : info}</p></div>` +
      inputs
        .map((key) => {
          const [label, options, unit] = fields[key];
          let values = options;
          if (key.endsWith("Votes")) values = range(p.MaxPass + 1, voters(p));
          if (key === "Failures" || key === "Recoveries") {
            const window = key === "Failures" ? p.FailWindow : p.RecoveryWindow;
            values = [...new Set([...options, p[key]])]
              .filter((v) => !window || v < window)
              .sort((a, b) => a - b);
          }
          if (values.length > 4) {
            const start = Math.min(
              values.length - 4,
              Math.max(0, values.indexOf(p[key]) - 1),
            );
            values = values.slice(start, start + 4);
          }
          return `<div><label>${label}</label><div role="group" aria-label="${label}" class="segment">${values.map((value) => `<button data-rule="${key}" data-value="${value}" class="${value === p[key] ? "selected" : ""}" aria-pressed="${value === p[key]}">${unit === "min" ? value / 60 + " 分钟" : value + " " + unit}</button>`).join("")}</div></div>`;
        })
        .join("") +
      picker +
      `<button class="text moreRules">${selected === "probe" ? "编辑检测目标与协议" : "全部轮次规则"} →</button><div class="estimate" title="假设持续断网或持续恢复，从首次变化估算，不计探测和系统写入耗时"><div>预计接管 <b>${fail}–${fail + p.Interval} 秒</b></div><div>预计切回 <b>${recover}–${recover + p.RecoveryInterval} 秒</b></div></div>`;
    document.querySelector(".moreRules").onclick = () =>
      editOptions(selected !== "probe");
    all("[data-rule]").forEach(
      (b) =>
        (b.onclick = () => {
          const k = b.dataset.rule,
            v = Number(b.dataset.value);
          if (saving || p[k] === v) return;
          replace({ ...draft, [k]: v });
          document
            .querySelector(`[data-rule="${k}"][data-value="${v}"]`)
            ?.focus({ preventScroll: true });
        }),
    );
  }
  // Colour of the current round's path: orange on the backup, amber while
  // Wi-Fi is failing, grey when unsure, blue otherwise.
  function pathTone(d, owned) {
    if (!d?.Path?.length) return "--accent";
    if (d.Move === "restore") return "--blue";
    if (owned || d.Move === "take") return "--orange";
    if (d.Path.at(-1) === "hold")
      return d.Path.includes("fail") ? "--amber" : "--gray";
    return "--blue";
  }
  // Dots travel the lit edges in order. They run on the document clock, so
  // rebuilding them for the same path doesn't restart the motion.
  function animate(route) {
    const key = route.join(" ");
    if (key === trailKey) return;
    trailKey = key;
    const d = route
      .map((e) => edges.find(([a, b]) => a + "-" + b === e)?.[2])
      .filter(Boolean)
      .join("");
    const box = $("packets");
    box.innerHTML = "";
    $("trail").setAttribute("d", d || "M0 0");
    if (!d || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const len = $("trail").getTotalLength(),
      dur = Math.max(1.4, len / 110),
      n = Math.max(2, Math.round(len / 70));
    box.innerHTML = Array.from(
      { length: n },
      (_, i) =>
        `<circle class="packet" r="2.6"><animateMotion dur="${dur.toFixed(2)}s" begin="${((-i * dur) / n).toFixed(2)}s" repeatCount="indefinite"><mpath href="#trail"/></animateMotion></circle>`,
    ).join("");
  }
  function paintIcons() {
    if (!$("inspectIcons")) return;
    $("inspectIcons").innerHTML = iconPicker();
    $("iconMode").textContent = state.Config.Icons?.[state.Net.USB.Name]
      ? "手动选择"
      : "自动识别";
  }
  function usesSystemRoute(i, decision) {
    const t = rounds[i];
    return t?.WiFi === -2 || t?.VPN || decision?.Path.at(-1) === "release";
  }
  function paint() {
    if (!draft || !state) return;
    const s = state,
      f = frames[cursor],
      d = actual ? s.Last : f?.Decision,
      path = d?.Path || [],
      owned = actual ? s.Owned : !!f?.Owned;
    if (shown !== look()) {
      inspectNode();
      renderFrames();
    }
    $("flow").classList.toggle("playing", path.length > 0);
    $("flow").style.setProperty("--tone", `var(${pathTone(d, owned)})`);
    all("[data-node]").forEach((b) => {
      const key = b.dataset.node;
      b.setAttribute("aria-pressed", String(selected === key));
      b.classList.toggle("visited", path.includes(key));
      b.classList.toggle("finish", path.at(-1) === key);
      b.querySelector(".title").textContent = nodeTitle(key);
      b.title = nodeTitle(key);
      b.querySelector("small").textContent = nodes[key][6](draft);
    });
    const route = path.slice(1).map((k, i) => path[i] + "-" + k);
    all("[data-edge]").forEach((el) =>
      el.classList.toggle(
        el.classList.contains("wire") ? "lit" : "pass",
        route.includes(el.dataset.edge),
      ),
    );
    animate(route);
    paintIcons();
    $("draftState").textContent = dirty() ? "草稿未保存" : "";
    $("discardRules").disabled = !dirty() || saving;
    $("saveRules").disabled = !dirty() || saving || s.Owned;
    $("saveRules").title = s.Owned ? "接管中请先恢复网络" : "";
    $("useDefaults").disabled = saving || equal(draft, factory);
    $("actualMode").disabled = dirty();
    $("actualMode").title = dirty() ? "请先保存或撤销草稿" : "";
    $("previewMode").classList.toggle("selected", !actual && !historical);
    $("historyMode").classList.toggle("selected", historical);
    $("settings").classList.toggle("historical", historical);
    $("backtest").hidden = !historical;
    $("recalculate").disabled = saving;
    for (const b of all("[data-policy-preset]")) b.disabled = saving;
    $("actualMode").classList.toggle("selected", actual);
    $("editTargets").textContent = `检测目标与协议 · ${voters(draft)} 项${draft.CriticalTCP ? " + TCP" : ""}`;
    $("editTargets").title = draft.CriticalTCP ? "已启用关键服务保护。模拟推演假设端口可达，历史回测只使用匹配的实测结果。" : "";
    $("editTargets").disabled = $("editRounds").disabled = saving;
    if (!$("settings").hidden)
      $("updated").textContent = historical
        ? "仅读取定时巡检 · 预设载入草稿后需另行保存"
        : actual
          ? `真实出口：${s.Route} · 定时巡检${s.Config.Monitor ? "已开启" : "已暂停"}`
          : "假设已开启自动切换 · 只做模拟，不发送探测请求";
    $("simulator").hidden = actual || historical;
    $("liveSummary").hidden = !actual;
    const onBackup = actual
      ? s.Owned || (!!s.Net.USB.Device && s.Net.Default === s.Net.USB.Device)
      : owned;
    const systemRoute = !actual && usesSystemRoute(cursor, d);
    const heading = actual
      ? "实况 · " + when(s.LastAt)
      : `模拟 · ${owned ? backupName() : systemRoute ? "系统选路" : "Wi-Fi"}`;
    $("decisionRoute").style.setProperty(
      "--c",
      `var(${onBackup ? "--orange" : "--blue"})`,
    );
    $("decisionRoute").innerHTML =
      device(onBackup ? "backup" : systemRoute ? "mac" : "router") +
      `<span>${esc(heading)}</span>`;
    $("decisionRoute").title = heading;
    $("decisionWhy").textContent =
      d?.Reason || (actual ? "等待下一次定时巡检" : "正在计算…");
    $("decisionNext").textContent = d?.Delay ? `下轮 ${d.Delay} 秒` : "";
    $("liveNote").textContent =
      `当前实际默认出口：${s.Route}。${s.Net.Guard || (!s.Config.Auto ? "仅观察，不更改出口。" : "自动切换已启用。")} 手动诊断不影响这条路径。`;
  }
  // Live throughput of the line macOS is using now, from interface byte
  // counters. It covers every app's traffic and sends nothing itself.
  const bars = Array(14).fill(0);
  async function pollRates() {
    if (!ready || !state || $("settings").hidden || document.hidden) return;
    let r;
    try {
      r = await call("Rates");
    } catch {
      return;
    }
    const n = state.Net,
      usb = state.Owned || (!!n.USB.Device && n.Default === n.USB.Device),
      wifi = !usb && !!n.Default && n.Default === n.WiFi.Device,
      el = $("liveRate");
    el.hidden = !usb && !wifi;
    if (el.hidden) return;
    const name = usb ? esc(backupName()) : "Wi-Fi",
      v = usb ? r.USB : r.WiFi;
    el.style.setProperty("--c", `var(${usb ? "--orange" : "--blue"})`);
    el.title = "按网卡收发字节计算，包含所有应用的流量，不额外发送请求";
    if (!r.OK) {
      el.innerHTML = `${name} · 采样中…`;
      return;
    }
    bars.push(v.Down);
    bars.shift();
    const top = Math.max(1, ...bars),
      fmt = (x) => (x >= 100 ? Math.round(x) : x.toFixed(1));
    el.innerHTML =
      `<span class="bars">${bars.map((x) => `<i style="height:${(2 + (12 * x) / top).toFixed(1)}px"></i>`).join("")}</span>` +
      `${name} 实时 ↓ ${fmt(v.Down)} ↑ ${fmt(v.Up)} Mbps`;
  }
  setInterval(pollRates, 1000);
  function preset(name) {
    const n = voters(draft),
      fail = Array(draft.Failures + draft.BackupRounds - 1).fill(0),
      ok = Array(draft.Recoveries).fill(n);
    const pattern = {
      outage: [n, ...fail, ...ok],
      flap: [n, 0, n, 0, 1, n],
      weak: [n, ...Array(Math.max(3, fail.length)).fill(1), n],
      spare: [n, ...fail, 0, n],
      vpn: [n, ...fail, 0, n],
      unplug: [n, ...fail, 0, n],
    }[name];
    rounds = pattern.map((WiFi, i) => ({
      WiFi,
      USB: name === "spare" ? 0 : name === "unplug" && i > fail.length ? -2 : n,
      VPN: name === "vpn",
    }));
    cursor = Math.min(fail.length, rounds.length - 1);
    if (name === "unplug") cursor++;
    if (name === "weak" || name === "flap") cursor = 1;
  }
  function trialStatus(hits) {
    if (hits === -2) return "未连接";
    if (hits === -1) return "结果未知";
    const total = voters(draft);
    if (hits === 0) return total === 1 ? "无法访问目标" : `${total} 项都不通`;
    if (hits === total) return total === 1 ? "目标可达" : `${total} 项都可达`;
    return `仅 ${hits}/${total} 项可达`;
  }
  function roundLabelForFrame(frame, systemRoute) {
    const { Move, Path } = frame.Decision;
    if (Move === "take") return "换到 " + backupName();
    if (Move === "restore")
      return Path.at(-1) === "wifi" ? "换回 Wi-Fi" : "恢复顺序";
    if (frame.Owned) return "在用 " + backupName();
    if (systemRoute) return "由系统选路";
    return Path.at(-1) === "hold" ? "先等等" : "继续用 Wi-Fi";
  }
  function renderFrames() {
    const t = rounds[cursor];
    $("roundNumber").textContent = `第 ${cursor + 1} / ${rounds.length} 轮`;
    $("roundFacts").textContent =
      `Wi-Fi ${trialStatus(t.WiFi)}，${backupName()} ${trialStatus(t.USB)}${t.VPN ? "，VPN 接管公网" : ""}`;
    const left = $("frames").scrollLeft;
    $("frames").innerHTML = frames
      .map((f, i) => {
        const d = f.Decision,
          systemRoute = usesSystemRoute(i, d),
          label = roundLabelForFrame(f, systemRoute);
        return `<button data-round="${i}" aria-pressed="${cursor === i}" title="${esc(label)} · ${esc(d.Reason)}">${device(f.Owned ? "backup" : systemRoute ? "mac" : "router")}<span><small>${i ? `+${f.At} 秒` : "开始"}</small>${esc(label)}</span></button>`;
      })
      .join("");
    $("frames").scrollLeft = left;
    all("[data-round]").forEach(
      (b) =>
        (b.onclick = () => {
          cursor = Number(b.dataset.round);
          showRound(true);
        }),
    );
  }
  function showRound(scroll = false) {
    const t = rounds[cursor];
    if (!t) return;
    $("scene").value = custom ? "custom" : scene;
    $("resetTrial").hidden = !custom;
    $("restart").disabled = cursor === 0;
    $("trialWifi").value = t.WiFi;
    $("trialUSB").value = t.USB;
    $("trialVPN").checked = t.VPN;
    $("back").disabled = cursor === 0;
    $("forward").disabled = cursor === rounds.length - 1;
    $("removeRound").disabled = rounds.length <= 1;
    $("addRound").disabled = rounds.length >= 32;
    renderFrames();
    const btn = document.querySelector("[data-round][aria-pressed=true]");
    if (scroll && btn) {
      const box = $("frames"),
        offset =
          btn.getBoundingClientRect().left - box.getBoundingClientRect().left;
      if (offset < 0 || offset + btn.offsetWidth > box.clientWidth)
        box.scrollLeft += offset + btn.offsetWidth / 2 - box.clientWidth / 2;
    }
    paint();
  }
  async function preview() {
    const seq = ++ticket;
    paint();
    try {
      const res = await call("Simulate", draft, rounds);
      if (seq !== ticket) return;
      frames = res;
      showRound(true);
    } catch (err) {
      if (seq === ticket) {
        frames = [];
        showRound();
        toast(String(err));
      }
    }
  }
  async function compareHistory() {
    const id = ++comparisonId;
    $("comparison").textContent = "正在读取本地记录…";
    try {
      const c = await call("Backtest", draft);
      if (!historical || id !== comparisonId) return;
      const cadence = (hits, window) => (window ? `${hits}/${window}` : hits);
      const row = (s, i) => {
        const p = s.Rules;
        const desc = `${cadence(p.Failures, p.FailWindow)} · ${p.BackupRounds} · ${cadence(p.Recoveries, p.RecoveryWindow)}`;
        const max = Math.max(1, ...c.Results.map((x) => x.Takes));
        return `<div class="btRow"><div><b>${esc(s.Name)}</b><small>${desc}</small></div><span>${s.Used} / ${c.Total}</span><span>${s.Skipped} / ${s.Missing}</span><span>${s.Protected}</span><span class="btTake" title="最近触发 ${when(s.LastTake, true)}">${s.Used ? s.Takes : "—"}<em style="width:${(s.Takes / max) * 100}%"></em></span><span>${s.Used ? s.Restores : "—"}</span>${i >= 2 ? `<button class="outline" data-policy-preset="${i}">载入草稿</button>` : "<small>参考</small>"}</div>`;
      };
      $("comparison").innerHTML =
        `<div class="btIntro">${c.Total ? `共 ${c.Total} 轮定时巡检 · 实际接管 ${c.Actual} 次` : "还没有定时巡检，仍可选择预设"}<small>下列次数为模拟结果</small></div><div class="btRow btLabels"><span>策略</span><span>采用 / 总轮</span><span>跳过 / 缺测</span><span>受保护</span><span>接管</span><span>恢复</span><span>预设</span></div>${c.Results.map(row).join("")}<small>策略下方依次为故障、备用验证、恢复轮数。预设仅调整这三项，改用连续轮次，保留其他草稿设置。</small>`;
      for (const button of all("[data-policy-preset]"))
        button.onclick = () => {
          if (saving || id !== comparisonId) return;
          replace(c.Results[Number(button.dataset.policyPreset)].Rules);
        };
    } catch (err) {
      if (id === comparisonId) $("comparison").textContent = String(err);
    }
  }
  $("historyMode").onclick = () => {
    historical = true;
    actual = false;
    paint();
    compareHistory();
  };
  $("recalculate").onclick = compareHistory;
  function replace(p) {
    draft = { ...p };
    if (historical) compareHistory();
    actual = false;
    const n = voters(draft);
    if (!custom) preset(scene);
    else
      for (const t of rounds) {
        t.WiFi = Math.min(n, t.WiFi);
        t.USB = Math.min(n, t.USB);
      }
    const options = [
      "未连接",
      "结果未知",
      ...range(0, n).map((i) => `${i} / ${n} 项`),
    ]
      .map((text, i) => `<option value="${i - 2}">${text}</option>`)
      .join("");
    $("trialWifi").innerHTML = $("trialUSB").innerHTML = options;
    inspectNode();
    preview();
  }
  function setScene(name) {
    scene = name;
    custom = false;
    preset(name);
    preview();
  }
  function updateRound() {
    custom = true;
    rounds[cursor] = {
      WiFi: Number($("trialWifi").value),
      USB: Number($("trialUSB").value),
      VPN: $("trialVPN").checked,
    };
    preview();
  }
  async function sync() {
    if (!state || $("settings").hidden) return;
    if (draft) {
      paint();
      return;
    }
    if (ready) return;
    ready = true;
    try {
      [base, factory] = await Promise.all([call("Policy"), call("Defaults")]);
      initDiagram();
      replace(base);
      $("settings").inert = false;
      $("ruleTools").inert = false;
    } catch (err) {
      ready = false;
      toast(String(err));
    }
  }
  $("saveRules").onclick = async () => {
    if (!dirty() || saving) return;
    saving = true;
    paint();
    const pending = { ...draft };
    try {
      await call("SaveRules", pending, base);
      base = pending;
      if (historical) compareHistory();
      toast("策略已保存 · 未更改自动切换开关");
      await refresh();
    } catch (err) {
      toast(String(err));
    } finally {
      saving = false;
      paint();
    }
  };
  $("discardRules").onclick = async () => {
    try {
      base = await call("Policy");
      replace(base);
    } catch (err) {
      toast(String(err));
    }
  };
  $("useDefaults").onclick = () => {
    if (factory) replace(factory);
  };
  $("actualMode").onclick = () => {
    historical = false;
    actual = true;
    paint();
  };
  $("previewMode").onclick = () => {
    historical = false;
    actual = false;
    paint();
  };
  $("scene").onchange = () => setScene($("scene").value);
  $("editTrial").onclick = () => {
    const editor = $("trialEditor");
    editor.hidden = !editor.hidden;
    $("editTrial").setAttribute("aria-expanded", String(!editor.hidden));
    $("editTrial").textContent = editor.hidden ? "修改本轮条件" : "收起条件";
    if (!editor.hidden) editor.scrollIntoView({ block: "nearest" });
  };
  $("resetTrial").onclick = () => setScene(scene);
  $("restart").onclick = () => {
    cursor = 0;
    showRound(true);
  };
  $("back").onclick = () => {
    cursor = Math.max(0, cursor - 1);
    showRound(true);
  };
  $("forward").onclick = () => {
    cursor = Math.min(rounds.length - 1, cursor + 1);
    showRound(true);
  };
  $("addRound").onclick = () => {
    if (rounds.length >= 32) return;
    custom = true;
    rounds.splice(cursor + 1, 0, { ...rounds[cursor] });
    cursor++;
    preview();
  };
  $("removeRound").onclick = () => {
    if (rounds.length <= 1) return;
    custom = true;
    rounds.splice(cursor, 1);
    cursor = Math.min(rounds.length - 1, cursor);
    preview();
  };
  $("trialWifi").onchange = $("trialUSB").onchange = updateRound;
  $("trialVPN").onchange = updateRound;
  return { sync };
})();
if (location.hash === "#strategy")
  document.querySelector("nav [data-tab=settings]").click();
