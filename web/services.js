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
  const hosts = () => (report?.Rows || []).map((r) => r.Host);
  const ok = (s) => ["正常", "重定向"].includes(s.Status);
  function line(label, s) {
    const tone = ok(s)
      ? "good"
      : !s.At || s.Status === "未连接"
        ? "none"
        : s.Status === "访问受限"
          ? "limited"
          : "bad";
    return `<div class="svcLine" data-tone="${tone}"><small>${label}</small><strong>${s.MS || "—"}${s.MS ? "<small> ms</small>" : ""}</strong><span>${esc(s.Status || (label === "Wi-Fi" ? "待检测" : "本轮未测"))}${s.Code ? " · " + s.Code : ""}</span></div>`;
  }
  function card(r) {
    const a = r.WiFi,
      b = r.Backup,
      diff = Math.abs(a.MS - b.MS);
    let note = "";
    if (report.Compared && ok(a) && ok(b) && a.MS && b.MS)
      note = diff
        ? `${a.MS < b.MS ? "Wi-Fi" : "备用"} 快 ${diff} ms`
        : "耗时相同";
    else if (report.Compared) note = "无法比较耗时";
    const history = r.Trend || [];
    return `<article class="panel svcCard"><div class="heading"><b>${esc(presets[r.Host] || r.Host)}</b><div class="space"></div><small>${note}</small></div><small>${esc(r.Host)}</small><div class="svcLines">${line("Wi-Fi", a)}${line("备用线路", b)}</div><div class="svcBars" aria-label="最近 ${history.length} 轮 Wi-Fi">${Array.from({ length: 24 }, (_, i) => `<i data-tone="${history[i - 24 + history.length] || "none"}"></i>`).join("")}</div></article>`;
  }
  function paint() {
    const list = report.Rows || [],
      at = list[0]?.WiFi.At;
    $("svcSchedule").textContent = report.Enabled
      ? state.Config.Monitor
        ? state.Net.Guard
          ? "网络保护中 · 已暂停"
          : "约 5 分钟 · Wi-Fi"
        : "随监测暂停"
      : "定时检测已关闭";
    $("svcAuto").setAttribute("aria-checked", report.Enabled);
    for (const id of ["svcAuto", "svcBoth", "svcSingle"])
      $(id).disabled =
        pending || report.Busy || !list.length || !$("svcEditor").hidden;
    $("svcEdit").disabled = pending || report.Busy;
    $("svcResults").innerHTML = list.length
      ? `<div class="heading svcSummary"><b>${report.Busy ? "正在检测…" : at ? `Wi-Fi · ${list.filter((r) => ok(r.WiFi)).length}/${list.length} 正常或重定向` : "等待首次检测"}</b><div class="space"></div><small>${at ? when(at, true) : ""}</small></div><div class="svcGrid">${list.map(card).join("")}</div>`
      : `<div class="healthBlank">尚未添加服务。选择「管理服务」添加要检测的域名。</div>`;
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
  function edit(open) {
    $("svcEditor").hidden = !open;
    $("svcEdit").setAttribute("aria-expanded", open);
    draft = hosts();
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
    if (add())
      act("SaveServices", {
        Hosts: draft,
        Enabled: !!draft.length && report.Enabled,
      });
  };
  $("svcAuto").onclick = () =>
    act("SaveServices", { Hosts: hosts(), Enabled: !report.Enabled });
  $("svcSingle").onclick = () => act("CheckServices", false);
  $("svcBoth").onclick = () => act("CheckServices", true);
  return { refresh };
})();
