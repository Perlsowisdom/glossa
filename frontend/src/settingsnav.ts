// The logic behind the Settings page list: which group a page is in, and which groups are open given what this
// device remembered and the page being shown. Pure, so it is tested without the interface.

export interface NavGroup { id: string; label: string; pages: string[]; startsOpen: boolean }

// The pages Glossa itself provides, in five groups. Each installed plugin's own page (plugin-<id>) joins "plugins".
export const NAV_GROUPS: NavGroup[] = [
  { id: "look", label: "Look and reading", pages: ["appearance", "writing", "sidebar"], startsOpen: true },
  { id: "books", label: "Books", pages: ["search", "online", "freebooks", "citations"], startsOpen: true },
  { id: "data", label: "Your data", pages: ["data", "storage", "sync", "privacy", "model"], startsOpen: true },
  { id: "plugins", label: "Plugins", pages: ["plugins", "plugins-browse"], startsOpen: false },
  { id: "advanced", label: "Advanced", pages: ["apps", "updates", "commands", "about"], startsOpen: true },
];

export const FOLD_KEY = "settings.groups";
export type FoldState = Record<string, boolean>;

// groupOf: the group a page is in (a plugin's own page is under Plugins), or undefined for an unknown page.
export function groupOf(page: string, groups: NavGroup[] = NAV_GROUPS): string | undefined {
  if (page.startsWith("plugin-")) return "plugins";
  return groups.find((g) => g.pages.includes(page))?.id;
}

// isOpen: the remembered state of a group, or its starting state; the group that holds the shown page is always open.
export function isOpen(g: NavGroup, stored: FoldState, shown: string): boolean {
  return g.id === groupOf(shown) || (typeof stored[g.id] === "boolean" ? stored[g.id] : g.startsOpen);
}

// normalizeFold keeps only true/false values for known groups from whatever was stored.
export function normalizeFold(raw: unknown, groups: NavGroup[] = NAV_GROUPS): FoldState {
  const out: FoldState = {};
  if (raw && typeof raw === "object") for (const g of groups) if (typeof (raw as FoldState)[g.id] === "boolean") out[g.id] = (raw as FoldState)[g.id];
  return out;
}

// toggled: the state to remember after a click on a group's heading.
export function toggled(g: NavGroup, stored: FoldState, shown: string): FoldState {
  return { ...stored, [g.id]: !isOpen(g, stored, shown) };
}

// opened: the state to remember once a page opens, so its group stays open after the person moves on.
export function opened(stored: FoldState, page: string, groups: NavGroup[] = NAV_GROUPS): FoldState {
  const id = groupOf(page, groups);
  const g = groups.find((x) => x.id === id);
  return g && !isOpen(g, stored, "") ? { ...stored, [g.id]: true } : stored;
}
