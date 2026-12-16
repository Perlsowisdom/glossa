// The pieces of a collapsible filter sidebar shared by Library and Notes: a header with Clear and
// close, and one folding group of checkbox rows with counts and "Show all N" for long lists.
// The caller owns the state and redraws the sidebar when it changes.

import { button, h } from "./dom";
import { LONG_FACET } from "./librarywords";

export interface SideOption {
  value: string;
  label: string;
  count?: number; // left out when the number is not known
}

export interface SideGroup {
  id: string;
  label: string;
  idPrefix: string; // makes the group's body id unique on the page
  options: SideOption[];
  chosen: ReadonlySet<string>;
  folded: Set<string>; // groups folded away, by id
  expanded: Set<string>; // long groups shown in full, by id
  onToggle: (value: string, on: boolean) => void;
  redraw: () => void;
}

// visibleSideOptions trims a long group to its first LONG_FACET rows; a chosen row past the cut stays listed.
export function visibleSideOptions(opts: SideOption[], chosen: ReadonlySet<string>, expanded: boolean, limit = LONG_FACET): SideOption[] {
  if (expanded || opts.length <= limit) return opts;
  return opts.filter((o, i) => i < limit || chosen.has(o.value));
}

// sideGroup is one folding group, or null when it has no rows to offer.
export function sideGroup(g: SideGroup): HTMLElement | null {
  if (g.options.length === 0) return null;
  const open = !g.folded.has(g.id);
  const expanded = g.expanded.has(g.id);
  const list = visibleSideOptions(g.options, g.chosen, expanded);
  const toggleMore = () => { if (expanded) g.expanded.delete(g.id); else g.expanded.add(g.id); g.redraw(); };
  const bodyId = `${g.idPrefix}-facet-${g.id}`;
  const body = h("div", { class: "facet-body", id: bodyId, hidden: !open },
    h("ul", { class: "facet-list" }, list.map((o) => {
      const input = h("input", { type: "checkbox", checked: g.chosen.has(o.value), "data-key": `${g.id}:${o.value}` });
      input.addEventListener("change", () => g.onToggle(o.value, input.checked));
      return h("li", { class: o.count === 0 && !g.chosen.has(o.value) ? "facet-row zero" : "facet-row" },
        h("label", {}, input, h("span", { class: "facet-name" }, o.label), o.count === undefined ? null : h("span", { class: "facet-count" }, String(o.count))));
    })),
    expanded || g.options.length > LONG_FACET ? button(expanded ? "Show fewer" : `Show all ${g.options.length}`, toggleMore, { class: "link small", "data-key": `more:${g.id}` }) : null);
  const head = h("button", { type: "button", class: "facet-head", "aria-expanded": String(open), "aria-controls": bodyId, "data-key": `head:${g.id}` },
    h("span", { class: "facet-caret", "aria-hidden": "true" }, open ? "▾" : "▸"), g.label,
    g.chosen.size ? h("span", { class: "facet-chosen" }, ` · ${g.chosen.size} chosen`) : null);
  head.addEventListener("click", () => { if (g.folded.has(g.id)) g.folded.delete(g.id); else g.folded.add(g.id); g.redraw(); });
  return h("section", { class: "facet-group", "aria-label": g.label }, head, body);
}

// sideHead is the sidebar's title row: Clear all (when something is chosen) and a close button.
export function sideHead(title: string, active: boolean, clearAll: () => void, close: () => void): HTMLElement {
  return h("div", { class: "row between side-head" }, h("h3", { class: "side-title" }, title),
    h("span", { class: "row" },
      active ? button("Clear all", clearAll, { class: "link small", "data-key": "clear" }) : null,
      button("×", close, { class: "icon", "aria-label": "Close the filter", "data-key": "close" })));
}

// keepFocus returns a function that puts focus back on the same control (by data-key) after a redraw.
export function keepFocus(side: HTMLElement): () => void {
  const focused = document.activeElement as HTMLElement | null;
  const keep = focused && side.contains(focused) ? focused.dataset.key : undefined;
  return () => { if (keep) side.querySelector<HTMLElement>(`[data-key="${CSS.escape(keep)}"]`)?.focus(); };
}
