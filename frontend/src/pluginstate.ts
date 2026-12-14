// What the plugin screens share: the shapes the plugin commands return, and the last store list the person opened.
// The store is only asked when Browse is opened, so "an update is known" means "Browse showed one".

import type { Kind } from "./pluginlist";

export interface Field { id: string; type: "text" | "secret" | "select" | "checkbox" | "folder" | "loopback"; label: string; help?: string; scope?: string; options?: { value: string; label: string }[]; hidden?: boolean }
export interface CardField extends Field { value?: unknown; set: boolean }
export interface Card { id: string; name: string; fields: CardField[]; buttons: { id: string; label: string; action?: string }[]; status: { text: string; tone?: string }[]; problem?: string; allowed_books?: number }
export interface Info {
  id: string; name: string; version: string; author: string; licence: string; kind: Kind; description?: string;
  enabled: boolean; not_reviewed: boolean; built_in: boolean; permissions: string[]; status?: string; status_text?: string;
  card?: { fields?: Field[]; buttons?: unknown[] }; can_sync: boolean; commands?: { id: string; description: string; writes: boolean }[]; links: number; sync_words?: { button?: string; openLabel?: string };
}
export interface Included { id: string; name: string; version: string; description?: string }
export interface PluginList { installed: Info[]; included: Included[]; all_off: boolean }
export interface Check {
  manifest: { id: string; name: string; version: string; author: string; licence: string; kind: Kind; description?: string };
  problems: string[]; permissions: string[]; adds_commands?: string; dropped?: string[]; not_reviewed: boolean; installed: boolean; from_version?: string; more_permissions?: string[];
}
export interface StoreItem {
  id: string; name: string; kind: Kind; version: string; author: string; licence: string; description: string; permissions: string[];
  min_glossa: string; size: number; sha256: string; installed: boolean; installed_version?: string; update: boolean; more_permissions?: string[]; needs_newer_glossa: boolean;
}
export interface StoreList { items: StoreItem[]; skipped: { id?: string; reason: string }[] }
export interface StoreCheck extends Check { sha256: string }
export interface SyncInfo { id: string; name: string; usable: boolean; on_open: boolean; last?: string; last_at?: number; conflicts: number }

// The store's list as Browse last showed it. Nothing is fetched to fill it.
let seen: StoreItem[] = [];
export const rememberStore = (items: StoreItem[]): void => { seen = items; };
export const storeItem = (id: string): StoreItem | undefined => seen.find((i) => i.id === id);
// updateFor: the store's newer version of an installed plugin, when Browse has shown one this session.
export const updateFor = (id: string): StoreItem | undefined => { const i = storeItem(id); return i?.update && !i.needs_newer_glossa ? i : undefined; };
export const forgetUpdate = (id: string): void => { const i = storeItem(id); if (i) Object.assign(i, { installed: true, installed_version: i.version, update: false, more_permissions: undefined }); };

// The words a person typed in the Plugins page when nothing installed matched: the Find new plugins page starts with them.
let wanted = "";
export const askStoreFor = (words: string): void => { wanted = words.trim(); };
export const takeStoreWords = (): string => { const w = wanted; wanted = ""; return w; };
