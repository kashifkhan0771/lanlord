import { api } from "../api.js";
import { h, toast, canUse, confirmDialog, timeShort, timeAgo } from "../dom.js";
import { schedulesSection } from "./schedules.js";

const connLabel = { wired: "Wired", "2.4ghz": "2.4 GHz", "5ghz": "5 GHz", "6ghz": "6 GHz" };

export async function devicesView(status, refresh) {
  const [devices, groups] = await Promise.all([api("GET", "/devices"), api("GET", "/groups")]);
  const guest = status.state === "guest";
  const canBlock = canUse(status, "block_device") && !guest;
  const note = status.profile?.caps?.devices?.note;

  const search = h("input", { type: "search", placeholder: "Search name, IP or MAC", class: "grow" });
  const groupFilter = h("select", {},
    h("option", { value: "" }, "All groups"),
    groups.map((g) => h("option", { value: g }, g)),
  );
  const body = h("tbody");

  const draw = () => {
    const q = search.value.trim().toLowerCase();
    const g = groupFilter.value;
    body.replaceChildren(...devices
      .filter((d) => !g || d.group === g)
      .filter((d) => !q || [d.name, d.hostname, d.ip, d.mac, d.vendor].join(" ").toLowerCase().includes(q))
      .map((d) => row(d, groups, canBlock, refresh)));
    if (!body.children.length) {
      body.append(h("tr", {}, h("td", { colspan: 6, class: "empty" }, "No devices match.")));
    }
  };
  search.addEventListener("input", draw);
  groupFilter.addEventListener("change", draw);
  draw();

  const newGroup = h("input", { placeholder: "New group, e.g. Kids", maxlength: 40, "aria-label": "New group name" });
  const addGroup = h("form", {
    class: "row gap",
    onsubmit: async (ev) => {
      ev.preventDefault();
      const name = newGroup.value.trim();
      if (!name) return;
      if (groups.some((g) => g.toLowerCase() === name.toLowerCase())) {
        toast(name + " already exists", "bad");
        return;
      }
      try {
        await api("POST", "/groups", { name });
        toast("Group " + name + " added. Pick it for devices below.", "ok");
        refresh();
      } catch (err) {
        toast(err.message, "bad");
      }
    },
  }, newGroup, h("button", { class: "btn", type: "submit" }, "Add group"));

  const online = devices.filter((d) => d.online).length;
  const schedules = await schedulesSection(status, groups, canBlock);
  return h("div", { class: "page" },
    h("div", { class: "row between wrap" },
      h("div", {}, h("h1", {}, "Devices"), h("p", { class: "muted" }, online + " online, " + devices.length + " seen")),
      addGroup,
    ),
    groupChips(groups, devices, refresh),
    note && h("div", { class: "banner" }, note),
    guest && h("div", { class: "banner" }, "Blocking needs the admin password. ", h("a", { href: "#/unlock" }, "Unlock")),
    h("div", { class: "card flush" },
      h("div", { class: "toolbar" }, search, groupFilter),
      h("table", { class: "devices" },
        h("thead", {}, h("tr", {},
          h("th", {}, "Device"), h("th", {}, "IP"), h("th", {}, "MAC"),
          h("th", {}, "Group"), h("th", {}, "Status"), h("th", {}, ""))),
        body,
      ),
    ),
    canBlock && h("p", { class: "hint" },
      "Some routers only apply a block when the device reconnects, so it may stay online for a minute."),
    schedules,
  );
}

function row(d, groups, canBlock, refresh) {
  const name = h("input", {
    class: "name",
    value: d.name,
    placeholder: d.hostname || "Unnamed device",
    maxlength: 64,
    "aria-label": "Device name",
    onchange: () => patch(d.mac, { name: name.value }),
    onkeydown: (ev) => ev.key === "Enter" && name.blur(),
  });

  const group = h("select", { onchange: () => patch(d.mac, { group: group.value }, refresh), "aria-label": "Group" },
    h("option", { value: "" }, "No group"),
    groups.map((g) => h("option", { value: g, selected: g === d.group }, g)),
  );

  const sub = [d.hostname && d.name ? d.hostname : null, d.vendor, connLabel[d.conn]].filter(Boolean).join(" · ");
  const tags = [
    d.this_computer && h("span", { class: "tag accent" }, "This computer"),
    d.private && h("span", { class: "tag", title: "Phones use a random Wi-Fi address for privacy, so there is no vendor." }, "Private MAC"),
    isNew(d) && h("span", { class: "tag new" }, "New"),
  ];

  let state;
  if (d.blocked) {
    state = h("span", { class: "status bad" }, d.blocked_until ? "Blocked until " + timeShort(d.blocked_until) : "Blocked");
  } else if (d.online) {
    state = h("span", { class: "status ok" }, "Online");
  } else {
    state = h("span", { class: "status" }, "Seen " + timeAgo(d.last_seen));
  }

  return h("tr", { class: d.blocked ? "blocked" : "" },
    h("td", {}, name, h("div", { class: "sub" }, sub, tags)),
    h("td", { class: "mono" }, d.ip || "-"),
    h("td", { class: "mono" }, d.mac),
    h("td", {}, group),
    h("td", {}, state),
    h("td", { class: "right" }, action(d, canBlock, refresh)),
  );
}

function action(d, canBlock, refresh) {
  if (!canBlock || d.this_computer) return null;
  if (d.blocked) {
    return h("button", { class: "btn small", onclick: () => unblock(d, refresh) }, "Unblock");
  }
  const pick = h("select", {
    class: "btn small",
    "aria-label": "Block",
    onchange: () => {
      const minutes = Number(pick.value);
      pick.value = "";
      block(d, minutes, refresh);
    },
  },
    h("option", { value: "" }, "Block..."),
    h("option", { value: "30" }, "30 minutes"),
    h("option", { value: "60" }, "1 hour"),
    h("option", { value: "120" }, "2 hours"),
    h("option", { value: "0" }, "Until I unblock"),
  );
  return pick;
}

function isNew(d) {
  return Date.now() - new Date(d.first_seen).getTime() < 24 * 3600 * 1000;
}

async function patch(mac, body, refresh) {
  try {
    await api("PATCH", "/devices/" + mac, body);
    toast("Saved", "ok");
    if (refresh) refresh();
  } catch (err) {
    toast(err.message, "bad");
  }
}

async function block(d, minutes, refresh) {
  try {
    await api("POST", "/devices/" + d.mac + "/block", { minutes });
    toast((d.name || d.hostname || d.mac) + " blocked", "ok");
  } catch (err) {
    toast(err.message, "bad");
  }
  refresh();
}

async function unblock(d, refresh) {
  try {
    await api("DELETE", "/devices/" + d.mac + "/block");
    toast((d.name || d.hostname || d.mac) + " unblocked", "ok");
  } catch (err) {
    toast(err.message, "bad");
  }
  refresh();
}

// groupChips lists the groups with how many devices each has, and lets the
// user delete one.
function groupChips(groups, devices, refresh) {
  if (groups.length === 0) {
    return h("p", { class: "muted small group-row" }, "No groups yet. Add one, for example Kids, then pick it for devices below.");
  }
  return h("div", { class: "group-row" },
    h("span", { class: "muted small" }, "Groups"),
    groups.map((g) => {
      const n = devices.filter((d) => d.group === g).length;
      const del = h("button", { class: "chip-x", type: "button", "aria-label": "Delete group " + g, title: "Delete group" }, "×");
      del.addEventListener("click", async () => {
        const ok = await confirmDialog("Delete the group " + g + "?",
          "Its devices stay, but are no longer in a group. Any schedules for " + g + " are deleted too.", "Delete group");
        if (!ok) return;
        try {
          await api("DELETE", "/groups/" + encodeURIComponent(g));
          toast("Group " + g + " deleted", "ok");
        } catch (err) {
          toast(err.message, "bad");
        }
        refresh();
      });
      return h("span", { class: "group-chip" },
        h("strong", {}, g), h("span", { class: "muted" }, " · " + n + (n === 1 ? " device" : " devices")), del);
    }));
}
