import { api } from "../api.js";
import { h, toast, popover, passwordField } from "../dom.js";
import { art } from "../art.js";
import { icon } from "../icons.js";

const presets = [
  ["full", "Everything works"],
  ["limited", "Typical ISP box, with limits"],
  ["minimal", "Lists devices only"],
];

// welcomeView is the start page: one sign in form, then guest mode and the
// demo, and help when sign in is not possible yet.
export function welcomeView(status, refresh) {
  const go = () => { location.hash = "#/"; refresh(); };
  const demo = status.demo;
  const driverFound = ["setup_needed", "login_failed", "guest", "ready"].includes(status.state);
  if (status.state === "starting") setTimeout(refresh, 1000);

  return h("div", { class: "welcome" },
    h("div", { class: "hero" },
      art(),
      h("h1", { class: "title" }, "Lanlord"),
      h("p", { class: "tagline" }, "Own your LAN. One calm dashboard for your router."),
      foundChip(status, driverFound)),
    signInCard(status, driverFound, go, refresh),
    h("div", { class: "divider" }, h("span", {}, "or look around without a password")),
    h("div", { class: "alt-row" },
      guestButton(status, driverFound, go),
      demoButton(demo, refresh)),
    demo && h("button", { class: "btn ghost small exit", onclick: () => exitDemo(refresh) }, "Exit demo, back to my router"),
    h("p", { class: "privacy muted small" }, icon("lock", 14),
      "Lanlord runs only on this computer. Your password stays in your system keychain."),
  );
}

function foundChip(status, driverFound) {
  const info = status.profile?.info || {};
  const name = [info.vendor, info.model].filter(Boolean).join(" ");
  if (status.demo) return h("p", { class: "found accent" }, h("span", { class: "live-dot on" }), "Demo: fake router (" + status.demo + ")");
  if (status.state === "starting") return h("p", { class: "found" }, h("span", { class: "spinner inline" }), "Looking for your router...");
  if (status.state === "no_gateway") return h("p", { class: "found warn" }, "No router found on this network");
  if (driverFound) return h("p", { class: "found ok" }, h("span", { class: "live-dot on" }), (name || "Router") + " at " + status.gateway_ip);
  return h("p", { class: "found warn" }, "Router at " + (status.gateway_ip || "your gateway") + " is not supported yet");
}

function signInCard(status, driverFound, go, refresh) {
  if (status.state === "ready") {
    return h("section", { class: "card signin" },
      h("div", { class: "signed" }, h("span", { class: "signed-icon" }, icon("check", 22)),
        h("div", {}, h("h2", {}, "Signed in as admin"),
          h("p", { class: "muted small" }, "Your password is saved in the system keychain."))),
      h("button", { class: "btn primary block", onclick: go }, "Open dashboard", icon("arrow", 18)),
      h("button", { class: "btn ghost small", onclick: () => forget(refresh) }, "Forget password"));
  }

  const disabled = !driverFound;
  const user = h("input", { name: "username", autocomplete: "username", value: "admin", required: true, disabled, "aria-label": "Admin username" });
  const pass = h("input", { name: "password", type: "password", autocomplete: "current-password", required: true, disabled, placeholder: "Admin password", "aria-label": "Admin password" });
  const submit = h("button", { class: "btn primary block", type: "submit", disabled }, "Sign in");

  return h("section", { class: "card signin" + (disabled ? " disabled" : "") },
    h("h2", {}, "Sign in to your router"),
    h("p", { class: "muted small" }, "Use the admin login from the sticker on your router or from your ISP."),
    status.state === "login_failed" && h("div", { class: "banner bad" }, "The router did not accept the password.",
      status.error && h("div", { class: "small mono" }, status.error)),
    status.demo && h("div", { class: "banner" }, "Demo login: admin / lanlord"),
    h("form", {
      class: "form",
      onsubmit: async (ev) => {
        ev.preventDefault();
        submit.disabled = true;
        submit.textContent = "Checking...";
        try {
          await api("POST", "/setup", { username: user.value, password: pass.value });
          toast("Signed in", "ok");
          go();
        } catch (err) {
          toast(err.message, "bad");
          refresh();
        }
      },
    },
    h("label", {}, "Username", user),
    h("label", {}, "Password", passwordField(pass)),
    submit),
    disabled
      ? noDriverHint(status)
      : h("p", { class: "hint" }, "Lanlord tries the password once. Many routers lock the admin account after a few wrong tries."));
}

function guestButton(status, driverFound, go) {
  const ready = status.state === "ready";
  const enter = async () => {
    if (driverFound && status.state !== "guest") {
      try {
        await api("POST", "/guest");
      } catch (err) {
        return toast(err.message, "bad");
      }
    }
    go();
  };
  return h("div", { class: "alt-box" + (ready ? " disabled" : "") },
    h("button", { class: "alt-main", onclick: enter, disabled: ready, title: ready ? "Forget the password first to use guest mode" : null },
      icon("guest", 18), "Guest mode"),
    popover("Guest mode",
      h("p", {}, "For when you are on the Wi-Fi but do not have the admin password."),
      h("ul", {},
        h("li", {}, "See router info and the devices this computer can find."),
        h("li", {}, "Run speed tests and connection checks."),
        h("li", {}, "Nothing on the router changes.")),
      h("p", { class: "muted" }, "Sign in later to unlock blocking, filters and backups.")));
}

function demoButton(demo, refresh) {
  const pick = h("select", { "aria-label": "Demo router" },
    presets.map(([id, label]) => h("option", { value: id, selected: id === (demo || "full") }, label)));
  const start = async () => {
    try {
      await api("POST", "/mode", { mode: "demo", preset: pick.value });
      toast("Demo started. Sign in with admin / lanlord, or try guest mode.", "ok");
      location.hash = "#/welcome";
      refresh();
    } catch (err) {
      toast(err.message, "bad");
    }
  };
  return h("div", { class: "alt-box" },
    h("button", { class: "alt-main", onclick: start }, icon("play", 18), demo ? "Restart demo" : "Demo mode"),
    popover("Demo mode",
      h("p", {}, "Try every feature on a pretend router. Nothing touches your real network, and the demo is wiped when you leave."),
      h("label", {}, "Pretend router", pick),
      h("p", { class: "muted" }, "Demo login: admin / lanlord")));
}

// noDriverHint sits under the disabled Sign in button and says why.
function noDriverHint(status) {
  if (status.state === "no_gateway") {
    return h("p", { class: "hint center" }, "Connect to your home network to sign in.");
  }
  if (status.state === "starting") return null;
  return h("p", { class: "no-driver" },
    h("span", { class: "muted" }, "No driver detected for this router."),
    h("a", { href: "#/add-router" }, "Learn how to add yours", icon("arrow", 14)));
}

async function forget(refresh) {
  try {
    await api("POST", "/forget");
    toast("Password forgotten, you are now in guest mode", "ok");
  } catch (err) {
    toast(err.message, "bad");
  }
  refresh();
}

export async function exitDemo(refresh) {
  try {
    await api("POST", "/mode", { mode: "real" });
    toast("Back to your real router", "ok");
  } catch (err) {
    toast(err.message, "bad");
  }
  location.hash = "#/welcome";
  refresh();
}
