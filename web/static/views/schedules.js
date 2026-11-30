import { api } from "../api.js";
import { h, toast, confirmDialog } from "../dom.js";

const dayNames = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const presets = [
  ["School nights", [0, 1, 2, 3, 4]],
  ["Every day", [0, 1, 2, 3, 4, 5, 6]],
  ["Weekends", [5, 6]],
];

// schedulesSection lets a parent block a device group at set times. It
// sits at the bottom of the Devices page.
export async function schedulesSection(status, groups, canBlock) {
  const list = await api("GET", "/schedules").catch(() => []);
  const body = h("div");
  const draw = (items) => body.replaceChildren(
    items.length === 0
      ? h("p", { class: "muted small" }, "No schedules yet.")
      : h("ul", { class: "entries schedules" }, items.map((s) => scheduleRow(s, draw, canBlock))));
  draw(list);

  let form;
  if (!canBlock) {
    form = h("p", { class: "small" }, status.state === "guest"
      ? ["Schedules need the admin password. ", h("a", { href: "#/unlock" }, "Sign in")]
      : "Schedules need a router that lets Lanlord block devices.");
  } else if (groups.length === 0) {
    form = h("p", { class: "small" }, "Add a group above, for example \"Kids\", and put devices in it first.");
  } else {
    form = scheduleForm(groups, draw);
  }

  return h("section", { class: "card" },
    h("h3", {}, "Schedules"),
    h("p", { class: "small muted" }, "Block every device in a group at set times, like bedtime on school nights. Lanlord does this itself, so it only happens while Lanlord is running."),
    body,
    form);
}

function scheduleRow(s, draw, canBlock) {
  const days = s.days.length === 7 ? "Every day" : s.days.map((d) => dayNames[d]).join(", ");
  const overnight = s.end <= s.start;
  let when;
  if (!s.enabled) when = h("span", { class: "muted" }, "Off");
  else if (s.active_until) when = h("span", { class: "status bad" }, "Blocking now until " + clock(s.active_until));
  else if (s.next) when = h("span", { class: "muted" }, "Next: " + dayTime(s.next));

  const toggle = h("input", { type: "checkbox", checked: s.enabled, disabled: !canBlock, "aria-label": "Schedule on" });
  toggle.addEventListener("change", async () => {
    try {
      draw(await api("PUT", "/schedules/" + s.id, { ...s, enabled: toggle.checked }));
    } catch (err) {
      toast(err.message, "bad");
      toggle.checked = !toggle.checked;
    }
  });
  const del = h("button", { class: "btn small ghost", type: "button", disabled: !canBlock }, "Delete");
  del.addEventListener("click", async () => {
    if (!(await confirmDialog("Delete this schedule?", "Devices it blocked right now stay blocked until the window ends, or until you unblock them.", "Delete"))) return;
    try {
      draw(await api("DELETE", "/schedules/" + s.id));
    } catch (err) {
      toast(err.message, "bad");
    }
  });
  return h("li", {},
    h("label", { class: "switch" }, toggle),
    h("div", { class: "grow" },
      h("strong", {}, s.group), " ", h("span", { class: "muted" }, s.start + " to " + s.end + (overnight ? " (next day)" : "")),
      h("div", { class: "sub" }, days, " · ", when)),
    del);
}

function scheduleForm(groups, draw) {
  const group = h("select", { "aria-label": "Group" }, groups.map((g) => h("option", { value: g }, g)));
  const start = h("input", { type: "time", value: "22:00", required: true, "aria-label": "Start" });
  const end = h("input", { type: "time", value: "07:00", required: true, "aria-label": "End" });
  const picked = new Set(presets[0][1]);
  const chips = h("div", { class: "day-chips" });
  const drawChips = () => chips.replaceChildren(...dayNames.map((name, i) =>
    h("button", {
      type: "button", class: "day-chip" + (picked.has(i) ? " on" : ""), "aria-pressed": String(picked.has(i)),
      onclick: () => { picked.has(i) ? picked.delete(i) : picked.add(i); drawChips(); },
    }, name)));
  drawChips();
  const quick = h("div", { class: "row gap wrap" }, presets.map(([label, days]) =>
    h("button", { type: "button", class: "btn small ghost", onclick: () => { picked.clear(); days.forEach((d) => picked.add(d)); drawChips(); } }, label)));

  return h("form", {
    class: "schedule-form",
    onsubmit: async (ev) => {
      ev.preventDefault();
      try {
        draw(await api("POST", "/schedules", { group: group.value, days: [...picked], start: start.value, end: end.value, enabled: true }));
        toast("Schedule added", "ok");
      } catch (err) {
        toast(err.message, "bad");
      }
    },
  },
  h("h4", {}, "New schedule"),
  h("div", { class: "row gap wrap" },
    h("label", {}, "Block group", group),
    h("label", {}, "From", start),
    h("label", {}, "Until", end)),
  h("p", { class: "muted small" }, "Starting on"),
  chips, quick,
  h("p", { class: "hint" }, "A window that ends earlier than it starts, like 22:00 to 07:00, runs into the next morning. Unblocking a device by hand during a window lets it back on until the next window."),
  h("button", { class: "btn primary", type: "submit" }, "Add schedule"));
}

function clock(iso) {
  return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

function dayTime(iso) {
  return new Date(iso).toLocaleString([], { weekday: "short", hour: "2-digit", minute: "2-digit" });
}
