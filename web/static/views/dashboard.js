import { api } from "../api.js";
import { h, capPill, canUse, healthBars, lineChart, sparkline, donut, ring, legend, timeAgo, dateTime } from "../dom.js";
import { icon } from "../icons.js";
import { openReport } from "./report.js";

// Built features, in display order, each with the screen that runs it.
const features = [
  { id: "devices", title: "Connected devices", text: "See who is on your network.", page: "#/devices", icon: "devices" },
  { id: "block_device", title: "Block devices", text: "Kick a device off, for good or for a while.", page: "#/devices", icon: "block" },
  { id: "mac_filter", title: "MAC filter", text: "Allow or block devices by hardware address.", page: "#/mac-filter", icon: "list" },
  { id: "site_filter", title: "Site filter", text: "Block specific websites.", page: "#/site-filter", icon: "globe" },
  { id: "dns", title: "Category blocker", text: "Block adult, malware or ad sites for the whole house.", page: "#/category-blocker", icon: "layers" },
  { id: "config_backup", title: "Backups", text: "Save router settings and restore them.", page: "#/backups", icon: "backup" },
  { id: "wifi", title: "Wi-Fi", text: "Names, passwords, QR codes and the quietest channel.", page: "#/wifi", icon: "wifi" },
  { id: "security", title: "Security check", text: "WPS, remote access, UPnP and weak Wi-Fi, with one-click fixes.", page: "#/security", icon: "lock" },
  { id: "reboot", title: "Reboot", text: "Restart the router now or every week.", page: "#/network", icon: "power" },
];

// Planned features, shown in one slim row so nothing looks broken.
const planned = [["devices", "Schedules per group"]];

export async function dashboardView(status) {
  const guest = status.state === "guest";
  const [devices, speeds, health] = await Promise.all([
    api("GET", "/devices").catch(() => []),
    api("GET", "/speedtest/history").catch(() => []),
    api("GET", "/uptime").catch(() => null),
  ]);

  return h("div", { class: "page dash" },
    heroCard(status, devices),
    h("div", { class: "tiles" },
      devicesTile(devices),
      speedTile("Download", speeds, "download_mbps", "down", "down"),
      speedTile("Upload", speeds, "upload_mbps", "up", "up"),
      uptimeTile(health)),
    h("div", { class: "dash-grid" },
      speedChartCard(speeds),
      connectionCard(devices)),
    h("div", { class: "dash-grid flip" },
      onlineCard(devices),
      healthCard(health)),
    h("h3", { class: "section-title" }, "Features"),
    h("div", { class: "features" }, features.map((f) => featureCard(f, status, guest))),
    h("div", { class: "planned" },
      h("span", { class: "muted small" }, "Coming soon"),
      planned.map(([ic, label]) => h("span", { class: "chip" }, icon(ic, 14), label))),
  );
}

function heroCard(status, devices) {
  const p = status.profile || {};
  const info = p.info || {};
  const generic = status.state === "generic";
  const guest = status.state === "guest";
  const name = status.demo ? "Fake Router" : [info.vendor, info.model].filter(Boolean).join(" ") || (generic ? "Your router" : "Router");
  const online = devices.filter((d) => d.online).length;
  const mode = status.demo ? "Demo" : { ready: "Admin", guest: "Guest", generic: "No driver" }[status.state] || "";

  return h("section", { class: "card hero-card" },
    h("div", { class: "hero-main" },
      h("div", { class: "router-badge" }, icon("router", 34), h("span", { class: "pulse" })),
      h("div", {},
        h("p", { class: "eyebrow" }, "Your router", mode && h("span", { class: "tag accent" }, mode)),
        h("h2", { class: "big" }, name),
        h("div", { class: "facts-row" },
          fact("Gateway", status.gateway_ip),
          fact("Firmware", info.firmware),
          fact("ISP", info.isp),
          fact("Online now", online + (online === 1 ? " device" : " devices"))))),
    h("div", { class: "quick" },
      h("a", { class: "btn primary", href: "#/network" }, icon("gauge", 18), "Speed test"),
      h("a", { class: "btn glass", href: "#/network" }, icon("pulse", 18), "Check connection"),
      canUse(status, "config_backup") && !guest && h("a", { class: "btn glass", href: "#/backups" }, icon("backup", 18), "Back up"),
      status.state === "ready" && !status.demo &&
        h("button", { class: "btn ghost", type: "button", onclick: (ev) => openReport(ev.currentTarget) }, icon("check", 18), "Works on my router")),
    p.untested && h("div", { class: "banner warn" }, "This firmware is not tested with Lanlord yet, so some features may behave differently."),
    generic && h("div", { class: "banner" }, "There is no driver for this router yet, so Lanlord shows what this computer sees. ",
      h("a", { href: "#/welcome" }, "How to enable sign in")),
    guest && h("div", { class: "banner" }, "Guest mode. You can look around, but changes need the admin password. ",
      h("a", { href: "#/unlock" }, "Sign in")));
}

function fact(label, value) {
  if (!value) return null;
  return h("div", { class: "fact" }, h("span", { class: "muted small" }, label), h("strong", {}, value));
}

// devicesPerDay counts devices seen on each of the last 7 days, from the
// first and last time each device was seen.
function devicesPerDay(devices) {
  const out = [];
  const day = 86400000;
  const end = new Date();
  end.setHours(24, 0, 0, 0);
  for (let i = 6; i >= 0; i--) {
    const hi = end.getTime() - i * day, lo = hi - day;
    out.push(devices.filter((d) => new Date(d.first_seen).getTime() < hi && new Date(d.last_seen).getTime() >= lo).length);
  }
  return out;
}

function tile(label, ic, value, unit, sub, extra) {
  return h("section", { class: "card tile" },
    h("div", { class: "tile-head" }, h("span", { class: "tile-icon" }, icon(ic, 18)), h("span", { class: "eyebrow" }, label)),
    h("p", { class: "tile-num" }, value, unit && h("small", {}, " " + unit)),
    h("p", { class: "muted small" }, sub),
    extra);
}

function devicesTile(devices) {
  const online = devices.filter((d) => d.online).length;
  const fresh = devices.filter((d) => Date.now() - new Date(d.first_seen).getTime() < 86400000).length;
  return tile("Devices online", "devices", String(online), "",
    devices.length + " known" + (fresh ? ", " + fresh + " new today" : ""),
    sparkline(devicesPerDay(devices), "c3", "Devices seen per day, last 7 days"));
}

function speedTile(label, speeds, key, cls, ic) {
  if (!speeds.length) {
    return tile(label, ic, "-", "", h("a", { href: "#/network" }, "Run your first speed test"));
  }
  const last = speeds[0];
  const series = speeds.slice(0, 12).reverse().map((s) => s[key]);
  return tile(label, ic, last[key].toFixed(0), "Mbps", "Tested " + timeAgo(last.created_at),
    sparkline(series, cls, label + " speed, recent tests"));
}

function uptimeTile(health) {
  const v = health?.day?.internet;
  if (v === null || v === undefined) {
    return tile("Uptime, 24 h", "pulse", "-", "", "Lanlord checks in the background while it runs.");
  }
  const cls = v >= 99 ? "good" : v >= 90 ? "meh" : "bad";
  return h("section", { class: "card tile" },
    h("div", { class: "tile-head" }, h("span", { class: "tile-icon" }, icon("pulse", 18)), h("span", { class: "eyebrow" }, "Uptime, 24 h")),
    h("div", { class: "tile-ring" },
      ring(v, cls, "Internet up " + v.toFixed(1) + "% of the last 24 hours"),
      h("div", {},
        h("p", { class: "tile-num" }, v.toFixed(v >= 99.95 ? 0 : 1), h("small", {}, " %")),
        h("p", { class: "muted small" }, health.outages.length ? health.outages.length + " outages logged" : "No outages"))));
}

function speedChartCard(speeds) {
  return h("section", { class: "card chart-card" },
    h("div", { class: "card-head" },
      h("div", {}, h("h3", {}, "Internet speed"), h("p", { class: "muted small" }, "Mbps, each speed test")),
      speeds.length > 0 && legend([["down", "Download"], ["up", "Upload"]])),
    speeds.length
      ? lineChart(speeds.slice(0, 30))
      : empty("gauge", "No speed tests yet", "Run one to see how fast your internet really is.", "#/network", "Run speed test"));
}

const connKinds = [
  ["wifi", "Wi-Fi", "c1", (c) => c && c !== "wired"],
  ["wired", "Cable", "c2", (c) => c === "wired"],
  ["unknown", "Unknown", "c0", (c) => !c],
];

function connectionCard(devices) {
  const online = devices.filter((d) => d.online);
  const segs = connKinds.map(([, label, cls, test]) => ({ label, cls, value: online.filter((d) => test(d.conn)).length }));
  return h("section", { class: "card chart-card" },
    h("div", { class: "card-head" }, h("div", {}, h("h3", {}, "How devices connect"), h("p", { class: "muted small" }, "Online now"))),
    online.length
      ? h("div", { class: "donut-wrap" },
          donut(segs, String(online.length), "online"),
          h("ul", { class: "donut-legend" }, segs.map((s) =>
            h("li", {}, h("span", { class: "key " + s.cls }), h("span", { class: "grow" }, s.label), h("strong", {}, String(s.value))))))
      : empty("wifi", "No devices online", "Devices show up here as soon as Lanlord sees them.", "#/devices", "Open devices"));
}

// kindOf guesses a device type from its name, for the avatar only.
function kindOf(d) {
  const s = [d.name, d.hostname, d.vendor].join(" ").toLowerCase();
  if (/iphone|android|pixel|galaxy|phone|oneplus|xiaomi|redmi|oppo|vivo|huawei-/.test(s)) return "phone";
  if (/macbook|laptop|thinkpad|notebook|desktop|-pc|windows|imac|dell|lenovo|hp /.test(s)) return "laptop";
  if (/tv|roku|chromecast|fire|bravia|appletv|apple-tv|shield/.test(s)) return "tv";
  return "chip";
}

function onlineCard(devices) {
  const online = devices.filter((d) => d.online).slice(0, 6);
  return h("section", { class: "card" },
    h("div", { class: "card-head" },
      h("div", {}, h("h3", {}, "Online now"), h("p", { class: "muted small" }, "Most recently seen")),
      h("a", { class: "btn small glass", href: "#/devices" }, "See all", icon("arrow", 14))),
    online.length
      ? h("ul", { class: "device-list" }, online.map((d) =>
          h("li", {},
            h("span", { class: "avatar " + kindOf(d) }, icon(kindOf(d), 18)),
            h("div", { class: "grow" },
              h("strong", {}, d.name || d.hostname || d.vendor || "Unknown device"),
              h("p", { class: "muted small" }, [d.ip, d.vendor].filter(Boolean).join(" · ") || d.mac)),
            d.blocked
              ? h("span", { class: "pill bad" }, "Blocked")
              : h("span", { class: "conn" }, icon(d.conn === "wired" ? "cable" : "wifi", 14), connLabel(d.conn)))))
      : empty("devices", "Nobody online yet", "Lanlord looks for devices every few minutes.", "#/devices", "Open devices"));
}

function connLabel(c) {
  return { wired: "Cable", "2.4ghz": "2.4 GHz", "5ghz": "5 GHz", "6ghz": "6 GHz" }[c] || "Online";
}

function healthCard(health) {
  const has = health && health.hours.some((hr) => hr.ok !== null);
  const last = health?.outages?.[0];
  return h("section", { class: "card chart-card" },
    h("div", { class: "card-head" },
      h("div", {}, h("h3", {}, "Connection, last 24 h"), h("p", { class: "muted small" }, "Share of good checks per hour")),
      has && legend([["good", "Good"], ["meh", "Some failed"], ["bad", "Mostly down"]])),
    has
      ? [healthBars(health.hours, 64),
         h("p", { class: "muted small top" }, last
           ? "Last outage " + dateTime(last.started_at) + (last.ended_at ? "" : ", still ongoing")
           : "No outages recorded.")]
      : empty("pulse", "No checks yet", "Lanlord checks the router and the internet in the background while it runs.", "#/network", "Open network"));
}

function featureCard(f, status, guest) {
  const cap = status.profile?.caps?.[f.id];
  const available = canUse(status, f.id);
  const locked = available && guest && f.id !== "devices";
  const href = available || f.id === "site_filter" || f.id === "dns" ? (locked ? "#/unlock" : f.page) : null;
  const body = [
    h("div", { class: "row between" }, h("span", { class: "feat-icon" }, icon(f.icon, 20)), locked ? h("span", { class: "pill" }, icon("lock", 12), "Admin") : capPill(cap)),
    h("h4", {}, f.title),
    h("p", { class: "muted small" }, f.text),
    cap?.note && h("p", { class: "note" }, cap.note),
    limits(cap?.limits),
  ];
  return href
    ? h("a", { class: "card feature", href }, body)
    : h("section", { class: "card feature off" }, body);
}

function limits(l) {
  if (!l) return null;
  const parts = [];
  if (l.max_entries) parts.push("Up to " + l.max_entries + " entries");
  if (l.https_aware === false) parts.push("HTTP only");
  if (Array.isArray(l.modes)) parts.push("Modes: " + l.modes.join(", "));
  return parts.length ? h("p", { class: "small muted" }, parts.join(" · ")) : null;
}

function empty(ic, title, text, href, action) {
  return h("div", { class: "empty-state" },
    h("span", { class: "empty-icon" }, icon(ic, 22)),
    h("strong", {}, title),
    h("p", { class: "muted small" }, text),
    h("a", { class: "btn small glass", href }, action));
}
