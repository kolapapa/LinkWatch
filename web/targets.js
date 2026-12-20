const voters = (p) => p.Targets.filter((t) => t.Mode === "vote").length;
const range = (start, end) =>
  Array.from({ length: Math.max(0, end - start + 1) }, (_, i) => i + start);
const roundLabel = (hits, window) =>
  window ? `近 ${window} 轮中 ${hits} 轮` : `连续 ${hits} 轮`;
const fullRequired = (p) =>
  p.MaxPass > 0 ||
  p.Targets.some((t) => t.Mode === "vote" && t.Protocol !== "HTTPS");

const optionsEditor = (() => {
  const dialog = $("options");
  let p,
    apply,
    adjusted,
    working = false;
  const choices = (values, selected, format = String) =>
    values
      .map(
        (v) =>
          `<option value="${v}" ${v === selected ? "selected" : ""}>${format(v)}</option>`,
      )
      .join("");
  function totals() {
    const n = voters(p),
      aux = p.Targets.filter((t) => t.Mode === "diag").length;
    $("optionTotals").textContent =
      `${n} 项判断 · ${aux} 项诊断 · ${p.Targets.length}/16`;
    $("addTarget").disabled = p.Targets.length >= 16;
    const max = Math.max(1, n);
    function clamp(key, min, limit) {
      const v = Math.max(min, Math.min(p[key], limit));
      if (v !== p[key]) {
        p[key] = v;
        adjusted = true;
      }
    }
    clamp("MaxPass", 0, max - 1);
    for (const key of ["BackupVotes", "RecoveryVotes"])
      clamp(key, p.MaxPass + 1, max);
    for (const [key, hits] of [
      ["FailWindow", "Failures"],
      ["RecoveryWindow", "Recoveries"],
    ]) {
      if (p[key] && p[key] <= p[hits]) {
        p[key] = 0;
        adjusted = true;
      }
    }
    $("optionNote").classList.remove("error");
    $("optionNote").textContent =
      (adjusted ? "部分阈值已随范围调整。" : "") +
      `故障 ≤ ${p.MaxPass} 项 · 备用 ≥ ${p.BackupVotes} 项 · 恢复 ≥ ${p.RecoveryVotes} 项。保存策略后生效。`;
  }
  $("criticalTCP").oninput = (e) => {
    p.CriticalTCP = e.target.value.trim();
    totals();
  };
  function renderTargets() {
    $("criticalTCP").value = p.CriticalTCP || "";
    $("targetList").innerHTML = p.Targets.map((t, i) => {
      const dns = t.Protocol === "DNS",
        ping = t.Protocol === "ICMP";
      const address = dns
        ? "查询域名"
        : ping
          ? "IPv4、域名或 gateway"
          : "域名或域名/路径";
      return `<div class="targetRow" data-index="${i}" data-mode="${t.Mode}"><span class="targetIndex">${String(i + 1).padStart(2, "0")}</span>
    <select data-field="Protocol" aria-label="目标 ${i + 1} 协议">${choices(["HTTPS", "HTTP", "DNS", "ICMP"], t.Protocol)}</select>
    <div class="addressGroup"><input type="text" spellcheck="false" autocomplete="off" maxlength="384" data-field="Address" aria-label="目标 ${i + 1} ${address}" placeholder="${address}" value="${esc(t.Address)}">
    ${dns ? `<input class="server" type="text" spellcheck="false" maxlength="15" data-field="Server" aria-label="目标 ${i + 1} DNS 服务器" placeholder="网卡 DNS 或 IPv4" value="${esc(t.Server)}">` : ""}</div>
    <select data-field="Mode" aria-label="目标 ${i + 1} 用途">${choices(["vote", "diag", "off"], t.Mode, (m) => ({ vote: "参与判断", diag: "仅诊断", off: "停用" })[m])}</select>
    <button data-remove aria-label="移除目标 ${i + 1}">移除</button></div>`;
    }).join("");
    totals();
  }
  $("targetList").oninput = (e) => {
    const el = e.target;
    if (el.tagName !== "INPUT") return;
    p.Targets[Number(el.closest(".targetRow").dataset.index)][
      el.dataset.field
    ] = el.value.trim();
    totals();
  };
  $("targetList").onchange = (e) => {
    const el = e.target;
    if (el.tagName !== "SELECT") return;
    const t = p.Targets[Number(el.closest(".targetRow").dataset.index)];
    t[el.dataset.field] = el.value;
    if (t.Protocol !== "DNS") t.Server = "";
    renderTargets();
  };
  $("targetList").onclick = (e) => {
    if (!e.target.matches("[data-remove]")) return;
    p.Targets.splice(Number(e.target.closest(".targetRow").dataset.index), 1);
    renderTargets();
  };
  $("addTarget").onclick = () => {
    p.Targets.push({
      Protocol: "HTTPS",
      Address: "",
      Server: "",
      Mode: voters(p) < 8 ? "vote" : "diag",
    });
    renderTargets();
    document.querySelector(".targetRow:last-child input").focus();
  };
  function renderRounds() {
    const n = Math.max(1, voters(p)),
      forced = fullRequired(p);
    const pick = (key, name, values, format = (v) => v + " 轮") =>
      `<label>${name}<select data-param="${key}">${choices(values, p[key], format)}</select></label>`;
    const seconds = (v) => v + " 秒",
      count = (v) => v + " / " + n + " 项";
    const hits = (key, window) =>
      pick(key, "命中次数", range(1, 10)) +
      pick(window, "统计范围", [0, ...range(p[key] + 1, 10)], (v) =>
        v ? `最近 ${v} 轮` : "连续命中",
      );
    const card = (i, name, body, summary) =>
      `<div class="roundCard"><h2><span>0${i}</span>${name}</h2>${body}<small>${summary}</small></div>`;
    $("roundCards").innerHTML =
      card(
        1,
        "正常巡检",
        pick("Interval", "巡检间隔", [60, 120, 300], (v) => v / 60 + " 分钟") +
          pick("Timeout", "单项超时", range(1, 8), seconds) +
          `<label>检测方式<select data-param="Full" ${forced ? "disabled" : ""}>${choices([false, true], forced || p.Full, (v) => (v ? "每轮全测" : "轮换轻测"))}</select></label>`,
        forced
          ? "非 HTTPS 投票或故障允许部分可达时全测。"
          : p.Full
            ? "每轮并行检测所有参与判断的目标。"
            : "每轮轮换一个 HTTPS 目标，失败时全测。",
      ) +
      card(
        2,
        "Wi-Fi 故障",
        pick("MaxPass", "可达数不超过", range(0, n - 1), count) +
          hits("Failures", "FailWindow") +
          pick("Retry", "异常复查间隔", [15, 30, 60], seconds),
        `${roundLabel(p.Failures, p.FailWindow)}可达 ≤ ${p.MaxPass} 项 → 验证备用`,
      ) +
      card(
        3,
        "验证 " + esc(backupName()),
        pick("BackupVotes", "可达数至少", range(p.MaxPass + 1, n), count) +
          pick("BackupRounds", "连续验证通过", range(1, 5)) +
          `<p>仅在 Wi-Fi 仍满足故障条件时验证。未通过则从头计数，使用异常复查间隔。</p>`,
        `连续 ${p.BackupRounds} 轮可达 ≥ ${p.BackupVotes} 项 → 允许接管`,
      ) +
      card(
        4,
        "恢复 Wi-Fi",
        pick("RecoveryVotes", "可达数至少", range(p.MaxPass + 1, n), count) +
          hits("Recoveries", "RecoveryWindow") +
          pick("RecoveryInterval", "恢复复查间隔", [30, 60, 120], seconds),
        `${roundLabel(p.Recoveries, p.RecoveryWindow)}可达 ≥ ${p.RecoveryVotes} 项 → 切回`,
      );
  }
  $("roundCards").onchange = (e) => {
    const k = e.target.dataset.param;
    p[k] = k === "Full" ? e.target.value === "true" : Number(e.target.value);
    totals();
    renderRounds();
  };
  function tab(rounds) {
    $("targetsTab").classList.toggle("selected", !rounds);
    $("roundsTab").classList.toggle("selected", rounds);
    $("targetPane").hidden = rounds;
    $("roundPane").hidden = !rounds;
    if (rounds) renderRounds();
    else renderTargets();
    dialog.querySelector(".optionsBody").scrollTop = 0;
  }
  $("targetsTab").onclick = () => tab(false);
  $("roundsTab").onclick = () => tab(true);
  $("cancelOptions").onclick = () => dialog.close();
  $("applyOptions").onclick = async () => {
    if (working) return;
    working = true;
    dialog.inert = true;
    const edited = structuredClone(p);
    for (const t of edited.Targets) {
      if (["HTTP", "HTTPS"].includes(t.Protocol))
        t.Address = t.Address.replace(
          new RegExp("^" + t.Protocol + "://", "i"),
          "",
        );
    }
    try {
      await call("ValidateRules", edited);
      if (dialog.open) {
        dialog.close();
        apply(edited);
      }
    } catch (err) {
      $("optionNote").classList.add("error");
      $("optionNote").textContent = String(err);
    } finally {
      dialog.inert = false;
      working = false;
    }
  };
  return (draft, rounds, onApply) => {
    if (working) return;
    p = structuredClone(draft);
    adjusted = false;
    apply = onApply;
    totals();
    tab(rounds);
    dialog.showModal();
  };
})();
