// h builds a DOM element. Text always goes in as text nodes, never as HTML,
// because device names come from the network and cannot be trusted.
export function h(tag, attrs = {}, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else if (k === "value") el.value = v;
    else if (v === true) el.setAttribute(k, "");
    else el.setAttribute(k, v);
  }
  for (const c of children.flat(Infinity)) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

let toastTimer;

// toast shows a short message at the bottom of the screen.
export function toast(message, kind = "info") {
  let el = document.getElementById("toast");
  if (!el) {
    el = h("div", { id: "toast", role: "status" });
    document.body.append(el);
  }
  el.textContent = message;
  el.className = "toast show " + kind;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.remove("show"), 4000);
}

// confirmDialog asks a yes or no question in a modal and resolves to a boolean.
export function confirmDialog(title, message, okLabel = "Continue") {
  return new Promise((resolve) => {
    const dlg = h("dialog", { class: "dialog" },
      h("h3", {}, title),
      h("p", {}, message),
      h("div", { class: "actions" },
        h("button", { class: "btn", onclick: () => dlg.close("no") }, "Cancel"),
        h("button", { class: "btn danger", onclick: () => dlg.close("yes") }, okLabel),
      ),
    );
    dlg.addEventListener("close", () => {
      dlg.remove();
      resolve(dlg.returnValue === "yes");
    });
    document.body.append(dlg);
    dlg.showModal();
  });
}

// pill shows a capability status.
export function capPill(cap) {
  const status = cap?.status || "unsupported";
  const label = { supported: "Available", partial: "Partial", unsupported: "Not supported" }[status] || "Not supported";
  return h("span", { class: "pill " + status }, label);
}

export function canUse(status, id) {
  const s = status.profile?.caps?.[id]?.status;
  return s === "supported" || s === "partial";
}

export function timeShort(iso) {
  return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export function timeAgo(iso) {
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return Math.floor(s / 60) + " min ago";
  if (s < 86400) return Math.floor(s / 3600) + " h ago";
  return Math.floor(s / 86400) + " d ago";
}
