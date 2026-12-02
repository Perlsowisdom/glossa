// How a source becomes a note. The note holds a line saying where the highlights came from, then each highlight as a quote with
// the reader's own note under it, its place in the source and a link back to Readwise, in the order they stand in the source.

import { Highlight, Source, Tag } from "./api";

const MAX_TAG_LEN = 40; // what a note accepts
const MAX_TAGS = 30;
const NOTE_TAG = "readwise";
const MAX_TITLE_LEN = 200;

// Meta is what is kept about a source so its note can be rebuilt without asking Readwise again. The names are the ones the
// Go connection kept, so what it left behind is read as it is.
export interface Meta {
  title: string;
  author?: string;
  category?: string;
  readwise_url?: string;
  source_url?: string;
  doc_note?: string;
  tags?: string[];
}

// HL is a kept highlight.
export interface HL {
  id: string;
  block: string;
  loc: number;
  at: string;
  updatedAt: string;
}

const runes = (s: string): string[] => [...s];

export function webURL(u: string | undefined): string {
  const t = (u || "").trim();
  return (t.startsWith("https://") || t.startsWith("http://")) && !/[ ()<>\n]/.test(t) ? t : "";
}

const tagName = (t: Tag): string => (typeof t === "string" ? t : (t && t.name) || "");

export function metaOf(s: Source): Meta {
  const title = (s.title || "").trim() || (s.readable_title || "").trim();
  const m: Meta = { title, author: (s.author || "").trim(), category: s.category || "", readwise_url: webURL(s.readwise_url), source_url: webURL(s.source_url), doc_note: (s.document_note || "").trim() };
  const tags = (s.book_tags || []).map(tagName);
  if (tags.length) m.tags = tags;
  return m;
}

// noteTitle is "Title — Author", or the title alone.
export function noteTitle(m: Meta): string {
  let t = m.title || "Untitled source";
  if (m.author) t += " — " + m.author;
  const r = runes(t);
  return r.length > MAX_TITLE_LEN ? r.slice(0, MAX_TITLE_LEN).join("") : t;
}

// noteTags is "readwise" and the source's own tags, made to fit what a note takes.
export function noteTags(m: Meta): string[] {
  const seen = new Set<string>([NOTE_TAG]);
  const out = [NOTE_TAG];
  for (const raw of m.tags || []) {
    let t = raw.split(",").join(" ").split(/\s+/).filter(Boolean).join(" ").toLowerCase();
    const r = runes(t);
    if (r.length > MAX_TAG_LEN) t = r.slice(0, MAX_TAG_LEN).join("").trim();
    if (!t || seen.has(t) || out.length >= MAX_TAGS) continue;
    seen.add(t);
    out.push(t);
  }
  return out;
}

function quote(text: string): string {
  return text.trim().split("\r\n").join("\n").split("\n").map((l) => ("> " + l).replace(/ +$/, "")).join("\n");
}

function place(h: Highlight): string {
  const loc = h.location === null || h.location === undefined ? "" : String(h.location).trim();
  if (loc === "" || loc === "0" || loc === "null") return "";
  if (h.location_type === "page") return "Page " + loc;
  if (h.location_type === "location") return "Location " + loc;
  return "";
}

// blockOf is one highlight as Markdown.
function blockOf(h: Highlight): string {
  const parts = [quote(h.text || "")];
  const n = (h.note || "").trim();
  if (n) parts.push("Note: " + n);
  const foot: string[] = [];
  const p = place(h);
  if (p) foot.push(p);
  const u = webURL(h.readwise_url);
  if (u) foot.push("[Open in Readwise](" + u + ")");
  if (foot.length) parts.push(foot.join(" · "));
  return parts.join("\n\n");
}

export function hlOf(h: Highlight): HL {
  const raw = h.location === null || h.location === undefined ? "" : String(h.location).trim();
  const loc = /^-?\d+$/.test(raw) ? parseInt(raw, 10) : 0;
  return { id: String(h.id), block: blockOf(h), loc, at: h.highlighted_at || "", updatedAt: h.updated_at || "" };
}

const cmp = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);

// bodyOf builds the note's text from the source's details and its highlights.
export function bodyOf(m: Meta, hls: HL[]): string {
  const sorted = hls.slice().sort((a, b) => a.loc - b.loc || cmp(a.at, b.at) || cmp(a.id, b.id));
  const head = [m.readwise_url ? "[From Readwise](" + m.readwise_url + ")" : "From Readwise"];
  if (m.source_url) head.push("[Original](" + m.source_url + ")");
  const out = ["*" + head.join(" · ") + "*"];
  if (m.doc_note) out.push("Note on the whole source: " + m.doc_note);
  if (!sorted.length) out.push("No highlights are kept in Readwise for this source now.");
  for (const h of sorted) out.push(h.block);
  return out.join("\n\n---\n\n");
}

// plainText turns the Markdown of a note into the words a person reads: quote marks, rules and emphasis go, a link keeps its
// text, and paragraphs stay apart on their own lines. The conflict list shows excerpts this way.
export function plainText(md: string): string {
  const lines = md.replace(/\r\n?/g, "\n").split("\n").map((l) => l
    .replace(/^\s{0,3}>\s?/, "")
    .replace(/^\s*#{1,6}\s+/, "")
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/(\*\*|__)(.+?)\1/g, "$2")
    .replace(/(^|[\s(])[*_]([^*_\n]+)[*_](?=$|[\s).,;:!?])/g, "$1$2")
    .replace(/`([^`]*)`/g, "$1")
    .trimEnd());
  const out: string[] = [];
  for (const l of lines) {
    if (/^\s*([-*_]\s*){3,}$/.test(l)) continue; // a horizontal rule
    if (!l.trim() && (!out.length || !out[out.length - 1])) continue;
    out.push(l.trim());
  }
  while (out.length && !out[out.length - 1]) out.pop();
  return out.join("\n");
}

// excerptText: what the conflict list shows of a note's Markdown, cut at a word with "…" when something was left out. A leading
// "… " (the text before the first difference was dropped) is kept.
export function excerptText(md: string, max = 220): string {
  const lead = md.startsWith("… ") ? "… " : "";
  const s = plainText(lead ? md.slice(2) : md);
  let t = s;
  if (s.length > max) {
    const cut = s.slice(0, max);
    const at = cut.search(/\s\S*$/);
    t = (at > max / 2 ? cut.slice(0, at) : cut).trimEnd() + "…";
  }
  return lead + t;
}
