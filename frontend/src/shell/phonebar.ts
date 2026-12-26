// The phone's own navigation (at 700 px wide or less, where style.css hides both rails): a bar with the Reader, the open
// tabs and a Menu. Tabs lists what is open, as a phone's browser does, since there is no room for tab strips; Menu holds
// the other places, the Reader's tools while reading, and what is needed less often.

import { h } from "../dom";
import type { TabKind } from "../document/grid";
import { tabList } from "../gridhook";
import { icon } from "../icons";
import { closePopover, togglePopover } from "../popover";
import type { PlaceId } from "../shellwords";
import { syncNow } from "../syncstate";
import { indicator } from "../syncwords";
import { onRailTools } from "./railtools";
import type { RailTool } from "./railtools";

export interface PhoneHooks {
  go(place: PlaceId): void;
  makeReader(): void; // the Reader holds the tabs, and is made when first needed
  settings(page?: string): void;
  studyTools(): void;
  help(): HTMLElement;
}

const PLACES: [PlaceId, string][] = [["search", "Search"], ["library", "Library"], ["work", "Documents"]];
const TAB_ICONS: Record<TabKind, string> = {
  bible: "reader", commentary: "quote", book: "library", note: "notes", sermon: "sermon", list: "list", library: "covers", work: "work", new: "plus",
};

export function phoneBar(hooks: PhoneHooks) {
  let place: PlaceId = "reader";
  let tools: RailTool[] = [];
  onRailTools((list) => { tools = list; });
  const reading = () => place === "reader" || place === "study";

  const item = (ic: Node, label: string, run: () => void, attrs: Record<string, unknown> = {}) =>
    h("button", { type: "button", class: "phone-tab", onclick: run, ...attrs }, ic, h("span", {}, label));
  const popup = { "aria-haspopup": "dialog", "aria-expanded": "false" };
  const reader = item(icon("reader"), "Reader", () => { closePopover(); hooks.go("reader"); });
  const count = h("span", { class: "tab-count", "aria-hidden": "true" });
  const tabs = item(count, "Tabs", () => { hooks.makeReader(); togglePopover(tabs, tabSheet, { label: "Open tabs", className: "phone-sheet" }); }, popup);
  const menu = item(icon("menu"), "Menu", () => togglePopover(menu, menuSheet, { label: "Menu", className: "phone-sheet" }), popup);

  const row = (ic: Node, label: string, run: () => void) =>
    h("button", { type: "button", class: "phone-row", onclick: () => { closePopover(); run(); } }, ic, h("span", {}, label));
  const caption = (t: string) => h("div", { class: "menu-cap" }, t);

  function paintCount() {
    const n = tabList()?.tabs().length ?? 0;
    count.textContent = n ? String(n) : "";
    tabs.setAttribute("aria-label", n ? `Tabs, ${n} open` : "Tabs");
  }
  document.addEventListener("glossa:pane-changed", paintCount);

  function tabSheet(): HTMLElement {
    const list = h("div", { class: "menu-list" });
    const draw = () => {
      const t = tabList();
      if (!t) return;
      const open = t.tabs();
      list.replaceChildren(
        caption("Open tabs"),
        ...open.map((x) => {
          const go = row(icon(TAB_ICONS[x.kind]), x.label, () => { t.select(x.id); hooks.go("reader"); });
          if (x.current) go.setAttribute("aria-current", "true");
          return h("div", { class: "phone-tab-row" }, go,
            h("button", { type: "button", class: "icon-btn phone-tab-close", "aria-label": `Close ${x.label}`, onclick: () => { t.close(x.id); draw(); } }, icon("close")));
        }),
        open.length ? h("div", { class: "menu-sep", role: "separator" }) : h("p", { class: "hint" }, "Nothing is open."),
        row(icon("plus"), "New tab", () => { t.add(); hooks.go("reader"); }),
        ...(t.canReopen() ? [row(icon("undo"), "Reopen closed tab", () => { t.reopen(); hooks.go("reader"); })] : []));
    };
    draw();
    return list;
  }

  function menuSheet(): HTMLElement {
    // Grid presets arrange panes side by side, which a phone has no room for.
    const mine = reading() ? tools.filter((t) => t.id !== "grid") : [];
    const sync = indicator(syncNow.status);
    return h("div", { class: "menu-list" },
      h("div", { class: "phone-places" }, PLACES.map(([p, label]) =>
        item(icon(p), label, () => { closePopover(); hooks.go(p); }, p === place ? { "aria-current": "page" } : {}))),
      mine.length ? caption("This page") : null,
      mine.map((t) => row(t.icon ? icon(t.id === "more" ? "report" : t.icon) : h("span", { class: "rail-aa", "aria-hidden": "true" }, t.glyph ?? ""),
        t.id === "more" ? "About this passage…" : t.label, () => t.run(menu, () => {}))),
      mine.length ? caption("Glossa") : null,
      row(icon("panel"), "Study tools", hooks.studyTools),
      sync ? row(icon("sync"), sync.label, () => hooks.settings("sync")) : null,
      row(icon("sliders"), "Settings", () => hooks.settings()),
      row(icon("help"), "Help", () => void togglePopover(menu, hooks.help, { label: "Help" })));
  }

  return {
    el: h("nav", { class: "phone-bar", "aria-label": "Places" }, reader, tabs, menu),
    setContext(p: PlaceId) {
      place = p;
      for (const [el, on] of [[reader, reading()], [menu, !reading()]] as [HTMLElement, boolean][]) {
        if (on) el.setAttribute("aria-current", "page");
        else el.removeAttribute("aria-current");
      }
    },
  };
}
