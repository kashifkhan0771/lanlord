import { api } from "../api.js";
import { h, toast } from "../dom.js";
import { icon } from "../icons.js";

// openReport builds the redacted router report and shows it before anything
// leaves this computer. Only the user's own click on GitHub sends it.
export async function openReport(button) {
  if (button) button.disabled = true;
  let rep;
  try {
    rep = await api("GET", "/report");
  } catch (err) {
    toast(err.message, "bad");
    return;
  } finally {
    if (button) button.disabled = false;
  }

  const copy = h("button", { class: "btn glass", type: "button" }, "Copy text");
  copy.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(rep.text);
      copy.textContent = "Copied";
    } catch {
      toast("Could not copy. Select the text and copy it by hand.", "bad");
    }
  });
  const dlg = h("dialog", { class: "dialog wide" },
    h("h3", {}, rep.kind === "works" ? "Works on my router" : "Send router details"),
    h("p", { class: "muted small" },
      "This is everything the report contains. Passwords, device MAC addresses and public IP addresses are masked. ",
      "Nothing is sent until you submit the issue on GitHub."),
    h("pre", { class: "report-text mono" }, rep.text),
    h("div", { class: "actions" },
      h("button", { class: "btn ghost", type: "button", onclick: () => dlg.close() }, "Cancel"),
      copy,
      h("a", { class: "btn primary", href: rep.issue_url, target: "_blank", rel: "noopener", onclick: () => dlg.close() },
        "Open GitHub issue", icon("arrow", 16))));
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
}
