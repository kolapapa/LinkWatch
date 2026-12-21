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
  const surfaces = new Map();
  function ticks(radius, n) {
    return times(
      n,
      (i) =>
        `<path d="M0 ${-radius}v${i % 10 ? 3 : 10}" transform="rotate(${(360 * i) / n})" stroke="currentColor" opacity="${i % 10 ? 0.34 : 0.75}" stroke-width="${i % 10 ? 0.6 : 1.3}"/>`,
    );
  }
  function lens() {
    return `<defs>
    <pattern id="lwLensGrid" width="24" height="24" patternUnits="userSpaceOnUse"><path d="M0 24V0H24" stroke="#347980" stroke-opacity=".13" fill="none" stroke-width=".6"/><circle r="1" fill="#175362" opacity=".33"/></pattern>
    <radialGradient id="lwLens" cx=".35" cy=".27" r=".75"><stop stop-color="#fff" stop-opacity=".75"/><stop offset=".8" stop-color="#62ceda" stop-opacity=".09"/><stop offset="1" stop-color="#037e86" stop-opacity=".21"/></radialGradient></defs>
    <rect width="754" height="475" fill="url(#lwLensGrid)"/><g transform="translate(377 237)" color="#136f77">
    <circle r="176" fill="url(#lwLens)" stroke="white" stroke-width="1.6"/>${ticks(207, 180)}
    ${[102, 136, 171, 189, 214].map((r) => `<circle r="${r}" fill="none" stroke="currentColor" stroke-opacity=".28" stroke-width=".75" stroke-dasharray="${r === 136 ? "2 5" : "none"}"/>`).join("")}
    ${times(4, (i) => `<circle r="181" fill="none" stroke="${i % 2 ? "white" : "#26989c"}" stroke-width="${i % 2 ? 4 : 2}" stroke-dasharray="${i % 2 ? 78 : 43} 1200" transform="rotate(${i * 90 + 12})" stroke-opacity=".86"/>`)}
    ${times(12, (i) => `<path transform="rotate(${i * 30})" d="M0 -97V-164" stroke="currentColor" stroke-opacity=".19" stroke-width=".7"/>`)}
    ${times(8, (i) => `<ellipse rx="${74 + i * 11}" ry="172" transform="rotate(-28)" stroke="white" stroke-opacity=".46" fill="none" stroke-width=".75"/>`)}
    <ellipse rx="327" ry="108" transform="rotate(-13)" stroke="#006372" fill="none" opacity=".26" stroke-width=".8" stroke-dasharray="3 5"/></g>`;
  }
  function deepSea() {
    return `${times(230, () => `<circle cx="${Math.round(rand() * 754)}" cy="${Math.round(rand() * 475)}" r="${rand().toFixed(2)}" fill="#bafefa" opacity="${(rand() * 0.6).toFixed(2)}"/>`)}
    ${times(50, (i) => `<path d="M-8 ${315 + i * 3}C192 ${151 + i * 7} 235 ${515 - i} 406 ${366 + i * 1.6}S636 ${237 + i * 4} 770 ${288 + i * 2.9}" fill="none" stroke="${i % 4 ? "#43d9de" : "#6fffe1"}" stroke-width=".65" opacity="${0.15 + i * 0.004}"/>`)}
    <g transform="translate(377 238)" fill="none" color="#4fe4ce">${ticks(196, 144)}<circle r="177" stroke="#66e9fa" opacity=".37" stroke-width=".7"/>
    ${times(35, (i) => `<ellipse ry="176" rx="${176 * Math.sin(((i + 1) * Math.PI) / 71)}" stroke="#68ffdd" stroke-width="1.15" stroke-dasharray=".2 5" stroke-linecap="round" transform="rotate(30)" opacity=".39"/>`)}
    ${times(4, (i) => `<ellipse rx="${292 + i * 12}" ry="${84 + i * 9}" transform="rotate(-17)" stroke="#73dedf" stroke-opacity=".23" stroke-width=".7"/>`)}</g>`;
  }
  function crystal() {
    return `<defs><pattern id="lwCircuitGrid" width="74" height="40" patternUnits="userSpaceOnUse"><path d="M0 0L74 40M74 0L0 40" fill="none" stroke="#9b5b2f" stroke-opacity=".17" stroke-width=".65"/></pattern>
    <linearGradient id="lwCrystal" x2=".9" y2=".6"><stop stop-color="#fff" stop-opacity=".9"/><stop offset=".5" stop-color="#fff9e7" stop-opacity=".48"/><stop offset="1" stop-color="#ff983f" stop-opacity=".25"/></linearGradient></defs>
    <rect width="754" height="475" fill="url(#lwCircuitGrid)"/>
    ${times(3, (i) => `<g transform="translate(377 ${251 - i * 14}) scale(1 .54) rotate(45)"><rect x="-146" y="-146" width="292" height="292" rx="26" fill="url(#lwCrystal)" stroke="${i === 2 ? "#fff" : "#ce7950"}" stroke-width="2"/><rect x="-134" y="-134" width="268" height="268" rx="22" fill="none" stroke="#c66828" opacity=".33"/></g>`)}
    ${times(4, (k) => `<g transform="translate(377 220) scale(1 .54) rotate(${45 + 90 * k})" stroke="#ac6537" fill="none" opacity=".46">${times(8, (i) => `<path d="M${i * 12 - 44} -149v-${i * 7 + 43}l23 -23v-52"/><circle cx="${i * 12 - 21}" cy="${-267 - i * 7}" r="2.6"/>`)}</g>`)}`;
  }
  function surface() {
    if (!surfaces.has(theme))
      surfaces.set(theme, [deepSea, lens, crystal][theme]());
    return `<defs><linearGradient id="lwFiber"><stop stop-color="var(--fiberStart)"/><stop offset=".5" stop-color="var(--fiberCore)"/><stop offset="1" stop-color="var(--fiberEnd)"/></linearGradient></defs>${surfaces.get(theme)}`;
  }
  function linkKind(p) {
    if (!p.Online) return "offline";
    if (!p.Active) return "idle";
    if (p.Path === "直连") return "direct";
    return p.Path.includes("中继") ? "relay" : "idle";
  }
  function wire(d, kind) {
    if (kind === "offline") return "";
    if (kind === "idle") return `<path class="skyWire idle" d="${d}"/>`;
    return `<g class="skyWire ${kind}"><path class="bloom" d="${d}"/><path class="sheath" d="${d}"/><path d="${d}"/><path class="moving" d="${d}"/></g>`;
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
      paths =
        theme === 2
          ? [
              "M377 241L276 190Q267 185 257 190L222 208Q212 213 201 207L193 203Q184 198 175 204L110 245",
              "M377 241L462 193Q472 188 472 178V136Q472 126 482 120L518 100Q528 94 538 99L632 142",
              "M377 242L477 297Q487 302 487 312V322Q487 332 497 337L536 357Q546 362 556 362H631",
            ]
          : [
              "M377 238C285 173 211 166 110 245",
              "M377 239C432 116 532 80 632 142",
              "M377 242C440 338 535 387 631 362",
            ];
    const nodes = [...peers.map((p, i) => [p, i]), [null, 3]];
    return `<div class="skyScene skySurface"><svg class="skyArt" aria-hidden="true" viewBox="0 0 754 475">${surface()}${peers.map((p, i) => wire(paths[i], linkKind(p))).join("")}${nodes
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
        const kind = linkKind(p);
        const label =
          kind === "offline"
            ? "离线"
            : kind === "idle"
              ? "待检测"
              : p.Path + (p.Samples?.length ? " · " + latest(p) : "");
        return `<span class="skyDelay ${kind}" style="${position(x, y)}">${esc(label)}</span>`;
      })
      .join(
        "",
      )}<div class="skyKey">━ 直连　<span>┄ 中继</span>　<span class="idle">┈ 待检测</span></div></div>`;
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
  function diagnostic(content) {
    prepare();
    return `<div class="skyDiagnostic"><svg class="skyArt" viewBox="0 0 754 475" preserveAspectRatio="xMidYMid slice">${landscape()}</svg>${content}</div>`;
  }
  return { peersView, diagnostic };
})();
