import { api } from "../api.js";
import { h, toast, confirmDialog, healthBars, lineChart, dateTime, duration } from "../dom.js";

const linkLabel = { wifi: "Wi-Fi", ethernet: "Cable", unknown: "Unknown connection" };
let poller = null;

export async function networkView(status, refresh) {
  const [history, health, live, tools] = await Promise.all([
    api("GET", "/speedtest/history"),
    api("GET", "/uptime"),
    api("GET", "/speedtest"),
    api("GET", "/router").catch(() => null),
  ]);
  return h("div", { class: "page" },
    h("div", {}, h("h1", {}, "Network"),
      h("p", { class: "muted" }, "Speed, connection checks and an outage log work without the router password. Router tools at the bottom need it.")),
    speedSection(history, live, refresh),
    checkSection(),
    uptimeSection(health, refresh),
    upnpSection(),
    tools && routerSection(status, tools, refresh));
}

// upnpSection shows what the router says over UPnP. It loads on its own,
// since asking the router takes a moment.
function upnpSection() {
  const body = h("div", {}, h("div", { class: "spinner" }));
  const card = h("section", { class: "card" },
    h("div", {}, h("h3", {}, "From your router (UPnP)"),
      h("p", { class: "small muted" }, "Many routers share their internet status over UPnP without a password.")),
    body);
  api("GET", "/upnp").then((u) => body.replaceChildren(upnpBody(u))).catch((err) =>
    body.replaceChildren(h("p", { class: "muted small top" }, err.message)));
  return card;
}

function upnpBody(u) {
  const up = (u.connection || "").toLowerCase() === "connected";
  return h("div", {},
    h("div", { class: "speed-row" },
      u.connection && metric("Internet link", h("span", { class: "status " + (up ? "ok" : "bad") }, u.connection), ""),
      u.uptime_seconds > 0 && metric("Link up for", uptime(u.uptime_seconds), ""),
      (u.bytes_received > 0 || u.bytes_sent > 0) && metric("Traffic", bytes(u.bytes_received) + " down", bytes(u.bytes_sent) + " up"),
      u.max_down_bits > 0 && metric("Line speed", Math.round(u.max_down_bits / 1e6) + " / " + Math.round(u.max_up_bits / 1e6), "Mbps")),
    u.external_ip && h("p", { class: "small muted" }, "Public IP address ", h("span", { class: "mono" }, u.external_ip),
      ". Lanlord shows it here only and leaves it out of reports."),
    (u.bytes_received > 0 || u.bytes_sent > 0) && h("p", { class: "hint" }, "Traffic counts since the router last restarted. Some routers reset the count when it gets large."),
    h("h4", { class: "top" }, "Ports opened by apps"),
    u.ports.length === 0
      ? h("p", { class: "muted small" }, "None right now.")
      : h("table", { class: "plain" },
        h("thead", {}, h("tr", {}, h("th", {}, "Port"), h("th", {}, "Device"), h("th", {}, "Opened by"))),
        h("tbody", {}, u.ports.map((p) => h("tr", {},
          h("td", { class: "mono" }, p.external_port + "/" + p.protocol),
          h("td", {}, p.device || p.internal_client, p.device && h("span", { class: "sub" }, p.internal_client)),
          h("td", { class: "muted" }, p.description || "Unnamed app"))))));
}

function uptime(sec) {
  const d = Math.floor(sec / 86400), hr = Math.floor((sec % 86400) / 3600), min = Math.floor((sec % 3600) / 60);
  return d > 0 ? d + " d " + hr + " h" : hr > 0 ? hr + " h " + min + " min" : min + " min";
}

function bytes(n) {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1000 && i < units.length - 1) { n /= 1000; i++; }
  return (n >= 100 || i === 0 ? Math.round(n) : n.toFixed(1)) + " " + units[i];
}

const days = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

// routerSection has reboot, the weekly reboot and the firmware version.
function routerSection(status, tools, refresh) {
  const admin = status.state === "ready";
  const fw = tools.firmware.version
    ? h("p", { class: "small" }, "Firmware ", h("strong", {}, tools.firmware.version),
        tools.firmware.old && h("span", { class: "pill partial fw-old" }, "Outdated"))
    : null;
  const head = h("div", {}, h("h3", {}, "Router"),
    h("p", { class: "small muted" }, "Restart the router now or every week."), fw);

  if (!tools.can_reboot) {
    return h("section", { class: "card" }, head,
      h("p", { class: "muted small top" }, status.state === "generic"
        ? "Rebooting needs a driver for this router."
        : "This router does not let Lanlord restart it."));
  }
  if (!admin) {
    return h("section", { class: "card" }, head,
      h("p", { class: "small top" }, "Restarting needs the admin password. ", h("a", { href: "#/unlock" }, "Sign in")));
  }

  const rebootBtn = h("button", { class: "btn danger", type: "button" }, "Reboot now");
  rebootBtn.addEventListener("click", async () => {
    const ok = await confirmDialog("Reboot the router?",
      "Everyone loses the internet for a minute or two while it restarts, including this computer.", "Reboot");
    if (!ok) return;
    rebootBtn.disabled = true;
    try {
      await api("POST", "/router/reboot");
      toast("Router is restarting. It is usually back within two minutes.", "ok");
    } catch (err) {
      toast(err.message, "bad");
    }
    rebootBtn.disabled = false;
  });

  const s = tools.schedule;
  const on = h("input", { type: "checkbox", checked: s.enabled, "aria-label": "Weekly reboot on" });
  const day = h("select", { "aria-label": "Day" }, days.map((d, i) => h("option", { value: i, selected: i === s.day }, d)));
  const hour = h("select", { "aria-label": "Hour" }, Array.from({ length: 24 }, (_, i) =>
    h("option", { value: i, selected: i === s.hour }, String(i).padStart(2, "0") + ":00")));
  const save = async () => {
    try {
      await api("PUT", "/router/reboot-schedule", { enabled: on.checked, day: Number(day.value), hour: Number(hour.value) });
      toast(on.checked ? "Weekly reboot set" : "Weekly reboot off", "ok");
    } catch (err) {
      toast(err.message, "bad");
      refresh();
    }
  };
  [on, day, hour].forEach((el) => el.addEventListener("change", save));

  return h("section", { class: "card" },
    h("div", { class: "row between wrap" }, head, rebootBtn),
    h("div", { class: "schedule-row" },
      h("label", { class: "switch" }, on, h("span", {}, "Reboot every week")),
      h("span", { class: "muted small" }, "on"), day, h("span", { class: "muted small" }, "at"), hour),
    h("p", { class: "hint" }, "Lanlord does the weekly reboot itself, so it only happens while Lanlord is running. ",
      tools.last_run ? "Last weekly reboot: " + tools.last_run + "." : ""));
}

function speedSection(history, live, refresh) {
  const big = h("div", { class: "speed-big" });
  const result = h("div");
  const btn = h("button", { class: "btn primary" }, "Run speed test");

  const showResult = (r) => {
    result.replaceChildren(
      h("div", { class: "speed-row" },
        metric("Download", r.download_mbps.toFixed(1), "Mbps"),
        metric("Upload", r.upload_mbps.toFixed(1), "Mbps"),
        metric("Latency", r.latency_ms.toFixed(0), "ms")),
      h("p", { class: "small muted" }, dateTime(r.created_at) + " · " + (linkLabel[r.link] || r.link) + " · " + r.server),
      r.link === "wifi" && h("p", { class: "hint" },
        "This computer is on Wi-Fi, so the result includes the Wi-Fi link. Test on a cable to measure only your internet line."));
  };

  const poll = async () => {
    clearInterval(poller);
    btn.disabled = true;
    poller = setInterval(async () => {
      const s = await api("GET", "/speedtest").catch(() => null);
      if (!s) return;
      if (s.running) {
        big.replaceChildren(
          h("span", { class: "phase" }, s.phase === "upload" ? "Upload" : s.phase === "download" ? "Download" : "Finding a server..."),
          s.mbps ? h("span", { class: "num" }, s.mbps.toFixed(1), h("small", {}, " Mbps")) : h("span", { class: "spinner inline" }));
        return;
      }
      clearInterval(poller);
      big.replaceChildren();
      btn.disabled = false;
      if (s.error) toast("Speed test failed: " + s.error, "bad");
      else refresh();
    }, 400);
  };

  btn.addEventListener("click", async () => {
    try {
      await api("POST", "/speedtest", {});
    } catch (err) {
      if (err.code !== "consent_required") return toast(err.message, "bad");
      const ok = await confirmDialog("Before the first speed test",
        "Lanlord uses M-Lab, an open measurement project. M-Lab publishes every test result, including your IP address, " +
        "as open research data. Lanlord itself sends nothing else.", "Run the test");
      if (!ok) return;
      try {
        await api("POST", "/speedtest", { accept: true });
      } catch (err2) {
        return toast(err2.message, "bad");
      }
    }
    poll();
  });

  if (live.running) poll();
  if (history.length) showResult(history[0]);

  return h("section", { class: "card" },
    h("div", { class: "row between" }, h("h3", {}, "Speed test"), btn),
    big,
    history.length ? result : h("p", { class: "muted" }, "No tests yet. A test takes about 20 seconds."),
    history.length > 1 && h("div", { class: "top" },
      h("div", { class: "legend small" }, h("span", { class: "key down" }), "Download", h("span", { class: "key up" }), "Upload"),
      lineChart(history)));
}

function metric(label, value, unit) {
  return h("div", { class: "metric" }, h("p", { class: "eyebrow" }, label), h("p", { class: "num" }, value, h("small", {}, " " + unit)));
}

function checkSection() {
  const out = h("div");
  const btn = h("button", { class: "btn" }, "Check my connection");
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    out.replaceChildren(h("p", { class: "muted" }, h("span", { class: "spinner inline" }), " Checking, this takes a few seconds..."));
    try {
      const r = await api("POST", "/diagnostics");
      out.replaceChildren(
        h("div", { class: "banner " + (r.healthy ? "ok" : "warn") }, r.verdict),
        h("ol", { class: "steps" }, r.steps.map((s) =>
          h("li", { class: s.status }, h("span", { class: "dot" }), h("strong", {}, s.title), h("span", { class: "muted small" }, s.detail)))));
    } catch (err) {
      out.replaceChildren(h("div", { class: "banner bad" }, err.message));
    }
    btn.disabled = false;
  });
  return h("section", { class: "card" },
    h("div", { class: "row between" },
      h("div", {}, h("h3", {}, "Is it my Wi-Fi, my router or my ISP?"),
        h("p", { class: "small muted" }, "Checks each step from this computer to the internet.")),
      btn),
    out);
}

// noChecksYet explains an empty uptime chart: checks only cover the router
// this computer is on now, and the first one runs after one interval.
function noChecksYet(seconds) {
  if (!seconds) return "Background checks are off. Turn them on above to see uptime for this router.";
  const every = seconds >= 60 ? seconds / 60 + (seconds === 60 ? " minute" : " minutes") : seconds + " seconds";
  return "No checks for this router yet. The first one runs within " + every + " of Lanlord starting.";
}

function uptimeSection(health, refresh) {
  const pct = (v) => (v === null || v === undefined ? "-" : v.toFixed(v >= 99.95 ? 0 : 1) + "%");
  const interval = h("select", {
    "aria-label": "Background check interval",
    onchange: async () => {
      try {
        await api("PUT", "/settings/pinger", { seconds: Number(interval.value) });
        toast("Saved", "ok");
      } catch (err) {
        toast(err.message, "bad");
      }
    },
  }, [[0, "Off"], [30, "Every 30 seconds"], [60, "Every minute"], [300, "Every 5 minutes"]].map(([v, l]) =>
    h("option", { value: v, selected: v === health.pinger_seconds }, l)));

  const outages = health.outages.length === 0
    ? h("p", { class: "muted small" }, "No outages recorded.")
    : h("table", { class: "plain" },
      h("thead", {}, h("tr", {}, h("th", {}, "Started"), h("th", {}, "Lasted"), h("th", {}, "What was down"))),
      h("tbody", {}, health.outages.map((o) => h("tr", {},
        h("td", {}, dateTime(o.started_at)),
        h("td", {}, o.ended_at ? duration(o.started_at, o.ended_at) : h("span", { class: "status bad" }, "Ongoing")),
        h("td", {}, o.kind === "router" ? "Router (from this computer)" : "Internet (router was fine)")))));

  return h("section", { class: "card" },
    h("div", { class: "row between wrap" },
      h("div", {}, h("h3", {}, "Uptime"),
        h("p", { class: "small muted" }, "Lanlord checks your router and the internet in the background while it runs.")),
      interval),
    h("div", { class: "speed-row" },
      metric("Internet, 24 h", pct(health.day.internet), ""),
      metric("Internet, 7 days", pct(health.week.internet), ""),
      metric("Router, 24 h", pct(health.day.router), "")),
    h("p", { class: "eyebrow top" }, "Last 24 hours"),
    health.hours.some((hr) => hr.ok !== null)
      ? healthBars(health.hours)
      : h("p", { class: "muted small" }, noChecksYet(health.pinger_seconds)),
    h("div", { class: "row between top" },
      h("h4", {}, "Outages"),
      h("a", { class: "btn small", href: "/api/v1/outages.csv", download: "lanlord-outages.csv" }, "Download CSV for your ISP")),
    outages);
}
