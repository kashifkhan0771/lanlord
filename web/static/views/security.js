import { api } from "../api.js";
import { h, toast, confirmDialog, timeShort, ring } from "../dom.js";
import { icon } from "../icons.js";

const statusInfo = {
  good: ["check", "Good"],
  warn: ["help", "Worth a look"],
  bad: ["block", "Fix this"],
  unknown: ["help", "Can't check"],
};

export async function securityView(status) {
  const body = h("div", { class: "stack" }, h("div", { class: "card center" }, h("div", { class: "spinner" }),
    h("p", { class: "muted small" }, "Checking your router and network...")));
  run(body, "POST", "/security/check");
  return h("div", { class: "page" },
    h("div", {}, h("h1", {}, "Security"),
      h("p", { class: "muted" }, "Common router settings that put a home network at risk, each with what it means and how to fix it.")),
    status.state === "generic" && h("div", { class: "banner" },
      "Lanlord has no driver for your router yet, so it checks what this computer can see. ", h("a", { href: "#/add-router" }, "Add your router")),
    ["guest", "setup_needed", "login_failed"].includes(status.state) && h("div", { class: "banner" },
      "Some checks need the admin password, so they show as \"Can't check\". ", h("a", { href: "#/unlock" }, "Sign in")),
    body);
}

async function run(body, method, path, payload) {
  try {
    const rep = await api(method, path, payload);
    body.replaceChildren(summary(rep, body), h("section", { class: "card flush" },
      h("ul", { class: "checks" }, rep.checks.map((c) => checkRow(c, body)))));
  } catch (err) {
    body.replaceChildren(h("div", { class: "banner bad" }, err.message));
  }
}

function summary(rep, body) {
  const known = rep.checks.filter((c) => c.status !== "unknown");
  const good = known.filter((c) => c.status === "good").length;
  const pct = known.length ? (good / known.length) * 100 : 0;
  const cls = rep.problems === 0 ? "good" : rep.checks.some((c) => c.status === "bad") ? "bad" : "meh";
  return h("section", { class: "card sec-summary" },
    ring(pct, cls, good + " of " + known.length + " checks good"),
    h("div", { class: "grow" },
      h("h2", {}, rep.problems === 0 ? "No problems found" : rep.problems + (rep.problems === 1 ? " thing" : " things") + " to look at"),
      h("p", { class: "muted small" }, good + " of " + known.length + " checks good" +
        (known.length < rep.checks.length ? ", " + (rep.checks.length - known.length) + " could not be checked" : "") +
        ". Checked at " + timeShort(rep.checked_at) + ".")),
    h("button", { class: "btn glass", type: "button", onclick: () => run(body, "POST", "/security/check") }, "Check again"));
}

function checkRow(c, body) {
  const [ic, label] = statusInfo[c.status] || statusInfo.unknown;
  const actions = [];
  if (c.fix) {
    actions.push(h("button", {
      class: "btn small " + (c.status === "bad" ? "primary" : "glass"), type: "button",
      onclick: async () => {
        const ok = await confirmDialog(c.fix + "?", "Lanlord saves a snapshot first, so you can undo this on the Backups page.", c.fix);
        if (!ok) return;
        await run(body, "POST", "/security/fix/" + encodeURIComponent(c.id));
        toast("Done", "ok");
      },
    }, c.fix));
  }
  if (c.link && c.status !== "good") {
    actions.push(h("a", { class: "btn small ghost", href: c.link }, "Open settings"));
  }
  if (c.ask) {
    actions.push(
      h("button", { class: "btn small glass", type: "button", onclick: () => run(body, "PUT", "/security/default-password", { still_default: true }) }, "Yes, still the default"),
      h("button", { class: "btn small glass", type: "button", onclick: () => run(body, "PUT", "/security/default-password", { still_default: false }) }, "No, I changed it"));
  }
  return h("li", { class: "check " + c.status },
    h("span", { class: "check-icon", "aria-hidden": "true" }, icon(ic, 18)),
    h("div", { class: "grow" },
      h("div", { class: "row gap wrap" }, h("h4", {}, c.title), h("span", { class: "check-label" }, label)),
      h("p", { class: "muted small" }, c.detail),
      actions.length > 0 && h("div", { class: "row gap wrap check-actions" }, actions)));
}
