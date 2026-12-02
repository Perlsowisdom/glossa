// A note or sermon as it is written to a file, a file read as one, and what each side "says" (the fingerprint that tells whether it changed).

import {
  KEY_CREATED, KEY_DOC_KIND, KEY_ID, KEY_KIND, KEY_PASSAGES, KEY_PREACHED, KEY_TAGS, KEY_THEME, KEY_TITLE, KEY_UPDATED,
  Parsed, items as listOf, listValue, parseFile, textValue, writeKey,
} from "./frontmatter";

export type Kind = "note" | "sermon";

export const MAX_TITLE = 200; // what a title is cut to on import
export const MAX_TAGS = 30; // what a note holds
export const MAX_TAG_LEN = 40;

// Item is a note or sermon as it is written to a file.
export interface Item {
  kind: Kind;
  id: string;
  title: string;
  body: string;
  docKind: string; // sermon, lesson or study (sermons only)
  passages: string[]; // plain references, as Glossa writes them
  tags: string[];
  created: number; // Unix milliseconds
  updated: number;
  preached: string;
  theme: string;
}

// FileView is a Markdown file read as a note would be: the title, text, passages and tags it holds.
export interface FileView {
  rel: string;
  id: string;
  kind: Kind;
  docKind: string;
  p: Parsed;
  title: string;
  body: string;
  passages: string[];
  tags: string[];
}

export const normBody = (s: string): string =>
  s.replace(/\r\n/g, "\n").replace(/\r/g, "\n").replace(/[ \t\n]+$/, "").replace(/^\n+/, "");

// byCodePoint sorts the way bytes of UTF-8 do, which is how the fingerprints were first made.
function byCodePoint(a: string, b: string): number {
  const x = Array.from(a);
  const y = Array.from(b);
  for (let i = 0; i < x.length && i < y.length; i++) {
    const d = x[i].codePointAt(0)! - y[i].codePointAt(0)!;
    if (d !== 0) return d;
  }
  return x.length - y.length;
}

// tagKey is a tag as Obsidian holds it: lower case, no spaces (Obsidian tags cannot have any) and no leading #.
export const tagKey = (t: string): string => t.trim().replace(/^#+/, "").split(/\s+/).filter((p) => p !== "").join("-").toLowerCase();

export function tagKeys(list: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const t of list) {
    const k = tagKey(t);
    if (k !== "" && !seen.has(k)) {
      seen.add(k);
      out.push(k);
    }
  }
  return out.sort(byCodePoint);
}

// ownPassages cleans passages Glossa itself gave (already written the way Glossa writes them).
export const ownPassages = (list: string[]): string[] => list.map((p) => p.trim()).filter((p) => p !== "");

// canonPassages writes passages the way Glossa does ("Jn 3:16" and "John 3:16" are the same passage), keeps what Glossa cannot read as it is,
// and drops empty ones.
export async function canonPassages(list: string[]): Promise<string[]> {
  const clean = ownPassages(list);
  if (!clean.length) return [];
  const canon = await glossa.items.passages(clean);
  return clean.map((p, i) => canon[i] || p);
}

// semHash is the fingerprint of what a note or sermon says, whichever side it is read from. Tags count only for notes (a sermon's tags cannot
// be changed from outside).
export function semHash(kind: Kind, title: string, body: string, passages: string[], tags: string[]): string {
  return glossa.sync.hash(kind, title.trim(), normBody(body), passages.join("\n"), (kind === "sermon" ? [] : tagKeys(tags)).join("\n"));
}

export const itemHash = (it: Item): string => semHash(it.kind, it.title, it.body, ownPassages(it.passages), it.tags);

// fileHash leaves out a title that is only the file name: renaming such a file is not an edit, and the file can be found again by its text.
export function fileHash(f: FileView): string {
  const title = (f.p.fields.get(KEY_TITLE)?.text || "").trim() === "" ? "" : f.title;
  return semHash(f.kind, title, f.body, f.passages, f.tags);
}

const baseName = (rel: string) => {
  const b = rel.slice(rel.lastIndexOf("/") + 1);
  const dot = b.lastIndexOf(".");
  return dot > 0 ? b.slice(0, dot) : b;
};

// view reads a file's text as a note or sermon.
export async function view(rel: string, raw: string): Promise<FileView> {
  const p = parseFile(raw);
  const f: FileView = { rel, p, kind: "note", id: "", docKind: "", title: "", body: "", passages: [], tags: [] };
  f.id = (p.fields.get(KEY_ID)?.text || "").trim();
  if ((p.fields.get(KEY_KIND)?.text || "").trim() === "sermon") f.kind = "sermon";
  f.docKind = (p.fields.get(KEY_DOC_KIND)?.text || "").trim();
  f.title = (p.fields.get(KEY_TITLE)?.text || "").trim();
  if (f.title === "") f.title = baseName(rel);
  f.body = normBody(p.body);
  f.passages = await canonPassages(listOf(p.fields.get(KEY_PASSAGES), ";"));
  f.tags = tagKeys(listOf(p.fields.get(KEY_TAGS), ","));
  return f;
}

export const stamp = (ms: number): string => (ms > 0 ? new Date(ms).toISOString().replace(/\.\d{3}Z$/, "Z") : "");

// render is the file for an item. extra is the other front matter a file already had, kept as it was.
export function render(it: Item, extra: string): string {
  let b = "---\n";
  b += writeKey(KEY_TITLE, textValue(it.title.trim()));
  b += writeKey(KEY_ID, textValue(it.id));
  b += writeKey(KEY_KIND, textValue(it.kind));
  if (it.kind === "sermon" && it.docKind !== "" && it.docKind !== "sermon") b += writeKey(KEY_DOC_KIND, textValue(it.docKind));
  b += writeKey(KEY_PASSAGES, listValue(ownPassages(it.passages)));
  b += writeKey(KEY_TAGS, listValue(tagKeys(it.tags)));
  b += writeKey(KEY_CREATED, textValue(stamp(it.created)));
  b += writeKey(KEY_UPDATED, textValue(stamp(it.updated)));
  b += writeKey(KEY_PREACHED, textValue(it.preached));
  b += writeKey(KEY_THEME, textValue(it.theme));
  b += extra;
  b += "---\n";
  if (it.body !== "") b += it.body + "\n";
  return b;
}

export function cut(s: string, n: number): string {
  const r = Array.from(s);
  return r.length > n ? r.slice(0, n).join("") : s;
}

// Wikilinks ---------------------------------------------------------------------------------------------

// targets maps the names a wikilink can use to the title of the note that file becomes.
export type Targets = Map<string, string>;

export function addTarget(t: Targets, rel: string, title: string): void {
  const dot = rel.lastIndexOf(".");
  const slash = rel.lastIndexOf("/");
  const noExt = dot > slash ? rel.slice(0, dot) : rel;
  t.set(noExt.toLowerCase(), title);
  const base = noExt.slice(noExt.lastIndexOf("/") + 1).toLowerCase();
  if (!t.has(base)) t.set(base, title);
}

// convertLinks turns [[wikilinks]] into plain text: the alias if there is one, else the title of the note the target file becomes (when it is
// in this import), else the target's name. Embeds (![[...]]) are left as they are and counted. Code is left alone.
export function convertLinks(body: string, t: Targets): { out: string; links: number; embeds: number } {
  const lines = body.split("\n");
  let fence = "";
  let links = 0;
  let embeds = 0;
  for (let i = 0; i < lines.length; i++) {
    const l = lines[i];
    const trim = l.replace(/^ +/, "");
    if (l.length - trim.length <= 3 && (trim.startsWith("```") || trim.startsWith("~~~"))) {
      const mark = trim.slice(0, 3);
      if (fence === "") fence = mark;
      else if (fence === mark) fence = "";
      continue;
    }
    if (fence !== "") continue;
    const parts = l.split("`");
    for (let j = 0; j < parts.length; j += 2) { // even parts are outside `code`
      parts[j] = parts[j].replace(/(!?)\[\[([^\[\]\n]+?)\]\]/g, (m, bang: string, inner: string) => {
        if (bang === "!") {
          embeds++;
          return m;
        }
        links++;
        return linkText(inner, t);
      });
    }
    lines[i] = parts.join("`");
  }
  return { out: lines.join("\n"), links, embeds };
}

function linkText(inner: string, t: Targets): string {
  const bar = inner.indexOf("|");
  let target = bar >= 0 ? inner.slice(0, bar) : inner;
  const alias = bar >= 0 ? inner.slice(bar + 1).trim() : "";
  if (alias !== "") return alias;
  const hash = target.indexOf("#");
  if (hash >= 0) target = target.slice(0, hash); // a heading or block inside the note
  target = target.trim();
  if (target.endsWith(".md")) target = target.slice(0, -3);
  target = target.trim();
  const title = t.get(target.toLowerCase());
  if (title !== undefined) return title;
  const base = target.slice(target.lastIndexOf("/") + 1);
  const byBase = t.get(base.toLowerCase());
  if (byBase !== undefined) return byBase;
  if (target === "") return inner.trim();
  return base;
}
