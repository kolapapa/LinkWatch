// Isometric 3D device illustrations drawn entirely in SVG code.
// Browser: <script src="devices.js"></script> then IsoDevices.install().
// Node:    const IsoDevices = require("./devices.js").
(function (root, factory) {
  const lib = factory();
  if (typeof module === "object" && module.exports) module.exports = lib;
  else root.IsoDevices = lib;
})(typeof self !== "undefined" ? self : this, function () {
  "use strict";

  // Shared paint servers and filters. Device bodies refer to them by id.
  const DEFS = `
  <linearGradient id="gWhite" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#e9edf3"/></linearGradient>
  <linearGradient id="gAlu" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#f6f7fa"/><stop offset=".55" stop-color="#e2e6ec"/><stop offset="1" stop-color="#cfd4dc"/></linearGradient>
  <linearGradient id="gDisplay" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#30333b"/><stop offset="1" stop-color="#121317"/></linearGradient>
  <linearGradient id="gRed" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ff6a5e"/><stop offset="1" stop-color="#cf2a22"/></linearGradient>
  <linearGradient id="gWall" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#1d1b4f"/><stop offset=".5" stop-color="#3a1f7d"/><stop offset="1" stop-color="#173a86"/></linearGradient>
  <radialGradient id="gBlobA"><stop offset="0" stop-color="#b48cff" stop-opacity=".95"/><stop offset="1" stop-color="#b48cff" stop-opacity="0"/></radialGradient>
  <radialGradient id="gBlobB"><stop offset="0" stop-color="#ff7ab8" stop-opacity=".9"/><stop offset="1" stop-color="#ff7ab8" stop-opacity="0"/></radialGradient>
  <radialGradient id="gBlobC"><stop offset="0" stop-color="#3fc8ff" stop-opacity=".9"/><stop offset="1" stop-color="#3fc8ff" stop-opacity="0"/></radialGradient>
  <radialGradient id="gGlobe" cx=".36" cy=".3" r=".78"><stop offset="0" stop-color="#c8dcff"/><stop offset=".42" stop-color="#5d8fff"/><stop offset=".8" stop-color="#2a55d6"/><stop offset="1" stop-color="#1b3194"/></radialGradient>
  <radialGradient id="gHalo"><stop offset=".55" stop-color="#6d9bff" stop-opacity=".38"/><stop offset="1" stop-color="#6d9bff" stop-opacity="0"/></radialGradient>
  <radialGradient id="gSheen" cx=".3" cy=".25" r=".8"><stop offset="0" stop-color="#fff" stop-opacity=".75"/><stop offset="1" stop-color="#fff" stop-opacity="0"/></radialGradient>
  <linearGradient id="gGauge" x1="0" y1="1" x2="1" y2="1"><stop offset="0" stop-color="#3fd0ff"/><stop offset=".55" stop-color="#6f7bff"/><stop offset="1" stop-color="#b35cff"/></linearGradient>
  <linearGradient id="gOrbit" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#a9c6ff" stop-opacity=".1"/><stop offset=".5" stop-color="#ffffff"/><stop offset="1" stop-color="#a9c6ff" stop-opacity=".1"/></linearGradient>
  <filter id="fShadow" x="-60%" y="-60%" width="220%" height="220%"><feGaussianBlur stdDeviation="7"/></filter>
  <filter id="fContact" x="-30%" y="-30%" width="160%" height="160%"><feGaussianBlur stdDeviation="2.4"/></filter>
  <filter id="fGlow" x="-150%" y="-150%" width="400%" height="400%"><feGaussianBlur stdDeviation="1.8" result="b"/><feMerge><feMergeNode in="b"/><feMergeNode in="b"/><feMergeNode in="SourceGraphic"/></feMerge></filter>
  <filter id="fBlur" x="-50%" y="-50%" width="200%" height="200%"><feGaussianBlur stdDeviation="4"/></filter>`;

  /* ---------------- isometric drawing kit ---------------- */
  // World axes: x runs to the lower right, y to the lower left, z straight up.
  const C = 0.8660254, S = 0.5, f = (n) => Math.round(n * 100) / 100;
  let bb;
  const reset = () => { bb = [1e9, 1e9, -1e9, -1e9]; };
  // Projects a world point. Every call also grows the device's bounding box.
  function iso(x, y, z = 0) {
    const X = (x - y) * C, Y = (x + y) * S - z;
    bb[0] = Math.min(bb[0], X); bb[1] = Math.min(bb[1], Y);
    bb[2] = Math.max(bb[2], X); bb[3] = Math.max(bb[3], Y);
    return [f(X), f(Y)];
  }
  // Flat 2D content (x, y in world units) on the horizontal plane at height z.
  const plane = (z, c) => `<g transform="matrix(${C} ${S} ${-C} ${S} 0 ${f(-z)})">${c}</g>`;
  // Content on the front-left wall (y = yf). u runs along +x from x0, v runs down from zTop.
  const faceY = (x0, yf, zTop, c) =>
    `<g transform="matrix(${C} ${S} 0 1 ${f((x0 - yf) * C)} ${f((x0 + yf) * S - zTop)})">${c}</g>`;
  // Content on the front-right wall (x = xf). u runs from the front corner (y0 + d) backwards.
  const faceX = (xf, y0, d, zTop, c) =>
    `<g transform="matrix(${C} ${-S} 0 1 ${f((xf - y0 - d) * C)} ${f((xf + y0 + d) * S - zTop)})">${c}</g>`;
  function shade(hex, k) {
    const n = parseInt(hex.slice(1), 16);
    const ch = [n >> 16, (n >> 8) & 255, n & 255].map((v) => Math.max(0, Math.min(255, Math.round(v * k))));
    return `rgb(${ch})`;
  }
  function outline(x0, y0, w, d, r, n = 10) {
    const pts = [];
    for (const [cx, cy, a0] of [[x0 + r, y0 + r, 180], [x0 + w - r, y0 + r, 270], [x0 + w - r, y0 + d - r, 0], [x0 + r, y0 + d - r, 90]])
      for (let i = 0; i <= n; i++) {
        const a = (a0 + (90 * i) / n) * Math.PI / 180;
        pts.push([cx + r * Math.cos(a), cy + r * Math.sin(a)]);
      }
    return pts;
  }
  // A rounded box: shaded front walls built from small quads, optional grooves, then the top face.
  // side must be a #rrggbb colour (walls are shaded from it); top may be any fill.
  function box({ x = 0, y = 0, z = 0, w, d, h, r, side, top, grooves = [], rim = 0.85 }) {
    const pts = outline(x, y, w, d, r), L = [-0.26, 0.966];
    let s = "";
    const vis = [];
    for (let i = 0; i < pts.length; i++) {
      const p = pts[i], q = pts[(i + 1) % pts.length], tx = q[0] - p[0], ty = q[1] - p[1], l = Math.hypot(tx, ty);
      iso(p[0], p[1], z); iso(p[0], p[1], z + h);
      if (l < 1e-6) continue;
      const nx = ty / l, ny = -tx / l;
      if (nx + ny <= 0.01) continue; // back walls are hidden by the top face
      const c = shade(side, 0.8 + 0.2 * (nx * L[0] + ny * L[1]));
      s += `<path d="M${iso(...p, z)}L${iso(...q, z)}L${iso(...q, z + h)}L${iso(...p, z + h)}Z" fill="${c}" stroke="${c}" stroke-width=".7"/>`;
      vis.push([p, q]);
    }
    const line = (zz, attrs) => vis.length
      ? `<path d="M${iso(...vis[0][0], zz)}${vis.map(([, q]) => "L" + iso(...q, zz)).join("")}" fill="none" stroke-linecap="round" ${attrs}/>`
      : "";
    for (const g of grooves)
      s += line(z + g, `stroke="#000" stroke-opacity=".07" stroke-width="1.1"`) + line(z + g - 1.1, `stroke="#fff" stroke-opacity=".7" stroke-width=".9"`);
    s += line(z + 0.6, `stroke="#000" stroke-opacity=".14" stroke-width="1"`);
    s += plane(z + h, `<rect x="${x}" y="${y}" width="${w}" height="${d}" rx="${r}" fill="${top}"/>`);
    s += line(z + h, `stroke="#fff" stroke-opacity="${rim}" stroke-width="1.3"`);
    return s;
  }
  // Soft floor shadow plus a tighter contact shadow under a w × d footprint.
  const shadow = (x, y, w, d, r, o = 0.2) => plane(0,
    `<rect x="${x - 8}" y="${y - 8}" width="${w + 16}" height="${d + 16}" rx="${r + 8}" fill="#0c1d4a" opacity="${o}" filter="url(#fShadow)"/>` +
    `<rect x="${x + 2}" y="${y + 2}" width="${w - 4}" height="${d - 4}" rx="${r}" fill="#0c1d4a" opacity="${o * 1.1}" filter="url(#fContact)"/>`);
  // Grows the bounding box for content that iso() never saw (plane text, custom paths).
  const bounds = (x0, y0, x1, y1) => {
    bb[0] = Math.min(bb[0], x0); bb[1] = Math.min(bb[1], y0);
    bb[2] = Math.max(bb[2], x1); bb[3] = Math.max(bb[3], y1);
  };
  // Filled polygon through world points [x, y, z].
  const poly = (pts, attrs = "") => `<path d="M${pts.map((p) => iso(...p)).join("L")}Z" ${attrs}/>`;
  const lerp = (a, b, t) => a.map((v, i) => v + (b[i] - v) * t);
  // Point on a quad facet. u runs p00 → p10, v runs p00 → p01.
  const bilerp = (p00, p10, p01, p11, u, v) => lerp(lerp(p00, p10, u), lerp(p01, p11, u), v);
  // Shade a sloped face from its world normal. Light comes from the upper left front.
  const LIGHT = [-0.35, 0.55, 0.76];
  function facetShade(hex, n) {
    const l = Math.hypot(...n), dot = (n[0] * LIGHT[0] + n[1] * LIGHT[1] + n[2] * LIGHT[2]) / l;
    return shade(hex, 0.76 + 0.28 * Math.max(0, dot));
  }
  // Flat local content (wl × hl units) mapped onto a small flat patch: (0,0)→O, (wl,0)→A, (0,hl)→B.
  // Use it for badges and labels on sloped faces. Keep the patch small on trapezoids.
  function onFacet(O, A, B, wl, hl, c) {
    const o = iso(...O), a = iso(...A), b = iso(...B), g = (n) => Math.round(n * 1e4) / 1e4;
    return `<g transform="matrix(${g((a[0] - o[0]) / wl)} ${g((a[1] - o[1]) / wl)} ${g((b[0] - o[0]) / hl)} ${g((b[1] - o[1]) / hl)} ${o[0]} ${o[1]})">${c}</g>`;
  }
  // Truncated pyramid: footprint w × d at height z, rising h to a plateau inset [left, back, right, front].
  // fills overrides any face: back, left, right, front, top. Faces turned away from the viewer are skipped.
  function frustum({ x = 0, y = 0, z = 0, w, d, h, inset: [l, b, r, fr], color, fills = {} }) {
    const z1 = z + h;
    const A = [x, y, z], B = [x + w, y, z], Cc = [x + w, y + d, z], D = [x, y + d, z];
    const a = [x + l, y + b, z1], bb2 = [x + w - r, y + b, z1], c = [x + w - r, y + d - fr, z1], dd = [x + l, y + d - fr, z1];
    const faces = { back: [A, B, bb2, a], left: [D, A, a, dd], right: [B, Cc, c, bb2], front: [Cc, D, dd, c], top: [a, bb2, c, dd] };
    let s = "";
    for (const [name, q] of Object.entries(faces)) {
      const u = q[1].map((v, i) => v - q[0][i]), v = q[3].map((t, i) => t - q[0][i]);
      let n = [u[1] * v[2] - u[2] * v[1], u[2] * v[0] - u[0] * v[2], u[0] * v[1] - u[1] * v[0]];
      if (n[2] < 0) n = n.map((t) => -t);
      if (n[0] + n[1] + n[2] <= 0) continue;
      const fill = fills[name] || facetShade(color, n);
      s += poly(q, `fill="${fill}" stroke="${fill.startsWith("url") ? "none" : fill}" stroke-width=".6" stroke-linejoin="round"`);
    }
    // Bright crease along the plateau rim catches the light.
    s += `<path d="M${[dd, c, bb2].map((p) => iso(...p)).join("L")}" fill="none" stroke="#fff" stroke-opacity=".8" stroke-width="1" stroke-linejoin="round"/>`;
    return s;
  }
  const kit = { C, S, f, iso, plane, faceX, faceY, box, shadow, shade, outline, bounds, poly, lerp, bilerp, facetShade, onFacet, frustum };

  /* ---------------- devices ---------------- */
  // Each draw() returns SVG markup in projected coordinates. clipPath ids must be unique per device.
  const registry = {};

  registry.f50pro = { label: "中兴 F50 Pro · 横纹随身 Wi-Fi", draw({ shadow, box, plane, faceX }) {
    let s = shadow(0, 0, 120, 120, 22, 0.22);
    s += box({ x: 3, y: 3, w: 114, d: 114, h: 7, r: 20, side: "#aeb5c1", top: "#c2c8d1", rim: 0.3 });
    s += box({ x: 0, y: 0, z: 6, w: 120, d: 120, h: 17, r: 23, side: "#f1f3f7", top: "url(#gWhite)", grooves: [6, 11] });
    const ribs = Array.from({ length: 8 }, (_, i) => {
      const y = 52 + i * 8;
      return `<line x1="4" x2="116" y1="${y}" y2="${y}" stroke="#dfe3ea" stroke-width="1.5"/><line x1="4" x2="116" y1="${y + 1.3}" y2="${y + 1.3}" stroke="#fff" stroke-width="1"/>`;
    }).join("");
    s += plane(23, `<defs><clipPath id="cF50"><rect width="120" height="120" rx="23"/></clipPath></defs>
      <g clip-path="url(#cF50)">${ribs}</g>
      <rect x="9" y="9" width="102" height="33" rx="13" fill="url(#gDisplay)"/>
      <rect x="12" y="10.5" width="96" height="11" rx="7" fill="#fff" opacity=".08"/>
      <g transform="translate(25 30)" fill="none" stroke="#ffad3b" stroke-width="2.3" stroke-linecap="round" filter="url(#fGlow)"><path d="M-8.5-4.5a12 12 0 0 1 17 0"/><path d="M-4.8-.8a6.5 6.5 0 0 1 9.6 0"/><circle cy="3.2" r="1.1" fill="#ffad3b"/></g>
      <g fill="#a35cff" filter="url(#fGlow)"><rect x="42" y="30" width="3" height="4" rx="1"/><rect x="47" y="27" width="3" height="7" rx="1"/><rect x="52" y="23.5" width="3" height="10.5" rx="1"/></g>
      <rect x="80" y="15.5" width="24" height="17" rx="5" fill="url(#gRed)"/><text x="92" y="27.8" font-size="10.5" font-weight="800" fill="#fff" text-anchor="middle" font-family="-apple-system,Helvetica,sans-serif">5G</text>
      <rect x="48" y="72" width="24" height="17" rx="5" fill="#8b919c"/><text x="60" y="83.6" font-size="7.6" font-weight="800" fill="#fff" text-anchor="middle" font-family="-apple-system,Helvetica,sans-serif">F50</text>`);
    s += faceX(120, 0, 120, 22, `<rect x="74" y="4.5" width="20" height="6.5" rx="3.2" fill="#e0382f" filter="url(#fGlow)"/>`);
    return s;
  } };

  // 白色方块：上段亮白条带带红色 5G 圆标和指示灯，下段哑光。
  registry.f50 = { label: "中兴 F50 · 方块随身 Wi-Fi", draw({ shadow, box, plane, faceX }) {
    const W = 112, F = `font-family="-apple-system,Helvetica,sans-serif"`;
    let s = shadow(0, 0, W, W, 24, 0.2);
    s += box({ w: W, d: W, h: 16, r: 24, side: "#e8ebef", top: "url(#gWhite)", grooves: [5], rim: 0.95 });
    s += plane(16, `<defs><clipPath id="cF50lite"><rect width="${W}" height="${W}" rx="24"/></clipPath></defs>
      <g clip-path="url(#cF50lite)"><rect y="36" width="${W}" height="${W - 36}" fill="#eceff3"/><rect y="35.3" width="${W}" height="1.4" fill="#fff"/>
        <rect y="36" width="${W}" height="${W - 36}" fill="url(#gSheen)" opacity=".45"/></g>
      <circle cx="21" cy="18" r="9.5" fill="url(#gRed)"/>
      <text x="20" y="21.6" font-size="9.5" font-weight="800" font-style="italic" fill="#fff" text-anchor="middle" ${F}>5G</text>
      <path d="M26.6 11.2v3.6M24.8 13h3.6" stroke="#fff" stroke-width="1.1" stroke-linecap="round"/>
      <g fill="#2fd283" filter="url(#fGlow)"><rect x="68" y="15" width="1.6" height="2.2" rx=".5"/><rect x="70.4" y="13.6" width="1.6" height="3.6" rx=".5"/><rect x="72.8" y="12" width="1.6" height="5.2" rx=".5"/></g>
      <g fill="none" stroke="#4aa7ff" stroke-width="1.1" stroke-linecap="round" filter="url(#fGlow)"><path d="M89.5 14a5 5 0 0 1 7 0"/><path d="M91.2 15.8a2.6 2.6 0 0 1 3.6 0"/></g>
      <text x="71" y="24.5" font-size="4.4" fill="#9aa1ab" text-anchor="middle" ${F}>NETWORK</text><text x="93" y="24.5" font-size="4.4" fill="#9aa1ab" text-anchor="middle" ${F}>WIFI</text>`);
    s += faceX(W, 0, W, 16, `<rect x="78" y="5" width="14" height="4.6" rx="2.3" fill="#c9ced6"/>`);
    return s;
  } };

  // 竖长条触屏机：上半部分黑色屏幕显示速率仪表盘，下半部分 NFC 标，右侧红色按键。
  registry.u60pro = { label: "中兴 U60 Pro · 触屏随身 Wi-Fi", draw({ shadow, box, plane, faceX }) {
    const W = 80, D = 164, H = 13, cx = 40, cy = 52, F = `font-family="-apple-system,Helvetica,sans-serif"`;
    let s = shadow(0, 0, W, D, 16, 0.2);
    s += box({ w: W, d: D, h: H, r: 16, side: "#dde1e7", top: "url(#gWhite)", grooves: [6], rim: 0.95 });
    // 270° gauge opening at the bottom, radius 18.
    const arc = `M${cx - 12.73} ${cy + 12.73}A18 18 0 1 1 ${cx + 12.73} ${cy + 12.73}`;
    s += plane(H, `<defs><clipPath id="cU60"><rect x="8" y="8" width="64" height="88" rx="6"/></clipPath></defs>
      <rect x="6.5" y="6.5" width="67" height="91" rx="7.5" fill="#0b0c0f"/>
      <g clip-path="url(#cU60)"><rect x="8" y="8" width="64" height="88" fill="url(#gDisplay)"/>
        <text x="12" y="14.5" font-size="3.6" fill="#cfd3da" ${F}>10:25</text><rect x="60" y="11.6" width="7.5" height="3.4" rx=".9" fill="none" stroke="#cfd3da" stroke-width=".6"/><rect x="61" y="12.6" width="5" height="1.4" fill="#cfd3da"/>
        <text x="${cx}" y="24" font-size="5.4" font-weight="700" fill="#fff" text-anchor="middle" ${F}>5G</text>
        <path d="${arc}" fill="none" stroke="#23262f" stroke-width="4.4" stroke-linecap="round"/>
        <path d="${arc}" fill="none" stroke="url(#gGauge)" stroke-width="4.4" stroke-linecap="round" stroke-dasharray="66 200" filter="url(#fGlow)"/>
        <text x="${cx}" y="${cy - 1}" font-size="8.4" font-weight="800" fill="#ffd24a" text-anchor="middle" ${F}>30.5</text>
        <rect x="${cx - 9}" y="${cy + 1.6}" width="18" height=".7" fill="#4a4f5a"/>
        <text x="${cx}" y="${cy + 10}" font-size="8.4" font-weight="800" fill="#7ee36a" text-anchor="middle" ${F}>89.6</text>
        <rect x="20" y="82" width="40" height="2.4" rx="1.2" fill="#2a2d36"/><rect x="20" y="82" width="13" height="2.4" rx="1.2" fill="#3fd0ff"/>
        <rect x="8" y="8" width="64" height="20" fill="#fff" opacity=".06"/></g>
      <g transform="translate(${cx} 132)" fill="none" stroke="#a8aeb8" stroke-width="1.2" stroke-linejoin="round"><rect x="-4.5" y="-5.5" width="9" height="11" rx="1.6"/><path d="M-2 3V-3l4 6V-3"/></g>`);
    // Right long side: red key beside the screen, printed spec lines near the bottom.
    s += faceX(W, 0, D, H, `<rect x="106" y="3.3" width="18" height="6.6" rx="3.3" fill="url(#gRed)" filter="url(#fGlow)"/>
      <rect x="16" y="5.6" width="44" height=".8" fill="#b3b9c2"/><rect x="16" y="7.6" width="30" height=".8" fill="#b3b9c2"/>`);
    return s;
  } };

  // 金字塔面板：方形底座上的棱台，前斜面为黑色屏幕（点阵 CYBERWIFI + 红色 5G+），顶面拉丝铝。
  registry.v50 = { label: "中兴 V50 · 金字塔 5G 路由", draw({ shadow, box, plane, iso, frustum, bilerp, onFacet }) {
    const W = 156, D = 112, z0 = 8, H = 15, [L, BK, R, FR] = [22, 18, 22, 38], z1 = z0 + H;
    const F = `font-family="-apple-system,Helvetica,sans-serif"`;
    let s = shadow(0, 0, W, D, 8, 0.22);
    s += box({ w: W, d: D, h: z0, r: 3, side: "#e2e5ea", top: "#f1f3f6", rim: 0.75 });
    s += frustum({ w: W, d: D, z: z0, h: H, inset: [L, BK, R, FR], color: "#f2f4f7", fills: { front: "#141519", top: "url(#gAlu)" } });
    // Front facet corners: outer edge at the base, inner edge at the plateau.
    const P = (u, v) => bilerp([0, D, z0], [W, D, z0], [L, D - FR, z1], [W - R, D - FR, z1], u, v);
    const font = { C: ".###.#....#....#.....###.", Y: "#...#.#.#...#....#....#..", B: "####.#...#####.#...#####.", E: "######....####.#....#####",
      R: "####.#...#####.#..#.#...#", W: "#...##...##.#.###.###...#", I: "#####..#....#....#..#####", F: "######....####.#....#...." };
    const text = "CYBERWIFI", cols = text.length * 7 - 2, u0 = 0.08, u1 = 0.73;
    let dots = "";
    [...text].forEach((ch, k) => {
      for (let i = 0; i < 25; i++) if (font[ch][i] === "#") {
        const u = u0 + (u1 - u0) * (k * 7 + (i % 5)) / (cols - 1), v = 0.73 - Math.floor(i / 5) * 0.075;
        const [x, y] = iso(...P(u, v));
        dots += `<circle cx="${x}" cy="${y}" r=".8"/>`;
      }
    });
    s += `<g fill="#f4f5f7">${dots}</g>`;
    s += onFacet(P(0.775, 0.8), P(0.895, 0.8), P(0.775, 0.38), 22, 15,
      `<rect width="22" height="15" rx="4" fill="url(#gRed)"/><text x="10.2" y="11" font-size="9" font-weight="800" fill="#fff" text-anchor="middle" ${F}>5G</text><path d="M18.4 3v3.4M16.7 4.7h3.4" stroke="#fff" stroke-width="1" stroke-linecap="round"/>`);
    for (const [u, t] of [[0.27, "NET1"], [0.46, "NET2"], [0.65, "WIFI"]])
      s += onFacet(P(u - 0.05, 0.27), P(u + 0.05, 0.27), P(u - 0.05, 0.1), 16, 6, `<text x="8" y="5" font-size="4.8" fill="#7c818b" text-anchor="middle" ${F}>${t}</text>`);
    // Plateau: radial sheen and a debossed NFC mark.
    const px = L, py = BK, pw = W - L - R, pd = D - BK - FR;
    s += plane(z1, `<rect x="${px}" y="${py}" width="${pw}" height="${pd}" fill="url(#gSheen)" opacity=".6"/>
      <g transform="translate(${px + pw / 2} ${py + pd * 0.62})" fill="none" stroke="#b9bec7" stroke-width="1.3" stroke-linejoin="round"><rect x="-5" y="-6" width="10" height="12" rx="1.8"/><path d="M-2.2 3.4V-3.4l4.4 6.8V-3.4"/></g>`);
    return s;
  } };

  registry.mbp = { label: "MacBook / 笔记本", draw({ C, S, f, iso, shadow, box, plane, faceY }) {
    const W = 170, D = 116, H = 7, HL = 114, sT = Math.sin(15 * Math.PI / 180), cT = Math.cos(15 * Math.PI / 180);
    let s = shadow(0, 0, W, D, 12, 0.2);
    s += box({ w: W, d: D, h: H, r: 11, side: "#bfc5ce", top: "url(#gAlu)", rim: 0.9 });
    let keys = "", yy = 13;
    for (const [kh, n] of [[4.2, 14], [7.6, 14], [7.6, 14], [7.6, 13], [7.6, 12]]) {
      const unit = (138 - (n - 1) * 1.5) / n;
      for (let i = 0; i < n; i++) keys += `<rect x="${f(16 + i * (unit + 1.5))}" y="${f(yy)}" width="${f(unit)}" height="${kh}" rx="1.4" fill="#202328"/>`;
      yy += kh + 1.6;
    }
    const last = [1, 1, 1, 1.3, 5.4, 1.3, 1, 1, 1], u = (138 - (last.length - 1) * 1.5) / last.reduce((a, b) => a + b);
    let xx = 16;
    for (const k of last) { keys += `<rect x="${f(xx)}" y="${f(yy)}" width="${f(k * u)}" height="7.6" rx="1.4" fill="#202328"/>`; xx += k * u + 1.5; }
    s += plane(H, `<rect x="12" y="9.5" width="146" height="${f(yy + 11 - 9.5)}" rx="6" fill="#b7bdc6"/>${keys}
      <rect x="57" y="${f(yy + 15)}" width="56" height="${f(D - yy - 22)}" rx="6" fill="#d9dde3" stroke="#bfc5cd" stroke-width=".8"/>`);
    s += faceY(0, D, H, `<rect x="74" y="0" width="22" height="2.2" rx="1.1" fill="#9ca3ad"/>`);
    // Lid: hinged on the back edge, leaning back 15°. The matrix maps lid (u, v) into screen space.
    const X0 = f(HL * sT * C), Y0 = f(-HL * sT * S - H - HL * cT), c2 = f(-sT * C), d2 = f(sT * S + cT);
    iso(0, -HL * sT, H + HL * cT); iso(W, -HL * sT, H + HL * cT); iso(W + 4, -HL * sT, H + HL * cT);
    const lid = (dx, dy, c) => `<g transform="matrix(${C} ${S} ${c2} ${d2} ${f(X0 + dx)} ${f(Y0 + dy)})">${c}</g>`;
    s += lid(2.6, -0.7, `<rect width="${W}" height="${HL}" rx="9" fill="#a9b0ba"/>`);
    s += lid(0, 0, `<defs><clipPath id="cScr"><rect x="5" y="5" width="${W - 10}" height="${HL - 11}" rx="5"/></clipPath></defs>
      <rect width="${W}" height="${HL}" rx="9" fill="#0b0c0f"/>
      <g clip-path="url(#cScr)"><rect width="${W}" height="${HL}" fill="url(#gWall)"/>
        <circle cx="40" cy="78" r="58" fill="url(#gBlobA)"/><circle cx="138" cy="26" r="52" fill="url(#gBlobB)"/><circle cx="120" cy="104" r="46" fill="url(#gBlobC)"/>
        <rect x="5" y="5" width="${W - 10}" height="5.5" fill="#fff" opacity=".2"/>
        <g transform="translate(46 24)"><rect width="80" height="54" rx="4.5" fill="#fff" opacity=".93"/><rect width="22" height="54" rx="4.5" fill="#eef1f6"/>
          <circle cx="5" cy="5" r="1.4" fill="#ff5f57"/><circle cx="9.5" cy="5" r="1.4" fill="#febc2e"/><circle cx="14" cy="5" r="1.4" fill="#28c840"/>
          <rect x="27" y="8" width="23" height="15" rx="2.5" fill="#e8efff"/><rect x="53" y="8" width="23" height="15" rx="2.5" fill="#fff3e6"/>
          ${Array.from({ length: 12 }, (_, i) => `<rect x="${27 + i * 4.1}" y="${f(30 + ((i * 7) % 5))}" width="2.8" height="${f(16 - ((i * 7) % 5))}" rx="1" fill="${i === 8 ? "#f6a33a" : "#2fc296"}"/>`).join("")}</g>
        <path d="M95 5L${W} 5L${W} 60Z" fill="#fff" opacity=".07"/></g>
      <rect x="${W / 2 - 10}" y="4" width="20" height="5" rx="2" fill="#0b0c0f"/>`);
    return s;
  } };

  registry.mini = { label: "Mac mini / 台式主机", draw({ shadow, box, plane, faceY }) {
    let s = shadow(0, 0, 112, 112, 24, 0.2);
    s += box({ x: 10, y: 10, w: 92, d: 92, h: 4, r: 18, side: "#26292e", top: "#33363c", rim: 0.1 });
    s += box({ z: 3, w: 112, d: 112, h: 38, r: 24, side: "#d9dde3", top: "url(#gAlu)", rim: 0.95 });
    s += plane(41, `<rect width="112" height="112" rx="24" fill="url(#gSheen)" opacity=".55"/>`);
    s += faceY(0, 112, 41, `<rect x="33" y="21" width="8" height="3.4" rx="1.7" fill="#3a3e45"/><rect x="45" y="21" width="8" height="3.4" rx="1.7" fill="#3a3e45"/><circle cx="60" cy="22.7" r="1.9" fill="#3a3e45"/><circle cx="82" cy="22.7" r="1.3" fill="#fff" filter="url(#fGlow)"/>`);
    return s;
  } };

  registry.router = { label: "Wi-Fi 路由器", draw({ shadow, box, plane, faceY }) {
    let s = shadow(0, 0, 150, 92, 16, 0.2);
    // Antennas stand behind the body, so draw them first.
    for (const x of [20, 73, 124]) s += box({ x, y: 3, z: 14, w: 7, d: 7, h: 80, r: 3.5, side: "#e7eaef", top: "#fafbfc", rim: 0.6 });
    s += box({ w: 150, d: 92, h: 24, r: 15, side: "#eceef2", top: "url(#gWhite)", grooves: [7] });
    let slots = "";
    for (let i = 0; i < 12; i++) slots += `<rect x="${21 + i * 9.2}" y="22" width="4.6" height="38" rx="2.3" fill="#dde1e8"/><rect x="${21 + i * 9.2}" y="23.3" width="4.6" height="1.2" rx=".6" fill="#c9ced7"/>`;
    s += plane(24, `${slots}<rect x="58" y="72" width="34" height="5" rx="2.5" fill="#29d07f" filter="url(#fGlow)"/>`);
    s += faceY(0, 92, 24, [30, 42, 54, 66].map((u, i) => `<circle cx="${u}" cy="12.5" r="2.2" fill="${i === 3 ? "#4aa7ff" : "#2fd283"}" filter="url(#fGlow)"/>`).join(""));
    return s;
  } };

  registry.phone = { label: "手机 / 热点", draw({ shadow, box, plane, faceX }) {
    let s = shadow(0, 0, 74, 148, 16, 0.2);
    s += box({ w: 74, d: 148, h: 8, r: 16, side: "#5d6370", top: "#1b1d22", rim: 0.35, grooves: [4] });
    s += plane(8, `<defs><clipPath id="cPhone"><rect x="4" y="4" width="66" height="140" rx="12"/></clipPath></defs>
      <g clip-path="url(#cPhone)"><rect width="74" height="148" fill="url(#gWall)"/>
        <circle cx="18" cy="110" r="42" fill="url(#gBlobA)"/><circle cx="62" cy="38" r="38" fill="url(#gBlobB)"/><circle cx="54" cy="128" r="30" fill="url(#gBlobC)"/></g>
      <rect x="26" y="10" width="22" height="7" rx="3.5" fill="#050608"/>
      <g transform="translate(37 74)" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round"><path d="M-4 3.5a5.5 5.5 0 0 1 0-7.5l3-3a5.5 5.5 0 0 1 7.8 7.8l-1.2 1.2"/><path d="M4-3.5a5.5 5.5 0 0 1 0 7.5l-3 3a5.5 5.5 0 0 1-7.8-7.8l1.2-1.2"/></g>
      <rect x="18" y="88" width="38" height="9" rx="4.5" fill="#2fd283"/><rect x="4" y="4" width="66" height="22" rx="12" fill="#fff" opacity=".08"/>`);
    s += faceX(74, 0, 148, 7, `<rect x="40" y="2.2" width="16" height="2.4" rx="1.2" fill="#8c929c"/>`);
    return s;
  } };

  registry.dongle = { label: "USB / 有线网卡", draw({ shadow, box, plane, faceX }) {
    let s = shadow(-34, 6, 104, 40, 10, 0.16);
    s += plane(0.5, `<path d="M-20 28C-30 40-28 58-8 62" fill="none" stroke="#2a2d33" stroke-width="5" stroke-linecap="round"/>`);
    s += box({ x: -30, y: 22, w: 16, d: 12, h: 6, r: 3, side: "#c9ced6", top: "#eef0f3", rim: 0.8 });
    s += box({ x: -16, y: 24, w: 10, d: 8, h: 5, r: 2, side: "#2a2d33", top: "#3a3e45", rim: 0.2 });
    s += box({ w: 64, d: 40, h: 16, r: 9, side: "#3c4048", top: "#50555e", rim: 0.35 });
    s += plane(16, `<rect x="8" y="8" width="48" height="24" rx="5" fill="#5b616b"/><text x="32" y="24" font-size="8" font-weight="700" fill="#aab1bc" text-anchor="middle" font-family="-apple-system,Helvetica,sans-serif">LAN</text>`);
    s += faceX(64, 0, 40, 16, `<rect x="10" y="3.5" width="20" height="10" rx="1.5" fill="#141518"/><g fill="#d6b04a">${[0, 1, 2, 3, 4, 5].map((i) => `<rect x="${12.5 + i * 2.6}" y="4.5" width="1.3" height="3"/>`).join("")}</g>
      <circle cx="6" cy="6" r="1.4" fill="#2fd283" filter="url(#fGlow)"/><circle cx="34" cy="6" r="1.4" fill="#ffb02e" filter="url(#fGlow)"/>`);
    return s;
  } };

  registry.cpe = { label: "5G CPE / 室内路由", draw({ shadow, box, plane, faceY }) {
    let s = shadow(0, 0, 64, 64, 18, 0.22);
    s += box({ w: 64, d: 64, h: 104, r: 18, side: "#eceff3", top: "url(#gWhite)", grooves: [10, 16, 22] });
    let holes = "";
    for (let i = 0; i < 5; i++) for (let j = 0; j < 5; j++) holes += `<circle cx="${16 + i * 8}" cy="${16 + j * 8}" r="1.6" fill="#d3d8e0"/>`;
    s += plane(104, holes);
    s += faceY(0, 64, 104, `<rect x="22" y="14" width="20" height="4" rx="2" fill="#2fd283" filter="url(#fGlow)"/><text x="32" y="38" font-size="11" font-weight="800" fill="#9aa1ab" text-anchor="middle" font-family="-apple-system,Helvetica,sans-serif">5G</text>`);
    return s;
  } };

  registry.globe = { label: "互联网 / 地球", pad: 2, draw({ bounds }) {
    bounds(-70, -70, 70, 70); // Drawn in plain 2D, so the box is declared by hand.
    return `<defs><clipPath id="cGlobe"><circle r="44"/></clipPath></defs>
    <ellipse cy="64" rx="42" ry="8" fill="#0c1d4a" opacity=".16" filter="url(#fShadow)"/>
    <circle r="64" fill="url(#gHalo)"/>
    <g transform="rotate(-16)"><path d="M-63 0A63 17 0 0 1 63 0" fill="none" stroke="#9fbcff" stroke-opacity=".55" stroke-width="2"/></g>
    <circle r="44" fill="url(#gGlobe)"/>
    <g clip-path="url(#cGlobe)">
      <g fill="#fff" opacity=".2"><path d="M-30-22c8-8 22-10 28-4 4 4-2 10-8 12-6 3-6 10-14 10-8 0-12-10-6-18z"/><path d="M8 4c8-4 22-2 26 6 3 7-6 18-14 22-6 3-10-4-10-10 0-6-8-14-2-18z"/><path d="M-40 10c4 0 8 6 6 12s-8 6-10 0 0-12 4-12z"/></g>
      <g fill="none" stroke="#fff" stroke-opacity=".3" stroke-width="1.1"><ellipse rx="44" ry="10"/><ellipse cy="-24" rx="37" ry="8"/><ellipse cy="24" rx="37" ry="8"/><ellipse rx="16" ry="44"/><ellipse rx="32" ry="44"/><line y1="-44" y2="44"/></g>
    </g>
    <ellipse cx="-15" cy="-21" rx="19" ry="11" fill="#fff" opacity=".5" filter="url(#fBlur)"/>
    <circle r="43.5" fill="none" stroke="#fff" stroke-opacity=".45"/>
    <g transform="rotate(-16)"><path d="M-63 0A63 17 0 0 0 63 0" fill="none" stroke="url(#gOrbit)" stroke-width="2.4"/><circle cx="44" cy="12.2" r="3.6" fill="#fff" filter="url(#fGlow)"/></g>`;
  } };

  /* ---------------- output ---------------- */
  const cache = {};
  let extraDefs = "";
  // Renders one device once and remembers its body and viewBox.
  function render(name) {
    if (cache[name]) return cache[name];
    const dev = registry[name];
    if (!dev) throw new Error(`unknown device "${name}". Known: ${Object.keys(registry).join(", ")}`);
    reset();
    const body = dev.draw(kit);
    const pad = dev.pad ?? 14;
    const [x0, y0, x1, y1] = bb;
    const view = [f(x0 - pad), f(y0 - pad), f(x1 - x0 + 2 * pad), f(y1 - y0 + 2 * pad)];
    return (cache[name] = { body, view });
  }
  const names = () => Object.keys(registry);
  const defs = () => DEFS + extraDefs;
  // Hidden <svg> holding shared defs and one <symbol id="dev-NAME"> per device.
  function sprite(list = names()) {
    const symbols = list.map((n) => { const { body, view } = render(n); return `<symbol id="dev-${n}" viewBox="${view.join(" ")}" overflow="visible">${body}</symbol>`; });
    return `<svg xmlns="http://www.w3.org/2000/svg" width="0" height="0" style="position:absolute" aria-hidden="true"><defs>${defs()}${symbols.join("")}</defs></svg>`;
  }
  // A self-contained .svg file for one device. width sets the pixel width; height follows the aspect ratio.
  function svg(name, { width } = {}) {
    const { body, view } = render(name);
    const w = width || Math.round(view[2]), h = Math.round(w * view[3] / view[2]);
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${view.join(" ")}" width="${w}" height="${h}" role="img" aria-label="${registry[name].label}"><defs>${defs()}</defs>${body}</svg>`;
  }
  // Inserts the sprite into the page once. Use with <svg><use href="#dev-mbp"/></svg>.
  function install(doc = document, list) {
    const old = doc.getElementById("iso-devices-sprite");
    if (old) old.remove();
    doc.body.insertAdjacentHTML("afterbegin", sprite(list).replace("<svg ", '<svg id="iso-devices-sprite" '));
  }
  // Registers a new device. draw(kit) gets the kit; give any clipPath a unique id.
  function add(name, { label = name, draw, pad, defs: more = "" }) {
    registry[name] = { label, draw, pad };
    delete cache[name];
    extraDefs += more;
  }
  const size = (name) => render(name).view.slice(2);
  const label = (name) => registry[name].label;

  return { kit, names, label, size, sprite, svg, install, add, DEFS };
});
