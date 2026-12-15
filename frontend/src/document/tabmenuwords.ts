// The items of the right-click menus that are not about selected text: on a tab in the tab strip, and on a pane's page when
// nothing is selected. Pure, so the lists are tested without a page (document/tabmenuwords.test.ts); studygrid.ts draws them
// and runs each id.

export interface CtxItem {
  id: string;
  label: string;
  keys?: string;
  disabled?: boolean;
  danger?: boolean;
}

export interface TabMenuState {
  tabs: number; // tabs in the pane
  canReopen: boolean; // a closed tab can be brought back (closedtabs.ts)
  canMove: boolean; // there is another pane to move to
  duplicate?: string; // why the tab cannot be duplicated (duplicatetab.ts), "" when it can
}

// tabMenuItems is the menu on a tab in the strip.
export function tabMenuItems(s: TabMenuState): CtxItem[] {
  return [
    { id: "duplicate", label: "Duplicate tab", keys: "Ctrl+Shift+D", disabled: !!s.duplicate },
    { id: "close", label: "Close", keys: "Delete" },
    { id: "close-others", label: "Close others", disabled: s.tabs < 2 },
    { id: "reopen", label: "Reopen closed tab", keys: "Ctrl+Shift+T", disabled: !s.canReopen },
    { id: "move-side", label: "Move to the other side", disabled: !s.canMove },
  ];
}

// paneMenuItems is the menu on a pane's page where no text is selected (a selection gets the text menu, contextmenu.ts).
export function paneMenuItems(duplicate = ""): CtxItem[] {
  return [
    { id: "new-tab", label: "Open in new tab", keys: "Ctrl+T" },
    { id: "duplicate", label: "Duplicate tab", keys: "Ctrl+Shift+D", disabled: !!duplicate },
    { id: "close", label: "Close tab", keys: "Ctrl+W" },
  ];
}

// otherSide picks the pane a tab moves to from the pane it is in: the next one in reading order, wrapping round. With one pane
// there is no other side and it gives back null.
export function otherSide(paneIds: string[], from: string): string | null {
  if (paneIds.length < 2) return null;
  const i = paneIds.indexOf(from);
  return paneIds[(i + 1) % paneIds.length] ?? null;
}

// editable says whether a right-click landed where the browser's own editing menu belongs (spelling, paste), which is left alone.
export function editable(el: Element | null): boolean {
  return !!el?.closest("input, textarea, select, [contenteditable=''], [contenteditable='true']");
}
