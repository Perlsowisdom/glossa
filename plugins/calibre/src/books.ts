// Adding books: search Calibre, choose books and which file of each (EPUB or PDF), and Glossa adds them the way it adds any book
// (glossa.books.add). A book with no EPUB or PDF is shown and said so; nothing in Calibre is ever changed.

import { Catalogue, Entry, Format, Listing, fail } from "./api";
import { searchFolder } from "./folder";
import { FORMAT, plain, syncBook } from "./highlights";
import { highlightMode, server, way } from "./state";

// say shows a notice in plain words, no longer than a notice may be.
export function say(text: string): void {
  const t = String(text).replace(/_/g, " ").replace(/[<>&]/g, "").replace(/\s+/g, " ").trim();
  glossa.ui.notice(t.length > 200 ? t.slice(0, 199) + "…" : t);
}

const PAGE = 50; // books in one list the person chooses from (a form holds up to 60 rows)
const ADDABLE = ["EPUB", "PDF"];
const NONE = "none";

const wanted = (e: Entry): Format[] => ADDABLE.map((f) => e.formats.find((x) => x.fmt === f)).filter((f): f is Format => !!f);

const byline = (e: Entry): string => plain(e.title + (e.authors.length ? " by " + e.authors.join(", ") : ""), 80);

export const fileName = (e: Entry, f: Format): string => plain(e.title, 100).replace(/[\/:*?"<>|]/g, " ") + "." + f.fmt.toLowerCase();

// Hands one chosen book to Glossa: downloads (or reads) the file, adds it, and links the library book to the Calibre one.
async function addOne(cat: Catalogue | null, e: Entry, f: Format): Promise<{ bookId: string; added: boolean }> {
  const file = cat ? await cat.file(f) : await glossa.folder.readBytes(f.href);
  const res = await glossa.books.add({
    file, name: cat ? fileName(e, f) : f.href.split("/").pop() || fileName(e, f), title: e.title, authors: e.authors, publisher: e.publisher || undefined,
    year: e.year || undefined, isbn: e.isbn || undefined, series: e.series || undefined, seriesNo: e.seriesNo || undefined, language: e.language || undefined,
  });
  await glossa.links.set("book", res.bookId, {
    outsideId: `${e.lib}/${e.id}`, extra: { lib: e.lib, id: e.id, fmt: f.fmt, t: e.title, via: cat ? "server" : "folder" },
  });
  return { bookId: res.bookId, added: res.added };
}

export async function addFlow(): Promise<void> {
  const viaFolder = (await way()) === "folder";
  const ask = await glossa.ui.dialog({
    title: "Add books from Calibre",
    intro: "Search your Calibre library by title or author. Leave it empty to see the newest books first.",
    fields: [{ id: "query", type: "text", label: "Search" }],
    ok: "Search",
  });
  if (!ask) return;
  const query = String(ask.query || "").trim();
  const cat = viaFolder ? null : new Catalogue(await server());
  let list: Listing = cat ? await cat.search(query) : await searchFolder(query);
  for (;;) {
    const entries = list.entries.slice(0, PAGE);
    if (!entries.length) return say("Calibre has no books for that search.");
    const rows = entries.map((e) => {
      const f = wanted(e);
      return { id: String(e.id), label: byline(e), value: "", options: f.length ? f.map((x) => ({ value: x.fmt, label: "Add the " + x.fmt })) : [{ value: NONE, label: "No EPUB or PDF, so it can’t be added" }] };
    });
    const answer = await glossa.ui.dialog({
      title: "Choose books to add",
      intro: "Choose a file for each book you want in Glossa. Books left out stay only in Calibre. A book with no EPUB or PDF can’t be added.",
      fields: [
        { id: "books", type: "mapping", label: "Books", emptyLabel: "Leave out", rows },
        ...(list.next ? [{ id: "more", type: "checkbox" as const, label: "Show the next books instead", default: false }] : []),
      ],
      ok: "Add",
    });
    if (!answer) return;
    if (answer.more && cat && list.next) {
      list = await cat.page(list.next);
      continue;
    }
    const picked = (answer.books || {}) as Record<string, string>;
    const chosen = entries.filter((e) => ADDABLE.includes(picked[String(e.id)]));
    if (!chosen.length) return say("No books were chosen.");
    let added = 0, had = 0;
    const done: { bookId: string; e: Entry; fmt: string }[] = [];
    for (const e of chosen) {
      const f = e.formats.find((x) => x.fmt === picked[String(e.id)])!;
      const r = await addOne(cat, e, f);
      if (r.added) added++;
      else had++;
      done.push({ bookId: r.bookId, e, fmt: f.fmt });
    }
    say(`${added === 1 ? "1 book was" : added + " books were"} added to Glossa` + (had ? `; ${had === 1 ? "1 was" : had + " were"} already there.` : "."));
    // the highlights Calibre has for the books just added come across straight away
    if (cat && (await highlightMode()) !== "off") {
      const out: SyncResult = { checked: 0, updatedThere: 0, updatedHere: 0, conflicts: [], changed: [] };
      for (const d of done) {
        if (d.fmt !== FORMAT) continue;
        try {
          await syncBook(cat.client, { bookId: d.bookId, lib: d.e.lib, id: d.e.id, fmt: d.fmt, title: d.e.title }, await highlightMode(), out);
        } catch (err) {
          console.log("highlights of one book could not be read: " + String((err as Error).message));
        }
      }
      if (out.updatedHere) say(out.updatedHere === 1 ? "1 highlight from Calibre was added." : `${out.updatedHere} highlights from Calibre were added.`);
    }
    return;
  }
}
