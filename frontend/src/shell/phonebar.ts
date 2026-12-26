// The phone's own navigation (at 700 px wide or less, where style.css hides both rails): a bar with five places a thumb
// can hit, and a More sheet for what is needed less often. The Reader's tools are in the sheet only while reading.

import { h } from "../dom";
import { icon } from "../icons";
import { closePopover, togglePopover } from "../popover";
import type { PlaceId } from "../shellwords";
import { syncNow } from "../syncstate";
import { indicator } from "../syncwords";
import { onRailTools } from "./railtools";
import type { RailTool } from "./railtools";

export interface PhoneHooks {
  go(place: PlaceId): void;
  settings(page?: string): void;
  studyTools(): void;
  help(): HTMLElement;
}

const TABS: [PlaceId, string, string][] = [
  ["reader", "reader", "Reader"], ["search", "search", "Search"], ["library", "library", "Library"], ["work", "work", "Documents"],
];

export function phoneBar(hooks: PhoneHooks) {
  let place: PlaceId = "reader";
  let tools: RailTool[] = [];
  onRailTools((list) => { tools = list; });

  const tab = (ic: string, label: string, run: () => void, attrs: Record<string, unknown> = {}) =>
    h("button", { type: "button", class: "phone-tab", onclick: run, ...attrs }, icon(ic), h("span", {}, label));
  const tabs = new Map(TABS.map(([p, ic, label]) => [p, tab(ic, label, () => { closePopover(); hooks.go(p); })]));
  const more = tab("menu", "More", () => togglePopover(more, sheet, { label: "More", menu: true, className: "phone-more" }),
    { "aria-haspopup": "menu", "aria-expanded": "false" });

  const row = (ic: Node, label: string, run: () => void) =>
    h("button", { type: "button", class: "phone-row", onclick: () => { closePopover(); run(); } }, ic, h("span", {}, label));
  const caption = (t: string) => h("div", { class: "menu-cap", role: "presentation" }, t);

  function sheet(): HTMLElement {
    const reading = place === "reader" || place === "study";
    // Grid presets arrange panes side by side, which a phone has no room for.
    const mine = reading ? tools.filter((t) => t.id !== "grid") : [];
    const sync = indicator(syncNow.status);
    return h("div", { class: "menu-list" },
      mine.length ? caption("This page") : null,
      mine.map((t) => row(t.icon ? icon(t.id === "more" ? "report" : t.icon) : h("span", { class: "rail-aa", "aria-hidden": "true" }, t.glyph ?? ""),
        t.id === "more" ? "About this passage…" : t.label, () => t.run(more, () => {}))),
      mine.length ? caption("Glossa") : null,
      row(icon("panel"), "Study tools", hooks.studyTools),
      place === "study" ? null : row(icon("study"), "Study with several panes", () => hooks.go("study")),
      sync ? row(icon("sync"), sync.label, () => hooks.settings("sync")) : null,
      row(icon("sliders"), "Settings", () => hooks.settings()),
      row(icon("help"), "Help", () => void togglePopover(more, hooks.help, { label: "Help" })));
  }

  return {
    el: h("nav", { class: "phone-bar", "aria-label": "Places" }, [...tabs.values()], more),
    setContext(p: PlaceId) {
      place = p;
      const on = p === "study" ? "reader" : p; // Study is a way of reading, so the Reader tab stays lit
      for (const [id, el] of tabs) {
        if (id === on) el.setAttribute("aria-current", "page");
        else el.removeAttribute("aria-current");
      }
    },
  };
}
