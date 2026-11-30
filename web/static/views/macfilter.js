import { api } from "../api.js";
import { h, toast, confirmDialog, canUse } from "../dom.js";

const modeLabel = { off: "Off", blocklist: "Blocklist", allowlist: "Allowlist" };

export async function macFilterView(status, refresh) {
  const cap = status.profile?.caps?.mac_filter;
  if (!canUse(status, "mac_filter")) {
    return h("div", { class: "page" }, h("h1", {}, "MAC filter"),
      h("section", { class: "card" },
        h("p", {}, "Your router does not support MAC filtering through Lanlord."),
        cap?.note && h("p", { class: "muted" }, cap.note)));
  }
  if (status.state === "guest") {
    return h("div", { class: "page" }, h("h1", {}, "MAC filter"),
      h("section", { class: "card" },
        h("p", {}, "Reading and changing the MAC filter needs the admin password."),
        h("a", { class: "btn primary", href: "#/unlock" }, "Unlock")));
  }

  const [filter, devices] = await Promise.all([api("GET", "/macfilter"), api("GET", "/devices")]);
  const max = cap?.limits?.max_entries || 0;
  const modes = ["off", ...(cap?.limits?.modes || ["blocklist", "allowlist"])];
  const host = status.host_mac;
  const byMAC = Object.fromEntries(devices.map((d) => [d.mac, d]));

  const state = { mode: filter.mode, entries: [...filter.entries] };
  const root = h("div", { class: "page" });

  const draw = () => {
    const full = max > 0 && state.entries.length >= max;
    const missingHost = state.mode === "allowlist" && host && !state.entries.includes(host);

    const segmented = h("div", { class: "segmented", role: "radiogroup" },
      modes.map((m) => h("button", {
        class: m === state.mode ? "on" : "",
        role: "radio",
        "aria-checked": String(m === state.mode),
        onclick: () => { state.mode = m; draw(); },
      }, modeLabel[m] || m)));

    const list = h("ul", { class: "entries" },
      state.entries.length === 0 && h("li", { class: "empty" }, "No entries yet."),
      state.entries.map((mac) => {
        const d = byMAC[mac];
        return h("li", {},
          h("span", { class: "mono" }, mac),
          h("span", { class: "muted grow" }, d ? (d.name || d.hostname || "") : "Unknown device"),
          mac === host && h("span", { class: "tag accent" }, "This computer"),
          h("button", {
            class: "btn small ghost",
            "aria-label": "Remove " + mac,
            onclick: () => { state.entries = state.entries.filter((e) => e !== mac); draw(); },
          }, "Remove"));
      }));

    const pick = h("select", { "aria-label": "Add a known device" },
      h("option", { value: "" }, "Add a known device..."),
      devices.filter((d) => !state.entries.includes(d.mac)).map((d) =>
        h("option", { value: d.mac }, (d.name || d.hostname || d.mac) + "  (" + d.mac + ")")));
    const manual = h("input", { placeholder: "or type a MAC, aa:bb:cc:dd:ee:ff", class: "mono grow" });
    const add = (mac) => {
      mac = mac.trim().toLowerCase().replaceAll("-", ":");
      if (!/^([0-9a-f]{2}:){5}[0-9a-f]{2}$/.test(mac)) return toast("That is not a MAC address", "bad");
      if (!state.entries.includes(mac)) state.entries.push(mac);
      draw();
    };
    pick.addEventListener("change", () => pick.value && add(pick.value));

    root.replaceChildren(
      h("div", { class: "row between wrap" },
        h("div", {}, h("h1", {}, "MAC filter"),
          h("p", { class: "muted" }, "Decide which devices may connect, by hardware address.")),
        segmented),
      state.mode === "allowlist" && h("div", { class: "banner warn" },
        "Allowlist mode blocks every device that is not on this list, including new phones and guests. ",
        "This computer must stay on the list so you keep access to the router.",
        missingHost && h("div", { class: "row gap top" },
          h("strong", {}, "This computer is not on the list."),
          h("button", { class: "btn small", onclick: () => { state.entries.push(host); draw(); } }, "Add this computer"))),
      h("section", { class: "card" + (state.mode === "off" ? " dim" : "") },
        h("div", { class: "row between" },
          h("h4", {}, state.mode === "allowlist" ? "Allowed devices" : "Blocked devices"),
          max > 0 && h("span", { class: "muted small" }, state.entries.length + " / " + max + " used")),
        list,
        h("div", { class: "row gap top" }, pick),
        h("form", { class: "row gap top", onsubmit: (ev) => { ev.preventDefault(); add(manual.value); } },
          manual, h("button", { class: "btn", disabled: full }, "Add")),
        full && h("p", { class: "hint" }, "The router's list is full."),
      ),
      h("div", { class: "row gap" },
        h("button", { class: "btn primary", onclick: () => save(state, filter.mode, refresh) }, "Save to router"),
        h("button", { class: "btn ghost", onclick: refresh }, "Discard changes")),
      h("section", { class: "card info" },
        h("h4", {}, "Good to know"),
        h("ul", {},
          h("li", {}, "MAC filtering keeps out casual users, not determined attackers. Anyone can copy an allowed address."),
          h("li", {}, "Phones use a private Wi-Fi address by default, and it can change. For a trusted phone, turn it off for your network:"),
          h("li", { class: "sub" }, "iPhone: Settings, Wi-Fi, tap (i) next to your network, turn off Private Wi-Fi Address."),
          h("li", { class: "sub" }, "Android: Settings, Wi-Fi, your network, Privacy, choose Use device MAC."),
          h("li", {}, "Lanlord saves a snapshot before every change."))),
    );
  };
  draw();
  return root;
}

async function save(state, currentMode, refresh) {
  const body = { mode: state.mode, entries: state.entries };
  try {
    await api("PUT", "/macfilter", body);
  } catch (err) {
    if (err.code !== "confirm_required") return toast(err.message, "bad");
    const ok = await confirmDialog(
      "Turn on allowlist mode?",
      "Every device that is not on the list will be disconnected and cannot join again until you add it. " +
        "This computer is on the list, so you will keep access.",
      "Turn on allowlist");
    if (!ok) return;
    try {
      await api("PUT", "/macfilter", { ...body, confirm: true });
    } catch (err2) {
      return toast(err2.message, "bad");
    }
  }
  toast(currentMode !== state.mode ? "MAC filter is now " + (modeLabel[state.mode] || state.mode) : "MAC filter saved", "ok");
  refresh();
}
