// What the person chose in the plugin's card, the saved sign-in, and the links that say which Glossa book is which BookFusion book.

import { fail } from "./api";

export const get = <T>(key: string): Promise<T | null> => glossa.settings.get(key) as Promise<T | null>;
export const put = (key: string, value: unknown): Promise<void> => glossa.settings.set(key, value);

// The access token. It lives only in the password store: it is never put in a setting, a link, a notice or the log.
export const token = (): Promise<string | null> => glossa.secret.get();

export async function needToken(): Promise<string> {
  const t = await token();
  if (!t) throw fail("signedOut");
  return t;
}

// Whether the person turned on sending reading time. It is off until they do.
export async function readingTimeOn(): Promise<boolean> {
  return (await get<boolean>("readingTime")) === true;
}

// ---- books -------------------------------------------------------------------------------------------------------------

// A Glossa book that matches a BookFusion book. `lastSync` is when the plugin last looked at it (milliseconds), kept so that a book is
// not looked at more than once a minute when Glossa tells the plugin of a change.
export interface BookLink {
  bookId: string; // Glossa's
  bfId: string; // BookFusion's
  fmt: "epub" | "pdf";
  title: string;
  lastSync: number;
  pos?: PosMark;
}

export interface PosMark { key: string; g: number; b: number }

export function bookLink(rec: LinkRecord): BookLink | null {
  const x = (rec.extra || {}) as { fmt?: string; t?: string; ls?: number; pos?: PosMark };
  if (!rec.outsideId) return null;
  return { bookId: rec.itemId, bfId: rec.outsideId, fmt: x.fmt === "pdf" ? "pdf" : "epub", title: String(x.t || ""), lastSync: Number(x.ls) || 0, pos: x.pos };
}

export const linkedBooks = async (): Promise<BookLink[]> => (await glossa.links.list("book")).map(bookLink).filter((b): b is BookLink => !!b);

export async function saveBook(b: BookLink): Promise<void> {
  await glossa.links.set("book", b.bookId, { outsideId: b.bfId, extra: { fmt: b.fmt, t: b.title, ls: b.lastSync, pos: b.pos } });
}

// A short, plain version of a title or note for a notice or a list.
export const plain = (s: string, max = 70): string => {
  const t = String(s || "").replace(/_/g, " ").replace(/[<>&]/g, "").replace(/\s+/g, " ").trim() || "(untitled)";
  return t.length > max ? t.slice(0, max - 1) + "…" : t;
};

// say shows a notice in plain words, no longer than a notice may be.
export function say(text: string): void {
  const t = String(text).replace(/_/g, " ").replace(/[<>&]/g, "").replace(/\s+/g, " ").trim();
  glossa.ui.notice(t.length > 200 ? t.slice(0, 199) + "…" : t);
}
