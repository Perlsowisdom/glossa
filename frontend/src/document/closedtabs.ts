// The tabs closed lately, so Ctrl+Shift+T can bring the last one back to the pane it was closed from.
// Pure functions on the grid model (grid.ts); document/studygrid.ts keeps the list and draws the result.

import { Grid, TabSpec, findPane, openTab, panes } from "./grid";

// How many closed tabs are kept; the oldest is forgotten first.
export const MAX_CLOSED = 20;

export interface ClosedTab {
  spec: TabSpec;
  paneId: string; // the pane it was closed from
  index: number; // its place in that pane's tab strip
}

// closedBetween lists the tabs that were in before and are gone from after, oldest strip position first. A tab that only moved
// to another pane keeps its id and is not listed.
export function closedBetween(before: Grid, after: Grid): ClosedTab[] {
  const kept = new Set(panes(after).flatMap((p) => p.tabs.map((t) => t.id)));
  const out: ClosedTab[] = [];
  for (const p of panes(before)) {
    p.tabs.forEach((t, index) => {
      if (kept.has(t.id)) return;
      // Where a book or note opens "once" (a link's target) is not part of the tab and is not kept.
      const { id: _id, locator: _l, anchor: _a, offset: _o, ...spec } = t;
      out.push({ spec, paneId: p.id, index });
    });
  }
  return out;
}

// remember adds closed tabs to the list, keeping the last MAX_CLOSED.
export function remember(list: ClosedTab[], closed: ClosedTab[]): ClosedTab[] {
  return closed.length ? [...list, ...closed].slice(-MAX_CLOSED) : list;
}

// reopen brings back the last closed tab: in its old pane, at its old place, when that pane is still there, and otherwise in
// the selected pane. It gives back null when nothing was closed.
export function reopen(g: Grid, list: ClosedTab[]): { grid: Grid; list: ClosedTab[] } | null {
  const last = list[list.length - 1];
  if (!last) return null;
  const home = findPane(g, last.paneId) ? last.paneId : undefined;
  const grid = openTab(g, last.spec, home);
  const pane = home ? findPane(grid, home)?.pane : undefined;
  if (pane) {
    const tab = pane.tabs.pop()!;
    pane.tabs.splice(Math.min(last.index, pane.tabs.length), 0, tab);
  }
  return { grid, list: list.slice(0, -1) };
}
