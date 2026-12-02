import type { Book } from "./helpers";

// Words and choices for a Bible tab's version control: the tab reads "ESV · Isaiah 64", and the "ESV"
// part opens the list of Bibles. Pure functions, so they are unit-tested (bibletabwords.test.ts).

export const NO_BIBLE = "No Bible";
const SEP = " · ";

// bibleTitle is the label of a Bible tab: the versions shown, then the passage.
export function bibleTitle(names: string[], passage: string): string {
  return `${names.length ? names.join(", ") : NO_BIBLE}${SEP}${passage}`;
}

// splitBibleTitle cuts a Bible tab's label into the versions and the rest. A label without both parts
// (a tab not read yet) has no version control.
export function splitBibleTitle(label: string): { version: string; rest: string } | null {
  const i = label.indexOf(SEP);
  if (i <= 0 || i + SEP.length >= label.length) return null;
  return { version: label.slice(0, i), rest: label.slice(i + SEP.length) };
}

// versionLabel is what a screen reader says for the version control.
export function versionLabel(version: string): string {
  return version === NO_BIBLE ? "Choose a Bible" : `Change Bible (${version})`;
}

// pickBible is a plain click in the list: that Bible replaces what was shown.
export function pickBible(_chosen: string[], id: string): string[] {
  return [id];
}

// toggleBible is the ＋ on a row: add the Bible beside the others, or take it away again. At least one
// stays chosen. The order follows the installed list.
export function toggleBible(chosen: string[], id: string, installed: string[]): string[] {
  const on = new Set(chosen);
  if (on.has(id)) on.delete(id);
  else on.add(id);
  const out = installed.filter((x) => on.has(x));
  return out.length ? out : chosen;
}

// canRemove says whether a chosen Bible may be taken out of the side-by-side view.
export function canRemove(chosen: string[]): boolean {
  return chosen.length > 1;
}

// passageLabel is what a screen reader says for the passage control ("Isaiah 64" is the passage part of the tab).
export function passageLabel(passage: string): string {
  return `Change passage (${passage})`;
}

export interface BookGroups {
  old: Book[];
  new: Book[];
  extra: Book[]; // the deuterocanon
}

// groupBooks sorts the books in Bible order into the Old Testament, the New Testament and the deuterocanon.
// have is the OSIS IDs of the books the shown Bibles hold; null offers every book. A book is only offered when
// some shown Bible has it.
export function groupBooks(books: Book[], have: Set<string> | null): BookGroups {
  const out: BookGroups = { old: [], new: [], extra: [] };
  for (const b of [...books].sort((a, c) => a.number - c.number)) {
    if (have && !have.has(b.osis)) continue;
    (b.number <= 39 ? out.old : b.number <= 66 ? out.new : out.extra).push(b);
  }
  return out;
}

// booksOf joins the books held by the shown Bibles. A Bible that does not list its books holds all of them,
// so the result is null (no limit).
export function booksOf(lists: string[][]): Set<string> | null {
  if (lists.length === 0 || lists.some((l) => !l || l.length === 0)) return null;
  return new Set(lists.flat());
}

// matchBooks narrows the books to those whose name or OSIS ID starts with what was typed (at most limit).
// Nothing is matched once a chapter number has been typed: that is a reference, not a book.
export function matchBooks(books: Book[], typed: string, limit = 8): Book[] {
  const q = typed.trim().toLowerCase();
  if (!q || /\d\s*$/.test(q)) return [];
  return books.filter((b) => b.name.toLowerCase().startsWith(q) || b.osis.toLowerCase().startsWith(q)).slice(0, limit);
}
