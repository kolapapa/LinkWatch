const overview = (() => {
  let single,
    frames,
    clock,
    elapsed = 0,
    lastTick,
    info = "",
    active = "";
  const paths = {
    single: "M110 106H690",
    WiFi: "M110 106C235 106 180 52 300 52H500C620 52 565 106 690 106",
    USB: "M110 106C235 106 180 160 300 160H500C620 160 565 106 690 106",
  };
  function wire(id, key, status, live) {
    const group = $(id);
    for (const p of group.children) p.setAttribute("d", paths[key]);
    group.setAttribute("class", `${status} ${live ? "selected" : ""}`);
  }
  function node(id, kind, title, value, status = "", live = false) {
    const b = $(id);
    b.className = `${status} ${live ? "selected" : ""}`;
    b.disabled = !!frames;
    b.title = title + " · " + value;
    b.innerHTML = `${device(kind, "mapArt")}<span><strong>${esc(title)}</strong><small>${esc(value)}</small></span>`;
  }
  function showInfo(key) {
    info = key;
    const n = state.Net;
    $("mapInfo").hidden = !key;
    $("mapInfo").textContent =
      key === "Mac"
        ? `本机 IPv4 · Wi-Fi ${n.WiFi.IP || "—"} · 备用 ${n.USB.IP || "—"}`
        : `系统默认接口 ${n.Default || "—"} · ${n.Guard || "路由检查正常"}`;
  }
  function inspect(key) {
    const detail = $("d" + key);
    if (detail) detail.open = true;
    const panel =
      key === "USB"
        ? $("links").lastElementChild
        : $("links").firstElementChild;
    panel.scrollIntoView({ block: "nearest" });
    detail?.querySelector("summary").focus({ preventScroll: true });
  }
  function tick() {
    if (frames || single || !state) return;
    const expired =
      state.BackupExpires && Date.now() / 1000 >= state.BackupExpires;
    const status = expired ? "待验证" : state.BackupStatus;
    $("readyState").textContent = `备用 · ${status || "待验证"}`;
    $("readyState").dataset.status = status;
    $("readyWhy").textContent = expired
      ? "请重新核对当前网络"
      : state.BackupReason;
    $("outletNote").textContent = $("readyWhy").textContent;
  }
  let expanded = false;
  function plot(route, now) {
    const start = now - 3600;
    const samples = rows.filter(
      (r) => r.Kind === "巡检" && r.At >= start && r.At <= now,
    );
    const valid = samples.filter(
      (r) => r.WiFi.State && r.WiFi.State !== "unknown",
    );
    const passed = valid.filter((r) => r.WiFi.State === "ok").length;
    $("wifiPct").textContent = valid.length
      ? ((100 * passed) / valid.length).toFixed(1)
      : "—";
    const points = route
      ? samples
          .reverse()
          .map((r) => ({
            at: r.At,
            interval: r.Interval || 60,
            ms: latency(r[route]),
          }))
      : [];
    const peak = Math.max(0, ...points.map((p) => p.ms || 0));
    const scale = Math.max(50, Math.ceil(peak / 50) * 50);
    $("noSamples").hidden = peak > 0;
    $("plotScale").textContent = peak ? `峰值 ${peak} ms` : "";
    const paths = [];
    let prev;
    for (const p of points) {
      if (p.ms) {
        if (!prev?.ms || p.at - prev.at > prev.interval + 20) paths.push([]);
        paths
          .at(-1)
          .push(
            `${(540 * (p.at - start)) / 3600},${132 - (128 * p.ms) / scale}`,
          );
      }
      prev = p;
    }
    $("plot").querySelector("svg").innerHTML = paths
      .map((path) => {
        const [x, y] = path.at(-1).split(",");
        return `<polyline points="${path.join(" ")}"/><circle cx="${x}" cy="${y}" r="3"/>`;
      })
      .join("");
  }
  function focus(route) {
    const c = state[route],
      now = Math.floor(Date.now() / 1000);
    const name =
      route === "USB"
        ? backupName()
        : route === "WiFi"
          ? "Wi-Fi"
          : state.Route || "等待网络";
    const fresh =
      c?.At && now - c.At <= (state.Last.Delay || state.Config.Interval) + 65;
    const label = !state.Config.Monitor
      ? "监测已暂停"
      : !route
        ? "系统选路"
        : !fresh
          ? "待确认"
          : c.State === "ok"
            ? route === "USB" && state.Owned
              ? "备用已接管"
              : "连接正常"
            : labels[c.State] || "待确认";
    $("focus").classList.toggle("usingBackup", route === "USB");
    $("focus").classList.toggle(
      "failed",
      !!fresh && ["down", "absent"].includes(c.State),
    );
    $("headline").textContent = label;
    $("outletLabel").textContent = name + " · 当前出口";
    $("outletNote").textContent = single
      ? "单线路监测"
      : $("readyWhy").textContent;
    $("delay").textContent = fresh ? (latency(c) ?? "—") : "—";
    if (!route || route !== active)
      $("rx").textContent = $("tx").textContent = "—";
    plot(route, now);
  }
  function render(isSingle) {
    single = isSingle;
    if ($("home").hidden && frames) stop();
    const demo = !!frames,
      solo = single && !demo;
    const n = state.Net;
    const index = Math.min(4, Math.floor(elapsed / 3));
    const frame = frames?.[index];
    const route = demo
      ? frame.Owned
        ? "USB"
        : "WiFi"
      : ["WiFi", "USB"].find((k) => n.Default && n[k].Device === n.Default) ||
        "";
    const name = demo ? "5G 备用" : backupName();
    const compact =
      !expanded && !demo && document.documentElement.dataset.theme !== "sea";
    $("home").classList.toggle("compact", compact);
    $("focus").hidden = demo;
    if (!demo && !$("home").hidden) focus(route);
    $("mapToggle").hidden =
      demo || document.documentElement.dataset.theme === "sea";
    $("mapToggle").textContent = expanded ? "收起拓扑" : "查看拓扑";
    $("mapToggle").setAttribute("aria-expanded", expanded);
    $("topology").classList.toggle("solo", solo);
    $("topology").classList.toggle("paused", demo && !clock);
    $("mapTitle").textContent = demo ? "模拟演示" : "当前出口";
    $("mapRoute").textContent = demo
      ? frame.Owned
        ? name
        : "Wi-Fi"
      : state.Route || "读取中";
    $("mapLive").hidden = $("demoStart").hidden = demo;
    $("mapDemo").hidden = $("demoNote").hidden = $("demoExit").hidden = !demo;
    $("addBackup").hidden = !solo;
    $("verifyBackup").hidden = solo;
    $("verifyBackup").disabled = !!busy || (state.Busy && state.Manual);
    $("mapUSB").hidden = solo;
    if (solo) {
      $("readyState").textContent = "单线路监测";
      $("readyState").dataset.status = "";
      $("readyWhy").textContent = "连接手机热点或有线网卡可启用自动切换";
    } else tick();
    if (demo) {
      $("demoCaption").textContent = frame.Decision.Reason;
      $("demoPause").disabled = elapsed >= 15;
      $("demoPause").textContent =
        elapsed >= 15 ? "已结束" : clock ? "暂停" : "继续";
    }
    const rate =
      !demo && route && active === route
        ? $("mapMac").querySelector("small")?.textContent
        : "";
    active = demo ? "" : route;
    node(
      "mapMac",
      "mac",
      "我的 Mac",
      demo ? "模拟设备" : rate || (route ? "采样中…" : "—"),
    );
    node(
      "mapGlobe",
      "globe",
      "互联网",
      demo ? "模拟公网" : n.Default || "无默认出口",
    );
    for (const key of ["WiFi", "USB"]) {
      const wifi = key === "WiFi",
        live = key === route;
      const c = state[key],
        ms = latency(c);
      const status = demo
        ? wifi && (index === 1 || index === 2)
          ? "down"
          : "ok"
        : !n[key].IP
          ? "absent"
          : c.State || "empty";
      const stale =
        !demo &&
        c.At &&
        status !== "absent" &&
        (!state.Config.Monitor ||
          Date.now() / 1000 - c.At >
            (state.Last.Delay || state.Config.Interval) + 65);
      const value = `${stale ? "上次 " : ""}${labels[status]}${!demo && ms ? ` · ${ms} ms` : ""}`;
      node(
        "map" + key,
        wifi ? "router" : demo ? "f50pro" : "backup",
        wifi ? "Wi-Fi" : name,
        value,
        status,
        live,
      );
      wire(
        wifi ? "wifiPath" : "backupPath",
        solo && wifi ? "single" : key,
        stale ? "empty" : status,
        live,
      );
    }
    showInfo(demo ? "" : info);
  }
  function stop() {
    clearInterval(clock);
    clock = frames = null;
    elapsed = 0;
  }
  function play() {
    lastTick = performance.now();
    clock = setInterval(() => {
      const now = performance.now();
      const before = Math.floor(elapsed / 3);
      elapsed = Math.min(15, elapsed + (now - lastTick) / 1000);
      lastTick = now;
      $("demoTime").value = elapsed;
      if (elapsed >= 15) {
        clearInterval(clock);
        clock = null;
      }
      if (before !== Math.floor(elapsed / 3)) render(single);
    }, 100);
    render(single);
  }
  function pause() {
    clearInterval(clock);
    clock = null;
    render(single);
  }
  async function start() {
    $("demoStart").disabled = true;
    try {
      const p = await call("Defaults");
      const votes = p.Targets.filter((t) => t.Mode === "vote").length;
      const result = await call(
        "Simulate",
        p,
        [votes, 0, 0, votes, votes].map((WiFi) => ({
          WiFi,
          USB: votes,
          VPN: false,
        })),
      );
      if ($("home").hidden || document.hidden) return;
      frames = result;
      $("demoTime").value = elapsed = 0;
      play();
    } catch (err) {
      toast(String(err));
    } finally {
      $("demoStart").disabled = false;
    }
  }
  async function rates() {
    if (document.hidden) return;
    if (!$("cockpit").hidden) return cockpit.sample();
    if (!active || $("home").hidden) return;
    const key = active;
    try {
      const r = await call("Rates");
      if (key !== active) return;
      if (!r.OK) {
        $("rx").textContent = $("tx").textContent = "—";
        $("mapMac").querySelector("small").textContent = "采样中…";
        return;
      }
      const v = r[key];
      $("rx").textContent = (v.Down / 8).toFixed(1);
      $("tx").textContent = (v.Up / 8).toFixed(1);
      $("mapMac").querySelector("small").textContent =
        `↓${(v.Down / 8).toFixed(1)} ↑${(v.Up / 8).toFixed(1)} MB/s`;
    } catch {
      if (key === active) {
        $("rx").textContent = $("tx").textContent = "—";
        $("mapMac").querySelector("small").textContent = "速率不可用";
      }
    }
  }
  document.addEventListener("DOMContentLoaded", () => {
    $("mapToggle").onclick = () => {
      expanded = !expanded;
      render(single);
    };
    $("verifyBackup").onclick = () => run("Check");
    $("addBackup").addEventListener("click", () => $("backup").focus());
    for (const key of ["WiFi", "USB"])
      $("map" + key).onclick = () => inspect(key);
    for (const key of ["Mac", "Globe"])
      $("map" + key).onclick = () => showInfo(info === key ? "" : key);
    $("demoStart").onclick = start;
    $("demoExit").onclick = () => {
      stop();
      render(single);
    };
    $("demoPause").onclick = () => (clock ? pause() : play());
    $("demoReplay").onclick = () => {
      clearInterval(clock);
      $("demoTime").value = elapsed = 0;
      play();
    };
    document.addEventListener("visibilitychange", () => {
      $("topology").classList.toggle("sleep", document.hidden);
      if (document.hidden && clock) pause();
    });
    setInterval(rates, 1000);
  });
  return { render, tick };
})();
