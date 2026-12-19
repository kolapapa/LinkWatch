const insights = (() => {
  const percent = (n, total) =>
    total ? `${((100 * n) / total).toFixed(1)}%` : "—";
  const hour = (h) => `${String(h).padStart(2, "0")}:00`;
  function week(report) {
    const w = report.Week,
      wifi = w.WiFi,
      events = report.Events || [],
      a = w.PairedWiFi,
      b = w.PairedBackup;
    if (!wifi.Valid && !w.Unknown)
      return '<div class="healthBlank">最近 7 天没有定时巡检记录。开启定时监测后，周报会随巡检更新。</div>';
    const volume = w.SessionCount
      ? w.Bytes >= 1e9
        ? `${(w.Bytes / 1e9).toFixed(2)} GB`
        : `${(w.Bytes / 1e6).toFixed(1)} MB`
      : "—";
    const stat = (name, value, detail) =>
      `<div><small>${name}</small><strong>${value}</strong><small>${detail}</small></div>`;
    const rank =
      a.Valid < 10
        ? "不足 10 轮，暂不排名"
        : a.Good === b.Good
          ? "正常率相同"
          : `${a.Good > b.Good ? "Wi-Fi" : "备用"} 正常率较高`;
    const line = (name, s) =>
      `<div class="pairScore"><span>${name}</span><div><i style="width:${s.Valid ? (s.Good / s.Valid) * 100 : 0}%"></i></div><b>${percent(s.Good, s.Valid)}</b></div>`;
    const worst = w.Hours[w.Peak];
    const peak = worst
      ? `${hour(w.Peak)} 起的一小时异常占比最高 · ${worst.Valid - worst.Good}/${worst.Valid} 轮`
      : "没有达到分析门槛的异常时段";
    let tip = "目前没有明显异常。继续定时监测，观察常用时段的变化。";
    if (w.Blocked)
      tip = `记录到 ${w.Blocked} 轮切换受阻。先在故障复盘中查看保护条件和操作结果，再核对系统网络服务顺序。`;
    else if (w.Absent)
      tip = `有 ${w.Absent} 轮 Wi-Fi 未连接。若当时并非主动断开，请检查自动加入和路由器供电。`;
    else if (worst)
      tip = `建议在 ${hour(w.Peak)} 至 ${hour((w.Peak + 1) % 24)} 复测网关和网页，区分本地连接问题与公网异常。`;
    else if (w.Unknown)
      tip = `有 ${w.Unknown} 轮结果不确定。请用网络体检检查网卡绑定、DNS 与证书提示。`;
    else if (wifi.Valid > wifi.Good)
      tip = "已有异常记录。展开故障复盘，检查当时的主检测目标和备用验证结果。";
    return `<div class="weekView"><div class="heading"><h2>最近 7 天</h2><div class="space"></div><small>仅定时巡检 · ${wifi.Valid} 轮有效 · ${w.Unknown} 轮未知</small></div>
 <article class="weekStats">${stat("Wi-Fi 可用率", percent(wifi.Good, wifi.Valid), `${wifi.Good} 轮正常`)}${stat("Wi-Fi 事件", events.length + " 起", `${w.Recovered} 起确认恢复`)}${stat("成功接管", w.Takes + " 次", `${w.Blocked} 轮切换受阻`)}${stat("接管用量", volume, w.Limited ? "仅最近 20 段" : `本周期开启 ${w.SessionCount} 段`)}</article>
 <article class="hourReport"><div class="heading"><h2>异常时段</h2><div class="space"></div><small id="hourReadout">${peak}</small></div><div class="weekBars">${w.Hours.map(
   (h, i) => {
     const bad = h.Valid - h.Good,
       desc = `${hour(i)} · ${bad}/${h.Valid} 轮异常 · ${percent(bad, h.Valid)}`;
     return `<button data-hour="${i}" data-desc="${desc}" title="${desc}" aria-label="${desc}" class="${!h.Valid ? "missing" : bad ? "problem" : ""}"><span><i style="height:${h.Valid ? Math.max(4, (100 * bad) / h.Valid) : 0}%"></i></span>${String(i).padStart(2, "0")}</button>`;
   },
 ).join(
   "",
 )}</div><small>按本地小时汇总。灰色无样本，部分可达、故障和未连接计为异常。每小时至少 10 轮且异常 ≥ 2 轮才参与排序。</small></article>
 <div class="weekPair"><article><div class="heading"><h2>双线同轮对比</h2><div class="space"></div><small>${rank}</small></div>${line("Wi-Fi", a)}${line("备用", b)}<small>${a.Valid} 轮主检测目标一致。备用常在故障时验证，仅反映这些轮次。</small></article>
 <article><h2>排查建议</h2><p>${tip}</p><button class="text" data-jump="${events.length ? "events" : "exam"}">${events.length ? "查看故障复盘" : "查看网络体检"} →</button></article></div></div>`;
  }
  let frames = [],
    key = 0,
    index = 0,
    timer = 0;
  function pause() {
    clearInterval(timer);
    timer = 0;
    if ($("playRound"))
      $("playRound").textContent =
        index === frames.length - 1 ? "重播" : "播放";
    $("roundBoard")?.classList.remove("playing");
  }
  function draw() {
    const r = frames[index];
    if (!r || !$("roundBoard")) return pause();
    const t = r.Trace,
      after = t?.After;
    $("roundPosition").textContent =
      `${index + 1} / ${frames.length} · ${when(r.At, true)}`;
    $("roundSlider").value = index;
    $("roundPrev").disabled = index === 0;
    $("roundNext").disabled = index === frames.length - 1;
    $("roundAction").textContent =
      r.At < key ? "异常前一轮" : r.Action || labels[r.WiFi.State] || "未测";
    $("roundText").textContent = r.Note || t?.Guard || "没有保存本轮说明";
    $("roundRoute").textContent = t ? `${t.Before} → ${t.After}` : "出口未记录";
    for (const [id, name] of [
      ["WiFi", "Wi-Fi"],
      ["USB", "备用"],
    ]) {
      const c = r[id],
        active = after === name;
      $("round" + id).classList.toggle("active", active);
      $("round" + id).dataset.status = c.State || "empty";
      $("round" + id + "State").textContent = labels[c.State] || "未测";
      $("wire" + id).setAttribute("class", active ? "active" : "");
    }
    if (index === frames.length - 1) pause();
    else $("playRound").textContent = timer ? "暂停" : "播放";
  }
  function mount(event, samples) {
    if (!samples.length) {
      pause();
      return "";
    }
    if (key !== event.Start) {
      pause();
      key = event.Start;
      index = 0;
    }
    frames = samples;
    index = Math.min(index, frames.length - 1);
    const node = (id, kind, name) =>
      `<div id="round${id}" class="roundNode">${device(kind, "roundIcon")}<div><b>${name}</b><small id="round${id}State"></small></div></div>`;
    return `<div id="roundBoard" class="${timer ? "playing" : ""}"><div class="heading"><b>故障回放</b><div class="space"></div><small id="roundPosition"></small></div>
 <div class="roundMap"><svg viewBox="0 0 600 160" preserveAspectRatio="none" aria-hidden="true"><path id="wireWiFi" d="M70 80 C150 80 130 33 210 33 H390 C470 33 450 80 530 80"/><path id="wireUSB" d="M70 80 C150 80 130 127 210 127 H390 C470 127 450 80 530 80"/></svg><div class="roundEnd">${device("mac", "roundIcon")}Mac</div>${node("WiFi", "router", "Wi-Fi")}${node("USB", "dongle", "备用")}<div class="roundEnd">${device("globe", "roundIcon")}互联网</div></div>
 <div class="heading"><strong id="roundAction"></strong><div class="space"></div><small id="roundRoute"></small></div><p id="roundText"></p>
 <div class="heading roundTools"><button class="text" id="roundPrev" aria-label="上一轮">◀</button><button class="primary" id="playRound" ${frames.length === 1 ? "disabled" : ""}>播放</button><button class="text" id="roundNext" aria-label="下一轮">▶</button><input id="roundSlider" aria-label="回放轮次" type="range" min="0" max="${frames.length - 1}" step="1"></div><small>每 2 秒一轮 · 亮线为当轮结束时的默认出口，设备为示意图。</small></div>`;
  }
  function bind() {
    if (!$("roundBoard")) {
      pause();
      frames = [];
      key = 0;
      return;
    }
    $("roundSlider").oninput = (e) => {
      pause();
      index = Number(e.target.value);
      draw();
    };
    $("roundPrev").onclick = () => {
      pause();
      index--;
      draw();
    };
    $("roundNext").onclick = () => {
      pause();
      index++;
      draw();
    };
    $("playRound").onclick = () => {
      if (timer) return pause();
      if (index === frames.length - 1) index = 0;
      timer = setInterval(() => {
        if (document.hidden || $("health").hidden) return pause();
        index++;
        draw();
      }, 2000);
      $("roundBoard").classList.add("playing");
      draw();
    };
    draw();
  }
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) pause();
  });
  document.addEventListener("DOMContentLoaded", () => {
    const c = $("healthContent");
    const inspect = (e) => {
      const h = e.target.closest("[data-hour]");
      if (h) $("hourReadout").textContent = h.dataset.desc;
    };
    c.addEventListener("mouseover", inspect);
    c.addEventListener("focusin", inspect);
    c.addEventListener("click", inspect);
  });
  return { week, mount, bind, pause };
})();
