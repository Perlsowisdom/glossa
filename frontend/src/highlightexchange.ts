// Export and import of highlights as Readium Annotations (.annotation) files, and the "Couldn't place" list
// of a book. Everything goes through highlight.export, highlight.import, highlight.unplaced and
// highlight.unplaced.remove; nothing is added until the person has seen the summary and said yes.

import { Message, pick, run, saveFile } from "./api";
import { ask } from "./ask";
import { button, clear, h } from "./dom";
import { icon } from "./icons";

export interface ImportSummary {
  title?: string;
  kind: "book" | "bible";
  count: number;
  about?: { title?: string };
  book?: { title: string };
  needs_book?: boolean;
  module?: string;
  added: number;
  already_there: number;
  unplaced: number;
  not_highlights?: number;
}

export interface ExportSummary {
  count: number;
  title: string;
  path?: string;
  quotes_left_out?: boolean;
}

export interface UnplacedRow {
  id: string;
  text: string;
  note?: string;
  reason: string;
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

// importSummary is what the person is asked about: how many highlights go in, and how many cannot be placed.
export function importSummary(r: ImportSummary, target: string): string[] {
  const lines = [r.added === 0 ? "Nothing new would be added." : `${plural(r.added, "highlight", "highlights")} would be added to ${target}.`];
  if (r.already_there > 0) lines.push(`${plural(r.already_there, "is", "are")} already there and stay as they are.`);
  if (r.unplaced > 0) lines.push(`${plural(r.unplaced, "highlight", "highlights")} could not be placed. ${r.unplaced === 1 ? "It goes" : "They go"} to the Couldn’t place list, where you can see the words.`);
  if (r.not_highlights) lines.push(`${plural(r.not_highlights, "bookmark", "bookmarks")} in the file ${r.not_highlights === 1 ? "is" : "are"} left out.`);
  return lines;
}

export function exportSummary(r: ExportSummary): string {
  const base = `${plural(r.count, "highlight", "highlights")} saved${r.path ? ` to ${r.path}` : ""}.`;
  return r.quotes_left_out ? `${base} This book’s licence does not allow its words in a file, so the file holds the places only.` : base;
}

export interface ExchangeScope {
  itemId?: string; // a book
  module?: string; // or a Bible
  title: string;
}

// exchangeBar: the Export and Import buttons, and (for a book) the Couldn't place list.
export function exchangeBar(scope: () => ExchangeScope | null, changed: () => void): HTMLElement {
  const msg = new Message();
  const unplaced = h("div", { class: "hl-unplaced" });
  const el = h("div", { class: "hl-exchange" });
  const exportBtn = button("Export highlights", () => void doExport(), { class: "link" });
  const importBtn = button("Import highlights", () => void doImport(), { class: "link" });
  el.append(h("div", { class: "row" }, exportBtn, importBtn),
    h("p", { class: "hint" }, "Export saves these highlights to a .annotation file that other reading apps can read. Import adds the highlights from such a file, after you confirm."),
    msg.el, unplaced);

  async function doExport() {
    const s = scope();
    if (!s) return;
    const path = await msg.attempt(() => saveFile("Save highlights", `${s.title.replace(/[^\p{L}\p{N} _-]+/gu, "").trim() || "highlights"}.annotation`, "annotation"));
    if (!path) return;
    const r = await msg.attempt(() => run<ExportSummary>("highlight.export", { ...(s.itemId ? { item_id: s.itemId } : { module: s.module }), path }));
    if (r) msg.ok(exportSummary(r));
  }

  async function doImport() {
    const s = scope();
    if (!s) return;
    const path = await msg.attempt(() => pick("file", "Choose a highlights file (.annotation)"));
    if (!path) return;
    const target = s.itemId ? { item_id: s.itemId } : { module: s.module };
    const pre = await msg.attempt(() => run<ImportSummary>("highlight.import", { path, ...target, preview: true }));
    if (!pre) return;
    const name = pre.title || pre.about?.title || "this file";
    const lines = importSummary(pre, s.title);
    if (pre.about?.title && s.itemId && pre.book && !sameTitle(pre.about.title, pre.book.title)) lines.unshift(`The file is for “${pre.about.title}”. Glossa will remember that it goes with “${pre.book.title}”.`);
    if (pre.added === 0 && pre.unplaced === 0) { msg.info(lines.join(" ")); return; }
    if (!await ask(`Import highlights from ${name}?`, lines.join(" "), "Import", false)) return;
    const done = await msg.attempt(() => run<ImportSummary>("highlight.import", { path, ...target, remember: !!s.itemId }));
    if (!done) return;
    msg.ok(`${plural(done.added, "highlight", "highlights")} added.${done.unplaced ? ` ${done.unplaced} could not be placed.` : ""}`);
    changed();
    document.dispatchEvent(new Event("glossa:marks-changed"));
    void drawUnplaced();
  }

  async function drawUnplaced() {
    const s = scope();
    if (!s) { clear(unplaced); return; }
    const rows = await msg.attempt(() => run<UnplacedRow[]>("highlight.unplaced", s.itemId ? { item_id: s.itemId } : { bible: true })) ?? [];
    if (rows.length === 0) { clear(unplaced); return; }
    const items = rows.map((r) => {
      const x = button("", async () => {
        if (await msg.attempt(() => run("highlight.unplaced.remove", { id: r.id })) !== undefined) void drawUnplaced();
      }, { class: "ghost-btn hl-x", "aria-label": "Remove this one from the list", title: "Remove" });
      x.append(icon("close"));
      return h("li", { class: "hl-row" }, h("span", { class: "hl-main" },
        h("span", { class: "hl-text" }, r.text ? `“${r.text.length > 220 ? `${r.text.slice(0, 220)}…` : r.text}”` : "(no words)"),
        h("span", { class: "hl-where" }, r.reason)), x);
    });
    clear(unplaced, h("h3", {}, `Couldn’t place (${rows.length})`), h("ul", { class: "hl-list" }, items));
  }

  void drawUnplaced();
  el.addEventListener("glossa:refresh-unplaced", () => void drawUnplaced());
  return el;
}

function sameTitle(a: string, b: string): boolean {
  const n = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, " ").trim();
  return n(a) === n(b);
}
