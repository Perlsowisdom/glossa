// What a pane's + menu offers, and what the New tab page lists: one list, so the two cannot drift apart.
// Pure data, no DOM (newtabwords.test.ts); studygrid.ts draws the menu from it and newtab.ts draws the page.

import type { TabSpec } from "./grid";

export interface NewTabItem {
  id: string;
  label: string;
  icon: string; // a name in icons.ts
  spec: TabSpec; // the tab this item opens (the menu adds it as a tab, the page turns its own tab into it)
}

export interface NewTabGroup {
  head: string; // a heading for the page; the menu is one list and shows none
  items: NewTabItem[];
}

export const NEW_TAB_GROUPS: NewTabGroup[] = [
  {
    head: "Open",
    items: [
      { id: "bible", label: "Bible", icon: "reader", spec: { kind: "bible" } },
      { id: "book", label: "Book from your library…", icon: "library", spec: { kind: "book" } },
      { id: "library", label: "Library browser", icon: "covers", spec: { kind: "library" } },
      { id: "work", label: "Documents browser", icon: "work", spec: { kind: "work" } },
      { id: "note", label: "New note", icon: "notes", spec: { kind: "note" } },
    ],
  },
];

// newTabItems is every item in order, groups flattened.
export function newTabItems(): NewTabItem[] {
  return NEW_TAB_GROUPS.flatMap((g) => g.items);
}

// stepLink gives the index of the link an arrow key moves to from index i among n links: Down and Right go on, Up and Left go
// back, Home and End go to the ends, and it stops at the ends. null means the key is not one that moves.
export function stepLink(key: string, i: number, n: number): number | null {
  if (n <= 0) return null;
  switch (key) {
    case "ArrowDown": case "ArrowRight": return Math.min(n - 1, i + 1);
    case "ArrowUp": case "ArrowLeft": return Math.max(0, i - 1);
    case "Home": return 0;
    case "End": return n - 1;
    default: return null;
  }
}
