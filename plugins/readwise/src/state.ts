// What this plugin remembers, as the plugin's own links (kept with the library, so they sync between devices) and settings.
//
//   a source        a link of kind "note": the item is the note made from it, the outside id is "source:<id>", the fingerprint is the
//                   hash of the note's title and text as Glossa last wrote them, and the extra holds the state, the library book the
//                   note is on, the details to rebuild the note without the network, and whether a conflict is waiting.
//   a highlight     a link of kind "highlight": the item is "<source id>/<highlight id>", the outside id is "highlight:<id>", and the
//                   extra holds the highlight as Markdown and its place and times. Glossa has no highlight item for it; the link is
//                   only where the plugin keeps it.
// The last import (when it started, for "only what changed after it") and what is left of an import that ran long are per-device
// settings. A link and a setting are written together in one step or not at all where the host allows it (links.batch).

import { HL, Meta } from "./render";

export type State = "linked" | "kept" | "removed";

export interface SourceLink {
  sid: string;
  noteId: string;
  book: string;
  state: State;
  hash: string;
  meta: Meta;
  pending: boolean; // a note the person edited, and newer highlights that have not been put in it
}

export interface LastImport {
  at: string; // when the last import started (UTC); the next one asks only for what changed after it
  sources: number;
  highlights: number;
  notes_new: number;
  notes_updated: number;
}

export interface Resume {
  since: string;
  cursor: string;
  started: string;
  sources: number;
  highlights: number;
  notes_new: number;
  notes_updated: number;
}

export const get = <T>(key: string): Promise<T | null> => glossa.settings.get(key) as Promise<T | null>;
export const put = (key: string, value: unknown): Promise<void> => glossa.settings.set(key, value);

const SOURCE = "source:";

export function toSource(rec: LinkRecord): SourceLink | null {
  if (!rec.outsideId.startsWith(SOURCE)) return null;
  const x = (rec.extra || {}) as { st?: State; b?: string; m?: Meta; c?: boolean };
  return { sid: rec.outsideId.slice(SOURCE.length), noteId: rec.itemId, book: x.b || "", state: x.st || "linked", hash: rec.fingerprint, meta: x.m || { title: "" }, pending: x.c === true };
}

export interface LinkSet { kind: ItemKind; itemId: string; outsideId: string; fingerprint?: string; extra?: unknown }

export function sourceSet(s: SourceLink): LinkSet {
  const extra: Record<string, unknown> = { st: s.state, m: s.meta };
  if (s.book) extra.b = s.book;
  if (s.pending) extra.c = true;
  return { kind: "note", itemId: s.noteId, outsideId: SOURCE + s.sid, fingerprint: s.hash, extra };
}

// loadSources reads every source's link, by source id.
export async function loadSources(): Promise<Map<string, SourceLink>> {
  const out = new Map<string, SourceLink>();
  for (const rec of await glossa.links.list("note")) {
    const s = toSource(rec);
    if (s) out.set(s.sid, s);
  }
  return out;
}

const hlKey = (sid: string, id: string) => sid + "/" + id;

// The extra of a link is up to 16 KB: a highlight longer than this is cut (Readwise's own limit is far below).
const MAX_BLOCK = 12000;

export const hlSet = (sid: string, h: HL): LinkSet => ({
  kind: "highlight", itemId: hlKey(sid, h.id), outsideId: "highlight:" + h.id, extra: { b: h.block.length > MAX_BLOCK ? h.block.slice(0, MAX_BLOCK) : h.block, l: h.loc, a: h.at, u: h.updatedAt },
});

export async function loadHighlights(sid: string): Promise<Map<string, HL>> {
  const out = new Map<string, HL>();
  const prefix = hlKey(sid, "");
  for (const rec of await glossa.links.list("highlight", { prefix })) {
    const x = (rec.extra || {}) as { b?: string; l?: number; a?: string; u?: string };
    const id = rec.itemId.slice(prefix.length);
    out.set(id, { id, block: x.b || "", loc: x.l || 0, at: x.a || "", updatedAt: x.u || "" });
  }
  return out;
}

export interface Delta {
  put: HL[];
  remove: string[];
  source?: SourceLink;
}

const CHUNK = 1500;

// apply writes what one source's import changes in the link tables: highlights first, in steps, and the source's own link
// with the last of them.
export async function apply(sid: string, d: Delta): Promise<void> {
  const sets: LinkSet[] = d.put.map((h) => hlSet(sid, h));
  const removes = d.remove.map((id) => ({ kind: "highlight" as ItemKind, itemId: hlKey(sid, id) }));
  if (d.source) sets.push(sourceSet(d.source));
  while (sets.length + removes.length > CHUNK) {
    const room = CHUNK;
    const r = removes.splice(0, room);
    const s = sets.splice(0, room - r.length);
    await glossa.links.batch({ set: s, remove: r });
  }
  if (sets.length || removes.length) await glossa.links.batch({ set: sets, remove: removes });
}
