import { api } from "../api.js";
import { h, capPill, canUse, healthBars, dateTime } from "../dom.js";

// Features in display order. "page" links to a built screen, the rest are
// planned and say so instead of showing a button that does nothing.
const features = [
  { id: "devices", title: "Connected devices", text: "See who is on your network.", page: "#/devices" },
  { id: "block_device", title: "Block devices", text: "Kick a device off, for good or for a while.", page: "#/devices" },
  { id: "mac_filter", title: "MAC filter", text: "Allow or block devices by hardware address.", page: "#/mac-filter" },
  { id: "site_filter", title: "Site filter", text: "Block specific websites.", page: "#/site-filter" },
  { id: "dns", title: "Category blocker", text: "Block adult, malware or ad sites for the whole house.", page: "#/category-blocker" },
  { id: "config_backup", title: "Backups", text: "Save router settings and restore them.", page: "#/backups" },
  { id: "reboot", title: "Reboot", text: "Restart the router now or on a schedule." },
  { id: "wifi", title: "Wi-Fi settings", text: "Channels, names and passwords." },
];

export async function dashboardView(status) {
  const p = status.profile || {};
  const info = p.info || {};
  const guest = status.state === "guest";
  const generic = status.state === "generic";

  const [devices, alerts, speeds, health] = await Promise.all([
    api("GET", "/devices").catch(() => []),
    api("GET", "/alerts").catch(() => []),
    api("GET", "/speedtest/history").catch(() => []),
    api("GET", "/uptime").catch(() => null),
  ]);
  const online = devices.filter((d) => d.online).length;
  const unread = alerts.filter((a) => !a.read).length;

  const routerCard = h("section", { class: "card router" },
    h("p", { class: "eyebrow" }, "Your router"),
    h("h2", { class: "big" }, [info.vendor, info.model].filter(Boolean).join(" ") || (generic ? "Unknown router" : "Router")),
    h("dl", { class: "facts" },
      fact("Gateway", status.gateway_ip),
      fact("Firmware", info.firmware),
      fact("Hardware", info.hardware),
      fact("ISP", info.isp),
      fact("Driver", p.driver_id),
    ),
    p.untested && h("div", { class: "banner warn" },
      "This firmware is not tested with Lanlord yet, so some features may behave differently."),
    generic && h("div", { class: "banner" },
      "There is no driver for this router yet, so Lanlord can only show what this computer sees. ",
      "Router settings need a driver."),
    guest && h("div", { class: "banner" },
      "Guest mode. You can look around, but changes need the admin password. ",
      h("a", { href: "#/unlock" }, "Unlock")),
  );

  const devicesCard = h("a", { class: "card stat", href: "#/devices" },
    h("p", { class: "eyebrow" }, "Devices"),
    h("p", { class: "stat-num" }, String(online)),
    h("p", { class: "muted" }, "online now, " + devices.length + " seen in total"),
    unread > 0 && h("p", { class: "new" }, unread + " new " + (unread === 1 ? "device" : "devices")),
  );

  const cards = features.map((f) => featureCard(f, p.caps?.[f.id], guest, status));

  const last = speeds[0];
  const speedCard = h("a", { class: "card stat", href: "#/network" },
    h("p", { class: "eyebrow" }, "Internet speed"),
    last
      ? [h("p", { class: "stat-num" }, last.download_mbps.toFixed(0), h("small", {}, " Mbps")),
         h("p", { class: "muted" }, "down, " + last.upload_mbps.toFixed(0) + " up, tested " + dateTime(last.created_at))]
      : h("p", { class: "muted" }, "No speed test yet. Run one on the Network page."));

  const internet = health?.day?.internet;
  const healthCard = h("a", { class: "card stat", href: "#/network" },
    h("p", { class: "eyebrow" }, "Connection, last 24 h"),
    internet === null || internet === undefined
      ? h("p", { class: "muted" }, "No checks yet. Lanlord checks in the background while it runs.")
      : [h("p", { class: "stat-num" }, internet.toFixed(internet >= 99.95 ? 0 : 1), h("small", {}, "% up")),
         healthBars(health.hours, 28)]);

  return h("div", { class: "page" },
    h("div", { class: "grid two" }, routerCard, devicesCard),
    h("div", { class: "grid two even" }, speedCard, healthCard),
    h("h3", { class: "section-title" }, "Features"),
    h("div", { class: "grid" }, cards),
  );
}

function featureCard(f, cap, guest, status) {
  const available = canUse(status, f.id);
  let footer = null;
  if (!available && (f.id === "site_filter" || f.id === "dns")) {
    // These pages explain what to do instead, so link them even when off.
    footer = h("a", { class: "link", href: f.page }, "What can I do?");
  } else if (available && guest && f.id !== "devices") {
    footer = h("a", { class: "lock", href: "#/unlock" }, "Needs admin password, unlock");
  } else if (available && f.page) {
    footer = h("a", { class: "link", href: f.page }, "Open");
  } else if (available) {
    footer = h("span", { class: "muted small" }, "Coming in a later version");
  }
  return h("section", { class: "card feature" + (available ? "" : " off") },
    h("div", { class: "row between" }, h("h4", {}, f.title), capPill(cap)),
    h("p", { class: "muted small" }, f.text),
    cap?.note && h("p", { class: "note" }, cap.note),
    limits(cap?.limits),
    footer,
  );
}

function limits(l) {
  if (!l) return null;
  const parts = [];
  if (l.max_entries) parts.push("Up to " + l.max_entries + " entries");
  if (l.https_aware === false) parts.push("HTTP only");
  if (Array.isArray(l.modes)) parts.push("Modes: " + l.modes.join(", "));
  return parts.length ? h("p", { class: "small muted" }, parts.join(" · ")) : null;
}

function fact(label, value) {
  if (!value) return null;
  return [h("dt", {}, label), h("dd", {}, value)];
}
