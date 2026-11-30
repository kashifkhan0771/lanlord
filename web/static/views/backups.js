import { api } from "../api.js";
import { h, toast, confirmDialog, canUse, dateTime } from "../dom.js";

const capLabel = {
  mac_filter: "MAC filter",
  site_filter: "Site filter",
  dns: "Category blocker (DNS)",
  block_device: "Blocked devices",
};

export async function backupsView(status, refresh) {
  if (status.state === "guest" || status.state === "generic") {
    return h("div", { class: "page" }, h("h1", {}, "Backups"),
      h("section", { class: "card" },
        h("p", {}, "Backups and rollback change router settings, so they need the admin password."),
        status.state === "guest" && h("a", { class: "btn primary", href: "#/unlock" }, "Unlock")));
  }
  const [snaps, backups] = await Promise.all([api("GET", "/snapshots"), api("GET", "/backups")]);
  return h("div", { class: "page" },
    h("div", {}, h("h1", {}, "Backups"),
      h("p", { class: "muted" }, "Lanlord saves a snapshot before every change it makes. Roll back any of them, or keep a full copy of the router's settings.")),
    routerBackups(status, backups, refresh),
    snapshotTimeline(snaps, refresh));
}

function routerBackups(status, backups, refresh) {
  if (!canUse(status, "config_backup")) {
    return h("section", { class: "card" },
      h("h3", {}, "Router config backup"),
      h("p", { class: "muted" }, "Your router does not let Lanlord export its full config. Snapshots below still cover every change Lanlord makes."));
  }
  const note = h("input", { placeholder: "Note, e.g. before ISP visit", maxlength: 200, class: "grow" });
  const form = h("form", {
    class: "row gap",
    onsubmit: async (ev) => {
      ev.preventDefault();
      try {
        await api("POST", "/backups", { note: note.value });
        toast("Backup saved", "ok");
        refresh();
      } catch (err) {
        toast(err.message, "bad");
      }
    },
  }, note, h("button", { class: "btn primary" }, "Back up now"));

  return h("section", { class: "card" },
    h("h3", {}, "Router config backup"),
    h("p", { class: "small muted" }, "A full copy of the router's own settings file, kept on this computer. Many routers encrypt it, so Lanlord stores it but cannot show what is inside."),
    form,
    backups.length === 0
      ? h("p", { class: "muted small top" }, "No backups yet.")
      : h("table", { class: "plain top" },
        h("thead", {}, h("tr", {}, h("th", {}, "Saved"), h("th", {}, "Firmware"), h("th", {}, "Size"), h("th", {}, "Note"), h("th", {}, ""))),
        h("tbody", {}, backups.map((b) => h("tr", {},
          h("td", {}, dateTime(b.created_at)),
          h("td", { class: "mono" }, b.firmware || "-"),
          h("td", {}, (b.size / 1024).toFixed(1) + " KB"),
          h("td", { class: "muted small" }, b.note),
          h("td", { class: "right nowrap" },
            h("a", { class: "btn small ghost", href: `/api/v1/backups/${b.id}/download`, download: b.file }, "Download"),
            h("button", { class: "btn small", onclick: () => restore(b, refresh) }, "Restore")))))));
}

async function restore(b, refresh) {
  const ok = await confirmDialog("Restore this backup?",
    "Every router setting goes back to how it was on " + dateTime(b.created_at) + ". The router may restart and drop the connection for a minute. " +
    "Lanlord saves a backup of the current settings first, so you can undo this.", "Restore");
  if (!ok) return;
  try {
    await api("POST", `/backups/${b.id}/restore`, { confirm: true });
    toast("Backup restored", "ok");
  } catch (err) {
    toast(err.message, "bad");
  }
  refresh();
}

function snapshotTimeline(snaps, refresh) {
  const save = h("button", {
    class: "btn",
    onclick: async () => {
      try {
        const r = await api("POST", "/snapshots");
        toast("Saved " + r.saved + " snapshots", "ok");
        refresh();
      } catch (err) {
        toast(err.message, "bad");
      }
    },
  }, "Save snapshot now");

  return h("section", { class: "card" },
    h("div", { class: "row between" },
      h("div", {}, h("h3", {}, "Snapshots"),
        h("p", { class: "small muted" }, "Rolling back saves the current state first, so a rollback can be undone too.")),
      save),
    snaps.length === 0
      ? h("p", { class: "muted small" }, "No snapshots yet. Lanlord makes one before each change.")
      : h("ul", { class: "timeline" }, snaps.map((s) => snapshotRow(s, refresh))));
}

function snapshotRow(s, refresh) {
  const details = h("div", { class: "diff", hidden: true });
  const view = h("button", { class: "btn small ghost" }, "View changes");
  view.addEventListener("click", async () => {
    if (!details.hidden) {
      details.hidden = true;
      return;
    }
    details.hidden = false;
    details.replaceChildren(h("p", { class: "muted small" }, "Comparing with the router..."));
    try {
      const d = await api("GET", `/snapshots/${s.id}/diff`);
      if (!d.restore.length && !d.remove.length) {
        details.replaceChildren(h("p", { class: "small" }, "The router already matches this snapshot."));
        return;
      }
      details.replaceChildren(
        h("p", { class: "small" }, "Rolling back will:"),
        h("ul", {},
          d.restore.map((l) => h("li", { class: "add mono" }, "+ " + l)),
          d.remove.map((l) => h("li", { class: "del mono" }, "- " + l))));
    } catch (err) {
      details.replaceChildren(h("p", { class: "small bad-text" }, err.message));
    }
  });
  const roll = h("button", {
    class: "btn small",
    onclick: async () => {
      const ok = await confirmDialog("Roll back?",
        "The " + (capLabel[s.cap] || s.cap) + " setting goes back to how it was on " + dateTime(s.created_at) + ".", "Roll back");
      if (!ok) return;
      try {
        await api("POST", `/snapshots/${s.id}/rollback`);
        toast("Rolled back", "ok");
        refresh();
      } catch (err) {
        toast(err.message, "bad");
      }
    },
  }, "Roll back");

  return h("li", {},
    h("div", { class: "row between wrap" },
      h("div", {},
        h("strong", {}, capLabel[s.cap] || s.cap),
        h("span", { class: "muted small" }, " · " + s.reason),
        h("div", { class: "small muted" }, dateTime(s.created_at) + " · #" + s.id)),
      h("div", { class: "row gap" }, view, roll)),
    details);
}
