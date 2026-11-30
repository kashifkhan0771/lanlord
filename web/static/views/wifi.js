import { api } from "../api.js";
import { h, toast, confirmDialog, canUse, timeShort, passwordField } from "../dom.js";
import { icon } from "../icons.js";

const bandLabel = { "2.4ghz": "2.4 GHz", "5ghz": "5 GHz", "6ghz": "6 GHz" };
const securityLabel = {
  open: "No password", wep: "WEP", wpa: "WPA", "wpa/wpa2": "WPA/WPA2", wpa2: "WPA2", "wpa2/wpa3": "WPA2/WPA3", wpa3: "WPA3",
};
const weak = ["open", "wep", "wpa", "wpa/wpa2"];
const channels = {
  "2.4ghz": [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13],
  "5ghz": [36, 40, 44, 48, 52, 56, 60, 64, 100, 104, 108, 112, 116, 120, 124, 128, 132, 136, 140, 149, 153, 157, 161, 165],
};

export async function wifiView(status, refresh) {
  const admin = status.state === "ready";
  const can = canUse(status, "wifi");
  let nets = null;
  let error = null;
  if (can && admin) {
    try {
      nets = await api("GET", "/wifi");
    } catch (err) {
      error = err.message;
    }
  }

  return h("div", { class: "page" },
    h("div", {}, h("h1", {}, "Wi-Fi"),
      h("p", { class: "muted" }, "Your networks, their passwords and a QR code to join, and the quietest channel nearby.")),
    networksSection(status, can, admin, nets, error, refresh),
    scanSection(status, refresh));
}

function networksSection(status, can, admin, nets, error, refresh) {
  if (!can) {
    return h("section", { class: "card" }, h("h3", {}, "Your networks"),
      h("p", { class: "muted small top" }, status.state === "generic"
        ? "Changing Wi-Fi needs a driver for this router. The channel scan below still works."
        : "This router does not let Lanlord change its Wi-Fi. The channel scan below still works."));
  }
  if (!admin) {
    return h("section", { class: "card" }, h("h3", {}, "Your networks"),
      h("p", { class: "small top" }, "Seeing and changing Wi-Fi needs the admin password. ", h("a", { href: "#/unlock" }, "Sign in")));
  }
  if (error) return h("div", { class: "banner bad" }, error);

  const guestOK = canUse(status, "guest_wifi");
  return h("div", { class: "stack" },
    h("div", { class: "wifi-grid" }, nets.map((n) => networkCard(n, guestOK, refresh))),
    h("p", { class: "hint" }, "Every change saves a snapshot you can roll back on the Backups page. Snapshots leave out Wi-Fi passwords, so a rollback keeps the current password."));
}

function networkCard(n, guestOK, refresh) {
  const locked = n.guest && !guestOK;
  const toggle = h("input", { type: "checkbox", checked: n.enabled, disabled: locked, "aria-label": "Network on" });
  toggle.addEventListener("change", async () => {
    if (!toggle.checked && !n.guest) {
      const ok = await confirmDialog("Turn off " + n.ssid + "?",
        "Devices on this network lose Wi-Fi. If this computer uses it, you lose Lanlord too until you connect another way.", "Turn off");
      if (!ok) { toggle.checked = true; return; }
    }
    await save(n, { enabled: toggle.checked }, refresh);
  });

  const pw = h("span", { class: "mono pw" }, n.has_password ? "••••••••••" : "None");
  const show = n.has_password && h("button", { class: "link-btn", type: "button" }, "Show");
  if (show) {
    show.addEventListener("click", async () => {
      if (show.textContent === "Hide") {
        pw.textContent = "••••••••••";
        show.textContent = "Show";
        return;
      }
      try {
        const r = await api("GET", "/wifi/" + encodeURIComponent(n.id) + "/password");
        pw.textContent = r.password;
        show.textContent = "Hide";
      } catch (err) {
        toast(err.message, "bad");
      }
    });
  }

  return h("section", { class: "card wifi-card" + (n.enabled ? "" : " off") },
    h("div", { class: "row between" },
      h("div", { class: "row gap" },
        h("span", { class: "wifi-icon" + (n.guest ? " guest" : "") }, icon(n.guest ? "guest" : "wifi", 20)),
        h("div", {},
          h("h3", {}, n.ssid, n.hidden && h("span", { class: "tag" }, "Hidden")),
          h("p", { class: "muted small" }, (n.guest ? "Guest · " : "") + bandLabel[n.band] + " · " +
            (n.channel ? "channel " + n.channel : "channel auto")))),
      h("label", { class: "switch", title: locked ? "This router does not let Lanlord change the guest network" : "" }, toggle)),
    h("dl", { class: "wifi-facts" },
      h("dt", {}, "Security"),
      h("dd", {}, h("span", { class: "pill " + (weak.includes(n.security) ? "partial" : "supported") }, securityLabel[n.security] || n.security)),
      h("dt", {}, "Password"),
      h("dd", { class: "row gap" }, pw, show)),
    h("div", { class: "row gap wrap top" },
      h("button", { class: "btn small glass", type: "button", disabled: !n.enabled, onclick: () => showQR(n) }, icon("sparkle", 14), "QR code"),
      h("button", { class: "btn small glass", type: "button", disabled: locked, onclick: () => editDialog(n, refresh) }, "Edit")));
}

async function save(n, change, refresh) {
  try {
    await api("PATCH", "/wifi/" + encodeURIComponent(n.id), change);
    toast("Saved. Devices may need to reconnect.", "ok");
  } catch (err) {
    toast(err.message, "bad");
  }
  refresh();
}

function showQR(n) {
  const img = h("img", { class: "qr", alt: "QR code to join " + n.ssid, src: "/api/v1/wifi/" + encodeURIComponent(n.id) + "/qr.png?t=" + Date.now() });
  const dlg = h("dialog", { class: "dialog qr-dialog" },
    h("h3", {}, "Join " + n.ssid),
    h("p", { class: "muted small" }, "Point a phone camera at the code to join without typing the password."),
    img,
    h("div", { class: "actions" }, h("button", { class: "btn primary", type: "button", onclick: () => dlg.close() }, "Done")));
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
}

function editDialog(n, refresh) {
  const ssid = h("input", { value: n.ssid, maxlength: 32, required: true });
  const security = h("select", {}, Object.entries(securityLabel)
    .filter(([k]) => !["wep", "wpa"].includes(k) || k === n.security)
    .map(([k, label]) => h("option", { value: k, selected: k === n.security }, label + (weak.includes(k) ? " (weak)" : ""))));
  const password = h("input", { type: "password", placeholder: n.has_password ? "Leave empty to keep the current one" : "8 to 63 characters", autocomplete: "new-password" });
  const channel = h("select", {},
    h("option", { value: 0, selected: n.channel === 0 }, "Automatic"),
    (channels[n.band] || []).map((c) => h("option", { value: c, selected: c === n.channel }, String(c))));
  const hidden = h("input", { type: "checkbox", checked: n.hidden });

  const dlg = h("dialog", { class: "dialog wide" });
  const form = h("form", {
    class: "form",
    onsubmit: async (ev) => {
      ev.preventDefault();
      const change = {};
      if (ssid.value.trim() !== n.ssid) change.ssid = ssid.value.trim();
      if (security.value !== n.security) change.security = security.value;
      if (password.value) change.password = password.value;
      if (Number(channel.value) !== n.channel) change.channel = Number(channel.value);
      if (hidden.checked !== n.hidden) change.hidden = hidden.checked;
      if (Object.keys(change).length === 0) { dlg.close(); return; }
      if (change.ssid || change.password || change.security) {
        const ok = await confirmDialog("Change " + n.ssid + "?",
          "Every device on this network disconnects and must join again with the new name or password. If this computer uses it, reconnect it before going back to Lanlord.", "Save changes");
        if (!ok) return;
      }
      dlg.close();
      await save(n, change, refresh);
    },
  },
  h("label", {}, "Network name", ssid),
  h("label", {}, "Security", security),
  h("label", {}, "New password", passwordField(password)),
  h("label", {}, "Channel", channel),
  h("label", { class: "switch" }, hidden, h("span", {}, "Hide the network name")),
  h("div", { class: "actions" },
    h("button", { class: "btn ghost", type: "button", onclick: () => dlg.close() }, "Cancel"),
    h("button", { class: "btn primary", type: "submit" }, "Save")));
  dlg.append(h("h3", {}, "Edit " + n.ssid), form);
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
}

function scanSection(status, refresh) {
  const out = h("div");
  const btn = h("button", { class: "btn primary", type: "button" }, icon("wifi", 16), "Scan nearby networks");
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    btn.lastChild.textContent = "Scanning...";
    out.replaceChildren(h("div", { class: "spinner" }));
    try {
      const rep = await api("POST", "/wifi/scan");
      out.replaceChildren(scanResult(rep, refresh));
    } catch (err) {
      out.replaceChildren(h("div", { class: "banner bad" }, err.message));
    }
    btn.disabled = false;
    btn.lastChild.textContent = "Scan again";
  });
  return h("section", { class: "card" },
    h("div", { class: "row between wrap" },
      h("div", {}, h("h3", {}, "Channel scan"),
        h("p", { class: "small muted" }, "Listens from this computer for nearby networks and finds the least crowded channel. Works on any router.")),
      btn),
    out);
}

function scanResult(rep, refresh) {
  if (rep.heard === 0) {
    return h("p", { class: "muted small top" }, "No networks heard. Is this computer's Wi-Fi on?");
  }
  return h("div", { class: "scan-bands" },
    h("p", { class: "muted small" }, rep.heard + " networks heard at " + timeShort(rep.scanned_at) + "."),
    rep.advice.filter((a) => a.usage.length > 0).map((a) => bandResult(a, rep, refresh)));
}

function bandResult(a, rep, refresh) {
  const mine = (rep.router || []).filter((n) => n.band === a.band && !n.guest);
  // The router's own setting when Lanlord can read it, else the channel
  // this computer is connected on, which is usually the user's router.
  const current = mine[0]?.channel || a.current || 0;
  let advice;
  if (!a.suggest) {
    advice = h("p", { class: "small" }, "Nothing to suggest.");
  } else if (current === a.suggest) {
    advice = h("p", { class: "small ok-text" }, icon("check", 14), " Your network is already on the quietest channel, " + a.suggest + ".");
  } else if (!mine.length && a.current) {
    advice = h("p", { class: "small" }, "Channel ", h("strong", {}, String(a.suggest)), " looks quietest. This computer is connected on " + a.current +
      ". Lanlord cannot change the channel here, so set it in your router's own settings page.");
  } else {
    advice = h("div", { class: "row gap wrap" },
      h("p", { class: "small" }, "Channel ", h("strong", {}, String(a.suggest)), " looks quietest" +
        (current ? ". Your network is on " + current + "." : ".")),
      rep.can_apply && mine.length > 0 && h("button", {
        class: "btn small glass", type: "button",
        onclick: async () => {
          const ok = await confirmDialog("Move " + mine[0].ssid + " to channel " + a.suggest + "?",
            "Devices on this network drop for a few seconds while the router switches.", "Switch channel");
          if (ok) await save(mine[0], { channel: a.suggest }, refresh);
        },
      }, "Use channel " + a.suggest));
  }
  return h("div", { class: "scan-band" },
    h("h4", {}, bandLabel[a.band]),
    channelBars(a, current),
    advice);
}

// channelBars draws one bar per channel heard, with the suggestion and the
// router's own channel marked by label, not only by color.
function channelBars(a, current) {
  const usage = [...a.usage];
  for (const ch of [a.suggest, current]) {
    if (ch && !usage.some((u) => u.channel === ch)) usage.push({ channel: ch, networks: 0 });
  }
  usage.sort((x, y) => x.channel - y.channel);
  const max = Math.max(...usage.map((u) => u.networks), 1);
  return h("div", { class: "chan-bars", role: "img", "aria-label": "Networks per channel, " + bandLabel[a.band] },
    usage.map((u) => {
      const cls = u.channel === a.suggest ? " best" : u.channel === current ? " mine" : "";
      return h("div", { class: "chan" + cls, title: "Channel " + u.channel + ": " + u.networks + " networks" },
        h("span", { class: "chan-count" }, String(u.networks)),
        h("span", { class: "chan-bar", style: "height:" + Math.max(6, (u.networks / max) * 80) + "px" }),
        h("span", { class: "chan-num" }, String(u.channel)),
        cls && h("span", { class: "chan-tag" }, u.channel === a.suggest ? "best" : "yours"));
    }));
}
