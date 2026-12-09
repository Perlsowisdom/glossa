// Finding books in the person's BookFusion library: adding one to Glossa, and matching a book Glossa already has. Nothing is ever
// matched silently: the person always picks the book, or "none of these".

import { HOST, authed, bad, fail, hostOf, listOf } from "./api";
import { BookLink, linkedBooks, needToken, plain, put, saveBook, say } from "./state";
import { syncBook } from "./sync";

const PAGE = 20; // books in one list the person chooses from
const NONE = "none";

export interface BFBook {
  id: number | string;
  title?: string;
  authors?: unknown;
  format?: string;
  formats?: unknown;
  language?: string;
  published_at?: string;
  series?: unknown;
  summary?: string;
}

const formatsOf = (b: BFBook): ("epub" | "pdf")[] => {
  const all = ([] as unknown[]).concat(b.formats || [], b.format || []).map((x) => String(typeof x === "object" && x ? (x as { name?: string; format?: string }).name || (x as { format?: string }).format || "" : x).toLowerCase());
  const out: ("epub" | "pdf")[] = [];
  if (all.some((f) => f.includes("epub"))) out.push("epub");
  if (all.some((f) => f.includes("pdf"))) out.push("pdf");
  return out;
};

const authorsOf = (b: BFBook): string[] => {
  const a = b.authors;
  if (Array.isArray(a)) return a.map((x) => String(typeof x === "object" && x ? (x as { name?: string }).name || "" : x)).filter(Boolean);
  return a ? String(a).split(/\s*,\s*/).filter(Boolean) : [];
};

const byline = (b: BFBook): string => plain((b.title || "(untitled)") + (authorsOf(b).length ? " by " + authorsOf(b).join(", ") : ""), 80);

async function search(tk: string, query: string, page: number): Promise<{ books: BFBook[]; more: boolean }> {
  const r = await authed("POST", "/api/user/books/search", { query: query || undefined, page, per_page: PAGE }, tk);
  if (!r.ok) throw bad(r, "BookFusion didn’t give its list of books");
  const books = listOf(r.json, "books") as BFBook[];
  const total = Number(r.headers["total-count"]);
  return { books, more: total ? page * PAGE < total : books.length >= PAGE };
}

const fileName = (b: BFBook, fmt: string): string => plain(b.title || "book", 100).replace(/[\/:*?"<>|]/g, " ") + "." + fmt;

// The file for one book: BookFusion gives an address, and the plugin downloads it from there. It may only come from BookFusion's own host,
// which is the only one the plugin declared; a file stored anywhere else is refused in words rather than fetched.
async function download(tk: string, b: BFBook, fmt: string): Promise<SyncBytes> {
  const r = await authed("POST", `/api/user/books/${encodeURIComponent(String(b.id))}/download`, { content_type: fmt }, tk);
  const url = r.ok && r.json && String(r.json.url || "");
  if (!url) throw bad(r, "BookFusion didn’t give a download address");
  const host = hostOf(url);
  if (host !== HOST) throw fail("other", `the file is kept at ${host || "an address Glossa can’t read"}, which this plugin hasn’t been allowed to use`);
  const got = await glossa.net.download(url, { headers: { Authorization: "Bearer " + tk } });
  if (!got.ok || !got.bytes) throw fail("other", `the download gave status ${got.status}`);
  return got.bytes;
}

export async function addFlow(): Promise<void> {
  const tk = await needToken();
  const ask = await glossa.ui.dialog({
    title: "Add a book from BookFusion",
    intro: "Search your BookFusion library by title or author. Leave it empty to see your books.",
    fields: [{ id: "query", type: "text", label: "Search" }],
    ok: "Search",
  });
  if (!ask) return;
  const query = String(ask.query || "").trim();
  const linked = new Map((await linkedBooks()).map((b) => [b.bfId, b]));
  let page = 1;
  for (;;) {
    const { books, more } = await search(tk, query, page);
    if (!books.length) return say(page > 1 ? "There are no more books." : "BookFusion has no books for that search.");
    const rows = books.map((b) => {
      const f = formatsOf(b);
      const here = linked.has(String(b.id));
      return {
        id: String(b.id), label: byline(b), value: "",
        options: here ? [{ value: NONE, label: "Already in Glossa" }] : f.length ? f.map((x) => ({ value: x, label: "Add the " + x.toUpperCase() })) : [{ value: NONE, label: "No EPUB or PDF, so it can’t be added" }],
      };
    });
    const answer = await glossa.ui.dialog({
      title: "Choose books to add",
      intro: "Choose a file for each book you want in Glossa. Books left out stay only in BookFusion. A book with no EPUB or PDF can’t be added.",
      fields: [
        { id: "books", type: "mapping", label: "Books", emptyLabel: "Leave out", rows },
        ...(more || page > 1 ? [{ id: "more", type: "checkbox" as const, label: more ? "Show the next books instead" : "Back to the first books instead", default: false }] : []),
      ],
      ok: "Add",
    });
    if (!answer) return;
    if (answer.more) {
      page = more ? page + 1 : 1;
      continue;
    }
    const picked = (answer.books || {}) as Record<string, string>;
    const chosen = books.filter((b) => (picked[String(b.id)] === "epub" || picked[String(b.id)] === "pdf") && !linked.has(String(b.id)));
    if (!chosen.length) return say("No books were chosen.");
    let added = 0, had = 0;
    const done: BookLink[] = [];
    for (const b of chosen) {
      const fmt = picked[String(b.id)] as "epub" | "pdf";
      const file = await download(tk, b, fmt);
      const year = Number(String(b.published_at || "").slice(0, 4)) || undefined;
      const res = await glossa.books.add({
        file, name: fileName(b, fmt), title: b.title, authors: authorsOf(b), year, language: b.language || undefined,
        series: typeof b.series === "string" ? b.series : (b.series as { name?: string } | null)?.name || undefined,
      });
      if (res.added) added++;
      else had++;
      const link: BookLink = { bookId: res.bookId, bfId: String(b.id), fmt, title: b.title || "", lastSync: 0 };
      await saveBook(link);
      done.push(link);
    }
    say(`${added === 1 ? "1 book was" : added + " books were"} added to Glossa` + (had ? `; ${had === 1 ? "1 was" : had + " were"} already there and is now linked.` : "."));
    // what BookFusion already has for the books just added (highlights and the place in the book) comes across straight away
    const out: SyncResult = { checked: 0, updatedThere: 0, updatedHere: 0, conflicts: [], changed: [] };
    for (const l of done) {
      try {
        await syncBook(l, tk, out);
      } catch (e) {
        console.log("one new book could not be synced yet: " + String((e as Error).message));
      }
    }
    if (out.updatedHere) say(out.updatedHere === 1 ? "1 thing from BookFusion was added: a highlight or your place." : `${out.updatedHere} things from BookFusion were added: highlights or your place.`);
    return;
  }
}

// The title of a library book, found by its id.
async function titleOf(bookId: string): Promise<string> {
  for (let offset = 0; offset < 20000; offset += 500) {
    const page = await glossa.items.books({ limit: 500, offset });
    const hit = page.find((x) => x.id === bookId);
    if (hit) return hit.title;
    if (page.length < 500) break;
  }
  return "";
}

// "Find in BookFusion…": search by title and let the person pick the match, or none. Never a silent match.
export async function findFlow(bookId: string | undefined): Promise<void> {
  if (!bookId) return say("Choose a book first.");
  const tk = await needToken();
  const have = await glossa.links.get("book", bookId);
  if (have) {
    const a = await glossa.ui.dialog({
      title: "This book is linked to BookFusion",
      intro: "Its highlights and your place in it are kept in step. You can stop that; nothing in BookFusion or in Glossa is deleted.",
      fields: [{ id: "unlink", type: "checkbox", label: "Stop syncing this book with BookFusion", default: false }],
      ok: "OK",
    });
    if (a && a.unlink) {
      await glossa.links.remove("book", bookId);
      for (const r of await glossa.links.list("highlight", { prefix: bookId + "/" })) await glossa.links.remove("highlight", r.itemId);
      say("This book is no longer synced with BookFusion.");
    }
    return;
  }
  const title = await titleOf(bookId);
  const ask = await glossa.ui.dialog({
    title: "Find this book in BookFusion",
    intro: "Glossa searches your BookFusion library for this title. You choose the match; nothing is matched on its own.",
    fields: [{ id: "query", type: "text", label: "Search", default: title }],
    ok: "Search",
  });
  if (!ask) return;
  const query = String(ask.query || "").trim();
  let page = 1;
  for (;;) {
    const { books, more } = await search(tk, query, page);
    if (!books.length) return say("BookFusion has no books for that search.");
    const pick = await glossa.ui.dialog({
      title: "Which one is it?",
      intro: "Choose the book in BookFusion that is the same as this one, or none of them.",
      fields: [
        { id: "match", type: "select", label: "Match", default: NONE, options: [{ value: NONE, label: "None of these" }, ...books.map((b) => ({ value: String(b.id), label: byline(b) }))] },
        ...(more || page > 1 ? [{ id: "more", type: "checkbox" as const, label: more ? "Show the next books instead" : "Back to the first books instead", default: false }] : []),
      ],
      ok: "Link",
    });
    if (!pick) return;
    if (pick.more) {
      page = more ? page + 1 : 1;
      continue;
    }
    const id = String(pick.match || NONE);
    if (id === NONE) return say("Nothing was linked.");
    const b = books.find((x) => String(x.id) === id);
    if (!b) return;
    const taken = (await linkedBooks()).find((l) => l.bfId === id);
    if (taken) return say("That BookFusion book is already linked to another book in Glossa.");
    const shown = await glossa.reading.position(bookId); // what the library book is, when Glossa knows; else the format BookFusion has
    const fmt: "epub" | "pdf" = shown && shown.format === "pdf" ? "pdf" : shown && shown.format === "epub" ? "epub" : formatsOf(b)[0] || "epub";
    const link: BookLink = { bookId, bfId: id, fmt, title: b.title || title, lastSync: 0 };
    await saveBook(link);
    await put("last", "");
    say("This book is linked to BookFusion.");
    const out: SyncResult = { checked: 0, updatedThere: 0, updatedHere: 0, conflicts: [], changed: [] };
    try {
      await syncBook(link, tk, out);
    } catch (e) {
      console.log("the new link could not be synced yet: " + String((e as Error).message));
    }
    return;
  }
}
