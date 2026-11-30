import { api } from "../api.js";
import { h, toast, canUse } from "../dom.js";

const bypasses = [
  "Browsers with Secure DNS (DNS over HTTPS) turned on skip the router's DNS.",
  "VPNs and iCloud Private Relay send DNS somewhere else.",
  "Some devices, like smart TVs and Chromecasts, have DNS servers built in.",
  "Your ISP may also hand out IPv6 DNS servers that skip this filter.",
  "A device with its own DNS servers set ignores the router's.",
];

export async function dnsBlockerView(status, refresh) {
  const cap = status.profile?.caps?.dns;
  if (!canUse(status, "dns")) return lockedView(cap);
  if (status.state === "guest") {
    return h("div", { class: "page" }, h("h1", {}, "Category blocker"),
      h("section", { class: "card" },
        h("p", {}, "Changing the router's DNS needs the admin password."),
        h("a", { class: "btn primary", href: "#/unlock" }, "Unlock")));
  }

  const st = await api("GET", "/dns");
  const result = h("div");

  const choose = async (id, btn) => {
    btn.disabled = true;
    try {
      await api("PUT", "/dns", { preset: id });
      toast(id === "off" ? "Category blocker is off" : "Filter applied to the router", "ok");
      await refresh();
    } catch (err) {
      toast(err.message, "bad");
      btn.disabled = false;
    }
  };

  const options = [
    { id: "off", name: "Off", provider: "", description: "Use the DNS your router had before Lanlord changed it." },
    ...st.presets,
  ];
  const cards = options.map((p) => {
    const on = st.preset === p.id;
    const btn = h("button", { class: "btn small" + (on ? " primary" : ""), disabled: on }, on ? "On" : "Turn on");
    btn.addEventListener("click", () => choose(p.id, btn));
    return h("section", { class: "card preset" + (on ? " selected" : "") },
      h("div", { class: "row between" }, h("h4", {}, p.name), btn),
      p.provider && h("p", { class: "small muted" }, p.provider + (p.servers ? " · " + p.servers.join(", ") : "")),
      h("p", { class: "small" }, p.description));
  });

  const current = st.preset === "custom"
    ? h("div", { class: "banner warn" }, "The router's DNS was changed outside Lanlord (" + st.router.servers.join(", ") + "). Pick a preset or turn it off to restore your original DNS.")
    : h("p", { class: "muted" }, "Router DNS now: " + (st.router.mode === "auto" ? "automatic from your ISP" : "manual") +
        (st.router.servers.length ? " (" + st.router.servers.join(", ") + ")" : ""));

  const isOn = st.preset !== "off" && st.preset !== "custom";
  const verifyBtn = h("button", { class: "btn", onclick: () => verify(result, verifyBtn) }, "Check it works");

  return h("div", { class: "page" },
    h("div", {}, h("h1", {}, "Category blocker"),
      h("p", { class: "muted" }, "Block whole categories of sites for the whole house by switching your router to a filtering DNS.")),
    current,
    isOn && !st.has_original && h("div", { class: "banner" },
      "Lanlord did not see your DNS before this filter was on, so Off will switch the router to automatic DNS from your ISP."),
    h("div", { class: "grid" }, cards),
    isOn && h("section", { class: "card" },
      h("div", { class: "row between" }, h("h4", {}, "Is it working?"), verifyBtn),
      h("p", { class: "small muted" }, "Lanlord looks up a test site through this computer's DNS and compares the answer with the filter's."),
      result),
    h("section", { class: "card info" },
      h("h4", {}, "Good to know"),
      h("ul", {},
        h("li", {}, "This applies to every device that uses the router's DNS. Most routers cannot set it per device."),
        h("li", {}, "Devices may need to reconnect, or wait a few minutes, before they see the change."),
        h("li", {}, "It is not unbreakable. People can get around it:"),
        bypasses.map((b) => h("li", { class: "sub" }, b)),
        h("li", {}, "Lanlord saves a snapshot before every change."))),
  );
}

async function verify(target, btn) {
  btn.disabled = true;
  target.replaceChildren(h("p", { class: "small muted" }, "Checking..."));
  try {
    const v = await api("POST", "/dns/verify");
    const kind = { active: "ok", not_reaching: "warn", unverified: "" }[v.outcome] ?? "";
    const label = { active: "Active", not_reaching: "Not reaching this computer", unverified: "Could not verify" }[v.outcome];
    target.replaceChildren(h("div", { class: "banner " + kind }, h("strong", {}, label + ". "), v.detail));
  } catch (err) {
    target.replaceChildren(h("div", { class: "banner bad" }, err.message));
  }
  btn.disabled = false;
}

// lockedView explains what to do when the router's DNS cannot be changed.
function lockedView(cap) {
  const ips = "1.1.1.3 and 1.0.0.3";
  return h("div", { class: "page" }, h("h1", {}, "Category blocker"),
    h("section", { class: "card" },
      h("div", { class: "row between" }, h("h4", {}, "Not supported on your router"), h("span", { class: "pill unsupported" }, "Not supported")),
      cap?.note && h("p", { class: "muted" }, cap.note),
      h("p", {}, "You can still set a filtering DNS on each device. For example, Cloudflare for Families (adult and malware) uses " + ips + ".")),
    h("section", { class: "card info" },
      h("h4", {}, "Set DNS on a device"),
      h("ul", {},
        h("li", {}, "Windows: Settings, Network and internet, your connection, DNS server assignment, Edit, Manual."),
        h("li", {}, "macOS: System Settings, Network, your connection, Details, DNS."),
        h("li", {}, "iPhone: Settings, Wi-Fi, tap (i) next to your network, Configure DNS, Manual."),
        h("li", {}, "Android: Settings, Network and internet, Private DNS. Use the provider's hostname, for example family.cloudflare-dns.com."))));
}
