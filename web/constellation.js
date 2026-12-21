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
  function globe() {
    let mesh = "";
    for (let i = 0; i <= 49; i++) {
      let t = (i / 49) * Math.PI;
      for (let j = 0; j < 57; j++) {
        let a = (j / 56) * Math.PI,
          x = Math.sin(t) * Math.cos(a),
          y = Math.cos(t);
        if (rand() < 0.08) continue;
        mesh += `M${(377 + (x * 0.94 - y * 0.34) * 192).toFixed(1)} ${(224 + (x * 0.34 + y * 0.94) * 192).toFixed(1)}h.12`;
      }
    }
    return `<defs><radialGradient id="ball" cx=".4" cy=".3" r=".75"><stop stop-color="var(--light)" stop-opacity="${theme ? 0.53 : 0.04}"/><stop offset=".76" stop-color="var(--halo)" stop-opacity=".10"/><stop offset=".98" stop-color="var(--halo)" stop-opacity=".44"/></radialGradient></defs><circle cx="377" cy="224" r="192" fill="url(#ball)" stroke="var(--light)" stroke-opacity=".45"/><path d="${mesh}" stroke="${theme ? "var(--path)" : "#a3f7ff"}" opacity=".26" stroke-width="1.65" stroke-linecap="round"/>${times(3, (i) => `<ellipse cx="377" cy="232" rx="${278 + i * 33}" ry="${97 + i * 22}" transform="rotate(-14 377 232)" stroke="var(--light)" stroke-opacity="${theme ? 0.8 : 0.24}" fill="none"/>`)}`;
  }
  function flowing(d, i, relay) {
    let c = relay ? "var(--via)" : "var(--path)";
    return `<path d="${d}" stroke="${c}" stroke-width="10" fill="none" style="filter:blur(5px)" opacity=".25"/><path d="${d}" stroke="${c}" stroke-width="${i === selected ? 3 : 2}" stroke-dasharray="${relay ? "6 6" : "none"}" fill="none"/>${`<path d="${d}" class="moving" stroke="var(--light)" stroke-width="3" fill="none"/>`}`;
  }

  function position(x, y) {
    return `left:${x / 7.54}%;top:${y / 4.75}%`;
  }
  function art(p) {
    return device(
      /ios|android|iphone/i.test(p.OS)
        ? "phone"
        : /linux|nas/i.test(p.OS)
          ? "cpe"
          : /windows/i.test(p.OS)
            ? "mbp"
            : "mini",
      "skyDevice",
    );
  }
  function timeText(us) {
    return us ? `${us < 1000 ? "<1" : Math.round(us / 1000)} ms` : "超时";
  }
  function latest(p) {
    const rows = p.Samples || [];
    return rows.length ? timeText(rows.at(-1).US) : "未采样";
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
        ["中位数", median ? timeText(median) : "—"],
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
    return `<div class="skySide"><div class="spread"><strong>${esc(p.Online ? p.Path : "离线")}</strong>${star("peer", p.ID)}</div><div class="identity">${art(p)}<div><h2>${esc(p.Name)}</h2><small>${esc(p.OS)} · ${p.Online ? "在线" : p.Seen ? "上次在线 " + when(p.Seen, true) : "离线"}</small></div></div><div class="spread"><button class="text" data-copy="${esc(p.IP)}" title="复制 IP">${esc(p.IP)} ⧉</button>${p.DNS ? `<button class="text" data-copy="${esc(p.DNS)}">复制域名</button>` : ""}</div><div class="chartHead spread"><b>${esc(latest(p))}</b><small>最近 ${samples.length} 次 Ping</small></div>${chart(p)}<small>${esc(pings.get(p.ID) || (last ? when(last.At, true) + " · " + last.Path : "仅统计本次运行的样本"))}</small><div class="facts" title="抖动为相邻成功样本延迟差的绝对值均值。超时率只统计明确超时或有响应的 Ping。">${facts.map(([k, v]) => `<div><small>${k}</small><b>${esc(v)}</b></div>`).join("")}</div><button class="primary" data-ping="${esc(p.ID)}" ${p.Online ? "" : "disabled"}>${icon("pulse")} Ping 测试</button></div>`;
  }
  function map(peers, total, online) {
    const pos = [
        [110, 246, 103],
        [632, 142, 110],
        [631, 362, 85],
        [377, 245, 151],
      ],
      paths = [
        "M355 237Q236 143 106 245",
        "M401 221Q485 76 631 142",
        "M404 243Q493 368 634 361",
      ];
    const nodes = [...peers.map((p, i) => [p, i]), [null, 3]];
    return `<div class="skyScene"><svg class="skyArt" viewBox="0 0 754 475">${landscape()}${globe()}${peers.map((p, i) => (p.Online && p.Active && p.Path !== "待检测" ? flowing(paths[i], i, p.Path.includes("中继")) : "")).join("")}${nodes
      .map(([p, i]) => {
        let [x, y, w] = pos[i];
        return `<g transform="translate(${x},${y})">${times(3, (j) => `<ellipse rx="${w * 0.52 + j * 10}" ry="${w * 0.16 + j * 4}" fill="none" stroke="${i === selected ? "var(--path)" : "var(--light)"}" opacity="${1 - j * 0.29}" stroke-width="${i === selected ? 2 : 1.4}"/>`)}</g>`;
      })
      .join(
        "",
      )}</svg><button class="skyCount" data-view="devices"><b>${online}</b> / ${total} 在线　›</button>${nodes
      .map(([p, i]) => {
        const [x, y, w] = pos[i];
        return `<button class="skyNode ${selected === i ? "chosen" : ""}" style="${position(x, y + 6)};width:${w / 7.54}%" ${p ? `data-peer="${esc(p.ID)}"` : "disabled"}>${p ? art(p) : device("mac", "skyDevice")}<span>${p ? esc(p.Name) : "这台 Mac"}</span></button>`;
      })
      .join("")}${peers
      .map((p, i) => {
        const [x, y] = [
          [220, 190],
          [469, 119],
          [493, 335],
        ][i];
        return `<span class="skyDelay" style="${position(x, y)};color:${p.Path.includes("中继") ? "var(--via)" : "var(--path)"}">${esc(!p.Online ? "离线" : p.Active && p.Path !== "待检测" ? p.Path + (p.Samples?.length ? " · " + latest(p) : "") : "待检测")}</span>`;
      })
      .join("")}<div class="skyKey">━ 直连　<span>┄ 中继</span></div></div>`;
  }
  function card(p, current, big) {
    return `<button class="skyTile ${current ? "chosen" : ""} ${big ? "large" : ""}" data-peer="${esc(p.ID)}" aria-pressed="${current}"><div class="identity">${art(p)}<div><b>${esc(p.Name)}</b><small>${esc(p.Path)}</small></div></div><div class="spread"><strong>${esc(latest(p))}</strong>${chart(p, true)}</div></button>`;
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
  function relayView(regions, code, home, tests, star) {
    prepare();
    const r =
      regions.find((v) => v.Code === code) ||
      regions.find((v) => v.Code === home) ||
      regions[0];
    const visible = [r, ...regions.filter((x) => x !== r)].slice(0, 4);
    const result = tests.get(r.Code);
    return `<div class="skyGrid"><div class="skyScene"><svg class="skyArt" viewBox="0 0 754 475">${landscape()}${globe()}</svg>${visible
      .map(
        (v, i) =>
          `<button class="skyRegion ${i === 0 ? "chosen" : ""}" data-region="${esc(v.Code)}" style="${position(
            ...[
              [365, 121],
              [165, 261],
              [584, 210],
              [397, 365],
            ][i],
          )}">${esc(v.Name || v.Code)}${v.Code === home ? " · 首选" : ""}</button>`,
      )
      .join(
        "",
      )}</div><div class="skySide"><div class="spread"><h2>${esc(r.Name || r.Code)}</h2>${star("region", r.Code)}</div>${device("globe", "skyWorld")}<small>${esc(r.Code)} · ${esc(r.Source)} · ${r.Nodes.length} 个地址</small><p>${esc(result || "尚未检测")}</p><button class="primary" data-compare="${esc(r.Code)}">双线 TCP 对比</button><p>会使用少量备用流量。节点位置仅作示意，选择节点不会更改首选中继。</p></div></div>`;
  }
  function diagnostic(content) {
    prepare();
    return `<div class="skyDiagnostic"><svg class="skyArt" viewBox="0 0 754 475" preserveAspectRatio="xMidYMid slice">${landscape()}</svg>${content}</div>`;
  }
  return { peersView, relayView, diagnostic };
})();
