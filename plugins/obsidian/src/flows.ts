// What the buttons, the menu entry and Sync now do: export notes and sermons, import files, settle a conflict, and the sync that does both.

import { Item, Kind, Targets, addTarget, view } from "./model";
import { Run, Conflict, ExportItem, newCounts, openRun, pathOf, reasonOf } from "./run";
import { Last, put } from "./state";
import { loadAll, loadItem } from "./glossa-items";
import { cleanRel } from "./names";
import { CHOICES, ExportCounts, ImportCountsOut, newExportCounts, plainTitle, plainText, sentText, syncLines } from "./words";

// A run that has gone on this long stops and leaves the rest for the next one (a plugin call may not run on past two minutes). Everything done
// so far is kept, and a file that is already up to date is skipped quickly the next time.
const BUDGET_MS = 90000;

const nowStamp = () => new Date().toISOString().replace(/\.\d{3}Z$/, "Z");

export const saveLastExport = (r: ExportCounts) => put("lastExport", { at: nowStamp(), written: r.written + r.updated, unchanged: r.unchanged } as Last);
export const saveLastImport = (n: { created: number; updated: number; unchanged: number }) => put("lastImport", { at: nowStamp(), created: n.created, updated: n.updated, unchanged: n.unchanged } as Last);

export const toSyncConflict = (c: Conflict): SyncConflict => ({
  kind: c.kind, itemId: c.id, title: plainTitle(c.title || c.obsidianTitle), glossaExcerpt: c.yourExcerpt, theirsExcerpt: c.obsidianExcerpt, choices: CHOICES,
});

// One thing at a time: a button, a menu entry and a sync never run over one another.
let tail: Promise<unknown> = Promise.resolve();
export function exclusive<T>(fn: () => Promise<T>): Promise<T> {
  const next = tail.then(fn, fn);
  tail = next.catch(() => undefined);
  return next;
}

// Export ----------------------------------------------------------------------------------------------------

export interface Exported {
  counts: ExportCounts;
  items: ExportItem[];
  conflicts: Conflict[];
  pulledIds: string[];
}

// exportItems writes each note or sermon. A failure on one file skips it and goes on.
export async function exportItems(run: Run, list: Item[], pullNewer: boolean, started = Date.now()): Promise<Exported> {
  const res: Exported = { counts: newExportCounts(run.shown), items: [], conflicts: [], pulledIds: [] };
  const c = res.counts;
  for (const it of list) {
    if (Date.now() - started > BUDGET_MS) {
      c.more = true;
      break;
    }
    try {
      const { out, conflict } = await run.export(it, pullNewer);
      res.items.push(out);
      switch (out.state) {
        case "written": c.written++; break;
        case "updated": c.updated++; break;
        case "unchanged": c.unchanged++; break;
        case "pulled": c.pulled++; res.pulledIds.push(it.id); break;
        case "obsidian_newer": c.obsidianNewer++; break;
        case "conflict": c.conflicts++; if (conflict) res.conflicts.push(conflict); break;
      }
    } catch (e) {
      c.skipped.push({ path: plainText(pathOf(e, it.title || "(untitled)")), reason: reasonOf(e) });
    }
  }
  return res;
}

// Import -----------------------------------------------------------------------------------------------------

export interface Imported {
  out: ImportCountsOut;
  conflicts: Conflict[];
  ids: { kind: Kind; id: string }[];
}

// importFolder reads the Markdown files under a folder of the vault ("" is the whole vault) and brings them in as notes.
export async function importFolder(run: Run, folder: string, started = Date.now()): Promise<Imported> {
  const clean = cleanRel(folder);
  if (clean === null) throw Object.assign(new Error("The folder must be inside the vault."), { plain: true });
  const { files, skips } = await run.vault.scan(clean);
  const shown = clean === "" ? "(the whole vault)" : clean;
  const n = newCounts();
  const conflicts: Conflict[] = [];
  const out: ImportCountsOut = { folder: shown, files: 0, created: 0, updated: 0, unchanged: 0, glossaNewer: 0, links: 0, embeds: 0, conflicts: 0, skipped: skips.map((s) => ({ path: s.path, reason: s.reason })), notes: [], more: false };
  const views = [];
  const tg: Targets = new Map();
  for (const rel of files) {
    try {
      const fv = await view(rel, await run.vault.read(rel));
      views.push(fv);
      addTarget(tg, rel, fv.title);
    } catch (e) {
      out.skipped.push({ path: rel, reason: reasonOf(e) });
    }
  }
  out.files = views.length;
  for (const fv of views) {
    if (Date.now() - started > BUDGET_MS) {
      out.more = true;
      break;
    }
    try {
      const r = await run.importFile(fv, tg, n);
      if (r.why) out.skipped.push({ path: fv.rel, reason: r.why });
      else if (r.conflict) conflicts.push(r.conflict);
    } catch (e) {
      out.skipped.push({ path: fv.rel, reason: reasonOf(e) });
    }
  }
  Object.assign(out, { created: n.created, updated: n.updated, unchanged: n.unchanged, glossaNewer: n.glossaNewer, links: n.links, embeds: n.embeds, notes: n.notes, conflicts: conflicts.length });
  out.skipped = out.skipped.map((s) => ({ path: plainText(s.path), reason: s.reason }));
  return { out, conflicts, ids: n.ids };
}

// Sync -------------------------------------------------------------------------------------------------------

// syncAll is Sync with Obsidian now. It brings in what is new or changed in the folder, then goes through every note and sermon that has a file
// (with "all", every note and sermon, which also sends the ones that have none yet), and compares each side with what it was at the last sync.
export async function syncAll(reason: SyncReason): Promise<SyncResult> {
  const started = Date.now();
  const run = await openRun();
  const imp = await importFolder(run, run.sub, started);
  const conflicts = new Map<string, Conflict>();
  for (const c of imp.conflicts) conflicts.set(c.kind + c.id, c);
  const changed: { kind: ItemKind; itemId: string }[] = [];
  const seenChanged = new Set<string>();
  const markChanged = (kind: Kind, id: string) => {
    if (!seenChanged.has(kind + id)) {
      seenChanged.add(kind + id);
      changed.push({ kind, itemId: id });
    }
  };
  for (const r of imp.ids) markChanged(r.kind, r.id);

  let list: Item[];
  if (reason === "all") {
    list = await loadAll(true, true);
  } else {
    list = [];
    for (const l of run.links.all()) {
      const it = await loadItem(l.kind, l.itemId);
      if (it) list.push(it);
    }
  }
  const ex = await exportItems(run, list, true, started);
  for (const c of ex.conflicts) conflicts.set(c.kind + c.id, c);
  for (const id of ex.pulledIds) markChanged(list.find((i) => i.id === id)?.kind || "note", id);
  const skipped = [...imp.out.skipped, ...ex.counts.skipped];
  const more = imp.out.more || ex.counts.more;
  const lines = syncLines({ written: ex.counts.written, updated: ex.counts.updated, pulled: ex.counts.pulled, imported: imp.out, skipped, more });
  await put("report", lines);
  await saveLastImport(imp.out);
  await saveLastExport(ex.counts);
  if (!ex.items.length && !imp.out.files && skipped.length) {
    throw Object.assign(new Error(`Nothing could be synced: ${skipped[0].path} (${skipped[0].reason})`), { plain: true });
  }
  return {
    checked: imp.out.files + ex.items.length,
    updatedThere: ex.counts.written + ex.counts.updated,
    updatedHere: imp.out.created + imp.out.updated + ex.counts.pulled,
    conflicts: [...conflicts.values()].map(toSyncConflict),
    changed,
  };
}

// Resolve ----------------------------------------------------------------------------------------------------

export async function resolve(kind: Kind, id: string, choice: "glossa" | "theirs" | "both"): Promise<string> {
  const run = await openRun();
  return (await run.resolveOne(kind, id, choice)).message;
}

// sendOne is "Send to Obsidian" for one note or sermon. A conflict is put to the person right away.
export async function sendOne(kind: Kind, id: string): Promise<void> {
  const it = await loadItem(kind, id);
  if (!it) throw Object.assign(new Error(`That ${kind} is not there (it may have been deleted).`), { plain: true });
  const run = await openRun();
  glossa.ui.notice("Sending to Obsidian…");
  const ex = await exportItems(run, [it], false);
  if (ex.counts.skipped.length) throw Object.assign(new Error(`${ex.counts.skipped[0].path}: ${ex.counts.skipped[0].reason}`), { plain: true });
  const c = ex.conflicts[0];
  if (c) {
    const what = kind === "sermon" ? "sermon" : "note";
    const a = await glossa.ui.dialog({
      title: `This ${what} changed in both Glossa and Obsidian`,
      intro: `Nothing has been changed yet. In Glossa: ${plainText(c.yourExcerpt || "(empty)", 80)} In Obsidian: ${plainText(c.obsidianExcerpt || "(empty)", 80)}`.slice(0, 300),
      fields: [{
        id: "keep", type: "select", label: "Keep", default: "glossa",
        options: [{ value: "theirs", label: CHOICES.theirs!.label }, { value: "glossa", label: CHOICES.glossa!.label }, { value: "both", label: CHOICES.both!.label }],
        help: "Using Obsidian’s text replaces the note. Keeping Glossa’s rewrites the file. Keeping both saves the file’s text as a new note first.",
      }],
      ok: "Keep", cancel: "Not now",
    });
    if (!a) return;
    const message = (await run.resolveOne(kind, id, String(a.keep) as "glossa" | "theirs" | "both")).message;
    glossa.ui.notice(message);
    return;
  }
  const item = ex.items[0];
  glossa.ui.notice(sentText(item?.state ?? "", item?.path ? plainText(item.path, 120) : undefined));
}

// What "Choose what to export…" lists: notes, sermons, or both, whose title has the words.
export async function chooseExport(): Promise<Item[] | null> {
  const a = await glossa.ui.dialog({
    title: "Export to Obsidian",
    intro: "Choose which notes and sermons to write as Markdown files in your vault. Files that are already up to date are left as they are.",
    fields: [
      { id: "what", type: "select", label: "Export", default: "notes", options: [{ value: "notes", label: "Notes" }, { value: "sermons", label: "Sermons, lessons and studies" }, { value: "both", label: "Notes, sermons, lessons and studies" }] },
      { id: "words", type: "text", label: "Only those with these words in the title", help: "Leave empty to export all of them." },
    ],
    ok: "Export",
  });
  if (!a) return null;
  const all = await loadAll(a.what !== "sermons", a.what !== "notes");
  const words = String(a.words || "").trim().toLowerCase();
  return words ? all.filter((i) => i.title.toLowerCase().includes(words)) : all;
}

// importFrom: the folder to import from, chosen from the folders of the vault.
export async function chooseFolder(run: Run): Promise<string | null> {
  const folders = await run.vault.folders(400);
  const options = [{ value: ".", label: "(the whole vault)" }, ...folders.slice(0, 199).map((f) => ({ value: f, label: plainText(f, 78) }))];
  const a = await glossa.ui.dialog({
    title: "Import from another folder",
    intro: "Choose a folder in your vault. Its Markdown files come in as notes, with the folders inside it.",
    fields: [{ id: "folder", type: "select", label: "Folder", options, default: "." }],
    ok: "Import",
  });
  if (!a) return null;
  return a.folder === "." ? "" : String(a.folder || "");
}

