const relayWorld = (() => {
  const index = new Map();
  for (const city of worldCities) {
    for (const name of new Set(city.slice(0, 3).filter(Boolean))) {
      const key = name.toLowerCase();
      if (index.has(key) && index.get(key) !== city) index.set(key, null);
      else index.set(key, city);
    }
  }
  const translations = new Map([
    ["seattle", "西雅图"],
    ["frankfurt", "法兰克福"],
    ["nuremberg", "纽伦堡"],
    ["ashburn", "阿什本"],
    ["dallas", "达拉斯"],
    ["new york city", "纽约"],
  ]);
  function locate(r) {
    const key = (r.Name || "").trim().toLowerCase(),
      city = index.get(key),
      name = city?.[2] || translations.get(key) || r.Name || r.Code;
    const reported =
      Number.isFinite(r.Latitude) && Number.isFinite(r.Longitude);
    const lon = reported ? r.Longitude : city?.[3],
      lat = reported ? r.Latitude : city?.[4];
    return {
      ...r,
      name,
      lon,
      lat,
      known: Number.isFinite(lat) && Number.isFinite(lon),
      reported,
    };
  }
  const coord = (n, pos, neg) =>
    `${Math.abs(n).toFixed(2)}°${n < 0 ? neg : pos}`;
  const clamp = (v, max) => Math.max(0, Math.min(v, max));
  const project = (lon, lat) => [(lon + 180) / 360, (90 - lat) / 180];
  function render(regions, code, home, tests, star, zoom) {
    const all = regions.map(locate),
      selected =
        all.find((p) => p.Code === code) ||
        all.find((p) => p.Code === home) ||
        all[0];
    const located = all.filter((p) => p.known);
    if (!selected.known) zoom = 1;
    const [cx, cy] = selected.known
      ? project(selected.lon, selected.lat)
      : [0.5, 0.5];
    const left = clamp(cx * zoom - 0.5, zoom - 1),
      top = clamp(cy * zoom - 0.5, zoom - 1);
    const xy = (lon, lat) => {
      const [px, py] = project(lon, lat);
      return [px * zoom - left, py * zoom - top];
    };
    const labels = [];
    const width = Math.max(480, $("tunnel").clientWidth - 4),
      height = width / 2;
    const points = located
      .map((p) => {
        const [x, y] = xy(p.lon, p.lat);
        return {
          ...p,
          x,
          y,
          priority: p === selected ? 2 : p.Code === home ? 1 : 0,
        };
      })
      .filter((p) => p.x >= 0 && p.x <= 1 && p.y >= 0 && p.y <= 1)
      .sort((a, b) => b.priority - a.priority);
    const pins = points
      .map((p) => {
        const px = p.x * width,
          py = p.y * height,
          w = Math.min(140, Math.max(42, p.name.length * 13 + 12)),
          below = py < 39;
        const x = clamp(px - w / 2, width - w),
          y = below ? py + 13 : py - 33;
        const show =
          p.priority === 2 ||
          (!labels.some(
            (l) =>
              x < l.x + l.w + 4 && x + w + 4 > l.x && Math.abs(l.y - y) < 24,
          ) &&
            !points.some(
              (q) =>
                q !== p &&
                q.x * width > x - 6 &&
                q.x * width < x + w + 6 &&
                q.y * height > y - 7 &&
                q.y * height < y + 26,
            ));
        if (show) labels.push({ x, y, w });
        const label = `${p.name} · ${p.Code}${p.Code === home ? " · 首选" : ""}${p.reported ? "" : " · 城市参考"}`;
        return `<button class="mapPin ${p.Code === home ? "home" : ""} ${p.reported ? "" : "estimated"}" data-region="${esc(p.Code)}" aria-label="${esc(label)}" aria-pressed="${p.priority === 2}" style="left:${p.x * 100}%;top:${p.y * 100}%"><i></i><span class="${show ? "visible" : ""}" style="left:${x - px + 9}px;width:${w}px;top:${below ? 22 : -24}px">${esc(p.name)}</span></button>`;
      })
      .join("");
    const position = selected.known
      ? `${selected.reported ? "客户端坐标" : "城市参考点"} · ${coord(selected.lat, "N", "S")}　${coord(selected.lon, "E", "W")}`
      : "客户端未提供坐标，无法定位";
    const unknown = all.filter((p) => !p.known);
    const land = `<svg class="atlas" viewBox="${(left * 3600) / zoom} ${(top * 1800) / zoom} ${3600 / zoom} ${1800 / zoom}" aria-hidden="true"><defs><pattern id="atlasGrid" width="300" height="300" patternUnits="userSpaceOnUse"><path d="M0 300V0H300" stroke="var(--coast)" opacity=".27" fill="none" stroke-width="2"/></pattern><linearGradient id="continent" x2="0" y2="1"><stop stop-color="var(--north)"/><stop offset="1" stop-color="var(--south)"/></linearGradient><pattern id="mapDots" patternTransform="scale(${1 / zoom})" width="13" height="13" patternUnits="userSpaceOnUse"><circle cx="6" cy="6" r="2.2" fill="var(--coast)" opacity=".45"/></pattern><path id="landShape" d="${worldLand}"/></defs><rect width="3600" height="1800" fill="url(#atlasGrid)"/><use href="#landShape" fill="url(#continent)" stroke="var(--coast)" stroke-width="${2 / Math.sqrt(zoom)}"/><use href="#landShape" fill="url(#mapDots)"/></svg>`;
    const name = selected.name === selected.Name ? "" : selected.Name;
    return `<div class="worldPanel"><div class="worldTop"><h2>全球中继</h2><small>${located.length} / ${all.length} 个区域已标注</small><div class="space"></div><div class="segment">${[1, 2, 4, 8].map((n) => `<button data-world-zoom="${n}" ${!selected.known && n > 1 ? "disabled" : ""} class="${zoom === n ? "selected" : ""}" aria-pressed="${zoom === n}">${n === 1 ? "全球" : n + "×"}</button>`).join("")}</div></div><div class="worldCanvas">${land}${pins}</div><div class="worldLegend"><span>● 客户端坐标</span><span>◇ 城市参考点</span><span>◎ 首选 ${esc(all.find((p) => p.Code === home)?.name || home || "未报告")}</span><div class="space"></div><small>Natural Earth</small></div></div>
 <div class="placeDetail">${star("region", selected.Code)}<div><h2>${esc(selected.name)} <small>${esc(name)} · ${esc(selected.Code)}</small></h2><small>${position}</small></div><div class="space"></div><b>${esc(tests.get(selected.Code) || "未检测")}</b><button class="outline" data-test="${esc(selected.Code)}">检测</button><button class="primary" data-compare="${esc(selected.Code)}">双线 TCP 对比</button></div>${unknown.length ? `<div class="unmapped"><small>未定位</small>${unknown.map((p) => `<button class="text" data-region="${esc(p.Code)}">${esc(p.name)}</button>`).join("")}</div>` : ""}`;
  }
  return { render, locate };
})();
