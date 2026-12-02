// Obsidian as a Glossa plugin: write notes and sermons into an Obsidian vault as Markdown files with front matter, bring the vault's
// Markdown files in as notes, and keep both in step. It only reads and writes files in the vault folder the person chose. See ../README.md.

import { chooseExport, chooseFolder, exclusive, exportItems, importFolder, resolve, saveLastExport, saveLastImport, sendOne, syncAll } from "./flows";
import { Kind } from "./model";
import { Last, Links, get, put, subfolderOf } from "./state";
import { openRun } from "./run";
import { exportLines, importLines, lastExportLine, lastImportLine, linkedLine, plainText, vaultLine } from "./words";

const report = (lines: string[]) => put("report", lines);

// say shows the first sentence as a notice (a notice is short); the whole answer stays on the card.
function say(lines: string[]) {
  const t = lines.join(" ");
  glossa.ui.notice(t.length > 190 ? lines[0] : t);
}

async function ready(): Promise<boolean> {
  const info = await glossa.folder.info();
  return info.chosen && !info.problem;
}

async function check(): Promise<void> {
  const info = await glossa.folder.info();
  if (!info.chosen) throw Object.assign(new Error("Choose your Obsidian vault folder first, in this plugin’s settings."), { plain: true });
  if (info.problem) throw Object.assign(new Error(info.problem), { plain: true });
  const sub = subfolderOf(await get<string>("subfolder"));
  glossa.ui.notice(`Ready. Notes and sermons go into the “${plainText(sub.shown, 60)}” folder of your vault.`);
}

async function exportChosen(): Promise<void> {
  const list = await chooseExport();
  if (!list) return;
  const run = await openRun();
  glossa.ui.notice("Exporting…");
  const ex = await exportItems(run, list, false);
  const lines = exportLines(ex.counts);
  await report(lines);
  await saveLastExport(ex.counts);
  say(lines);
}

async function importFrom(folder: string | null): Promise<void> {
  const run = await openRun();
  if (folder === null) folder = run.sub;
  glossa.ui.notice("Reading the vault…");
  const r = await importFolder(run, folder);
  const lines = importLines(r.out);
  await report(lines);
  await saveLastImport(r.out);
  say(lines);
}

async function importOther(): Promise<void> {
  const run = await openRun();
  const folder = await chooseFolder(run);
  if (folder === null) return;
  await importFrom(folder);
}

async function status(): Promise<StatusLine[]> {
  const info = await glossa.folder.info();
  if (!info.chosen) return [{ text: "Choose your Obsidian vault folder above to begin.", tone: "warn" }];
  if (info.problem) return [{ text: info.problem, tone: "problem" }];
  let shown: string;
  try {
    shown = subfolderOf(await get<string>("subfolder")).shown;
  } catch (e) {
    return [{ text: (e as Error).message, tone: "problem" }];
  }
  const lines: StatusLine[] = [{ text: vaultLine(info.path, info.name, shown), tone: "ok" }];
  lines.push({ text: lastExportLine(await get<Last>("lastExport")), tone: "ok" }, { text: lastImportLine(await get<Last>("lastImport")), tone: "ok" });
  const kept = await get<string>("vaultId");
  if (!kept || kept === info.id) {
    const n = (await Links.load()).all().length;
    if (n) lines.push({ text: linkedLine(n), tone: "ok" });
  }
  const rep = (await get<string[]>("report")) || [];
  for (const l of rep) if (typeof l === "string" && l && l.length <= 200) lines.push({ text: l, tone: "ok" });
  return lines;
}

glossa.register({
  ready,

  async menu(call) {
    if (call.id !== "send") return;
    if (call.where !== "note" && call.where !== "sermon") throw Object.assign(new Error("This goes on a note or a sermon."), { plain: true });
    const kind: Kind = call.where;
    return exclusive(() => sendOne(kind, call.itemId!));
  },

  async button(call) {
    return exclusive(async () => {
      switch (call.id) {
        case "check": return check();
        case "exportChosen": return exportChosen();
        case "import": return importFrom(null);
        case "importOther": return importOther();
        case "importAll": return importFrom("");
      }
    });
  },

  async status() {
    return status();
  },

  async sync(call) {
    return exclusive(() => syncAll(call.reason));
  },

  async resolve(call) {
    if (call.kind !== "note" && call.kind !== "sermon") return;
    const kind: Kind = call.kind;
    await exclusive(() => resolve(kind, call.itemId, call.choice));
  },
});
