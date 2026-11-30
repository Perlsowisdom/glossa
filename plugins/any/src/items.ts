// A note or sermon as it is sent, what its two sides' fingerprints are, and how a page's text becomes a note's.

import { Page } from "./api";

export type Kind = "note" | "sermon";

export interface Doc {
  kind: Kind;
  id: string;
  title: string;
  body: string;
  tags: string[];
  passages: string; // "John 3:16; Rom 8:1": a note has one, a sermon has its passages
  createdAt: number;
  updatedAt: number;
  preachedOn: string;
  theme: string;
  docKind: string; // sermon, lesson or study
}

export async function loadDoc(kind: Kind, id: string): Promise<Doc> {
  if (kind === "note") {
    const n = (await glossa.items.get("note", id)) as NoteItem;
    return { kind, id, title: n.title || "", body: n.body || "", tags: n.tags || [], passages: n.passage || "", createdAt: n.createdAt || 0, updatedAt: n.updatedAt || 0, preachedOn: "", theme: "", docKind: "" };
  }
  const d = (await glossa.items.get("sermon", id)) as SermonItem;
  return { kind, id, title: d.title || "", body: d.body || "", tags: d.tags || [], passages: (d.passages || []).join("; "), createdAt: d.createdAt || 0, updatedAt: d.updatedAt || 0, preachedOn: d.preachedOn || "", theme: d.theme || "", docKind: d.docKind || "" };
}

// A missing or binned item is not an error for a sync: it is skipped and Any's page is never touched.
export function isMissing(e: unknown): boolean {
  const m = String((e as Error)?.message || "").toLowerCase();
  return m.includes("bin") || m.includes("no note") || m.includes("no document") || m.includes("not found") || m.includes("no such");
}

export const kindWord = (k: Kind) => (k === "note" ? "note" : "sermon");

// pageText is a page's title and text as a note would hold them. Any may start the text with the title as a
// heading; the note already has the title, so that heading is dropped.
export function pageText(p: { name: string; markdown: string }): { title: string; body: string } {
  const title = p.name.trim();
  let body = p.markdown;
  const nl = body.indexOf("\n");
  if (nl >= 0 && title) {
    const first = body.slice(0, nl);
    if (first.startsWith("#") && first.replace(/^[# ]+/, "").trim() === title) body = body.slice(nl + 1).replace(/^\n+/, "");
  }
  return { title, body: body.trim() };
}

// The fingerprints. With no mapped properties they are the same values the Go connection kept (title, text and
// passages; page name and text), so a link carried over from it sees no false change on the first sync.
export function glossaPrint(d: Doc, mapped?: string): string {
  const parts = [d.title.trim(), d.body.trim(), d.passages];
  if (mapped !== undefined) parts.push(mapped);
  return glossa.sync.hash(...parts);
}

export function anyPrint(p: { name: string; markdown: string }, snapshot?: string): string {
  const parts = [p.name.trim(), p.markdown.trim()];
  if (snapshot !== undefined) parts.push(snapshot);
  return glossa.sync.hash(...parts);
}

export function words(s: string): number {
  const m = s.trim().match(/\S+/g);
  return m ? m.length : 0;
}

export function excerpt(s: string, max = 240): string {
  const t = s.split(/\s+/).filter(Boolean).join(" ");
  return t.length > max ? t.slice(0, max) + "…" : t;
}

// plain makes a name from Any fit Glossa's plain-words check (no snake_case), and shortens it.
export function plain(s: string, max = 70): string {
  let t = String(s || "").replace(/_/g, " ").replace(/[<>&]/g, "").replace(/\s+/g, " ").trim();
  if (!t) t = "(untitled)";
  return t.length > max ? t.slice(0, max - 1) + "…" : t;
}
