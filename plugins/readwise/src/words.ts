// The plain words of a preview, an import and the card: what a preview says, what an import did, and when it last ran. Each is a
// few sentences; the card shows each sentence on its own line.

import { LastImport } from "./state";

export interface Result {
  preview: boolean;
  full: boolean;
  since: string;
  sources: number;
  highlights: number;
  matched: number;
  ambiguous: number;
  notes_new: number;
  notes_new_on_book: number;
  notes_updated: number;
  notes_unchanged: number;
  highlights_new: number;
  highlights_changed: number;
  highlights_gone: number;
  skipped: number;
  conflicts: number;
}

export const newResult = (preview: boolean, full: boolean, since: string): Result => ({
  preview, full, since, sources: 0, highlights: 0, matched: 0, ambiguous: 0, notes_new: 0, notes_new_on_book: 0, notes_updated: 0, notes_unchanged: 0,
  highlights_new: 0, highlights_changed: 0, highlights_gone: 0, skipped: 0, conflicts: 0,
});

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

// previewLines: what an import would do.
export function previewLines(r: Result): string[] {
  if (r.sources === 0) return [r.full ? "Readwise has no highlights to bring in." : "Nothing in Readwise has changed since the last import."];
  const out = [`Readwise has ${count(r.highlights, "highlight", "highlights")} from ${count(r.sources, "source", "sources")}${r.full ? "" : ", new or changed since the last import"}.`];
  out.push(r.matched
    ? `${count(r.matched, "source matches a book", "sources match books")} in your library by title and author; the highlights of ${r.matched === 1 ? "that book go" : "those books go"} on the book.`
    : "None of them match a book in your library by title and author.");
  const notes = [r.notes_new ? `make ${count(r.notes_new, "note", "notes")}` : "", r.notes_updated ? `update ${count(r.notes_updated, "note", "notes")}` : ""].filter(Boolean);
  out.push(notes.length ? `Importing would ${notes.join(" and ")}.` : "Importing would change no notes.");
  if (r.ambiguous) out.push(`${count(r.ambiguous, "source fits", "sources fit")} more than one book, so ${r.ambiguous === 1 ? "it stays" : "they stay"} separate notes.`);
  if (r.conflicts) {
    const n = r.conflicts;
    out.push(`${count(n, "note", "notes")} you edited ${n === 1 ? "has" : "have"} newer highlights in Readwise; an import would leave ${n === 1 ? "it" : "them"} as ${n === 1 ? "it is" : "they are"}.`);
  }
  return out;
}

// importLines: what an import did.
export function importLines(r: Result): string[] {
  if (r.sources === 0 && !r.notes_new && !r.notes_updated && !r.highlights_gone && !r.conflicts) {
    return [r.full ? "Readwise has no highlights to bring in." : "Nothing in Readwise has changed since the last import."];
  }
  const out = [`Imported ${count(r.highlights, "highlight", "highlights")} from ${count(r.sources, "source", "sources")}.`];
  const did = [r.notes_new ? `${count(r.notes_new, "note", "notes")} made` : "", r.notes_updated ? `${count(r.notes_updated, "note", "notes")} updated` : "",
    r.notes_unchanged ? `${count(r.notes_unchanged, "note", "notes")} already up to date` : ""].filter(Boolean);
  if (did.length) out.push(`${did.join(", ")}.`);
  if (r.highlights_gone) out.push(`${count(r.highlights_gone, "highlight was", "highlights were")} taken out of their notes.`);
  if (r.skipped) out.push(`${count(r.skipped, "source was", "sources were")} left alone because you deleted the note or chose to keep your own.`);
  if (r.conflicts) {
    const n = r.conflicts;
    out.push(`${count(n, "note", "notes")} you edited ${n === 1 ? "has" : "have"} newer highlights in Readwise and ${n === 1 ? "was" : "were"} left as ${n === 1 ? "it is" : "they are"}. Choose what to do in the list that needs you.`);
  }
  return out;
}

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const two = (n: number) => (n < 10 ? "0" + n : String(n));

// lastImportLine: "Last imported 3 March 2026, 10:00: 6 highlights from 4 sources, 2 notes made and 0 updated."
export function lastImportLine(last: LastImport | null): string {
  if (!last) return "Not imported yet. The first import brings in everything; later ones bring in only what changed.";
  const d = new Date(last.at);
  const when = isNaN(d.getTime()) ? "" : ` ${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}, ${two(d.getHours())}:${two(d.getMinutes())}`;
  return `Last imported${when}: ${count(last.highlights, "highlight", "highlights")} from ${count(last.sources, "source", "sources")}, ${count(last.notes_new, "note", "notes")} made and ${last.notes_updated} updated.`;
}

export const linkedLine = (n: number): string => (n === 0 ? "" : `${count(n, "source has", "sources have")} a note in Glossa.`);

// The words of the three choices for a note that was edited in Glossa and also has newer highlights in Readwise.
export const CHOICES = {
  glossa: { label: "Keep mine", hint: "Keeps your note as it is and stops updating it." },
  theirs: { label: "Use Readwise’s text", hint: "Replaces your note with what Readwise has." },
  both: { label: "Keep both", hint: "Keeps your note, and puts Readwise’s text in a new note that stays up to date." },
};
