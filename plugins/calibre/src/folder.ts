// Reading a Calibre library folder, for books only. Each book has its own folder, "<Author>/<Title> (<number>)", holding its files and a
// metadata.opf file. Glossa only reads here (the folder:read permission): it never writes in Calibre's folder, which Calibre owns.

import { Entry, Format, Listing, fail } from "./api";

const PAGE = 40; // books shown at a time
const BUDGET_MS = 60000; // a look through the folder stops here and shows what it found

const unxml = (s: string): string =>
  s.replace(/&#x([0-9a-f]+);/gi, (_m, h: string) => String.fromCodePoint(parseInt(h, 16)))
    .replace(/&#(\d+);/g, (_m, d: string) => String.fromCodePoint(Number(d)))
    .replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, '"').replace(/&apos;/g, "'").replace(/&amp;/g, "&");

function all(xml: string, name: string): { attrs: string; text: string }[] {
  const out: { attrs: string; text: string }[] = [];
  const re = new RegExp("<" + name + "([ \n\r\t][^>]*)?>([^]*?)</" + name + ">", "g");
  let m: RegExpExecArray | null;
  while ((m = re.exec(xml))) out.push({ attrs: m[1] || "", text: unxml(m[2].trim()) });
  return out;
}

const meta = (xml: string, name: string): string => {
  const m = new RegExp('<meta[ \n\r\t][^>]*name="' + name + '"[^>]*content="([^"]*)"', "i").exec(xml) || new RegExp('<meta[ \n\r\t][^>]*content="([^"]*)"[^>]*name="' + name + '"', "i").exec(xml);
  return m ? unxml(m[1]) : "";
};

// The details Calibre keeps about a book in metadata.opf.
export function readOpf(xml: string): Partial<Entry> {
  const title = all(xml, "dc:title")[0]?.text || "";
  const isbn = all(xml, "dc:identifier").find((i) => /isbn/i.test(i.attrs))?.text || "";
  const date = all(xml, "dc:date")[0]?.text || "";
  return {
    title, authors: all(xml, "dc:creator").map((c) => c.text).filter(Boolean), publisher: all(xml, "dc:publisher")[0]?.text || "",
    year: Number(date.slice(0, 4)) || 0, isbn, language: all(xml, "dc:language")[0]?.text || "", series: meta(xml, "calibre:series"),
    seriesNo: meta(xml, "calibre:series_index").replace(/\.0+$/, ""),
  };
}

const FORMATS = ["epub", "pdf"];

// One book's folder as a list entry: its files Glossa reads, and what metadata.opf says.
async function book(path: string, id: number, name: string, author: string): Promise<Entry> {
  const files = await glossa.folder.list(path);
  let opf: Partial<Entry> = {};
  if (files.some((f) => f.name === "metadata.opf")) {
    try {
      opf = readOpf(await glossa.folder.read(path + "/metadata.opf"));
    } catch (e) {
      /* a book with no readable details is listed by its folder's name */
    }
  }
  const formats: Format[] = [];
  for (const ext of FORMATS) {
    const f = files.find((x) => !x.dir && x.name.toLowerCase().endsWith("." + ext));
    if (f) formats.push({ fmt: ext.toUpperCase(), href: f.path });
  }
  return { id, lib: "", title: opf.title || name, authors: opf.authors?.length ? opf.authors : [author], publisher: opf.publisher || "", year: opf.year || 0, isbn: opf.isbn || "",
    series: opf.series || "", seriesNo: opf.seriesNo || "", language: opf.language || "", formats };
}

const folderId = (name: string): { title: string; id: number } | null => {
  const m = /^(.*) \((\d+)\)$/.exec(name);
  return m ? { title: m[1], id: Number(m[2]) } : null;
};

// search looks through the library folder, author by author, for books whose author or title has every word typed. With nothing
// typed it shows the first books. It stops after one page of books or when its time is up.
export async function searchFolder(query: string): Promise<Listing> {
  const info = await glossa.folder.info();
  if (!info.chosen) throw fail("other", "no folder is chosen yet");
  if (info.problem) throw fail("other", info.problem);
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const started = Date.now();
  const entries: Entry[] = [];
  const authors = (await glossa.folder.list("")).filter((e) => e.dir && !e.name.startsWith("."));
  for (const a of authors) {
    if (entries.length >= PAGE || Date.now() - started > BUDGET_MS) break;
    let dirs;
    try {
      dirs = (await glossa.folder.list(a.path)).filter((d) => d.dir);
    } catch (e) {
      continue;
    }
    for (const d of dirs) {
      const f = folderId(d.name);
      if (!f) continue; // not one of Calibre's book folders
      const hay = (a.name + " " + f.title).toLowerCase();
      if (!words.every((w) => hay.includes(w))) continue;
      entries.push(await book(d.path, f.id, f.title, a.name));
      if (entries.length >= PAGE) break;
    }
  }
  return { entries, next: "" };
}
