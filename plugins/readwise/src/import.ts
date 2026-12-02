// The import: Readwise's highlights become notes, one per source. A source that was imported before updates the same note; a note
// the person edited is never overwritten (it goes to the list that needs them); a note the person deleted is not made again.
// Readwise is only ever read from.

import { MAX_PAGES, Source, exportPage } from "./api";
import { Matcher } from "./match";
import { HL, Meta, bodyOf, excerptText, hlOf, metaOf, noteTags, noteTitle } from "./render";
import { Delta, LastImport, Resume, SourceLink, apply, get, loadHighlights, loadSources, put } from "./state";
import { CHOICES, Result, newResult } from "./words";

// An import that has run this long stops and leaves the rest for the next one (a plugin call may not run on past two minutes).
// What is left is remembered, so the next import carries on where this one stopped.
const BUDGET_MS = 90000;
const MAX_TAGS = 30;

export interface Options {
  dry: boolean;
  full: boolean; // ask for everything again, and take out highlights that were deleted in Readwise
}

export interface Done {
  res: Result;
  conflicts: SyncConflict[];
  changed: { kind: ItemKind; itemId: string }[];
  checked: number; // sources looked at
  more: boolean; // stopped before the end: the rest is for the next import
}

const hash = (title: string, body: string) => glossa.sync.hash(title, body);

interface NoteState { exists: boolean; title: string; body: string; tags: string[] }

// A missing or binned note is not an error here: the person deleted it, so it is not made again.
export function isMissing(e: unknown): boolean {
  const m = String((e as Error)?.message || "").toLowerCase();
  return m.includes("bin") || m.includes("no note") || m.includes("not found") || m.includes("no such");
}

export async function readNote(id: string): Promise<NoteState> {
  try {
    const n = (await glossa.items.get("note", id)) as NoteItem;
    return { exists: true, title: n.title || "", body: n.body || "", tags: n.tags || [] };
  } catch (e) {
    if (isMissing(e)) return { exists: false, title: "", body: "", tags: [] };
    throw e;
  }
}

// makeNote creates a note, on the library book when there is one. Readwise knows a place as a Kindle location, not a place in this
// book, so the note goes to the book as a whole.
async function makeNote(title: string, body: string, tags: string[], book: string): Promise<string> {
  const n = await glossa.items.create("note", book ? { title, body, tags, bookId: book } : { title, body, tags });
  return n.id;
}

// rewrite replaces a note's title and text, adding any tags it lacks and keeping the ones the person added.
export async function rewrite(id: string, title: string, body: string, want: string[], have: string[]): Promise<void> {
  const tags = have.slice();
  for (const t of want) if (!have.includes(t) && tags.length < MAX_TAGS) tags.push(t);
  await glossa.items.update("note", id, { title, body, tags });
}

// A title for the conflict list that passes the plain-words check.
export function plainTitle(s: string): string {
  const t = (s || "").replace(/_/g, " ").replace(/[<>&]/g, "").replace(/\s+/g, " ").trim();
  if (!t) return "(untitled)";
  return t.length > 100 ? t.slice(0, 99) + "…" : t;
}

export function conflictOf(noteId: string, cur: NoteState, title: string, body: string): SyncConflict {
  const x = glossa.sync.excerpt(cur.body, body);
  return { kind: "note", itemId: noteId, title: plainTitle(cur.title), glossaExcerpt: excerptText(x.glossa), theirsExcerpt: excerptText(x.theirs), choices: CHOICES };
}

interface Ctx {
  dry: boolean;
  res: Result;
  links: Map<string, SourceLink>;
  touched: Set<string>;
  conflicts: SyncConflict[];
  changed: { kind: ItemKind; itemId: string }[];
  matcher: () => Promise<Matcher>;
}

// one brings in one source.
async function one(c: Ctx, src: Source): Promise<void> {
  if (src.is_deleted) return;
  const res = c.res;
  const sid = String(src.user_book_id);
  c.touched.add(sid);
  const stored = await loadHighlights(sid);
  const have = new Map(stored);
  const d: Delta = { put: [], remove: [] };
  const seen = new Set<string>();
  let live = 0;
  for (const h of src.highlights || []) {
    const id = String(h.id);
    seen.add(id);
    if (h.is_deleted || h.is_discard) {
      if (have.has(id)) {
        have.delete(id);
        d.remove.push(id);
        res.highlights_gone++;
      }
      continue;
    }
    live++;
    const hl = hlOf(h);
    const old = have.get(id);
    if (!old) res.highlights_new++;
    else if (old.block !== hl.block || old.loc !== hl.loc || old.at !== hl.at) res.highlights_changed++;
    else continue;
    have.set(id, hl);
    d.put.push(hl);
  }
  if (res.full) {
    for (const id of stored.keys()) {
      if (!seen.has(id)) {
        have.delete(id);
        d.remove.push(id);
        res.highlights_gone++;
      }
    }
  }
  if (live > 0) {
    res.sources++;
    res.highlights += live;
  }
  const meta = metaOf(src);
  const link = c.links.get(sid);
  let item = "";
  let ambiguous = false;
  if (!link && (src.category || "").toLowerCase() === "books") {
    const books = await c.matcher();
    const m = books.match(src.title || "", src.author || "");
    item = m.id;
    ambiguous = m.ambiguous;
  }
  if (link) item = link.book;
  if (item) res.matched++;
  if (ambiguous) res.ambiguous++;
  const hls: HL[] = [...have.values()];
  const title = noteTitle(meta);
  const body = bodyOf(meta, hls);
  if (!link) {
    if (have.size === 0) return;
    res.notes_new++;
    if (item) res.notes_new_on_book++;
    if (c.dry) return;
    const id = await makeNote(title, body, noteTags(meta), item);
    d.source = { sid, noteId: id, book: item, state: "linked", hash: hash(title, body), meta, pending: false };
    c.changed.push({ kind: "note", itemId: id });
  } else if (link.state !== "linked") {
    res.skipped++;
    d.source = { ...link, meta };
  } else {
    const cur = await readNote(link.noteId);
    const next: SourceLink = { ...link, meta, pending: false };
    if (!cur.exists) {
      res.skipped++;
      next.state = "removed";
    } else if (hash(title, body) === link.hash) {
      res.notes_unchanged++;
    } else if (hash(cur.title, cur.body) !== link.hash) {
      c.conflicts.push(conflictOf(link.noteId, cur, title, body));
      res.conflicts++;
      next.pending = true;
    } else {
      res.notes_updated++;
      if (!c.dry) {
        await rewrite(link.noteId, title, body, noteTags(meta), cur.tags);
        next.hash = hash(title, body);
        c.changed.push({ kind: "note", itemId: link.noteId });
      }
    }
    if (!c.dry) d.source = next;
  }
  if (c.dry) return;
  await apply(sid, d);
  if (d.source) c.links.set(sid, d.source);
}

// pendingConflicts are the notes the person edited that have newer highlights waiting, from earlier imports: what the card
// can tell without asking Readwise. A note edited back to what Glossa wrote is no longer one.
async function pendingConflicts(c: Ctx): Promise<void> {
  for (const link of c.links.values()) {
    if (!link.pending || link.state !== "linked" || c.touched.has(link.sid)) continue;
    const cur = await readNote(link.noteId);
    const hls = [...(await loadHighlights(link.sid)).values()];
    const title = noteTitle(link.meta);
    const body = bodyOf(link.meta, hls);
    if (!cur.exists || hash(cur.title, cur.body) === link.hash || hash(title, body) === link.hash) {
      if (link.pending) await apply(link.sid, { put: [], remove: [], source: { ...link, pending: false } });
      continue;
    }
    c.conflicts.push(conflictOf(link.noteId, cur, title, body));
  }
}

// runImport asks Readwise for the highlights (everything the first time and when asked, otherwise what changed after the last
// import) and brings them in. A preview changes nothing.
export async function runImport(token: string, o: Options): Promise<Done> {
  const t0 = Date.now();
  const last = await get<LastImport>("last");
  let resume = !o.dry && !o.full ? await get<Resume>("resume") : null;
  if (resume && !resume.started) resume = null;
  const hasLast = !!last && !!last.at;
  const full = resume ? resume.since === "" : o.full || !hasLast;
  const since = resume ? resume.since : full ? "" : last!.at;
  const started = resume ? resume.started : new Date().toISOString().slice(0, 19) + "Z";
  const acc = resume ? { sources: resume.sources, highlights: resume.highlights, notes_new: resume.notes_new, notes_updated: resume.notes_updated } : { sources: 0, highlights: 0, notes_new: 0, notes_updated: 0 };
  const res = newResult(o.dry, full, since);
  let matcher: Promise<Matcher> | null = null;
  const c: Ctx = {
    dry: o.dry, res, links: await loadSources(), touched: new Set(), conflicts: [], changed: [],
    matcher: () => (matcher = matcher || Matcher.load()),
  };
  let cursor = resume ? resume.cursor : "";
  let checked = 0;
  let more = false;
  for (let i = 0; i < MAX_PAGES; i++) {
    const page = await exportPage(token, since, cursor);
    const results = page.results || [];
    for (const src of results) await one(c, src);
    checked += results.length;
    const next = page.nextPageCursor || "";
    if (!next) break;
    cursor = next;
    if (Date.now() - t0 > BUDGET_MS) {
      more = true;
      break;
    }
  }
  if (!o.dry) {
    if (more) {
      await put("resume", { since, cursor, started, sources: acc.sources + res.sources, highlights: acc.highlights + res.highlights, notes_new: acc.notes_new + res.notes_new, notes_updated: acc.notes_updated + res.notes_updated } as Resume);
    } else {
      await put("last", { at: started, sources: acc.sources + res.sources, highlights: acc.highlights + res.highlights, notes_new: acc.notes_new + res.notes_new, notes_updated: acc.notes_updated + res.notes_updated } as LastImport);
      await put("resume", null);
      await pendingConflicts(c);
    }
  }
  return { res, conflicts: c.conflicts, changed: c.changed, checked, more };
}

// resolve settles a note the person edited and Readwise also changed. Nothing is asked of Readwise.
export async function resolve(noteId: string, choice: "glossa" | "theirs" | "both"): Promise<void> {
  const links = await loadSources();
  let src: SourceLink | undefined;
  for (const s of links.values()) if (s.noteId === noteId) src = s;
  if (!src || src.state !== "linked") throw plainError("That source has no note waiting for a decision.");
  const hls = [...(await loadHighlights(src.sid)).values()];
  const meta: Meta = src.meta;
  const title = noteTitle(meta);
  const body = bodyOf(meta, hls);
  const next: SourceLink = { ...src, pending: false };
  switch (choice) {
    case "glossa":
      next.state = "kept";
      break;
    case "theirs": {
      const cur = await readNote(src.noteId);
      if (!cur.exists) throw plainError("The note is gone.");
      await rewrite(src.noteId, title, body, noteTags(meta), cur.tags);
      next.hash = hash(title, body);
      break;
    }
    case "both":
      next.noteId = await makeNote(title, body, noteTags(meta), src.book);
      next.hash = hash(title, body);
      break;
  }
  await apply(src.sid, { put: [], remove: [], source: next });
}

function plainError(msg: string): Error {
  const e = new Error(msg) as Error & { plain: boolean };
  e.plain = true;
  return e;
}
