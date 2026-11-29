// What is usable, as one pure rule (T46 part 1). Connection entries in menus appear only when their
// connection is usable:
//   Any: turned on and paired.   Obsidian: turned on, with a vault and no problem.
//   Readwise, Zotero: turned on, with a key where one is needed.
// A plugin's entry is usable when the plugin is on and its ready() says yes (the app host answers that).

import { ConnectionInfo } from "./connectwords";

export type Place = "note" | "sermon" | "highlight" | "book" | "work";
export const PLACES: Place[] = ["note", "sermon", "highlight", "book", "work"];

export interface PluginEntry { plugin: string; plugin_name: string; id: string; label: string; action?: "sync" }

export interface ConnState {
  conns: ConnectionInfo[];
  anyPaired: boolean;
  obsidian: { vault: boolean; problem: boolean };
  menus: Record<Place, PluginEntry[]>;
}

export function emptyState(): ConnState {
  return { conns: [], anyPaired: false, obsidian: { vault: false, problem: false }, menus: { note: [], sermon: [], highlight: [], book: [], work: [] } };
}

export function isUsable(id: string, s: ConnState): boolean {
  const c = s.conns.find((x) => x.id === id);
  if (!c?.enabled) return false;
  switch (id) {
    case "any": return s.anyPaired;
    case "obsidian": return s.obsidian.vault && !s.obsidian.problem;
    default: return !c.key?.required || c.key_set;
  }
}

// The words of the citation picker follow what is usable.
export function citeSearchHint(zoteroUsable: boolean): string {
  return zoteroUsable ? "Search your books, Bibles and Zotero" : "Search your books and Bibles";
}
export function citationHint(zoteroUsable: boolean): string {
  return zoteroUsable ? "A source from your library, a Bible or Zotero" : "A source from your library or a Bible";
}

// Whether Zotero can be used now, kept here so plain-words modules can follow it without loading the interface.
let zoteroNow = false;
export function setZoteroUsable(on: boolean): void { zoteroNow = on; }
export function zoteroUsable(): boolean { return zoteroNow; }
