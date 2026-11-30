import { api } from "../api.js";
import { h, toast, canUse } from "../dom.js";

export async function siteFilterView(status, refresh) {
  const cap = status.profile?.caps?.site_filter;
  if (!canUse(status, "site_filter")) {
    return h("div", { class: "page" }, h("h1", {}, "Site filter"),
      h("section", { class: "card" },
        h("p", {}, "Your router does not have a website filter Lanlord can use."),
        cap?.note && h("p", { class: "muted" }, cap.note),
        h("p", {}, "You can still block whole categories with the ", h("a", { href: "#/category-blocker" }, "Category Blocker"),
          ", or set a filtering DNS on each device.")));
  }
  if (status.state === "guest") {
    return h("div", { class: "page" }, h("h1", {}, "Site filter"),
      h("section", { class: "card" },
        h("p", {}, "Reading and changing the site filter needs the admin password."),
        h("a", { class: "btn primary", href: "#/unlock" }, "Unlock")));
  }

  const view = await api("GET", "/sitefilter");
  const httpsAware = cap?.limits?.https_aware !== false;
  const full = view.max > 0 && view.used >= view.max;

  const input = h("input", { placeholder: "Website, e.g. tiktok.com", class: "grow", autocomplete: "off" });
  const addBtn = h("button", { class: "btn primary", disabled: full }, "Block site");
  const form = h("form", {
    class: "row gap",
    onsubmit: async (ev) => {
      ev.preventDefault();
      if (!input.value.trim()) return;
      addBtn.disabled = true;
      try {
        const v = await api("POST", "/sitefilter", { domain: input.value });
        const site = v.sites[v.sites.length - 1];
        const note = site && site.entries.length < 3 ? " (only " + site.entries.length + " of 3 entries fit)" : "";
        toast("Blocked " + (site?.domain || input.value) + note, "ok");
        refresh();
      } catch (err) {
        toast(err.code === "list_full" ? "The router's site list is full. Remove a site first." : err.message, "bad");
        addBtn.disabled = false;
      }
    },
  }, input, addBtn);

  const list = h("ul", { class: "entries" },
    view.sites.length === 0 && h("li", { class: "empty" }, "No sites blocked yet."),
    view.sites.map((s) => h("li", {},
      h("strong", {}, s.domain),
      h("span", { class: "muted small grow" }, s.entries.filter((e) => e !== s.domain).join(", ")),
      h("button", { class: "btn small ghost", "aria-label": "Unblock " + s.domain, onclick: () => remove(s.domain, refresh) }, "Unblock"),
    )));

  return h("div", { class: "page" },
    h("div", {}, h("h1", {}, "Site filter"),
      h("p", { class: "muted" }, "Block specific websites for every device, using your router's own filter.")),
    !httpsAware && h("div", { class: "banner warn" },
      "Your router only checks plain HTTP. Most sites use HTTPS, so they may still load. ",
      "For reliable blocking use the ", h("a", { href: "#/category-blocker" }, "Category Blocker"), "."),
    h("section", { class: "card" },
      form,
      h("p", { class: "hint" }, "Lanlord also blocks the www. and m. versions of a site when there is room."),
      h("div", { class: "row between top" },
        h("h4", {}, "Blocked sites"),
        view.max > 0 && h("span", { class: "muted small" }, view.used + " / " + view.max + " used")),
      list,
      full && h("p", { class: "hint" }, "The router's list is full.")),
  );
}

async function remove(domain, refresh) {
  try {
    await api("DELETE", "/sitefilter/" + encodeURIComponent(domain));
    toast("Unblocked " + domain, "ok");
  } catch (err) {
    toast(err.message, "bad");
  }
  refresh();
}
