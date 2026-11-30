import { api } from "./api.js";
import { h, toast, timeAgo } from "./dom.js";
import { welcomeView, exitDemo } from "./views/welcome.js";
import { dashboardView } from "./views/dashboard.js";
import { devicesView } from "./views/devices.js";
import { macFilterView } from "./views/macfilter.js";
import { siteFilterView } from "./views/sitefilter.js";
import { dnsBlockerView } from "./views/dnsblocker.js";
import { networkView } from "./views/network.js";
import { backupsView } from "./views/backups.js";

const $ = (id) => document.getElementById(id);
const routes = {
  "#/": ["dashboard", dashboardView],
  "#/devices": ["devices", devicesView],
  "#/mac-filter": ["mac-filter", macFilterView],
  "#/site-filter": ["site-filter", siteFilterView],
  "#/category-blocker": ["category-blocker", dnsBlockerView],
  "#/network": ["network", networkView],
  "#/backups": ["backups", backupsView],
};

// The three filter screens share one nav item and a tab row.
const filterTabs = [
  ["mac-filter", "#/mac-filter", "MAC filter"],
  ["site-filter", "#/site-filter", "Site filter"],
  ["category-blocker", "#/category-blocker", "Categories"],
];

let rendering = 0;

// render draws the screen for the current URL and connection state.
async function render() {
  const run = ++rendering;
  let status;
  try {
    status = await api("GET", "/status");
  } catch {
    $("view").replaceChildren(h("section", { class: "card narrow" },
      h("h1", {}, "Lanlord is not running"), h("p", { class: "muted" }, "Start it again with lanlord serve.")));
    return;
  }

  drawMode(status);
  drawDemoBanner(status);
  const hash = location.hash;

  // A new visit (no path) always starts on the welcome page, and so does
  // any state where the user still has to choose how to continue.
  const mustChoose = ["starting", "setup_needed", "login_failed"].includes(status.state);
  const welcome = ["", "#", "#/welcome", "#/unlock"].includes(hash) || mustChoose;

  let name = null;
  let view;
  if (welcome) {
    view = () => welcomeView(status, render);
  } else {
    [name, view] = routes[hash] || routes["#/"];
  }
  const inFilters = filterTabs.some(([n]) => n === name);
  document.querySelectorAll("#nav a").forEach((a) =>
    a.classList.toggle("active", a.dataset.route === name || (inFilters && a.dataset.route === "filters")));
  document.body.classList.toggle("on-welcome", welcome);

  try {
    let el = await view(status, render);
    if (inFilters) {
      el = h("div", {},
        h("div", { class: "tabs" }, filterTabs.map(([n, href, label]) => h("a", { href, class: n === name ? "on" : "" }, label))),
        el);
    }
    if (run === rendering) $("view").replaceChildren(el);
  } catch (err) {
    if (run === rendering) {
      $("view").replaceChildren(h("section", { class: "card" }, h("h1", {}, "Something went wrong"), h("p", {}, err.message)));
    }
  }
  drawAlerts();
}

function drawDemoBanner(status) {
  let el = $("demo-banner");
  if (!status.demo) {
    if (el) el.remove();
    return;
  }
  if (!el) {
    el = h("div", { id: "demo-banner", class: "demo-banner" });
    $("view").before(el);
  }
  el.replaceChildren(
    h("span", {}, h("strong", {}, "Demo mode. "), "You are using a fake router (" + status.demo + "). Nothing here touches your real network."),
    h("button", { class: "btn small", onclick: () => exitDemo(render) }, "Exit demo"));
}

function drawMode(status) {
  if (status.demo) {
    $("mode").textContent = "Demo";
    $("mode").className = "mode guest";
    $("mode").hidden = false;
    return;
  }
  const labels = {
    guest: ["Guest", "guest"],
    generic: ["No driver", "guest"],
    ready: ["Admin", "ok"],
    login_failed: ["Password needed", "bad"],
  };
  const [text, kind] = labels[status.state] || ["", ""];
  const el = $("mode");
  el.textContent = text;
  el.className = "mode " + kind;
  el.hidden = !text;
}

async function drawAlerts() {
  const alerts = await api("GET", "/alerts").catch(() => []);
  const unread = alerts.filter((a) => !a.read).length;
  $("bell").hidden = false;
  $("badge").hidden = unread === 0;
  $("badge").textContent = String(unread);
  $("alerts").replaceChildren(
    h("h4", {}, "Alerts"),
    alerts.length === 0
      ? h("p", { class: "muted small" }, "Nothing yet. You will see new devices here.")
      : h("ul", {}, alerts.slice(0, 20).map((a) =>
          h("li", { class: a.read ? "" : "unread" }, h("span", {}, a.message), h("span", { class: "muted small" }, timeAgo(a.created_at))))),
  );
}

$("bell").addEventListener("click", async () => {
  const panel = $("alerts");
  panel.hidden = !panel.hidden;
  if (!panel.hidden && !$("badge").hidden) {
    await api("POST", "/alerts/read").catch((err) => toast(err.message, "bad"));
    $("badge").hidden = true;
  }
});
document.addEventListener("click", (ev) => {
  if (!ev.target.closest("#alerts, #bell")) $("alerts").hidden = true;
});

api("GET", "/health").then((hlt) => { $("version").textContent = hlt.version; }).catch(() => {});
window.addEventListener("hashchange", render);
render();
