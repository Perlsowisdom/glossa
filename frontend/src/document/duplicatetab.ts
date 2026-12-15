// Duplicate tab: a copy of a tab, next to it, with what the tab saves (the same fields closedtabs.ts keeps for Ctrl+Shift+T).
// Pure functions on the grid model (grid.ts); document/studygrid.ts runs them and exports the action for menus.

import { Grid, Tab, TabSpec, findPane, findTab, openTab } from "./grid";

// duplicateBlock says why a tab cannot be duplicated, or gives "" when it can. The New tab page is only a chooser: it has
// no document or place to copy.
export function duplicateBlock(tab: Tab | null | undefined): string {
  if (!tab) return "There is no tab to duplicate.";
  if (tab.kind === "new") return "A New tab page has nothing to copy. Press Ctrl+T for another.";
  return "";
}

// duplicateSpec is the tab's saved state without its id and without the place a book opens at once (a link's target), which is
// not part of the tab. The copy shares no object with the original.
export function duplicateSpec(tab: Tab): TabSpec {
  const { id: _id, locator: _l, anchor: _a, offset: _o, ...spec } = tab;
  return JSON.parse(JSON.stringify(spec)) as TabSpec;
}

// duplicateTab puts a copy of the tab right after it, in its pane, and makes the copy current. It gives back null when the tab
// is not there or cannot be duplicated (duplicateBlock).
export function duplicateTab(g: Grid, tabId: string): Grid | null {
  const f = findTab(g, tabId);
  if (!f || duplicateBlock(f.tab)) return null;
  const n = openTab(g, duplicateSpec(f.tab), f.pane.id);
  const pane = findPane(n, f.pane.id)!.pane;
  const copy = pane.tabs.pop()!;
  pane.tabs.splice(f.index + 1, 0, copy);
  return n;
}
