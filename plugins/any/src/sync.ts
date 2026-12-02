// The sync: every link takes part, and each side is compared with what it looked like at the last sync.
//   only Glossa changed -> the page is updated        only Any changed -> the note or sermon is updated
//   both changed        -> nothing is changed; it goes to the conflict list
//   neither             -> nothing
// Deletes are never synced: a page that is gone from Any is listed ("Page removed in Any") for the person to send
// again or unlink, and a note or sermon that is gone from Glossa (or in its bin) is skipped and its page left alone.
// One item at a time, and a page whose change time is the one saved at the last sync is not even read.

import { fail, isKind } from "./api";
import { fromRecord, reconcile } from "./core";
import { excerpt, isMissing, loadDoc } from "./items";
import { session } from "./state";

// A sync that has run this long stops and leaves the rest for the next one (a plugin call may not run on past
// two minutes). The links are taken oldest first, so every link gets its turn.
const BUDGET_MS = 100000;

export async function syncAll(reason: "now" | "start" | "all"): Promise<SyncResult> {
  const links = (await glossa.links.list()).filter((l) => l.kind === "note" || l.kind === "sermon");
  let cl;
  try {
    cl = await session();
  } catch (e) {
    if (reason === "start" && isKind(e, "notRunning")) return { skipped: "Any wasn’t open when Glossa started.", updatedThere: 0, updatedHere: 0 };
    throw e;
  }
  const out: SyncResult = { checked: 0, updatedThere: 0, updatedHere: 0, conflicts: [], changed: [] };
  const started = Date.now();
  let failed: unknown = null;
  links.sort((a, b) => a.updatedAt - b.updatedAt);
  for (const rec of links) {
    if (Date.now() - started > BUDGET_MS) break;
    const link = fromRecord(rec);
    let doc;
    try {
      doc = await loadDoc(link.kind, link.id);
    } catch (e) {
      if (isMissing(e)) continue; // in Glossa's bin or deleted: skipped, and the page is never touched
      failed = failed || e;
      continue;
    }
    try {
      const o = await reconcile(cl, "syncing", doc, link);
      out.checked = (out.checked || 0) + 1;
      if (o.state === "sent") out.updatedThere++;
      else if (o.state === "pulled") {
        out.updatedHere++;
        out.changed!.push({ kind: link.kind, itemId: link.id });
      } else if (o.state === "both_changed" || o.state === "any_changed") {
        out.conflicts!.push({ kind: link.kind, itemId: link.id, title: doc.title || "(untitled)", glossaExcerpt: o.sides!.glossaExcerpt, theirsExcerpt: o.sides!.anyExcerpt });
      } else if (o.state === "removed") {
        out.conflicts!.push({ kind: link.kind, itemId: link.id, title: doc.title || "(untitled)", glossaExcerpt: excerpt(doc.body), theirsExcerpt: "Page removed in Any", removed: true });
      }
    } catch (e) {
      failed = failed || e;
      if (isKind(e, "rateLimited") || isKind(e, "notRunning")) break; // Any asked to slow down, or went away: what was done is kept, and the rest waits for the next sync
      console.log("sync: one item could not be synced: " + String((e as Error).message));
    }
  }
  if (failed && !out.checked) throw failed instanceof Error ? failed : fail("other");
  return out;
}
