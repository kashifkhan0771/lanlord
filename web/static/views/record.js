import { api } from "../api.js";
import { h, toast, confirmDialog } from "../dom.js";
import { icon } from "../icons.js";
import { openReport } from "./report.js";

// The checklist, in the order the core expects (core.RecordSteps).
const steps = [
  ["login", "Sign in", "Click Open router page and sign in with the admin password, as you normally do."],
  ["info", "Router info", "Open the status or device information page that shows the model and firmware."],
  ["devices", "Connected devices", "Open the list of connected devices. It is often under LAN, DHCP or Home network."],
  ["block", "Block a device", "Block one device, then unblock it. Pick a phone or a TV, never this computer."],
  ["mac_filter", "MAC filter", "Open the MAC filter page, sometimes called access control. Just open it, no need to change anything."],
  ["url_filter", "Website filter", "Open the URL filter, website filter or parental control page."],
  ["dns", "DNS and LAN", "Open the DNS or LAN (DHCP) settings page."],
  ["wifi", "Wi-Fi", "Open the Wi-Fi (WLAN) settings page."],
  ["backup", "Config backup", "Find Backup or Configuration file and download a backup. Lanlord does not keep the file itself, only that the button exists."],
  ["logout", "Sign out", "Sign out of the router page, then click Finish."],
];

let poller = null;

export async function recordView(status) {
  clearInterval(poller);
  const root = h("div", { class: "record-page" });
  const head = h("div", { class: "add-head" },
    h("span", { class: "add-icon" }, icon("play", 28)),
    h("h1", {}, "Record my router"),
    h("p", { class: "muted" }, "Lanlord records your router's own admin page while you click through it, so a driver can be built for it."));
  const body = h("div", { class: "stack" });
  root.append(h("a", { class: "back", href: "#/add-router" }, icon("arrow", 16), "Back"), head, body);

  if (status.demo) {
    body.append(h("div", { class: "banner" }, "Recording works on your real router, so it is off in demo mode. Exit the demo first."));
    return root;
  }
  if (status.state === "no_gateway") {
    body.append(h("div", { class: "banner warn" }, "No router found on this network. Connect to your home Wi-Fi or a cable first."));
    return root;
  }
  const rec = await api("GET", "/record");
  draw(body, rec);
  return root;
}

function draw(body, rec) {
  clearInterval(poller);
  if (rec.active) {
    body.replaceChildren(...recording(body, rec));
    poller = setInterval(async () => {
      if (!document.body.contains(body)) {
        clearInterval(poller);
        return;
      }
      try {
        const next = await api("GET", "/record");
        if (!next.active) {
          draw(body, next);
          toast("The recording stopped after 15 minutes without use. Nothing was saved.", "bad");
          return;
        }
        updateCounts(body, next);
      } catch {
        // keep the last view; the next poll tries again
      }
    }, 2000);
    return;
  }
  body.replaceChildren(intro(body));
}

function intro(body) {
  const start = h("button", { class: "btn primary", type: "button" }, icon("play", 16), "Start recording");
  start.addEventListener("click", async () => {
    start.disabled = true;
    try {
      draw(body, await api("POST", "/record/start"));
    } catch (err) {
      toast(err.message, "bad");
      start.disabled = false;
    }
  });
  return h("section", { class: "card" },
    h("h3", {}, "How it works"),
    h("ol", { class: "how" },
      h("li", {}, "Lanlord opens your router's admin page in a new tab, through Lanlord, so it can see what the page does."),
      h("li", {}, "A checklist here tells you which pages to open. Skip any your router does not have."),
      h("li", {}, "When you finish, Lanlord masks passwords, cookies, tokens, public IP addresses and device MAC addresses, and saves only the cleaned file.")),
    h("p", { class: "muted small" }, "Your password passes through Lanlord on this computer while you sign in, like it would through your browser. It is never written to disk or logs. Nothing is sent anywhere until you choose to share the file."),
    h("div", { class: "row gap wrap top" }, start,
      h("a", { class: "btn ghost", href: "#/add-router" }, "Not now")));
}

function recording(body, rec) {
  const current = steps.findIndex(([id]) => id === rec.step);
  const go = async (i) => {
    if (i < 0 || i >= steps.length) return;
    try {
      draw(body, await api("PUT", "/record/step", { step: steps[i][0] }));
    } catch (err) {
      toast(err.message, "bad");
    }
  };
  const [, title, text] = steps[Math.max(0, current)];

  const finish = h("button", { class: "btn primary", type: "button" }, icon("check", 16), "Finish");
  finish.addEventListener("click", async () => {
    finish.disabled = true;
    try {
      const capture = await api("POST", "/record/finish");
      clearInterval(poller);
      body.replaceChildren(review(body, capture));
    } catch (err) {
      toast(err.message, "bad");
      finish.disabled = false;
    }
  });
  const cancel = h("button", { class: "btn ghost", type: "button" }, "Cancel");
  cancel.addEventListener("click", async () => {
    if (!(await confirmDialog("Cancel the recording?", "Everything recorded so far is thrown away.", "Throw away"))) return;
    try {
      await api("POST", "/record/cancel");
    } catch (err) {
      toast(err.message, "bad");
    }
    draw(body, await api("GET", "/record"));
  });

  const now = h("section", { class: "card record-now" },
    h("p", { class: "eyebrow" }, "Step " + (current + 1) + " of " + steps.length),
    h("h2", {}, title),
    h("p", {}, text),
    h("div", { class: "row gap wrap top" },
      h("a", { class: "btn primary", href: rec.proxy_url, target: "_blank", rel: "noopener" }, "Open router page", icon("arrow", 16)),
      h("button", { class: "btn glass", type: "button", disabled: current === 0, onclick: () => go(current - 1) }, "Back"),
      current < steps.length - 1
        ? h("button", { class: "btn glass", type: "button", onclick: () => go(current + 1) }, "Next step")
        : null,
      current < steps.length - 1 && h("button", { class: "btn ghost", type: "button", onclick: () => go(current + 1) }, "My router has no such page")),
    h("p", { class: "hint" }, "Router at ", h("span", { class: "mono" }, rec.router), ". Page looks broken in the new tab? ",
      h("a", { href: "#/add-router" }, "Use the browser tools instead"), "."));

  const list = h("ol", { class: "record-steps" }, steps.map(([id, name], i) =>
    h("li", { class: i === current ? "now" : i < current ? "past" : "", "data-step": id },
      h("button", { class: "step-btn", type: "button", onclick: () => go(i) },
        h("span", { class: "step-num" }, String(i + 1)),
        h("span", { class: "grow" }, name),
        h("span", { class: "step-count" }, countLabel(rec.counts?.[id]))))));

  return [
    h("div", { class: "record-grid" }, now, h("section", { class: "card" }, h("h3", {}, "Checklist"), list)),
    h("div", { class: "row between wrap" },
      h("p", { class: "muted small" }, h("span", { class: "rec-dot" }), "Recording. ", h("span", { class: "total" }, totalLabel(rec.counts)), " so far."),
      h("div", { class: "row gap" }, cancel, finish)),
  ];
}

function countLabel(n) {
  return n ? n + (n === 1 ? " request" : " requests") : "";
}

function totalLabel(counts) {
  const n = Object.values(counts || {}).reduce((a, b) => a + b, 0);
  return n + (n === 1 ? " request" : " requests");
}

function updateCounts(body, rec) {
  body.querySelectorAll(".record-steps li").forEach((li) => {
    li.querySelector(".step-count").textContent = countLabel(rec.counts?.[li.dataset.step]);
  });
  const t = body.querySelector(".total");
  if (t) t.textContent = totalLabel(rec.counts);
}

function review(body, c) {
  const rows = steps.map(([id, name]) => [name, c.steps[id] || 0]);
  const empty = rows.filter(([, n]) => n === 0).map(([name]) => name);
  return h("section", { class: "card" },
    h("div", { class: "signed" }, h("span", { class: "signed-icon" }, icon("check", 22)),
      h("div", {}, h("h2", {}, "Recording saved"),
        h("p", { class: "muted small" }, c.requests + " requests, cleaned and saved as ", h("span", { class: "mono" }, c.file)))),
    h("table", { class: "plain" },
      h("thead", {}, h("tr", {}, h("th", {}, "Step"), h("th", { class: "right" }, "Requests"))),
      h("tbody", {}, rows.map(([name, n]) => h("tr", {}, h("td", {}, name), h("td", { class: "right" }, n ? String(n) : h("span", { class: "muted" }, "none")))))),
    empty.length > 0 && h("p", { class: "hint top" }, "Nothing recorded for: " + empty.join(", ") + ". That is fine if your router has no such page."),
    h("p", { class: "muted small top" }, "Saved on this computer at ", h("span", { class: "mono" }, c.path),
      ". Look through it before sharing: Wi-Fi and device names are kept."),
    h("div", { class: "row gap wrap top" },
      h("a", { class: "btn glass", href: "/api/v1/captures/" + encodeURIComponent(c.file), download: c.file }, "Download"),
      h("button", { class: "btn primary", type: "button", onclick: (ev) => openReport(ev.currentTarget) }, "Send router details", icon("arrow", 16)),
      h("button", { class: "btn ghost", type: "button", onclick: () => draw(body, { active: false }) }, "Record again")),
    h("p", { class: "hint" }, "Send router details opens a GitHub issue. Attach the downloaded file to it."));
}
