// Your data: export and import in open formats, backups now, and the automatic backup schedule.

import { ask } from "../ask";
import { Message, pick, run } from "../api";
import { chip, segmented, segmentedValue, setSegmented, settingRow, switchInput } from "../controls";
import { button, clear, h } from "../dom";

const TYPES: [string, string][] = [
  ["note", "Notes"], ["highlight", "Highlights"], ["list", "Lists"], ["collection", "Collections"],
  ["reading_plan", "Reading plans"], ["document", "Documents and sermons"],
];

interface BackupInfo { path: string; bytes: number; scheduled?: boolean; time?: string }
interface Schedule { every: string; keep: number; dir?: string }

function counts(c: Record<string, number> | undefined): string {
  const parts = Object.entries(c ?? {}).filter(([, n]) => n > 0).map(([t, n]) => `${n} ${t.replace("_", " ")}`);
  return parts.length ? parts.join(", ") : "nothing";
}

function size(bytes: number): string {
  return bytes > 1 << 20 ? `${(bytes / (1 << 20)).toFixed(1)} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

export function dataSection(): { el: HTMLElement; show: () => void } {
  const msg = new Message();
  const boxes = TYPES.map(([value, label]) => {
    return chip({ label, value, checked: true });
  });
  const history = switchInput(false, () => {});
  const every = segmented<string>({ label: "Automatic backups", options: [["off", "Off"], ["daily", "Daily"], ["weekly", "Weekly"]], value: "off", onChange: () => {} });
  const keep = h("input", { type: "number", min: "1", max: "100", value: "7", id: "backup-keep" }) as HTMLInputElement;
  const list = h("ul", { class: "plain" });

  const chosen = () => boxes.map((b) => b.querySelector("input") as HTMLInputElement).filter((b) => b.checked).map((b) => b.value);

  async function exportTo(kind: "folder" | "zip") {
    const dir = await msg.attempt(() => pick("folder", kind === "zip" ? "Folder for the .zip file" : "Folder for the export"));
    if (!dir) return;
    const path = kind === "zip" ? `${dir}/glossa-export-${new Date().toISOString().slice(0, 10)}.zip` : dir;
    msg.info("Exporting…");
    const r = await msg.attempt(() => run<{ path: string; counts: Record<string, number> }>("export.data",
      { path, types: chosen(), history: history.checked }));
    if (r) msg.ok(`Exported ${counts(r.counts)} to ${r.path}.`);
  }

  async function importFrom(kind: "file" | "folder") {
    const path = await msg.attempt(() => pick(kind, kind === "file" ? "Choose an export .zip" : "Choose an export folder"));
    if (!path) return;
    if (!(await ask("Merge this export into your library?", "Anything that is already here and also in the export is replaced by the export's copy. Every change is recorded in the history.", "Merge", false))) return;
    msg.info("Importing…");
    const r = await msg.attempt(() => run<{ created: Record<string, number>; updated: Record<string, number> }>("import.data", { path }));
    if (r) msg.ok(`Imported: created ${counts(r.created)}; updated ${counts(r.updated)}.`);
  }

  async function backupNow() {
    msg.info("Backing up…");
    const r = await msg.attempt(() => run<{ path: string; bytes: number }>("backup.create"));
    if (r) {
      msg.ok(`Backed up ${size(r.bytes)} to ${r.path}.`);
      refresh();
    }
  }

  async function saveSchedule() {
    const n = Number(keep.value);
    if (await msg.attempt(() => run("backup.settings.set", { every: segmentedValue(every), keep: n >= 1 && n <= 100 ? n : 7 }))) {
      msg.ok(segmentedValue(every) === "off" ? "Automatic backups are off." : `Backing up ${segmentedValue(every)}, keeping ${keep.value} copies.`);
      await msg.attempt(() => run("backup.auto"));
      refresh();
    }
  }

  async function refresh() {
    const s = await msg.attempt(() => run<Schedule>("backup.settings.get"));
    if (s) {
      setSegmented(every, s.every || "off");
      if (s.keep) keep.value = String(s.keep);
    }
    const copies = await msg.attempt(() => run<BackupInfo[]>("backup.list"));
    if (!copies) return;
    clear(list, ...(copies.length ? copies.slice(0, 10).map((c) => h("li", {},
      h("code", {}, c.path), " ", h("span", { class: "hint" },
        `${size(c.bytes)}${c.time ? ", " + new Date(c.time).toLocaleString() : ""}${c.scheduled ? ", scheduled" : ""}`)))
      : [h("li", { class: "hint" }, "No backups yet.")]));
  }

  const el = h("div", { class: "data-page" },
    h("h3", { id: "data-h" }, "Export and import"),
    h("div", { class: "settings-card" },
      h("fieldset", { class: "setting-block" }, h("legend", {}, "What to export"), h("div", { class: "chip-row" }, boxes),
        h("p", { class: "hint" }, "Markdown and JSON, in open formats that other tools can read.")),
      settingRow("Include the change history", undefined, history),
      settingRow("Export", "To a folder, or as one .zip file.",
        h("div", { class: "row wrap" }, button("Export to a folder", () => exportTo("folder"), { class: "primary" }), button("Export as .zip", () => exportTo("zip")))),
      settingRow("Import", "Merge an export into this library. Glossa asks first.",
        h("div", { class: "row wrap" }, button("Import a .zip", () => importFrom("file")), button("Import a folder", () => importFrom("folder"))))),
    h("h3", {}, "Backups"),
    h("div", { class: "settings-card" },
      settingRow("Back up now", "A complete copy of your library database, made safely while Glossa runs.", button("Back up now", backupNow)),
      settingRow("Automatic backups", undefined, every),
      settingRow("Copies to keep", undefined, h("div", { class: "row wrap" }, keep, button("Save schedule", saveSchedule)), "backup-keep"),
      h("div", { class: "setting-block" }, list)),
    msg.el);

  return { el, show: refresh };
}
