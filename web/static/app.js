import { api } from "./api.js";
import { h, toast, timeAgo } from "./dom.js";
import { setupView } from "./views/setup.js";
import { dashboardView } from "./views/dashboard.js";
import { devicesView } from "./views/devices.js";
import { macFilterView } from "./views/macfilter.js";
import { siteFilterView } from "./views/sitefilter.js";
import { dnsBlockerView } from "./views/dnsblocker.js";

const $ = (id) => document.getElementById(id);
const routes = {
  "#/": ["dashboard", dashboardView],
  "#/devices": ["devices", devicesView],
  "#/mac-filter": ["mac-filter", macFilterView],
  "#/site-filter": ["site-filter", siteFilterView],
  "#/category-blocker": ["category-blocker", dnsBlockerView],
};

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
  const hash = location.hash || "#/";

  // While detection runs, poll until it settles.
  if (status.state === "starting") {
    $("view").replaceChildren(h("section", { class: "card narrow center" },
      h("div", { class: "spinner" }), h("p", {}, "Looking for your router...")));
    setTimeout(render, 1000);
    return;
  }

  let name = null;
  let view;
  const needsSetup = ["setup_needed", "login_failed", "no_gateway"].includes(status.state);
  if (needsSetup || hash === "#/unlock") {
    view = () => setupView(status, render);
  } else {
    [name, view] = routes[hash] || routes["#/"];
  }
  document.querySelectorAll("#nav a").forEach((a) => a.classList.toggle("active", a.dataset.route === name));
  $("nav").hidden = needsSetup;

  try {
    const el = await view(status, render);
    if (run === rendering) $("view").replaceChildren(el);
  } catch (err) {
    if (run === rendering) {
      $("view").replaceChildren(h("section", { class: "card" }, h("h1", {}, "Something went wrong"), h("p", {}, err.message)));
    }
  }
  drawAlerts();
}

function drawMode(status) {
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
