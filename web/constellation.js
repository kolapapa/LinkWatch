const constellation = (() => {
  let theme, selected, seed;
  const times = (n, fn) => Array.from({ length: n }, (_, i) => fn(i)).join(""),
    rand = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  function landscape() {
    let night = theme === 0,
      sea = theme === 1;
    let colors = [
      ["#225074", "#1b4460", "#112c49", "#0b2238"],
      ["#84c9df", "#6ec6ce", "#44acbb", "#228fa7"],
      ["#efa288", "#d47c73", "#ae6378", "#794e6b"],
    ][theme];
    let body = night
      ? `${times(125, (i) => `<circle cx="${rand() * 754}" cy="${rand() * 413}" r="${rand() * 1.35}" fill="white" opacity="${rand() * 0.75}"/>`)}<g style="filter:blur(12px)">${times(54, (i) => `<path d="M-45 ${50 + i * 2}Q153 ${230 - i * 2} 302 ${80 + i * 1.5}T830 ${60 - i * 2}" fill="none" stroke="${i < 26 ? "#19ffbb" : "#478aff"}" stroke-width="4" opacity=".085"/>`)}</g>`
      : `<g opacity=".83">${times(3, (i) => `<circle cx="${sea ? 175 : 533}" cy="${sea ? 131 : 110}" r="${64 + i * 26}" fill="${sea ? "#ffffff" : "#fff9c0"}" opacity="${i ? ".18" : ".94"}"/>`)}</g>`;
    if (sea) {
      body +=
        times(
          4,
          (i) =>
            `<path d="M0 ${326 + i * 33}Q135 ${242 + i * 47} 378 ${332 + i * 35}T754 ${289 + i * 35}V476H0Z" fill="${colors[i]}" opacity=".53"/>`,
        ) +
        times(
          27,
          (i) =>
            `<path d="M0 ${352 + i * 6} Q160 ${241 + i * 10} 355 ${364 + i * 5}T760 ${315 + i * 6}" stroke="#f5ffff" opacity=".5" fill="none"/>`,
        );
    } else {
      body += times(4, (k) => {
        let y = 314 + 37 * k;
        return `<path fill="${colors[k]}" opacity=".8" d="M0 475V${y} ${times(
          170,
          (j) => {
            let x = j * 4.5;
            return `L${x} ${y + 36 * Math.sin(x / 107 + 2 * k) + 12 * Math.sin(x / 44 + k) + 5 * rand()}`;
          },
        )}V475Z"/>`;
      });
    }
    return body;
  }
  // Coordinates are in the same 754 × 475 space as the connection paths.
  const slots = [
    [116, 250, 105, "M377 218 Q246 102 116 222"],
    [632, 144, 106, "M377 218 Q453 49 632 114"],
    [632, 359, 96, "M377 218 Q535 202 632 328"],
    [377, 248, 143],
  ];
  let background;
  function paintDots(canvas) {
    const nodes = [...canvas.parentElement.querySelectorAll(".skyNode")].map(
      (node) => slots[node.dataset.slot],
    );
    const color = getComputedStyle(canvas).color;
    if (background?.color === color && background.count === nodes.length) {
      canvas.replaceWith(background.canvas);
      return;
    }
    const ctx = canvas.getContext("2d");
    ctx.scale(2, 2);
    ctx.fillStyle = color;
    background = { canvas, color, count: nodes.length };
    seed = 49;
    for (let row = 4; row < 475; row += 8) {
      for (let col = 4; col < 754; col += 8) {
        const x = col + (rand() - 0.5) * 1.6,
          y = row + (rand() - 0.5) * 1.6,
          noise =
            14 * Math.sin(x / 34 + y / 42) + 8 * Math.cos(y / 19 - x / 23),
          edge = Math.min(x, 754 - x, y, 475 - y);
        let a = Math.min(1, (edge + noise) / 84);
        for (const [cx, cy, w] of nodes) {
          const distance = Math.hypot(x - cx, (y - cy + 8) * 0.95);
          a = Math.min(a, (distance - w * 0.48 + noise * 0.6) / 63);
        }
        const radius = 1.05 + rand() * 0.65,
          opacity = 0.22 + rand() * 0.26;
        if (rand() > 0.5 + a || a <= 0) continue;
        ctx.globalAlpha = opacity * a;
        ctx.beginPath();
        ctx.arc(x, y, radius * (0.6 + a * 0.4), 0, 2 * Math.PI);
        ctx.fill();
      }
    }
  }
  function linkKind(p) {
    if (!p.Online) return "offline";
    if (!p.Active) return "idle";
    if (p.Path === "直连") return "direct";
    return p.Path.includes("中继") ? "relay" : "idle";
  }
  function wire(p, i) {
    const kind = linkKind(p);
    if (kind === "offline") return "";
    const [x, , , d] = slots[i];
    if (kind === "idle") return `<path class="skyWire idle" d="${d}"/>`;
    // All arcs run from the Mac to a peer with no horizontal reversals.
    return `<g class="skyWire ${kind}">
      <linearGradient id="skyFade${i}" gradientUnits="userSpaceOnUse" x1="377" x2="${x}" y1="0" y2="0">
        <stop offset="0.16" stop-color="currentColor" stop-opacity="0"/>
        <stop offset="0.32" stop-color="currentColor"/>
        <stop offset="0.62" stop-color="currentColor"/>
        <stop offset="0.86" stop-color="currentColor" stop-opacity="0"/>
      </linearGradient>
      <path class="route" d="${d}"/>
      <g class="moving" stroke="url(#skyFade${i})">
        <path d="${d}" stroke-width="14" opacity=".16"/>
        <path d="${d}" stroke-width="6"/>
      </g></g>`;
  }

  function position(x, y) {
    return `left:${x / 7.54}%;top:${y / 4.75}%`;
  }
  const peerLabels = {
    mbp: "MacBook",
    mini: "Mac mini",
    phone: "手机",
    router: "路由器",
    f50pro: "F50 Pro",
    f50: "F50",
    u60pro: "U60 Pro",
    v50: "V50",
    dongle: "有线网卡",
    cpe: "5G CPE",
  };
  function guess(p) {
    if (!p) return devKind("mac");
    if (/ios|android|iphone/i.test(p.OS)) return "phone";
    if (/linux|nas/i.test(p.OS)) return "cpe";
    return /windows/i.test(p.OS) ? "mbp" : "mini";
  }
  function art(p) {
    const kind = state.Config.PeerIcons?.[p?.ID || "@self"];
    return device(
      Object.hasOwn(peerLabels, kind) ? kind : guess(p),
      "skyDevice",
    );
  }
  function peerName(p) {
    return (
      state.Config.PeerAliases?.[p?.ID || "@self"] || p?.Name || "这台 Mac"
    );
  }
  function editPeer(p, save) {
    const id = p?.ID || "@self",
      dialog = $("peerPicker");
    const original = p?.Name || "这台 Mac";
    const alias = $("peerAlias"),
      grid = dialog.querySelector(".peerKinds");
    let chosen = state.Config.PeerIcons?.[id] || "";
    alias.value = state.Config.PeerAliases?.[id] || "";
    $("peerOriginal").textContent =
      `原名：${original} · 仅在本机显示，最多 24 个字符`;
    $("peerError").textContent = "";
    grid.innerHTML = ["", ...Object.keys(peerLabels)]
      .map(
        (k) =>
          `<button type="button" data-kind="${k}" aria-pressed="${chosen === k}">${device(k || guess(p))}${k ? peerLabels[k] : "自动识别"}</button>`,
      )
      .join("");
    grid.onclick = (e) => {
      const b = e.target.closest("button");
      if (!b) return;
      chosen = b.dataset.kind;
      for (const item of grid.children)
        item.setAttribute("aria-pressed", item === b);
    };
    $("peerClose").onclick = () => dialog.close();
    $("peerForm").onsubmit = async (e) => {
      e.preventDefault();
      if ($("peerSave").disabled) return;
      $("peerSave").disabled = true;
      try {
        const name = alias.value.trim();
        await save(id, chosen, name === original ? "" : name);
        dialog.close();
      } catch (error) {
        $("peerError").textContent = String(error);
      } finally {
        $("peerSave").disabled = false;
      }
    };
    dialog.showModal();
  }
  function timeText(us) {
    return us ? `${us < 1000 ? "<1" : Math.round(us / 1000)} ms` : "超时";
  }
  function pingText(us) {
    const ms = Math.round(us / 1000);
    return `<span class="pingTime ${us ? latencyBand(ms) : "severe"}">${esc(timeText(us))}</span>`;
  }
  function latest(p) {
    const rows = p.Samples || [];
    return rows.length ? pingText(rows.at(-1).US) : "未采样";
  }
  function chart(p, small = false) {
    const rows = p.Samples || [],
      valid = rows.filter((r) => r.US > 0);
    if (!valid.length)
      return small
        ? ""
        : `<div class="noTrend">${rows.length ? "尚未收到回复" : "Ping 后显示实测延迟"}</div>`;
    const w = small ? 86 : 306,
      h = small ? 26 : 120,
      lo = Math.min(...valid.map((r) => r.US)),
      hi = Math.max(...valid.map((r) => r.US)),
      x = (j) =>
        rows.length === 1 ? w / 2 : 5 + (j * (w - 10)) / (rows.length - 1),
      y = (r) =>
        h -
        6 -
        (h - 14) * (0.13 + (0.87 * (r.US - lo)) / Math.max(1000, hi - lo));
    let line = "",
      points = "";
    rows.forEach((r, j) => {
      const px = x(j);
      if (!r.US) {
        points += `<circle cx="${px}" cy="${h - 4}" r="3" fill="var(--red)"/>`;
        return;
      }
      line += `${rows[j - 1]?.US ? "L" : "M"}${px} ${y(r)}`;
      if (j === rows.length - 1 || !rows[j - 1]?.US || !rows[j + 1]?.US)
        points += `<circle cx="${px}" cy="${y(r)}" r="${small ? 2 : 3}" fill="var(--path)"/>`;
    });
    return `<svg class="${small ? "tinyTrend" : "skyChart"}" viewBox="0 0 ${w} ${h}" aria-label="最近 ${rows.length} 次 Ping，红点为超时">${small ? "" : times(4, (j) => `<path d="M3 ${12 + j * 31}H302" stroke="var(--line)" stroke-dasharray="4 4"/>`) + times(9, (j) => `<path d="${line}" transform="translate(0 ${j * 4 + 4})" fill="none" stroke="var(--path)" opacity="${0.23 - j * 0.023}"/>`)}<path d="${line}" stroke="var(--path)" stroke-width="${small ? 1.4 : 2.4}" fill="none" stroke-linejoin="round"/>${points}</svg>`;
  }
  function details(p, star, pings) {
    if (!p) return "";
    const samples = p.Samples || [],
      sorted = samples
        .filter((v) => v.US)
        .map((v) => v.US)
        .sort((a, b) => a - b),
      mid = Math.floor(sorted.length / 2),
      median = sorted.length
        ? (sorted[mid] + sorted[Math.floor((sorted.length - 1) / 2)]) / 2
        : 0,
      diffs = [];
    samples.forEach((s, i) => {
      if (s.US && samples[i - 1]?.US)
        diffs.push(Math.abs(s.US - samples[i - 1].US));
    });
    const last = samples.at(-1),
      facts = [
        ["中位数", median ? pingText(median) : "—"],
        [
          "抖动",
          diffs.length
            ? (diffs.reduce((a, b) => a + b, 0) / diffs.length / 1000).toFixed(
                1,
              ) + " ms"
            : "—",
        ],
        [
          "超时率",
          samples.length
            ? Math.round(100 * (1 - sorted.length / samples.length)) + "%"
            : "—",
        ],
      ];
    return `<div class="skySide"><div class="spread"><strong>${esc(p.Online ? p.Path : "离线")}</strong>${star("peer", p.ID)}</div><div class="identity"><button class="changePeerIcon" data-icon-peer="${esc(p.ID)}" title="编辑设备别名与图标" aria-label="编辑设备别名与图标">${art(p)}</button><div><h2 title="${esc(p.Name)}">${esc(peerName(p))}</h2><small>${esc(p.OS)} · ${p.Online ? "在线" : p.Seen ? "上次在线 " + when(p.Seen, true) : "离线"}</small></div></div><div class="spread"><button class="text" data-copy="${esc(p.IP)}" title="复制 IP">${esc(p.IP)} ⧉</button>${p.DNS ? `<button class="text" data-copy="${esc(p.DNS)}">复制域名</button>` : ""}</div><div class="chartHead spread"><b>${latest(p)}</b><small>最近 ${samples.length} 次 Ping</small></div>${chart(p)}<small>${esc(pings.get(p.ID) || (last ? when(last.At, true) + " · " + last.Path : "仅统计本次运行的样本"))}</small><div class="facts" title="抖动为相邻成功样本延迟差的绝对值均值。超时率只统计明确超时或有响应的 Ping。">${facts.map(([k, v]) => `<div><small>${k}</small><b>${v}</b></div>`).join("")}</div><button class="primary" data-ping="${esc(p.ID)}" ${p.Online ? "" : "disabled"}>${icon("pulse")} Ping 测试</button></div>`;
  }
  function map(peers, total, online) {
    const nodes = [...peers.map((p, i) => [p, i]), [null, 3]];
    return `<div class="skyScene skySurface">
      <canvas class="skyArt" width="1508" height="950" aria-hidden="true"></canvas>
      <svg class="skyArt" aria-hidden="true" viewBox="0 0 754 475">${peers.map(wire).join("")}</svg>
      <button class="skyCount" data-view="devices"><b>${online}</b> / ${total} 在线　›</button>${nodes
        .map(([p, i]) => {
          const [x, y, w] = slots[i];
          return `<button class="skyNode ${selected === i ? "chosen" : ""}" data-slot="${i}" style="${position(x, y)};width:${w / 7.54}%" ${p ? `data-peer="${esc(p.ID)}" aria-pressed="${selected === i}"` : 'data-icon-peer="@self" aria-label="编辑这台 Mac 的别名与图标"'}>
            ${art(p)}
            <span title="${esc(p?.Name || "这台 Mac")}">${esc(peerName(p))}</span>${p ? delay(p) : ""}</button>`;
        })
        .join(
          "",
        )}<div class="skyKey">━ 直连　<span>┄ 中继</span>　<span class="idle">┈ 待检测</span></div></div>`;
  }
  function delay(p) {
    const kind = linkKind(p);
    const label =
      kind === "offline"
        ? "离线"
        : kind === "idle"
          ? "待检测"
          : esc(p.Path) + (p.Samples?.length ? " · " + latest(p) : "");
    return `<small class="skyDelay ${kind}">${label}</small>`;
  }
  function card(p, current, big) {
    if (big) {
      const path = p.Online ? p.Path : "离线";
      return `<button class="skyTile ${current ? "chosen" : ""}" data-peer="${esc(p.ID)}" aria-pressed="${current}">
        ${art(p)}<span class="peerIdentity"><b title="${esc(p.Name)}">${esc(peerName(p))}</b><small>${esc(p.OS || "未知系统")} · ${p.Online ? "在线" : "离线"}</small></span>
        <span class="peerRoute ${linkKind(p)}">${esc(path)}</span>
        <span class="peerTrend">${chart(p, true)}</span><strong>${latest(p)}</strong></button>`;
    }
    return `<button class="skyTile ${current ? "chosen" : ""}" data-peer="${esc(p.ID)}" aria-pressed="${current}"><div class="identity">${art(p)}<div><b title="${esc(p.Name)}">${esc(peerName(p))}</b><small>${esc(p.Path)}</small></div></div><div class="spread"><strong>${latest(p)}</strong>${chart(p, true)}</div></button>`;
  }
  function prepare() {
    seed = 49;
    theme =
      { aurora: 0, sea: 1, apricot: 2 }[
        document.documentElement.dataset.theme
      ] ?? 0;
  }
  function peersView(devices, id, big, star, pings) {
    prepare();
    const p = devices.find((v) => v.ID === id) || devices[0];
    let shown = devices.slice(0, 3);
    if (!shown.includes(p)) shown[2] = p;
    selected = shown.indexOf(p);
    return `<div class="skyGrid"><div>${big ? "" : map(shown, devices.length, devices.filter((v) => v.Online).length)}<div class="skyTiles ${big ? "catalog" : ""}">${(big ? devices : shown).map((v) => card(v, v === p, big)).join("")}</div></div>${details(p, star, pings)}</div>`;
  }
  function diagnostic(content) {
    prepare();
    return `<div class="skyDiagnostic"><svg class="skyArt" viewBox="0 0 754 475" preserveAspectRatio="xMidYMid slice">${landscape()}</svg>${content}</div>`;
  }
  return { peersView, diagnostic, paintDots, editPeer };
})();
