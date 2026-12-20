// What the "Find duplicates" panel needs to decide and say: who is kept, and what the others carry.

export interface DuplicateBook {
  id: string;
  title: string;
  authors: string[];
  year?: number;
  formats: string[];
  folders: string[];
  size_bytes: number;
  added_at: number;
  highlights: number;
  notes: number;
  sessions: number;
  collections: number;
}

export interface DuplicateGroup {
  reason: "same_file" | "same_book";
  books: DuplicateBook[];
}

// lostLine says in one line what the copies that go would leave behind in the bin, or "" if nothing.
export function leftBehind(books: DuplicateBook[], keepId: string): string {
  const others = books.filter((b) => b.id !== keepId);
  const parts: string[] = [];
  const add = (n: number, one: string, many: string) => { if (n > 0) parts.push(`${n} ${n === 1 ? one : many}`); };
  add(others.reduce((n, b) => n + b.highlights, 0), "highlight", "highlights");
  add(others.reduce((n, b) => n + b.notes, 0), "note", "notes");
  if (!parts.length) return "";
  const who = others.length === 1 ? "The other copy has" : "The other copies have";
  return `${who} ${parts.join(" and ")}; they stay with ${others.length === 1 ? "it" : "them"} in the bin.`;
}

// Ids of the copies to remove when `keepId` is kept.
export function othersThan(group: DuplicateGroup, keepId: string): string[] {
  return group.books.filter((b) => b.id !== keepId).map((b) => b.id);
}
