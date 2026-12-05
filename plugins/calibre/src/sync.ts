// Sync with Calibre: for each book Glossa remembers from Calibre, the highlights are compared with what each side looked like at the
// last sync (see highlights.ts). Only the content server carries highlights, so the library folder way has nothing to sync.

import { Catalogue, explain, fail, isKind } from "./api";
import { BookLink, bookLink, resolveHighlight, syncBook } from "./highlights";
import { highlightMode, server, way } from "./state";

const BUDGET_MS = 100000; // a sync that has run this long stops, and the rest waits for the next one

export async function syncAll(reason: "now" | "start" | "all"): Promise<SyncResult> {
  const empty: SyncResult = { updatedThere: 0, updatedHere: 0 };
  if ((await way()) === "folder") return { ...empty, skipped: "Highlights need Calibre’s content server. Choose it in this plugin’s settings; the library folder way only reads books." };
  const mode = await highlightMode();
  if (mode === "off") return { ...empty, skipped: "Syncing highlights is turned off in this plugin’s settings." };
  const books = (await glossa.links.list("book")).map(bookLink).filter((b): b is BookLink => !!b && b.fmt === "EPUB");
  if (!books.length) return { ...empty, skipped: "No book in Glossa is from Calibre yet. Add one with “Add books from Calibre…”." };
  const cl = await server();
  try {
    await new Catalogue(cl).check();
  } catch (e) {
    if (reason === "start" && isKind(e, "notRunning")) return { ...empty, skipped: "Calibre’s content server wasn’t running when Glossa started." };
    throw e;
  }
  const out: SyncResult = { checked: 0, updatedThere: 0, updatedHere: 0, conflicts: [], changed: [] };
  const started = Date.now();
  let failed: unknown = null;
  let noHighlights = 0;
  for (const b of books) {
    if (Date.now() - started > BUDGET_MS) break;
    try {
      if ((await syncBook(cl, b, mode, out)).noHighlights) noHighlights++;
    } catch (e) {
      failed = failed || e;
      if (isKind(e, "notRunning") || isKind(e, "wrongPassword") || isKind(e, "needsPassword")) break;
      console.log("sync: one book could not be synced: " + String((e as Error).message));
    }
  }
  if (failed && !out.checked && !noHighlights) throw failed instanceof Error ? failed : fail("other");
  if (!out.checked && noHighlights) return { ...empty, skipped: explain("noHighlights") };
  return out;
}

export async function resolveLink(itemId: string, choice: "glossa" | "theirs" | "both"): Promise<void> {
  const slash = itemId.indexOf("/");
  if (slash < 0) throw fail("other", "that is not a highlight Glossa knows");
  const rec = await glossa.links.get("book", itemId.slice(0, slash));
  const b = rec && bookLink(rec);
  if (!b) throw fail("other", "that book is not linked to Calibre any more");
  await resolveHighlight(await server(), b, itemId.slice(slash + 1), choice);
}
