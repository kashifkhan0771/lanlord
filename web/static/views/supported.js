import { api } from "../api.js";
import { h, toast } from "../dom.js";
import { icon } from "../icons.js";

const badges = {
  verified: ["Verified", "ok"],
  community_tested: ["Community tested", "ok"],
  experimental: ["Experimental", "warn"],
  detected_only: ["Detected only", ""],
};

const capNames = [
  ["devices", "Devices"], ["block_device", "Block"], ["mac_filter", "MAC filter"], ["site_filter", "Site filter"],
  ["dns", "DNS"], ["config_backup", "Backup"], ["reboot", "Reboot"], ["wifi", "Wi-Fi"],
];

// supportedView lists the routers this version of Lanlord has drivers for.
export async function supportedView() {
  const list = await api("GET", "/supported");
  const all = list.routers || [];
  const routers = all.filter((r) => !r.example);
  const examples = all.filter((r) => r.example);
  const body = h("div", { class: "supported-list" });
  const search = h("input", { type: "search", placeholder: "Search brand, model or ISP", "aria-label": "Search routers" });
  const draw = () => {
    const q = search.value.trim().toLowerCase();
    const shown = routers.filter((r) => !q || [r.vendor, r.model, ...r.isps, ...r.firmware].join(" ").toLowerCase().includes(q));
    body.replaceChildren(...(shown.length ? shown.map(card) : [emptyState(routers.length === 0)]));
  };
  search.addEventListener("input", draw);
  draw();

  return h("div", { class: "add-router" },
    h("a", { class: "back", href: "#/welcome" }, icon("arrow", 16), "Back"),
    h("div", { class: "add-head" },
      h("span", { class: "add-icon" }, icon("list", 28)),
      h("h1", {}, "Supported routers"),
      h("p", { class: "muted" }, "Routers this version of Lanlord has a driver for. Updated with every release.")),
    routers.length > 0 && search,
    body,
    examples.length > 0 && h("h3", { class: "section-title" }, "Example"),
    examples.map(card));
}

function card(r) {
  const [label, kind] = r.example ? ["Demo", "demo"] : badges[r.status] || badges.detected_only;
  const pillClass = { ok: "supported", warn: "partial", demo: "demo" }[kind] || "";
  return h("section", { class: "card router-row" + (r.example ? " example" : "") },
    h("div", { class: "row between" },
      h("div", {}, h("h3", {}, r.vendor + " " + r.model),
        h("p", { class: "muted small" }, r.example
          ? "Lanlord's built-in demo router. Not a real router: it shows what a complete entry looks like."
          : [
              r.firmware.length ? "Firmware " + r.firmware.join(", ") : "",
              r.isps.length ? r.isps.join(", ") : "",
              r.last_check ? "verified " + r.last_check : "",
            ].filter(Boolean).join(" · "))),
      h("span", { class: "pill " + pillClass }, label)),
    h("div", { class: "cap-chips" }, capNames.map(([id, name]) => {
      const s = r.caps[id];
      return h("span", { class: "cap-chip " + s, title: name + ": " + (s === "supported" ? "works" : s === "partial" ? "partly works" : "not supported") },
        s === "supported" ? icon("check", 12) : s === "partial" ? "~" : icon("block", 12), name);
    })),
    r.example && h("button", { class: "btn small primary try", type: "button", onclick: tryDemo }, icon("play", 14), "Try the demo"));
}

async function tryDemo() {
  try {
    await api("POST", "/mode", { mode: "demo", preset: "full" });
    toast("Demo started. Sign in with admin / lanlord, or try guest mode.", "ok");
    location.hash = "#/welcome";
  } catch (err) {
    toast(err.message, "bad");
  }
}

function emptyState(none) {
  return h("section", { class: "card empty-state" },
    h("span", { class: "empty-icon" }, icon("router", 22)),
    h("strong", {}, none ? "No routers yet" : "No match"),
    h("p", { class: "muted small" }, none
      ? "The first drivers are being built. Yours could be one of them."
      : "Lanlord has no driver for that router yet."),
    h("a", { class: "btn small primary", href: "#/add-router" }, "Add your router"));
}
