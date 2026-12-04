// The state the menus and the citation picker follow. Connection entries in menus appear only when their
// plugin is on and ready (plugin.menu answers that); this module keeps the places they go and whether the
// Zotero plugin is on, so the citation words can follow it without loading the interface.

export type Place = "note" | "sermon" | "highlight" | "book" | "work";
export const PLACES: Place[] = ["note", "sermon", "highlight", "book", "work"];

export interface PluginEntry { plugin: string; plugin_name: string; id: string; label: string; action?: "sync" }

export interface ConnState {
  menus: Record<Place, PluginEntry[]>;
}

export function emptyState(): ConnState {
  return { menus: { note: [], sermon: [], highlight: [], book: [], work: [] } };
}

// The words of the citation picker follow what is usable.
export function citeSearchHint(zoteroUsable: boolean): string {
  return zoteroUsable ? "Search your books, Bibles and Zotero" : "Search your books and Bibles";
}
export function citationHint(zoteroUsable: boolean): string {
  return zoteroUsable ? "A source from your library, a Bible or Zotero" : "A source from your library or a Bible";
}

// Whether Zotero can be used now (its plugin is on), kept here so plain-words modules can follow it.
let zoteroNow = false;
export function setZoteroUsable(on: boolean): void { zoteroNow = on; }
export function zoteroUsable(): boolean { return zoteroNow; }
