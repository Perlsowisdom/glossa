// The Notes filter without any DOM: which choices are on, the rows of the sidebar's lists and the
// parameters note.search takes. Unit-tested (noteswords.test.ts).

import type { SideOption } from "./facetside";

export type NoteGroup = "book" | "item" | "on";

// Each list lets one choice be on at a time, because note.search takes one book, one library book and one "on".
export interface NoteFilter {
  book: string;
  item: string;
  on: string;
}

export const NO_NOTE_FILTER: NoteFilter = { book: "", item: "", on: "" };

export const NOTE_GROUPS: { id: NoteGroup; label: string }[] = [
  { id: "on", label: "Attached to" },
  { id: "book", label: "Book of the Bible" },
  { id: "item", label: "Library book" },
];

export const ON_CHOICES: SideOption[] = [
  { value: "verses", label: "On Bible verses" },
  { value: "books", label: "In library books" },
  { value: "nothing", label: "Not attached" },
];

export interface NoteSources {
  bible_books: { name: string; count: number }[];
  library_books: { item_id: string; title: string; count: number }[];
}

// sideOptions lists the rows of one group. The chosen value stays listed even if the sources no longer have it.
export function sideOptions(group: NoteGroup, sources: NoteSources | null, f: NoteFilter): SideOption[] {
  let rows: SideOption[];
  if (group === "on") rows = ON_CHOICES;
  else if (group === "book") rows = (sources?.bible_books ?? []).map((b) => ({ value: b.name, label: b.name, count: b.count }));
  else rows = (sources?.library_books ?? []).map((b) => ({ value: b.item_id, label: b.title || "Untitled", count: b.count }));
  const chosen = f[group];
  if (chosen && !rows.some((r) => r.value === chosen)) rows = [...rows, { value: chosen, label: chosen, count: 0 }];
  return rows;
}

// choose turns one value on or off in its group; turning one on replaces the group's other choice.
export function choose(f: NoteFilter, group: NoteGroup, value: string, on: boolean): NoteFilter {
  if (on) return { ...f, [group]: value };
  return f[group] === value ? { ...f, [group]: "" } : f;
}

export function filterCount(f: NoteFilter): number {
  return Number(!!f.book) + Number(!!f.item) + Number(!!f.on);
}

// The search text is not counted: it has its own box.
export function isFiltered(f: NoteFilter, text: string): boolean {
  return filterCount(f) > 0 || text.trim() !== "";
}

// withSermons: sermons in a folder show only when no note-only filter is on.
export function withSermons(f: NoteFilter): boolean {
  return filterCount(f) === 0;
}

export function filterParams(f: NoteFilter, text: string): Record<string, string> {
  const p: Record<string, string> = {};
  if (text.trim()) p.query = text.trim();
  if (f.book) p.book = f.book;
  if (f.item) p.item_id = f.item;
  if (f.on) p.on = f.on;
  return p;
}

export function countLabel(n: number): string {
  return n ? `Filter, ${n} chosen` : "Filter";
}
