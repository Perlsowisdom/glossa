// When and what syncs: for each book linked to BookFusion, the highlights and the reading position are compared with what each side looked
// like at the last sync (highlights.ts, position.ts), and reading time goes out if the person turned that on (readtime.ts).
// It runs on "Sync now" and when Glossa opens, and when Glossa says a book's position or reading time changed (a book was closed or
// read). A book is never looked at more than once a minute for those last ones, and a failed call is simply tried again at the next one.

import { explain, fail, isKind } from "./api";
import { syncHighlights } from "./highlights";
import { syncPosition } from "./position";
import { sendReadingTime } from "./readtime";
import { BookLink, bookLink, linkedBooks, needToken, plain, saveBook, token } from "./state";

const MIN_GAP_MS = 60000; // the least time between two looks at one book that Glossa did not ask for by hand
const BUDGET_MS = 100000; // a sync that has run this long stops, and the rest waits for the next one

// One book: highlights, then position. Each is tried even if the other failed; the first failure is thrown at the end.
export async function syncBook(b: BookLink, tk: string, out: SyncResult): Promise<void> {
  let first: unknown = null;
  const shown = await glossa.reading.position(b.bookId);
  if (shown && (shown.format === "pdf" || shown.format === "epub")) b.fmt = shown.format; // the library book's own format decides
  try {
    const c = await syncHighlights(b, tk);
    out.updatedHere += c.here;
    out.updatedThere += c.there;
    if (c.here) out.changed!.push({ kind: "book", itemId: b.bookId });
  } catch (e) {
    first = e;
  }
  try {
    const p = await syncPosition(b, tk);
    if (p.pulled) {
      out.updatedHere++;
      out.changed!.push({ kind: "book", itemId: b.bookId });
    }
    if (p.pushed) out.updatedThere++;
  } catch (e) {
    first = first || e;
  }
  b.lastSync = Date.now();
  await saveBook(b);
  if (first) throw first;
  out.checked = (out.checked || 0) + 1;
}

export async function syncAll(reason: SyncReason): Promise<SyncResult> {
  const empty: SyncResult = { updatedThere: 0, updatedHere: 0 };
  const tk = await token();
  if (!tk) return { ...empty, skipped: "Sign in to BookFusion in this plugin’s settings first." };
  const books = await linkedBooks();
  if (!books.length) return { ...empty, skipped: "No book in Glossa is linked to BookFusion yet. Add one with “Add a book from BookFusion…” or find one with “Find in BookFusion…”." };
  const out: SyncResult = { checked: 0, updatedThere: 0, updatedHere: 0, conflicts: [], changed: [] };
  const started = Date.now();
  let failed: unknown = null;
  for (const b of books) {
    if (Date.now() - started > BUDGET_MS) break;
    if (reason === "start" && Date.now() - b.lastSync < MIN_GAP_MS) continue;
    try {
      await syncBook(b, tk, out);
    } catch (e) {
      failed = failed || e;
      if (isKind(e, "offline") || isKind(e, "signedOut")) break;
      console.log("sync: one book could not be synced: " + String((e as Error).message));
    }
  }
  try {
    await sendReadingTime(books, tk);
  } catch (e) {
    failed = failed || e;
  }
  if (failed) {
    if (reason === "start" && isKind(failed, "offline")) return { ...empty, skipped: "BookFusion couldn’t be reached when Glossa started." };
    if (!out.checked || isKind(failed, "signedOut")) throw failed instanceof Error ? failed : fail("other");
  }
  return out;
}

// Glossa says a book's position or reading time changed. Quiet: a book that is not linked, or looked at a moment ago, is left; a failure
// (no connection, say) is logged and the next trigger tries again.
export async function changed(bookId: string): Promise<void> {
  const tk = await token();
  if (!tk) return;
  const rec = await glossa.links.get("book", bookId);
  const b = rec && bookLink(rec);
  if (!b) return;
  if (Date.now() - b.lastSync < MIN_GAP_MS) return;
  const out: SyncResult = { checked: 0, updatedThere: 0, updatedHere: 0, conflicts: [], changed: [] };
  try {
    await syncBook(b, tk, out);
    await sendReadingTime([b], tk);
  } catch (e) {
    console.log("bookfusion: not synced just now: " + String((e as Error).message));
    b.lastSync = Date.now(); // a failed try counts too, so a lost connection is not asked about again at once
    await saveBook(b).catch(() => {});
  }
}

export { explain, needToken, plain };
