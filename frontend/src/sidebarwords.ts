// The right sidebar's Notes tool (T71): which notes are relevant to what the focused pane shows, and the pins that keep
// chosen notes at the top. Pure logic; notes.ts draws it and asks the commands.

import type { Note } from "./api";
import type { Tab } from "./document/grid";

// What the focused pane shows, as far as notes are concerned.
export type Focus =
  | { kind: "passage"; ref: string }
  | { kind: "book"; itemId: string; title: string; ref: string; bibleBook: boolean }
  | { kind: "doc"; docKind: "note" | "sermon"; id: string; title: string };

// focusOf reads a pane's current tab. ref is the passage the pane is at; bibleBooks holds the library books typed Bible, whose
// notes also include those on the verses the pane shows. A tab with no notes of its own (a list, the Library) gives null.
export function focusOf(tab: Pick<Tab, "kind" | "target" | "itemId" | "title"> | null, ref: string, bibleBooks: ReadonlySet<string>): Focus | null {
  if (!tab) return null;
  switch (tab.kind) {
    case "bible":
    case "commentary":
      return ref ? { kind: "passage", ref } : null;
    case "book":
      return tab.itemId ? { kind: "book", itemId: tab.itemId, title: tab.title || "this book", ref, bibleBook: bibleBooks.has(tab.itemId) } : null;
    case "note":
    case "sermon":
      return tab.target ? { kind: "doc", docKind: tab.kind, id: tab.target, title: tab.title || "" } : null;
    default:
      return null;
  }
}

// focusKey is the same for two focuses that list the same notes, so a redraw of the grid does not reload the panel.
export function focusKey(f: Focus | null): string {
  if (!f) return "";
  switch (f.kind) {
    case "passage": return `p:${f.ref}`;
    case "book": return `b:${f.itemId}:${f.bibleBook ? f.ref : ""}`;
    case "doc": return `d:${f.docKind}:${f.id}`;
  }
}

// A group of related notes with the words that say why they are related.
export interface Group {
  why: string;
  notes: Note[];
}

// dedupe keeps each note once, in the order given.
export function dedupe(notes: Note[]): Note[] {
  const seen = new Set<string>();
  return notes.filter((n) => !seen.has(n.id) && !!seen.add(n.id));
}

export function newestFirst(notes: Note[]): Note[] {
  return [...notes].sort((a, b) => b.updated_at - a.updated_at || (a.id < b.id ? -1 : 1));
}

// withoutPinned leaves out the notes that are pinned: they show once, at the top.
export function withoutPinned(groups: Group[], pinned: ReadonlySet<string>): Group[] {
  return groups.map((g) => ({ ...g, notes: g.notes.filter((n) => !pinned.has(n.id)) })).filter((g) => g.notes.length > 0);
}

// How a note's related notes are grouped. rel is note.related's answer.
export function relatedGroups(rel: { links_to: Note[]; linked_from: Note[]; same_tags: Note[] }): Group[] {
  return [
    { why: "Linked from this page", notes: rel.links_to },
    { why: "Link to this page", notes: rel.linked_from },
    { why: "Share a tag", notes: rel.same_tags },
  ].filter((g) => g.notes.length > 0);
}

// How the caption names the focus.
export function captionFor(f: Focus | null): string {
  if (!f) return "";
  switch (f.kind) {
    case "passage": return `On ${f.ref}`;
    case "book": return `In or about ${f.title}`;
    case "doc": return f.title ? `Related to “${f.title}”` : "Related to this page";
  }
}

// emptyLine is the one line shown when nothing is related.
export function emptyLine(f: Focus | null): string {
  if (!f) return "Nothing open here has related notes. Search for one below.";
  switch (f.kind) {
    case "passage": return "No notes on these verses yet. Search for a note below.";
    case "book": return "No notes in or about this book yet. Search for a note below.";
    case "doc": return "No notes are linked to this page or share its tags. Search for a note below.";
  }
}

// Pins ------------------------------------------------------------------------------------------------------------------

// togglePin pins a note at the end of the pins, or unpins it.
export function togglePin(pins: readonly string[], id: string): string[] {
  return pins.includes(id) ? pins.filter((p) => p !== id) : [...pins, id];
}

// movePin puts a pinned note at a position, keeping the order of the others.
export function movePin(pins: readonly string[], id: string, to: number): string[] {
  if (!pins.includes(id)) return [...pins];
  const rest = pins.filter((p) => p !== id);
  rest.splice(Math.max(0, Math.min(to, rest.length)), 0, id);
  return rest;
}

// pinsOf reads the saved pins, whatever was saved: anything but a list of unique, non-empty ids is ignored.
export function pinsOf(saved: unknown): string[] {
  if (!Array.isArray(saved)) return [];
  return [...new Set(saved.filter((x): x is string => typeof x === "string" && x !== ""))];
}

// inPinOrder puts notes in the order of the pins; a pin with no note (the note was deleted) is left out.
export function inPinOrder(pins: readonly string[], notes: Note[]): Note[] {
  const by = new Map(notes.map((n) => [n.id, n]));
  return pins.map((id) => by.get(id)).filter((n): n is Note => !!n);
}
