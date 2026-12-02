// Connection entries in menus, shown only when usable (T46 part 1): one helper for the built-in connections
// (Any, Obsidian) and for the menu entries plugins declare. The state is loaded once and kept; a menu is built
// from it when it opens, and the owner of an open menu asks again and rebuilds it if the answer changed, so
// turning a connection on while a note is open shows its entry without reopening the note.

import { Message, afterCommand, onEvent, run } from "./api";
import { ConnState, PLACES, Place, PluginEntry, emptyState, isUsable, setZoteroUsable } from "./connectionstate";
import { ConnectionInfo } from "./connectwords";
import { sendToObsidian } from "./obsidianaction";
import { ObsidianStatus, menuLabel as obsidianLabel } from "./obsidianwords";
import { closePopover } from "./popover";
import { PluginCall, askPluginDialog, noticeQueue } from "./plugindialog";
import { announce, syncPlugin } from "./syncaction";

export type { Place, PluginEntry };
export type MenuLine = [string, () => void];

let state: ConnState = emptyState();
let loaded = false;
const listeners = new Set<() => void>();

export function usable(id: string): boolean { return isUsable(id, state); }

// onConnectionsChanged runs fn each time the state was loaded again and differs from before.
export function onConnectionsChanged(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

let inflight: Promise<void> | null = null;
let again = false;

// refreshConnections loads the state again. Callers at the same moment share one load; one asked for while a
// load is running starts another when it ends, so a change that happened meanwhile is never missed.
export function refreshConnections(): Promise<void> {
  listen();
  if (inflight) {
    again = true;
    return inflight;
  }
  inflight = load().finally(async () => {
    inflight = null;
    if (again) {
      again = false;
      await refreshConnections();
    }
  });
  return inflight;
}

async function load(): Promise<void> {
  const next = emptyState();
  try {
    next.conns = await run<ConnectionInfo[]>("connect.list");
    if (next.conns.find((c) => c.id === "obsidian")?.enabled) {
      const st = await run<ObsidianStatus>("obsidian.status", {}).catch(() => null);
      next.obsidian = { vault: !!st?.vault, problem: !!st?.problem };
    }
  } catch {
    /* with no list of connections nothing is offered */
  }
  await Promise.all(PLACES.map(async (p) => {
    next.menus[p] = await run<{ entries: PluginEntry[] }>("plugin.menu", { where: p }).then((r) => r.entries, () => []);
  }));
  const changed = !loaded || JSON.stringify(next) !== JSON.stringify(state);
  state = next;
  setZoteroUsable(isUsable("zotero", next));
  loaded = true;
  if (changed) listeners.forEach((l) => l());
}

// A connection or plugin was turned on or off, paired or changed: ask again. api.ts calls this after the
// commands that do that, and the app tells us when a plugin's own state changed.
export function connectionsMayHaveChanged(): void { void refreshConnections(); }
let listening = false;
function listen(): void {
  if (listening || typeof window === "undefined") return;
  listening = true;
  onEvent("plugin:changed", () => connectionsMayHaveChanged());
  afterCommand(() => connectionsMayHaveChanged());
  window.addEventListener("focus", () => { if (loaded) connectionsMayHaveChanged(); });
}

// Per item: whether it already has a file in Obsidian ("Update in ..." instead of "Send to ..."), and the label each
// plugin entry has for it (labels, keyed "plugin/entry", where a plugin's entry says something else once linked).
const linked = new Map<string, { obsidian: boolean; labels?: Record<string, string> }>();
const key = (kind: string, id: string) => `${kind}:${id}`;

async function loadLinks(kind: "note" | "sermon", id: string): Promise<void> {
  const l: { obsidian: boolean; labels: Record<string, string> } = { obsidian: false, labels: {} };
  try {
    if (usable("obsidian")) l.obsidian = !!(await run<ObsidianStatus>("obsidian.status", { kind, id })).item_path;
  } catch {
    /* an entry that cannot say is "Send to ..." */
  }
  try {
    const r = await run<{ entries: PluginEntry[] }>("plugin.menu", { where: kind, itemId: id });
    for (const e of r.entries) l.labels[e.plugin + "/" + e.id] = e.label;
  } catch {
    /* an entry that cannot say keeps its own label */
  }
  linked.set(key(kind, id), l);
}

// entryLabel is a plugin entry's label for the item the menu is for: its own, or what the plugin says once linked.
const entryLabel = (e: PluginEntry, l?: { labels?: Record<string, string> }): string => l?.labels?.[e.plugin + "/" + e.id] ?? e.label;

// runPluginHandler runs one of a plugin's handlers (a menu entry or a button): notices one at a time,
// questions as forms, an error as one sentence. It resolves to what the plugin returned.
export async function runPluginHandler(plugin: string, handler: "menu" | "button", arg: Record<string, unknown>, msg: Message): Promise<void> {
  try {
    let out = await run<PluginCall>("plugin.invoke", { id: plugin, handler, arg });
    for (;;) {
      noticeQueue(out.notices);
      if (out.done) break;
      const values = await askPluginDialog(out.dialog!.spec);
      out = await run<PluginCall>("plugin.reply", { call: out.call, dialog: out.dialog!.id, ...(values ? { values } : {}) });
    }
  } catch (err) {
    msg.error(err);
  }
}

// runPluginSync is a menu entry that syncs (Sync with … now in My work): the same command as the button on the
// plugin's card, with its one summary line.
export async function runPluginSync(plugin: string, msg: Message): Promise<void> {
  try {
    msg.info("Syncing…");
    const r = await syncPlugin(plugin);
    msg.ok(r.message);
    announce(r);
  } catch (err) {
    msg.error(err);
  }
}

export function runPluginEntry(e: PluginEntry, arg: Record<string, unknown>, msg: Message): Promise<void> {
  return runPluginHandler(e.plugin, "menu", { id: e.id, ...arg }, msg);
}

interface EntryOptions { id?: string | null; extra?: Record<string, unknown>; msg: Message; before?: () => Promise<void>; after?: () => void }

// entriesFor lists the connection entries of a place that can be used now.
export function entriesFor(place: Place, o: EntryOptions): MenuLine[] {
  const out: MenuLine[] = [];
  const kind = place === "note" || place === "sermon" ? place : null;
  const get = () => (kind && o.id ? linked.get(key(kind, o.id)) : undefined);
  const guard = (fn: () => Promise<void>): (() => void) => () => {
    if (!o.id) return o.msg.info("Write something first.");
    void (async () => { await o.before?.(); await fn(); })();
  };
  if (kind) {
    if (usable("obsidian")) out.push([obsidianLabel(!!get()?.obsidian), guard(() => sendToObsidian(kind, o.id!, o.msg, async () => { linked.set(key(kind, o.id!), { obsidian: true }); o.after?.(); }))]);
  }
  for (const e of state.menus[place]) {
    out.push([entryLabel(e, get()), () => void (async () => {
      if (kind && !o.id) return o.msg.info("Write something first.");
      await o.before?.();
      if (e.action === "sync") await runPluginSync(e.plugin, o.msg);
      else await runPluginEntry(e, { where: place, ...(o.id ? { itemId: o.id } : {}), ...(o.extra ?? {}) }, o.msg);
    })()]);
  }
  return out;
}

// signature changes when the entries of a place would.
export function signature(place: Place, id: string | null | undefined): string {
  const kind = place === "note" || place === "sermon" ? place : null;
  const l = kind && id ? linked.get(key(kind, id)) : undefined;
  return JSON.stringify([usable("obsidian"), !!l?.obsidian, state.menus[place].map((e) => e.plugin + e.id + entryLabel(e, l))]);
}

// connectionMenu is what a note's or sermon's page keeps: refresh when the page opens and after a send, entries
// when the menu is built.
export function connectionMenu(place: "note" | "sermon") {
  return {
    async refresh(id: string | null): Promise<void> {
      await refreshConnections();
      if (id) await loadLinks(place, id);
    },
    entries: (id: string | null, msg: Message, before?: () => Promise<void>, after?: () => void) => entriesFor(place, { id, msg, before, after }),
    signature: (id: string | null) => signature(place, id),
  };
}

// watchMenu rebuilds an open menu when the state changes while it is open (a connection turned on, a plugin
// ready) and the entries differ from what it shows. It stops watching when the menu closes.
export function watchMenu(place: Place, id: string | null | undefined, rebuild: () => void): void {
  const before = signature(place, id);
  const off = onConnectionsChanged(() => {
    if (!document.querySelector(".popover")) return off();
    if (signature(place, id) !== before) {
      off();
      closePopover(true);
      rebuild();
    }
  });
  setTimeout(off, 60000);
}
