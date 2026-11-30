import { icon } from "./icons.js";

// h builds a DOM element. Text always goes in as text nodes, never as HTML,
// because device names come from the network and cannot be trusted.
export function h(tag, attrs = {}, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else if (k === "value") el.value = v;
    else if (v === true) el.setAttribute(k, "");
    else el.setAttribute(k, v);
  }
  for (const c of children.flat(Infinity)) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

// passwordField wraps a password input with a button that shows or hides
// what was typed.
export function passwordField(input) {
  const toggle = h("button", { class: "pw-toggle", type: "button", "aria-label": "Show password", "aria-pressed": "false", title: "Show password" }, icon("eye", 18));
  toggle.addEventListener("click", () => {
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    const label = show ? "Hide password" : "Show password";
    toggle.setAttribute("aria-label", label);
    toggle.setAttribute("aria-pressed", String(show));
    toggle.title = label;
    toggle.replaceChildren(icon(show ? "eyeOff" : "eye", 18));
    input.focus();
  });
  if (input.disabled) toggle.disabled = true;
  return h("span", { class: "pw-field" }, input, toggle);
}

let toastTimer;

// toast shows a short message at the bottom of the screen.
export function toast(message, kind = "info") {
  let el = document.getElementById("toast");
  if (!el) {
    el = h("div", { id: "toast", role: "status" });
    document.body.append(el);
  }
  el.textContent = message;
  el.className = "toast show " + kind;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.remove("show"), 4000);
}

// confirmDialog asks a yes or no question in a modal and resolves to a boolean.
export function confirmDialog(title, message, okLabel = "Continue") {
  return new Promise((resolve) => {
    const dlg = h("dialog", { class: "dialog" },
      h("h3", {}, title),
      h("p", {}, message),
      h("div", { class: "actions" },
        h("button", { class: "btn", onclick: () => dlg.close("no") }, "Cancel"),
        h("button", { class: "btn danger", onclick: () => dlg.close("yes") }, okLabel),
      ),
    );
    dlg.addEventListener("close", () => {
      dlg.remove();
      resolve(dlg.returnValue === "yes");
    });
    document.body.append(dlg);
    dlg.showModal();
  });
}

// pill shows a capability status.
export function capPill(cap) {
  const status = cap?.status || "unsupported";
  const label = { supported: "Available", partial: "Partial", unsupported: "Not supported" }[status] || "Not supported";
  return h("span", { class: "pill " + status }, label);
}

export function canUse(status, id) {
  const s = status.profile?.caps?.[id]?.status;
  return s === "supported" || s === "partial";
}

export function timeShort(iso) {
  return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export function timeAgo(iso) {
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return Math.floor(s / 60) + " min ago";
  if (s < 86400) return Math.floor(s / 3600) + " h ago";
  return Math.floor(s / 86400) + " d ago";
}

const SVG = "http://www.w3.org/2000/svg";

function svgEl(tag, attrs) {
  const el = document.createElementNS(SVG, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  return el;
}

// The hover tooltip, shared by every chart. Lines are plain text.
function tip(ev, lines) {
  let el = document.getElementById("tip");
  if (!el) {
    el = h("div", { id: "tip", class: "tip", role: "tooltip" });
    document.body.append(el);
  }
  if (!lines) {
    el.classList.remove("show");
    return;
  }
  el.replaceChildren(...lines.map((l, i) => h("div", { class: i === 0 ? "tip-title" : "" }, l)));
  el.classList.add("show");
  const pad = 14;
  const r = el.getBoundingClientRect();
  let x = ev.clientX + pad;
  if (x + r.width > window.innerWidth - 8) x = ev.clientX - r.width - pad;
  el.style.left = x + "px";
  el.style.top = Math.max(8, ev.clientY - r.height - pad) + "px";
}

function hoverable(el, lines) {
  el.addEventListener("mousemove", (ev) => tip(ev, lines()));
  el.addEventListener("mouseleave", (ev) => tip(ev, null));
  return el;
}

let gradID = 0;

// niceMax rounds a chart top up to 1, 2 or 5 times a power of ten.
function niceMax(v) {
  if (v <= 0) return 1;
  const p = Math.pow(10, Math.floor(Math.log10(v)));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p;
  return 10 * p;
}

// healthBars draws one bar per hour: full when every check passed, shorter
// and amber or red when some failed, a stub when none ran.
export function healthBars(hours, height = 40) {
  const w = 8, gap = 3;
  const svg = svgEl("svg", { viewBox: `0 0 ${hours.length * (w + gap) - gap} ${height}`, class: "bars", role: "img",
    "aria-label": "Connection health for the last 24 hours", preserveAspectRatio: "none" });
  hours.forEach((hr, i) => {
    const ok = hr.ok;
    const hgt = ok === null ? 3 : Math.max(4, (ok / 100) * height);
    const cls = ok === null ? "none" : ok >= 99 ? "good" : ok >= 90 ? "meh" : "bad";
    const r = svgEl("rect", { x: i * (w + gap), y: height - hgt, width: w, height: hgt, rx: 2, class: "bar " + cls });
    hoverable(r, () => [timeShort(hr.hour), ok === null ? "No checks" : ok.toFixed(0) + "% of checks good"]);
    svg.append(r);
  });
  return svg;
}

// lineChart draws download and upload speed over the saved tests, oldest
// on the left, as two soft areas with a hover crosshair.
export function lineChart(tests, height = 200) {
  const W = 640, H = height, L = 44, R = 12, T = 12, B = 26;
  const data = [...tests].reverse();
  const max = niceMax(Math.max(1, ...data.flatMap((t) => [t.download_mbps, t.upload_mbps])));
  const x = (i) => L + (data.length === 1 ? (W - L - R) / 2 : (i * (W - L - R)) / (data.length - 1));
  const y = (v) => T + (1 - v / max) * (H - T - B);
  const svg = svgEl("svg", { viewBox: `0 0 ${W} ${H}`, class: "chart", role: "img", "aria-label": "Speed test history, download and upload in Mbps" });
  const defs = svgEl("defs", {});
  svg.append(defs);

  for (const f of [0, 0.5, 1]) {
    svg.append(svgEl("line", { x1: L, x2: W - R, y1: y(max * f), y2: y(max * f), class: f === 0 ? "axis" : "gridline" }));
    const t = svgEl("text", { x: L - 8, y: y(max * f) + 4, class: "axis-label", "text-anchor": "end" });
    t.textContent = String(Math.round(max * f));
    svg.append(t);
  }
  if (data.length) {
    for (const [i, anchor] of [[0, "start"], [data.length - 1, "end"]]) {
      if (i === 0 && data.length === 1) continue;
      const t = svgEl("text", { x: x(i), y: H - 6, class: "axis-label", "text-anchor": data.length === 1 ? "middle" : anchor });
      t.textContent = dateShort(data[i].created_at);
      svg.append(t);
    }
  }

  for (const [key, cls] of [["download_mbps", "down"], ["upload_mbps", "up"]]) {
    const id = "g" + ++gradID;
    const g = svgEl("linearGradient", { id, x1: 0, y1: 0, x2: 0, y2: 1 });
    g.append(svgEl("stop", { offset: 0, class: "stop " + cls, "stop-opacity": 0.32 }));
    g.append(svgEl("stop", { offset: 1, class: "stop " + cls, "stop-opacity": 0 }));
    defs.append(g);
    const pts = data.map((t, i) => [x(i), y(t[key])]);
    if (pts.length > 1) {
      const area = `M${pts[0][0]},${y(0)} ` + pts.map(([a, b]) => `L${a},${b}`).join(" ") + ` L${pts[pts.length - 1][0]},${y(0)} Z`;
      svg.append(svgEl("path", { d: area, fill: `url(#${id})` }));
      svg.append(svgEl("polyline", { points: pts.map((p) => p.join(",")).join(" "), class: "series " + cls }));
    } else if (pts.length === 1) {
      svg.append(svgEl("circle", { cx: pts[0][0], cy: pts[0][1], r: 5, class: "dot " + cls }));
    }
  }

  // Crosshair and tooltip for the nearest test.
  const cross = svgEl("line", { y1: T, y2: H - B, class: "cross", visibility: "hidden" });
  const dots = ["down", "up"].map((cls) => svgEl("circle", { r: 5, class: "dot ring " + cls, visibility: "hidden" }));
  svg.append(cross, ...dots);
  const hit = svgEl("rect", { x: L, y: T, width: W - L - R, height: H - T - B, fill: "transparent" });
  hit.addEventListener("mousemove", (ev) => {
    if (!data.length) return;
    const box = svg.getBoundingClientRect();
    const px = ((ev.clientX - box.left) / box.width) * W;
    let i = data.length === 1 ? 0 : Math.round(((px - L) / (W - L - R)) * (data.length - 1));
    i = Math.max(0, Math.min(data.length - 1, i));
    const t = data[i];
    cross.setAttribute("x1", x(i));
    cross.setAttribute("x2", x(i));
    cross.setAttribute("visibility", "visible");
    [t.download_mbps, t.upload_mbps].forEach((v, k) => {
      dots[k].setAttribute("cx", x(i));
      dots[k].setAttribute("cy", y(v));
      dots[k].setAttribute("visibility", "visible");
    });
    tip(ev, [dateTime(t.created_at), "Download " + t.download_mbps.toFixed(1) + " Mbps", "Upload " + t.upload_mbps.toFixed(1) + " Mbps"]);
  });
  hit.addEventListener("mouseleave", (ev) => {
    cross.setAttribute("visibility", "hidden");
    dots.forEach((d) => d.setAttribute("visibility", "hidden"));
    tip(ev, null);
  });
  svg.append(hit);
  return svg;
}

// sparkline draws a small trend line with a soft fill, for stat tiles.
export function sparkline(values, cls, label) {
  const W = 120, H = 36, P = 3;
  const svg = svgEl("svg", { viewBox: `0 0 ${W} ${H}`, class: "spark", role: "img", "aria-label": label, preserveAspectRatio: "none" });
  if (values.length < 2) return svg;
  const lo = Math.min(...values), hi = Math.max(...values);
  // A flat series sits in the middle, not on the bottom edge.
  const yOf = (v) => (hi === lo ? H / 2 : H - P - ((v - lo) / (hi - lo)) * (H - 2 * P));
  const pts = values.map((v, i) => [(i * W) / (values.length - 1), yOf(v)]);
  const id = "g" + ++gradID;
  const g = svgEl("linearGradient", { id, x1: 0, y1: 0, x2: 0, y2: 1 });
  g.append(svgEl("stop", { offset: 0, class: "stop " + cls, "stop-opacity": 0.3 }));
  g.append(svgEl("stop", { offset: 1, class: "stop " + cls, "stop-opacity": 0 }));
  const defs = svgEl("defs", {});
  defs.append(g);
  svg.append(defs,
    svgEl("path", { d: `M0,${H} ` + pts.map(([a, b]) => `L${a},${b}`).join(" ") + ` L${W},${H} Z`, fill: `url(#${id})` }),
    svgEl("polyline", { points: pts.map((p) => p.join(",")).join(" "), class: "series " + cls, "vector-effect": "non-scaling-stroke" }));
  return svg;
}

// donut draws parts of a whole. segments: [{label, value, cls}].
export function donut(segments, centerText, centerSub) {
  const S = 140, r = 54, sw = 16, c = 2 * Math.PI * r;
  const total = segments.reduce((a, s) => a + s.value, 0);
  const svg = svgEl("svg", { viewBox: `0 0 ${S} ${S}`, class: "donut", role: "img",
    "aria-label": segments.map((s) => s.label + " " + s.value).join(", ") });
  svg.append(svgEl("circle", { cx: S / 2, cy: S / 2, r, class: "donut-track", "stroke-width": sw, fill: "none" }));
  let offset = 0;
  const gap = segments.filter((s) => s.value > 0).length > 1 ? 3 : 0;
  for (const s of segments) {
    if (!s.value) continue;
    const len = (s.value / total) * c;
    const arc = svgEl("circle", {
      cx: S / 2, cy: S / 2, r, fill: "none", "stroke-width": sw, class: "donut-seg " + s.cls,
      "stroke-dasharray": `${Math.max(0, len - gap)} ${c}`, "stroke-dashoffset": -offset,
      transform: `rotate(-90 ${S / 2} ${S / 2})`,
    });
    hoverable(arc, () => [s.label, s.value + " of " + total + " (" + Math.round((s.value / total) * 100) + "%)"]);
    svg.append(arc);
    offset += len;
  }
  const t1 = svgEl("text", { x: S / 2, y: S / 2 + 4, class: "donut-num", "text-anchor": "middle" });
  t1.textContent = centerText;
  const t2 = svgEl("text", { x: S / 2, y: S / 2 + 22, class: "donut-sub", "text-anchor": "middle" });
  t2.textContent = centerSub;
  svg.append(t1, t2);
  return svg;
}

// ring draws a percentage as a circle that fills up.
export function ring(pct, cls, label) {
  const S = 64, r = 26, sw = 7, c = 2 * Math.PI * r;
  const svg = svgEl("svg", { viewBox: `0 0 ${S} ${S}`, class: "ring", role: "img", "aria-label": label });
  svg.append(svgEl("circle", { cx: S / 2, cy: S / 2, r, fill: "none", "stroke-width": sw, class: "donut-track" }));
  svg.append(svgEl("circle", {
    cx: S / 2, cy: S / 2, r, fill: "none", "stroke-width": sw, class: "ring-fill " + cls, "stroke-linecap": "round",
    "stroke-dasharray": `${(Math.max(0, Math.min(100, pct)) / 100) * c} ${c}`, transform: `rotate(-90 ${S / 2} ${S / 2})`,
  }));
  return svg;
}

// legend lists series with a color key, so color is never the only label.
export function legend(items) {
  return h("div", { class: "legend small" }, items.map(([cls, label]) => h("span", { class: "legend-item" }, h("span", { class: "key " + cls }), label)));
}

// popover is a "?" button that opens a short explanation next to it.
export function popover(title, ...body) {
  const panel = h("div", { class: "popover", role: "dialog", "aria-label": title, hidden: true },
    h("h4", {}, title), ...body);
  const btn = h("button", { type: "button", class: "help-btn", "aria-label": "What is " + title + "?", "aria-expanded": "false" }, "?");
  const close = () => { panel.hidden = true; btn.setAttribute("aria-expanded", "false"); };
  btn.addEventListener("click", (ev) => {
    ev.stopPropagation();
    const open = panel.hidden;
    document.querySelectorAll(".popover").forEach((p) => { p.hidden = true; });
    panel.hidden = !open;
    btn.setAttribute("aria-expanded", String(open));
  });
  panel.addEventListener("click", (ev) => ev.stopPropagation());
  panel.addEventListener("close-popover", close);
  return h("span", { class: "pop-wrap" }, btn, panel);
}

// One listener for every popover: a click outside or Escape closes them.
function closePopovers() {
  document.querySelectorAll(".popover").forEach((p) => p.dispatchEvent(new Event("close-popover")));
}
document.addEventListener("click", closePopovers);
document.addEventListener("keydown", (ev) => { if (ev.key === "Escape") closePopovers(); });

export function dateShort(iso) {
  return new Date(iso).toLocaleDateString([], { month: "short", day: "numeric" });
}

export function dateTime(iso) {
  return new Date(iso).toLocaleString([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

export function duration(fromIso, toIso) {
  const mins = Math.round((new Date(toIso) - new Date(fromIso)) / 60000);
  if (mins < 60) return mins + " min";
  return Math.floor(mins / 60) + " h " + (mins % 60) + " min";
}
