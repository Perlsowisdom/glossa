// The plain words of an export, an import and the card: what each did, when they last ran, and how to settle a note that changed both in
// Glossa and in its file. Each is a few sentences; the card shows each sentence on its own line.

import { Last } from "./state";

export const plural = (n: number, one: string, many: string): string => (n === 1 ? `1 ${one}` : `${n} ${many}`);

// plainText makes a title or path fit the checks every word a plugin shows goes through: no code-like names (a file called my_note.md is shown
// as "my note.md"), no markup.
export function plainText(s: string, max = 100): string {
  // A bare "null" or "undefined" would pass for a code value: it is shown with a capital.
  const t = (s || "").replace(/_/g, " ").replace(/[<>&]/g, "").replace(/\b(undefined|null|NaN)\b/g, (w) => w[0].toUpperCase() + w.slice(1)).replace(/\s+/g, " ").trim();
  if (!t) return "(untitled)";
  const r = Array.from(t);
  return r.length > max ? r.slice(0, max - 1).join("") + "…" : t;
}

export const plainTitle = (s: string): string => plainText(s, 100);

// The three choices of a note that changed in both places, in Obsidian's words.
export const CHOICES: Partial<Record<"glossa" | "theirs" | "both", { label: string; hint?: string }>> = {
  theirs: { label: "Use Obsidian’s text", hint: "Replaces the note in Glossa with the text in the file." },
  glossa: { label: "Keep Glossa’s text", hint: "Keeps the note and rewrites the file from it." },
  both: { label: "Keep both", hint: "Puts the file’s text in a new note, then rewrites the file from Glossa’s note." },
};

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

function when(at: string): string {
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return "";
  const two = (n: number) => (n < 10 ? "0" + n : String(n));
  return ` ${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}, ${two(d.getHours())}:${two(d.getMinutes())}`;
}

export function vaultLine(path: string, name: string, shown: string): string {
  const full = `Vault: ${path}. Notes and sermons go to the “${shown}” folder in it.`;
  return plainText(full.length <= 200 ? full : `Vault: ${name}. Notes and sermons go to the “${shown}” folder in it.`, 200);
}

export function lastExportLine(e: Last | null): string {
  return e ? `Last exported${when(e.at)}: ${plural(e.written ?? 0, "file", "files")} written, ${e.unchanged} already up to date.` : "Nothing exported yet.";
}

export function lastImportLine(i: Last | null): string {
  return i ? `Last imported${when(i.at)}: ${plural(i.created ?? 0, "note", "notes")} made, ${i.updated ?? 0} updated, ${i.unchanged} already up to date.` : "Nothing imported yet.";
}

export const linkedLine = (n: number): string => `${plural(n, "note or sermon is", "notes and sermons are")} linked to files.`;

export interface ExportCounts {
  folder: string;
  written: number;
  updated: number;
  unchanged: number;
  pulled: number;
  obsidianNewer: number;
  conflicts: number;
  skipped: { path: string; reason: string }[];
  more: boolean;
}

export const newExportCounts = (folder: string): ExportCounts => ({ folder, written: 0, updated: 0, unchanged: 0, pulled: 0, obsidianNewer: 0, conflicts: 0, skipped: [], more: false });

// skippedLine: the first few files that were left out, and why.
function skippedList(list: { path: string; reason: string }[]): string {
  return list.slice(0, 3).map((s) => `${s.path} (${s.reason})`).join("; ") + (list.length > 3 ? "; and more" : "");
}

export function conflictsLine(n: number): string {
  return `${plural(n, "note", "notes")} changed in both Glossa and Obsidian and ${n === 1 ? "was" : "were"} left as ${n === 1 ? "it is" : "they are"}. Sync with Obsidian now lists ${n === 1 ? "it" : "them"} so you can choose.`;
}

// exportLines: what an export did.
export function exportLines(r: ExportCounts): string[] {
  const did = [r.written ? plural(r.written, "file made", "files made") : "", r.updated ? plural(r.updated, "file updated", "files updated") : "",
    r.unchanged ? `${r.unchanged} already up to date` : ""].filter(Boolean);
  const out = [did.length ? `${did.join(", ")} in “${r.folder}”.` : "Nothing was written."];
  if (r.obsidianNewer) out.push(`${plural(r.obsidianNewer, "file has", "files have")} newer changes made in Obsidian and ${r.obsidianNewer === 1 ? "was" : "were"} left alone. Importing brings ${r.obsidianNewer === 1 ? "it" : "them"} in.`);
  if (r.conflicts) out.push(conflictsLine(r.conflicts));
  if (r.skipped.length) out.push(`${plural(r.skipped.length, "item was", "items were")} skipped: ${skippedList(r.skipped)}.`);
  if (r.more) out.push("That took a while, so it stopped. Do it again to carry on.");
  return out;
}

export interface ImportCountsOut {
  folder: string;
  files: number;
  created: number;
  updated: number;
  unchanged: number;
  glossaNewer: number;
  links: number;
  embeds: number;
  conflicts: number;
  skipped: { path: string; reason: string }[];
  notes: string[];
  more: boolean;
}

export function importLines(r: ImportCountsOut): string[] {
  if (r.files === 0 && !r.skipped.length) return [`There are no Markdown files in “${r.folder}”.`];
  const out = [`${plural(r.created, "note", "notes")} made, ${r.updated} updated, ${r.unchanged} already up to date.`];
  if (r.links) out.push(`${plural(r.links, "[[link]] was", "[[links]] were")} turned into plain words.`);
  if (r.embeds) out.push(`${plural(r.embeds, "embed (![[…]]) was", "embeds (![[…]]) were")} left as text, because a note cannot show another note or a picture inside it.`);
  if (r.glossaNewer) out.push(`${plural(r.glossaNewer, "note has", "notes have")} newer changes in Glossa and ${r.glossaNewer === 1 ? "was" : "were"} left alone. Exporting sends ${r.glossaNewer === 1 ? "it" : "them"}.`);
  if (r.conflicts) out.push(conflictsLine(r.conflicts));
  if (r.skipped.length) out.push(`${plural(r.skipped.length, "file was", "files were")} skipped: ${skippedList(r.skipped)}.`);
  for (const n of r.notes.slice(0, 3)) out.push(n + ".");
  if (r.more) out.push("That took a while, so it stopped. Import again to carry on.");
  return out;
}

// sentText: what a single send said, in a few words.
export function sentText(state: string, path?: string): string {
  switch (state) {
    case "written": return `Sent to Obsidian${path ? ` as ${path}` : ""}.`;
    case "updated": return "Updated in Obsidian.";
    case "unchanged": return "Already up to date in Obsidian.";
    case "obsidian_newer": return "The file in Obsidian has newer changes than this. Nothing was changed; import it from this plugin’s settings, or sync.";
    default: return "Done.";
  }
}

// syncLines: what a sync that was not a plain count did, for the card.
export function syncLines(r: { written: number; updated: number; pulled: number; imported: ImportCountsOut | null; skipped: { path: string; reason: string }[]; more: boolean }): string[] {
  const out: string[] = [];
  const there = r.written + r.updated;
  const here = (r.imported ? r.imported.created + r.imported.updated : 0) + r.pulled;
  out.push(there || here ? `${plural(there, "file", "files")} written in Obsidian, ${plural(here, "note", "notes")} brought in or updated in Glossa.` : "Everything is up to date.");
  if (r.imported && r.imported.embeds) out.push(`${plural(r.imported.embeds, "embed (![[…]]) was", "embeds (![[…]]) were")} left as text.`);
  if (r.skipped.length) out.push(`${plural(r.skipped.length, "item was", "items were")} skipped: ${skippedList(r.skipped)}.`);
  if (r.more) out.push("That took a while, so it stopped. Sync again to carry on.");
  return out;
}
