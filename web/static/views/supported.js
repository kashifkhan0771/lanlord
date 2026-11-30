import { api } from "../api.js";
import { h, toast } from "../dom.js";
import { icon } from "../icons.js";

const badges = {
  verified: ["Verified", "supported"],
  community_tested: ["Community tested", "supported"],
  experimental: ["Experimental", "partial"],
  detected_only: ["Detected only", ""],
};

const capNames = [
  ["devices", "Devices"], ["block_device", "Block"], ["mac_filter", "MAC filter"], ["site_filter", "Site filter"],
  ["dns", "DNS"], ["config_backup", "Backup"], ["reboot", "Reboot"], ["wifi", "Wi-Fi"], ["guest_wifi", "Guest Wi-Fi"],
];

// supportedView lists the routers this version of Lanlord has drivers for,
// as an alphabetical table with search. The demo router is the last row.
export async function supportedView() {
  const list = await api("GET", "/supported");
  const name = (r) => (r.vendor + " " + r.model).toLowerCase();
  const routers = (list.routers || []).filter((r) => !r.example).sort((a, b) => name(a).localeCompare(name(b)));
  const examples = (list.routers || []).filter((r) => r.example);

  const tbody = h("tbody");
  const search = h("input", { type: "search", placeholder: "Search brand, model, firmware, ISP or feature", "aria-label": "Search routers" });
  const draw = () => {
    const q = search.value.trim().toLowerCase();
    const match = (r) => !q || haystack(r).includes(q);
    const shown = routers.filter(match);
    const demo = examples.filter(match);
    const rows = shown.map(row);
    if (shown.length === 0) {
      rows.push(h("tr", {}, h("td", { class: "empty", colspan: 5 },
        routers.length === 0 ? "No routers are supported yet. " : "No router matches that search. ",
        h("a", { href: "#/add-router" }, "Add your router"))));
    }
    rows.push(...demo.map(row));
    tbody.replaceChildren(...rows);
  };
  search.addEventListener("input", draw);
  draw();

  return h("div", { class: "supported-page" },
    h("a", { class: "back", href: "#/welcome" }, icon("arrow", 16), "Back"),
    h("div", { class: "add-head" },
      h("span", { class: "add-icon" }, icon("list", 28)),
      h("h1", {}, "Supported routers"),
      h("p", { class: "muted" }, "Routers this version of Lanlord has a driver for. Updated with every release.")),
    search,
    h("section", { class: "card flush" },
      h("table", { class: "supported-table" },
        h("thead", {}, h("tr", {},
          h("th", {}, "Router"), h("th", {}, "Firmware"), h("th", {}, "ISPs"), h("th", {}, "Status"), h("th", {}, "Features"))),
        tbody)),
    h("p", { class: "muted small legend-line" },
      h("span", { class: "cap-chip supported" }, icon("check", 12), "works"),
      h("span", { class: "cap-chip partial" }, "~ partly works"),
      h("span", { class: "cap-chip" }, icon("block", 12), "not supported")));
}

function haystack(r) {
  const feats = capNames.filter(([id]) => r.caps[id] === "supported" || r.caps[id] === "partial").map(([, n]) => n);
  return [r.vendor, r.model, ...r.firmware, ...r.isps, ...feats, r.example ? "demo" : ""].join(" ").toLowerCase();
}

function row(r) {
  const [label, cls] = r.example ? ["Demo", "demo"] : badges[r.status] || badges.detected_only;
  return h("tr", { class: r.example ? "example" : "" },
    h("td", {},
      h("strong", {}, r.vendor + " " + r.model),
      r.example && h("div", { class: "sub" }, "Built-in demo, not a real router. ",
        h("button", { class: "link-btn", type: "button", onclick: tryDemo }, "Try it"))),
    h("td", { class: "mono small" }, r.firmware.join(", ") || "-"),
    h("td", { class: "small" }, r.isps.join(", ") || "-"),
    h("td", {}, h("span", { class: "pill " + cls }, label)),
    h("td", {}, h("div", { class: "cap-chips" }, capNames.map(([id, n]) => {
      const s = r.caps[id];
      return h("span", { class: "cap-chip " + (s || ""), title: n + ": " + (s === "supported" ? "works" : s === "partial" ? "partly works" : "not supported") },
        s === "supported" ? icon("check", 12) : s === "partial" ? "~" : icon("block", 12), n);
    }))));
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
