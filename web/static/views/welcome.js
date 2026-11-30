import { api } from "../api.js";
import { h, toast } from "../dom.js";
import { art } from "../art.js";

const presets = [
  ["full", "Everything works"],
  ["limited", "Typical ISP box, with limits"],
  ["minimal", "Lists devices only"],
];

// welcomeView is the start page: sign in, guest mode or the demo, with a
// plain explanation of each.
export function welcomeView(status, refresh) {
  const go = () => { location.hash = "#/"; refresh(); };
  const demo = status.demo;
  const driverFound = ["setup_needed", "login_failed", "guest", "ready"].includes(status.state);
  const info = status.profile?.info || {};
  const routerName = [info.vendor, info.model].filter(Boolean).join(" ");

  let found;
  if (demo) {
    found = h("p", { class: "found" }, "You are in the demo with a fake router.");
  } else if (status.state === "starting") {
    found = h("p", { class: "found" }, h("span", { class: "spinner inline" }), "Looking for your router...");
    setTimeout(refresh, 1000);
  } else if (status.state === "no_gateway") {
    found = h("p", { class: "found warn" }, "Lanlord could not find a router on this network.");
  } else if (driverFound) {
    found = h("p", { class: "found ok" }, "Router found" + (routerName ? ": " + routerName : "") + " at " + status.gateway_ip);
  } else {
    found = h("p", { class: "found warn" }, "Found a router at " + (status.gateway_ip || "your gateway") + ", but Lanlord does not support it yet.");
  }

  const help = helpPanel(status);
  help.hidden = true;

  return h("div", { class: "welcome" },
    h("div", { class: "hero" },
      art(),
      h("h1", { class: "title" }, "Lanlord"),
      h("p", { class: "tagline" }, "Own your LAN. One clean dashboard for the router your ISP gave you."),
      found),
    h("div", { class: "choices" },
      adminCard(status, driverFound, go, refresh, help),
      guestCard(status, driverFound, go),
      demoCard(demo, go, refresh)),
    help,
    h("p", { class: "privacy muted small" },
      "Lanlord runs only on this computer. Your router password stays in your system keychain, and nothing is sent to the internet."),
  );
}

function adminCard(status, driverFound, go, refresh, help) {
  const head = [
    h("span", { class: "choice-icon" }, "A"),
    h("h3", {}, "Sign in as admin"),
    h("p", { class: "muted small" }, "Full control: block devices, filter websites, change DNS and more. Use the admin password from your router's sticker or your ISP."),
  ];

  if (!driverFound) {
    return h("section", { class: "card choice disabled" }, head,
      h("p", { class: "small" }, status.state === "no_gateway"
        ? "Connect to your home network first."
        : "Sign in needs a driver for your router, and there is none yet."),
      h("button", { class: "btn", onclick: () => { help.hidden = !help.hidden; help.scrollIntoView({ behavior: "smooth" }); } }, "What's needed?"));
  }

  if (status.state === "ready") {
    return h("section", { class: "card choice" }, head,
      h("p", { class: "small ok-text" }, "You are signed in. Your password is saved in the keychain."),
      h("button", { class: "btn primary", onclick: go }, "Open dashboard"),
      h("button", { class: "btn ghost small", onclick: () => forget(refresh) }, "Forget password"));
  }

  const user = h("input", { name: "username", autocomplete: "username", value: "admin", required: true, "aria-label": "Admin username" });
  const pass = h("input", { name: "password", type: "password", autocomplete: "current-password", required: true, placeholder: "Admin password", "aria-label": "Admin password" });
  const submit = h("button", { class: "btn primary", type: "submit" }, "Sign in");
  return h("section", { class: "card choice" }, head,
    status.state === "login_failed" && h("div", { class: "banner bad" }, "The router did not accept the password."),
    status.demo && h("p", { class: "small accent-text" }, "Demo router password: lanlord"),
    h("form", {
      class: "stack tight",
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
    }, user, pass, submit),
    h("p", { class: "hint" }, "Lanlord tries the password once. Many routers lock the admin account after a few wrong tries."));
}

function guestCard(status, driverFound, go) {
  const head = [
    h("span", { class: "choice-icon" }, "G"),
    h("h3", {}, "Guest mode"),
    h("p", { class: "muted small" }, "No admin password? Look around safely: router info and the devices this computer can see. Nothing on the router changes, and you can sign in later."),
  ];
  if (status.state === "ready") {
    return h("section", { class: "card choice dim" }, head, h("p", { class: "small" }, "You are signed in as admin. Use Forget password to switch to guest."));
  }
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
  return h("section", { class: "card choice" }, head, h("button", { class: "btn", onclick: enter }, "Continue as guest"));
}

function demoCard(demo, go, refresh) {
  const pick = h("select", { "aria-label": "Demo router" },
    presets.map(([id, label]) => h("option", { value: id, selected: id === (demo || "full") }, label)));
  const start = async () => {
    try {
      await api("POST", "/mode", { mode: "demo", preset: pick.value });
      toast("Demo started. Sign in with admin / lanlord, or look around as a guest.", "ok");
      location.hash = "#/welcome";
      refresh();
    } catch (err) {
      toast(err.message, "bad");
    }
  };
  return h("section", { class: "card choice" + (demo ? " active" : "") },
    h("span", { class: "choice-icon" }, "D"),
    h("h3", {}, demo ? "Demo running" : "Try the demo"),
    h("p", { class: "muted small" }, demo
      ? "You are exploring a fake router. Nothing touches your real network. Exit to get back to your own router."
      : "Explore every feature with a pretend router. Nothing touches your real network, and the demo is wiped when you leave."),
    pick,
    h("button", { class: "btn", onclick: start }, demo ? "Restart demo" : "Start demo"),
    demo && h("button", { class: "btn ghost small", onclick: () => exitDemo(refresh) }, "Exit demo"));
}

function helpPanel(status) {
  return h("section", { class: "card help", id: "help" },
    h("h3", {}, "Why can't I sign in?"),
    status.state === "no_gateway"
      ? h("p", {}, "This computer has no route to a router. Connect to your home Wi-Fi or plug in a cable, then reload this page.")
      : h("p", {}, "Every router brand talks a little differently, so Lanlord needs a small driver for each family of routers. Yours at " +
          (status.gateway_ip || "your gateway") + " does not have one yet."),
    h("p", {}, "A driver is built once, from a recording of the router's own admin pages. After that, everyone with the same router gets it automatically in the next version of Lanlord."),
    h("p", { class: "small" }, "To help add your router, run this in a terminal and share the output in a GitHub issue. It contains no passwords, but check it first:"),
    h("pre", { class: "mono" }, "lanlord detect --json"),
    h("p", { class: "small" }, h("a", { href: "https://github.com/kashifkhan0771/lanlord/issues", target: "_blank", rel: "noopener" }, "Open an issue on GitHub")),
    h("p", { class: "small muted" }, "Until then, guest mode and the demo work."));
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
