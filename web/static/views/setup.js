import { api } from "../api.js";
import { h, toast } from "../dom.js";

// setupView asks for the router admin password, or lets the user continue
// as a guest. It is also the "unlock" screen for guests.
export function setupView(status, refresh) {
  if (status.state === "no_gateway") {
    return h("section", { class: "card narrow" },
      h("h1", {}, "Can't find your router"),
      h("p", { class: "muted" }, status.error || "This computer has no default gateway."),
      h("p", {}, "Check that you are connected to your home Wi-Fi or network cable, then try again."),
      h("button", { class: "btn primary", onclick: () => detectAgain(refresh) }, "Try again"),
    );
  }

  const unlocking = status.state === "guest";
  const failed = status.state === "login_failed";
  const info = status.profile?.info || {};
  const routerName = [info.vendor, info.model].filter(Boolean).join(" ") || "Your router";

  const user = h("input", { name: "username", autocomplete: "username", value: "admin", required: true });
  const pass = h("input", { name: "password", type: "password", autocomplete: "current-password", required: true });
  const submit = h("button", { class: "btn primary", type: "submit" }, unlocking ? "Unlock" : "Connect");

  const form = h("form", {
    class: "stack",
    onsubmit: async (ev) => {
      ev.preventDefault();
      submit.disabled = true;
      submit.textContent = "Checking...";
      try {
        await api("POST", "/setup", { username: user.value, password: pass.value });
        toast("Connected to " + routerName, "ok");
        location.hash = "#/";
        refresh();
      } catch (err) {
        toast(err.message, "bad");
        refresh();
      }
    },
  },
    h("label", {}, "Admin username", user),
    h("label", {}, "Admin password", pass),
    h("p", { class: "hint" },
      "Lanlord tries this password only once. Many routers lock the admin account after a few wrong tries, so check it before you continue. ",
      "It is stored in your system keychain, never in a file."),
    h("div", { class: "row gap" },
      submit,
      unlocking
        ? h("a", { class: "btn", href: "#/" }, "Back")
        : h("button", { class: "btn", type: "button", onclick: () => guest(refresh) }, "Continue as guest"),
    ),
  );

  return h("section", { class: "card narrow" },
    h("p", { class: "eyebrow" }, unlocking ? "Unlock admin features" : "Router found"),
    h("h1", {}, routerName),
    h("p", { class: "muted" }, "Gateway " + (status.gateway_ip || "unknown") + " · driver " + (status.driver_id || "none")),
    failed && h("div", { class: "banner bad" }, "The router did not accept the password. ", status.error || ""),
    form,
    !unlocking && h("div", { class: "guest-note" },
      h("strong", {}, "No admin password? "),
      "Guest mode still shows your router and the devices this computer can see. ",
      "You can unlock blocking and filtering any time later."),
  );
}

async function guest(refresh) {
  try {
    await api("POST", "/guest");
    location.hash = "#/";
    refresh();
  } catch (err) {
    toast(err.message, "bad");
  }
}

async function detectAgain(refresh) {
  try {
    await api("POST", "/detect");
  } catch (err) {
    toast(err.message, "bad");
  }
  refresh();
}
