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

// healthBars draws one bar per hour: full and green when every check
// passed, shorter and orange or red when some failed, a stub when none ran.
export function healthBars(hours, height = 36) {
  const w = 8, gap = 3;
  const svg = svgEl("svg", { viewBox: `0 0 ${hours.length * (w + gap)} ${height}`, class: "bars", role: "img",
    "aria-label": "Connection health for the last 24 hours" });
  hours.forEach((hr, i) => {
    const ok = hr.ok;
    const hgt = ok === null ? 3 : Math.max(4, (ok / 100) * height);
    const cls = ok === null ? "none" : ok >= 99 ? "good" : ok >= 90 ? "meh" : "bad";
    const r = svgEl("rect", { x: i * (w + gap), y: height - hgt, width: w, height: hgt, rx: 2, class: "bar " + cls });
    const t = svgEl("title", {});
    t.textContent = new Date(hr.hour).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) +
      (ok === null ? ", no checks" : ", " + ok.toFixed(0) + "% good");
    r.append(t);
    svg.append(r);
  });
  return svg;
}

// lineChart draws download and upload speed over the saved tests, oldest
// on the left.
export function lineChart(tests) {
  const W = 600, H = 140, pad = 24;
  const data = [...tests].reverse();
  const max = Math.max(1, ...data.flatMap((t) => [t.download_mbps, t.upload_mbps]));
  const x = (i) => pad + (data.length === 1 ? (W - 2 * pad) / 2 : (i * (W - 2 * pad)) / (data.length - 1));
  const y = (v) => H - pad - (v / max) * (H - 2 * pad);
  const svg = svgEl("svg", { viewBox: `0 0 ${W} ${H}`, class: "chart", role: "img", "aria-label": "Speed test history" });
  svg.append(svgEl("line", { x1: pad, x2: W - pad, y1: H - pad, y2: H - pad, class: "axis" }));
  const top = svgEl("text", { x: pad, y: 12, class: "axis-label" });
  top.textContent = Math.round(max) + " Mbps";
  svg.append(top);
  for (const [key, cls] of [["download_mbps", "down"], ["upload_mbps", "up"]]) {
    const pts = data.map((t, i) => `${x(i)},${y(t[key])}`).join(" ");
    svg.append(svgEl("polyline", { points: pts, class: "series " + cls }));
    data.forEach((t, i) => svg.append(svgEl("circle", { cx: x(i), cy: y(t[key]), r: 3, class: "dot " + cls })));
  }
  return svg;
}

export function dateTime(iso) {
  return new Date(iso).toLocaleString([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

export function duration(fromIso, toIso) {
  const mins = Math.round((new Date(toIso) - new Date(fromIso)) / 60000);
  if (mins < 60) return mins + " min";
  return Math.floor(mins / 60) + " h " + (mins % 60) + " min";
}
