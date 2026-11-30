import { h, toast } from "../dom.js";
import { icon } from "../icons.js";
import { openReport } from "./report.js";

const repo = "https://github.com/kashifkhan0771/lanlord";

// addRouterView explains how to get a driver for a router Lanlord does not
// support yet, with commands the user can copy.
export function addRouterView(status) {
  const gw = status.gateway_ip || "your router's address";
  const noNetwork = status.state === "no_gateway";

  return h("div", { class: "add-router" },
    h("a", { class: "back", href: "#/welcome" }, icon("arrow", 16), "Back to sign in"),
    h("div", { class: "add-head" },
      h("span", { class: "add-icon" }, icon("router", 28)),
      h("h1", {}, "Add support for your router"),
      h("p", { class: "muted" }, noNetwork
        ? "This computer is not connected to a router right now. Connect to your home Wi-Fi or plug in a cable first, then follow these steps."
        : "Lanlord found a router at " + gw + ", but there is no driver for it yet.")),

    h("section", { class: "card" },
      h("h3", {}, "Why a driver?"),
      h("p", { class: "muted" }, "Every router brand talks a little differently. A driver teaches Lanlord how to talk to one family of routers. It is built once, from a recording of the router's own admin pages, and then everyone with the same router gets it in the next version."),
      h("p", { class: "muted" }, "Lanlord never guesses how your router works, because a wrong guess could lock you out or change the wrong setting.")),

    h("section", { class: "card" },
      h("h3", {}, "Three steps"),
      h("ol", { class: "how" },
        h("li", {},
          h("strong", {}, "Record the router page. "),
          "Open ", h("span", { class: "mono" }, noNetwork ? "your router's address" : "http://" + gw),
          " in your browser with the developer tools recording. Sign in, then open the device list, filters and settings pages. ",
          h("a", { href: repo + "/blob/main/docs/capturing-a-har.md", target: "_blank", rel: "noopener" }, "Step by step guide for each browser")),
        h("li", {},
          h("strong", {}, "Clean the recording. "),
          "The saved file holds your password. This command removes it, along with cookies, tokens and public IPs, and writes router.redacted.har:",
          copyBox("lanlord report --har router.har")),
        h("li", {},
          h("strong", {}, "Share it. "),
          "Send your router details to a new GitHub issue, then attach router.redacted.har to it. You see the full text first, and it holds no passwords.",
          h("div", { class: "row gap wrap issue" },
            h("button", { class: "btn primary", type: "button", onclick: (ev) => openReport(ev.currentTarget) }, "Send router details", icon("arrow", 16)),
            h("a", { class: "btn glass", href: "#/supported" }, "See supported routers")),
          h("p", { class: "muted small" }, "Prefer the terminal? This prints the same details:"),
          copyBox("lanlord detect --json")))),

    h("section", { class: "card soft" },
      h("p", {}, h("strong", {}, "In the meantime: "),
        "guest mode shows the devices this computer can see, speed tests and connection checks, and the demo lets you try every feature on a pretend router."),
      h("a", { class: "btn glass", href: "#/welcome" }, "Back to sign in")),
  );
}

// copyBox shows a command with a button that copies it.
function copyBox(cmd) {
  const btn = h("button", { type: "button", class: "copy-btn" }, "Copy");
  btn.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(cmd);
      btn.textContent = "Copied";
      setTimeout(() => { btn.textContent = "Copy"; }, 1500);
    } catch {
      toast("Could not copy. Select the command and copy it by hand.", "bad");
    }
  });
  return h("div", { class: "copy-box" }, h("code", { class: "mono" }, cmd), btn);
}
