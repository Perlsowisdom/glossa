// The local API's window (ADR 0019): when another app on this computer asks to connect, Glossa asks the person
// here, and the app gets nothing until they press Allow. Also shows a place an app asked to open.

import { onEvent, run } from "./api";
import { button, h } from "./dom";
import { closePopover } from "./popover";
import { AskInfo, levelWords, parseAsk, parseOpen } from "./localapiwords";

const open = new Map<string, HTMLDialogElement>();

// startLocalApi listens for questions from apps and for places to open. Both events come only when the person
// turned the switch on in Settings (Advanced, Other apps). go.address shows an app address, go.search a search.
export function startLocalApi(go: { address: (a: string) => void; search: (q: string) => void }) {
  onEvent("localapi:ask", (d) => {
    const a = parseAsk(d);
    if (a) askAbout(a);
  });
  onEvent("localapi:ask-done", (d) => {
    const id = (d as { id?: string } | null)?.id;
    if (id) closeAsk(id);
  });
  onEvent("localapi:open", (d) => {
    const t = parseOpen(d);
    if (t?.address) go.address(t.address);
    else if (t?.search) go.search(t.search);
  });
  // Questions that came before this window was ready are still waiting.
  void run<AskInfo[]>("localapi.pending").then((l) => l.forEach((x) => { const a = parseAsk(x); if (a) askAbout(a); })).catch(() => undefined);
}

function closeAsk(id: string) {
  const dlg = open.get(id);
  if (!dlg) return;
  open.delete(id);
  dlg.close();
  dlg.remove();
}

// askAbout shows the window for one app. Deny has the focus: nothing is allowed by pressing Enter.
function askAbout(a: AskInfo) {
  if (open.has(a.id)) return;
  const answer = async (allow: boolean) => {
    closeAsk(a.id);
    await run("localapi.answer", { id: a.id, allow }).catch(() => undefined);
  };
  const deny = button("Deny", () => void answer(false));
  const allow = button("Allow", () => void answer(true), { class: "primary" });
  const tid = "localapi-ask-" + a.id;
  const dlg = h("dialog", { class: "confirm localapi-dialog", "data-ask": a.id, "aria-labelledby": tid },
    h("h2", { id: tid }, `${a.name} wants to:`),
    h("ul", { class: "localapi-wants" }, levelWords(a.levels).map((w) => h("li", {}, w))),
    h("p", {}, "Allow? You can remove it later in Settings, under Other apps."),
    h("div", { class: "row confirm-actions" }, deny, allow));
  dlg.addEventListener("cancel", (e) => {
    e.preventDefault();
    void answer(false);
  });
  open.set(a.id, dlg);
  document.body.append(dlg);
  closePopover();
  dlg.showModal();
  deny.focus();
}
