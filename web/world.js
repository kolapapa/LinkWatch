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
  const rad = Math.PI / 180;
  let land, observer, frame, center;
  function sphere(lon, lat) {
    const r = Math.cos(lat * rad);
    return [
      r * Math.cos(lon * rad),
      Math.sin(lat * rad),
      r * Math.sin(lon * rad),
    ];
  }
  // Sample the offline land mask once, with fewer columns near the poles.
  function landDots() {
    const mask = document.createElement("canvas");
    mask.width = 1440;
    mask.height = 720;
    const ctx = mask.getContext("2d");
    ctx.scale(0.4, 0.4);
    ctx.fill(new Path2D(worldLand), "evenodd");
    const pixels = ctx.getImageData(0, 0, 1440, 720).data;
    const dots = [];
    for (let lat = -89; lat <= 89; lat += 1.05) {
      const step = 1.05 / Math.cos(lat * rad);
      for (let lon = -180; lon < 180; lon += step) {
        const x = Math.floor((lon + 180) * 4),
          y = Math.floor((90 - lat) * 4);
        if (pixels[(y * 1440 + x) * 4 + 3] > 127) dots.push(sphere(lon, lat));
      }
    }
    return dots;
  }
  function stop() {
    observer?.disconnect();
    cancelAnimationFrame(frame);
  }
  function mount() {
    stop();
    const canvas = document.querySelector(".worldCanvas canvas");
    if (!canvas) {
      center = null;
      return;
    }
    land ??= landDots();
    const { lon, lat, zoom } = canvas.dataset;
    const focus = [lon, lat, zoom].join(":");
    const reposition = center && center.focus !== focus;
    center ??= { focus, lon: +lon, lat: +lat };
    const pins = [...canvas.parentNode.querySelectorAll(".mapPin")].map(
      (el) => [el, sphere(+el.dataset.lon, +el.dataset.lat)],
    );
    const ctx = canvas.getContext("2d"),
      colors = getComputedStyle(canvas);
    let w, h, radius, drag;
    function paint() {
      ctx.clearRect(0, 0, w, h);
      const cx = w / 2,
        cy = h / 2;
      const sin = Math.sin(center.lon * rad),
        cos = Math.cos(center.lon * rad);
      const tilt = Math.sin(center.lat * rad),
        up = Math.cos(center.lat * rad);
      // Rotate each unit vector into the camera frame. Points behind the horizon are hidden.
      function plot([x, y, z], pin) {
        const front = x * cos + z * sin,
          depth = y * tilt + front * up;
        const px = cx + radius * (z * cos - x * sin),
          py = cy - radius * (y * up - front * tilt);
        const visible = depth > 0 && px > 0 && px < w && py > 0 && py < h;
        if (pin) {
          pin.hidden = !visible;
          pin.style.left = `${px}px`;
          pin.style.top = `${py}px`;
          return;
        }
        if (!visible) return;
        ctx.moveTo(px + 1.5, py);
        ctx.arc(
          px,
          py,
          Math.min(1.65, radius * 0.007) * (0.45 + 0.55 * depth),
          0,
          Math.PI * 2,
        );
      }
      ctx.beginPath();
      ctx.arc(cx, cy, radius, 0, Math.PI * 2);
      ctx.fillStyle = colors.getPropertyValue("--ocean");
      ctx.fill();
      ctx.strokeStyle = colors.getPropertyValue("--line");
      ctx.stroke();
      ctx.beginPath();
      for (const point of land) plot(point);
      ctx.fillStyle = colors.color;
      ctx.fill();
      for (const [pin, point] of pins) plot(point, pin);
    }
    function resize() {
      w = canvas.clientWidth;
      h = canvas.clientHeight;
      if (!w || !h) return;
      const dpr = Math.min(devicePixelRatio, 2);
      canvas.width = w * dpr;
      canvas.height = h * dpr;
      ctx.scale(dpr, dpr);
      radius = Math.min(w, h) * 0.46 * Number(zoom);
      paint();
    }
    function turn() {
      cancelAnimationFrame(frame);
      const from = { ...center },
        start = performance.now();
      const angle = (+lon - from.lon) * rad;
      const delta = Math.atan2(Math.sin(angle), Math.cos(angle)) / rad;
      const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
      function tick(now) {
        const progress = reduced
          ? 1
          : Math.min(1, Math.max(0, now - start) / 580);
        const t = progress * progress * (3 - 2 * progress);
        center.lon = from.lon + delta * t;
        center.lat = from.lat + (+lat - from.lat) * t;
        paint();
        if (progress < 1) frame = requestAnimationFrame(tick);
        else center.focus = focus;
      }
      frame = requestAnimationFrame(tick);
    }
    resize();
    if (reposition) turn();
    observer = new ResizeObserver(resize);
    observer.observe(canvas);
    canvas.onpointerdown = (e) => {
      if (e.button !== 0) return;
      cancelAnimationFrame(frame);
      canvas.setPointerCapture(e.pointerId);
      drag = { x: e.clientX, y: e.clientY, ...center };
    };
    canvas.onlostpointercapture = () => {
      drag = null;
    };
    canvas.onpointermove = (e) => {
      if (!drag) return;
      center.lon = drag.lon - (e.clientX - drag.x) / radius / rad;
      center.lat = Math.max(
        -89,
        Math.min(89, drag.lat + (e.clientY - drag.y) / radius / rad),
      );
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(paint);
    };
    canvas.onkeydown = (e) => {
      const dx = { ArrowLeft: -12, ArrowRight: 12, ArrowUp: 0, ArrowDown: 0 }[
        e.key
      ];
      if (dx === undefined) return;
      e.preventDefault();
      cancelAnimationFrame(frame);
      center.lon += dx;
      center.lat = Math.max(
        -89,
        Math.min(89, center.lat + (dx ? 0 : e.key === "ArrowUp" ? 10 : -10)),
      );
      paint();
    };
    canvas.parentNode.querySelector("[data-recenter]").onclick = turn;
  }
  function timing(v) {
    const ms = (us) =>
      us < 10 ? "&lt;0.01 ms" : `${(us / 1000).toFixed(us < 10000 ? 2 : 1)} ms`;
    if (!v.ConnectUS) return `<small>${esc(v.Problem)}</small>`;
    return `<div class="relayTimes"><span>建连 <b>${ms(v.ConnectUS)}</b></span><span>TLS <b>${ms(v.TLSUS)}</b></span>${v.Problem ? `<small class="tsWarning">${esc(v.Problem)}</small>` : ""}</div>`;
  }
  function render(
    regions,
    code,
    home,
    devices,
    pins,
    tests,
    star,
    showAll,
    zoom,
  ) {
    const active = new Set(
      devices
        .filter((p) => p.Online && p.Active && p.Path.startsWith("中继 "))
        .map((p) => p.Path.slice(3)),
    );
    const all = regions.map(locate);
    const relevant = all.filter(
      (p) => p.Code === home || pins.includes(p.Code) || active.has(p.Code),
    );
    const shown = showAll || !relevant.length ? all : relevant;
    const selected =
      shown.find((p) => p.Code === code) ||
      shown.find((p) => p.Code === home) ||
      shown[0];
    const target = selected.known ? selected : shown.find((p) => p.known);
    const magnification =
      zoom || (showAll || !relevant.length || !selected.known ? 1 : 2);
    const stateText = (p) =>
      [
        p.Code === home ? "首选" : "",
        active.has(p.Code) ? "活跃中继" : "",
        pins.includes(p.Code) ? "已收藏" : "",
      ]
        .filter(Boolean)
        .join(" · ");
    const result = tests.get(selected.Code);
    const results = result?.values
      .map((v, i) => {
        const node =
          selected.Nodes.length > 1 && v.Node ? ` · 地址 ${v.Node}` : "";
        return `<div class="relayResult"><strong>${esc(result.labels[i] + node)}</strong>${timing(v)}</div>`;
      })
      .join("");
    const location = selected.known
      ? `${selected.reported ? "客户端坐标" : "城市参考点"} · ${coord(selected.lat, "N", "S")} ${coord(selected.lon, "E", "W")}`
      : "未定位 · 无可用坐标";
    const markers = shown
      .filter((p) => p.known)
      .map(
        (p) =>
          `<button class="mapPin ${p.Code === home ? "home" : ""} ${p.reported ? "" : "estimated"}" data-region="${esc(p.Code)}" data-lat="${p.lat}" data-lon="${p.lon}" aria-label="${esc(p.name)}" aria-pressed="${p === selected}" hidden><i></i><span>${esc(p.name)}</span></button>`,
      )
      .join("");
    const list = shown
      .map(
        (p) =>
          `<div class="relayRow">${star("region", p.Code)}<button data-region="${esc(p.Code)}" aria-pressed="${p === selected}"><b>${esc(p.name)} · ${esc(p.Code)}</b><small>${esc(stateText(p) || p.Source)}</small><small>${p.known ? p.Nodes.length + " 个地址" : "未定位"}</small><span>›</span></button></div>`,
      )
      .join("");
    return `<div class="worldPanel"><div class="worldTop"><h2>DERP 中继</h2><div class="space"></div><div class="segment">${["常用", "全部"].map((s, i) => `<button data-scope="${i}" aria-pressed="${!!i === showAll}" class="${!!i === showAll ? "selected" : ""}">${s} ${i ? all.length : relevant.length}</button>`).join("")}</div></div>
      ${!relevant.length && !showAll ? "<p>暂无首选、活跃或收藏的中继，显示全部区域。</p>" : ""}
      <div class="globeGrid"><div class="worldCanvas"><canvas data-zoom="${magnification}" data-lon="${target?.lon ?? 0}" data-lat="${target?.lat ?? 0}" tabindex="0" aria-label="拖动或按方向键旋转地球"></canvas>${markers}
        <div class="globeTools"><div class="segment">${[1, 2, 4, 8].map((n) => `<button data-world-zoom="${n}" class="${magnification === n ? "selected" : ""}">${n === 1 ? "全球" : n + "×"}</button>`).join("")}</div><button class="outline" data-recenter>回正</button></div><small>拖动旋转 · Natural Earth</small></div>
        <div class="placeDetail"><div class="heading"><h2>${esc(selected.name)} · ${esc(selected.Code)}</h2>${star("region", selected.Code)}</div><small>${esc([stateText(selected), selected.Source].filter(Boolean).join(" · "))}</small><small>${location}</small>
        <div class="relayActions"><button class="outline" data-test="${esc(selected.Code)}">默认出口检测</button><button class="primary" data-compare="${esc(selected.Code)}">双线对比</button></div>
        ${results || "<p>默认出口跟随系统路由。双线对比分别绑定 Wi-Fi 和备用网卡，会使用少量备用流量。</p>"}
        <details><summary>如何看耗时？</summary><p>建连包含必要的解析和 TCP 连接。上游可能提前应答。TLS 单独计时，失败时显示耗时和错误。两项都不是设备 Ping。</p></details></div></div></div>
      ${shown.length > 1 ? `<div class="relayList">${list}</div>` : ""}`;
  }
  return { render, mount };
})();
