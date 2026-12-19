// Pure helpers with no DOM or app access, so they can be unit tested.

export interface CommandError {
  code: string;
  message: string;
}

export interface Schema {
  type: string;
  description?: string;
  properties?: Record<string, Schema>;
  required?: string[];
  items?: Schema;
  enum?: string[];
}

const KNOWN_CODES = ["bad_params", "not_found", "unknown_command", "unavailable", "failed", "bad_request", "not_allowed", "conflict", "not_paired", "refused",
  // Sync (internal/sync): shown in plain words by Settings → Sync.
  "wrong_password", "folder_missing", "locked", "corrupt", "missing_file", "newer_version", "clock_skew", "disk_full", "forgotten",
  "weak_password", "not_initialised", "already_exists", "not_configured", "cancelled"];

// parseError turns whatever a rejected App.Run gives ("code: message", an Error, or an object)
// into a code and message.
export function parseError(e: unknown): CommandError {
  if (e && typeof e === "object" && "code" in e && "message" in e) {
    const o = e as { code: unknown; message: unknown };
    return { code: String(o.code), message: String(o.message) };
  }
  const text = e instanceof Error ? e.message : String(e);
  const i = text.indexOf(": ");
  if (i > 0 && KNOWN_CODES.includes(text.slice(0, i))) {
    return { code: text.slice(0, i), message: text.slice(i + 2) };
  }
  return { code: "failed", message: text };
}

const CODE_TITLES: Record<string, string> = {
  bad_params: "Please check the details",
  bad_request: "Please check the details",
  not_allowed: "Not allowed by the licence",
  not_found: "Not found",
  conflict: "The page changed",
  not_paired: "Not paired",
  refused: "Any said no",
  unknown_command: "This action is not available",
  unavailable: "Not available right now",
  failed: "Something went wrong",
};

// errorText is a sentence for people: a title for the code, then the command's message with the
// "command.id: " prefix removed.
export function errorText(err: CommandError): string {
  const title = CODE_TITLES[err.code] ?? "Something went wrong";
  const msg = err.message.replace(/^[a-z_]+\.[a-z_.]+: /, "");
  return `${title}: ${msg}`;
}

// exampleParams fills each required parameter with a placeholder.
export function exampleParams(schema: Schema | null | undefined): string {
  const o: Record<string, unknown> = {};
  for (const [k, p] of Object.entries(schema?.properties ?? {})) {
    if (!(schema?.required ?? []).includes(k)) continue;
    o[k] = p.enum ? p.enum[0] : p.type === "integer" || p.type === "number" ? 0
      : p.type === "object" ? {} : p.type === "array" ? [] : p.type === "boolean" ? false : "";
  }
  return JSON.stringify(o, null, 2);
}

// Verse IDs are integers BBCCCVVV.
export function verseParts(id: number): { book: number; chapter: number; verse: number } {
  return { book: Math.floor(id / 1_000_000), chapter: Math.floor(id / 1000) % 1000, verse: id % 1000 };
}

export interface Book {
  number: number;
  osis: string;
  name: string;
  chapters: number;
}

// chapterRef names a whole chapter. A one-chapter book needs the verse range, because "Jude 1" reads as
// verse 1 of Jude.
export function chapterRef(name: string, chapter: number, chapters: number): string {
  return chapters === 1 ? `${name} 1:1-999` : `${name} ${chapter}`;
}

// neighbourChapters returns references for the chapters before and after the one a verse is in,
// crossing book boundaries, or null at either end of the canon.
export function neighbourChapters(id: number, books: Book[]): { prev: string | null; next: string | null } {
  const sorted = [...books].sort((a, b) => a.number - b.number);
  const { book, chapter } = verseParts(id);
  const i = sorted.findIndex((b) => b.number === book);
  if (i < 0) return { prev: null, next: null };
  const b = sorted[i];
  let prev: string | null = null;
  let next: string | null = null;
  if (chapter > 1) prev = chapterRef(b.osis, chapter - 1, b.chapters);
  else if (i > 0) prev = chapterRef(sorted[i - 1].osis, sorted[i - 1].chapters, sorted[i - 1].chapters);
  if (chapter < b.chapters) next = chapterRef(b.osis, chapter + 1, b.chapters);
  else if (i < sorted.length - 1) next = chapterRef(sorted[i + 1].osis, 1, sorted[i + 1].chapters);
  return { prev, next };
}

export interface Verse {
  id: number;
  base_id: number;
  end: number;
  ref: string;
  text: string;
  markup?: string;
}

export interface Column {
  module: string;
  ref: string;
  attribution: string;
  verses: Verse[];
}

// alignColumns lines parallel columns up by base verse, keeping canonical order. Each row has one
// cell per column; a cell is empty where that Bible has no such verse.
export function alignColumns(columns: Column[]): { base: number; cells: (Verse | null)[] }[] {
  const ids = new Set<number>();
  for (const c of columns) for (const v of c.verses) ids.add(v.base_id || v.id);
  const order = [...ids].sort((a, b) => a - b);
  const lookup = columns.map((c) => {
    const m = new Map<number, Verse>();
    for (const v of c.verses) if (!m.has(v.base_id || v.id)) m.set(v.base_id || v.id, v);
    return m;
  });
  return order.map((base) => ({ base, cells: lookup.map((m) => m.get(base) ?? null) }));
}

// splitList reads a comma- or line-separated list, dropping blanks.
export function splitList(text: string): string[] {
  return text.split(/[\n,;]/).map((s) => s.trim()).filter(Boolean);
}

// changedFields returns the fields of next that differ from before.
export function changedFields<T extends Record<string, unknown>>(before: T, next: T): Partial<T> {
  const out: Partial<T> = {};
  for (const k of Object.keys(next) as (keyof T)[]) {
    if (JSON.stringify(before[k] ?? "") !== JSON.stringify(next[k] ?? "")) out[k] = next[k];
  }
  return out;
}

// formatTime shows a millisecond Unix time in the user's locale.
export function formatTime(ms: number): string {
  if (!ms) return "";
  return new Date(ms).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

// pageLabel describes one page of a paged list.
export function pageLabel(offset: number, count: number, total: number): string {
  if (total === 0) return "No items";
  return `${offset + 1}–${offset + count} of ${total}`;
}

// summarise shortens a value from the change history for display.
export function summarise(v: unknown, max = 80): string {
  if (v === null || v === undefined) return "—";
  const s = typeof v === "string" ? pictureWords(v) : JSON.stringify(v);
  return s.length > max ? s.slice(0, max - 1) + "…" : s;
}

// markSegments splits a search snippet with <mark></mark> around matches into plain segments, so
// it can be shown without treating the text as HTML.
export function markSegments(snippet: string): { text: string; mark: boolean }[] {
  const out: { text: string; mark: boolean }[] = [];
  const re = /<mark>([\s\S]*?)<\/mark>/g;
  let last = 0;
  for (let m; (m = re.exec(snippet)); ) {
    if (m.index > last) out.push({ text: snippet.slice(last, m.index), mark: false });
    out.push({ text: m[1], mark: true });
    last = m.index + m[0].length;
  }
  if (last < snippet.length) out.push({ text: snippet.slice(last), mark: false });
  return out;
}

// selectionRuns groups selected verses into runs of neighbours in the order they are shown, so
// "John 3:16, 17 and 20" becomes two ranges. order lists the verse IDs on screen.
export function selectionRuns(order: number[], selected: Set<number>): [number, number][] {
  const runs: [number, number][] = [];
  let start: number | null = null;
  let last = 0;
  for (const id of order) {
    if (selected.has(id)) {
      if (start === null) start = id;
      last = id;
    } else if (start !== null) {
      runs.push([start, last]);
      start = null;
    }
  }
  if (start !== null) runs.push([start, last]);
  return runs;
}

// verseRangeText writes a verse range as a reference the core can read, such as "Romans 8:28-9:2".
export function verseRangeText(start: number, end: number, books: Book[]): string {
  const a = verseParts(start);
  const b = verseParts(end);
  const name = books.find((x) => x.number === a.book)?.name ?? `Book ${a.book}`;
  if (start === end) return `${name} ${a.chapter}:${a.verse}`;
  if (a.book !== b.book) return `${name} ${a.chapter}:${a.verse}`;
  if (a.chapter === b.chapter) return `${name} ${a.chapter}:${a.verse}-${b.verse}`;
  return `${name} ${a.chapter}:${a.verse}-${b.chapter}:${b.verse}`;
}

// highlightFor finds the newest highlight covering a verse (in English numbering).
export function highlightFor<T extends { verse_start?: number; verse_end?: number }>(list: T[], base: number): T | undefined {
  for (let i = list.length - 1; i >= 0; i--) {
    const x = list[i];
    if (x.verse_start !== undefined && x.verse_end !== undefined && x.verse_start <= base && base <= x.verse_end) return x;
  }
  return undefined;
}

// Pictures in a note's text (ADR 0021) are one line each, ![caption](picture:<id>?w=<width>).
const PICTURE_LINE = /^!\[((?:[^\]\\\n]|\\.)*)\]\(picture:([0-9a-f]{64})(?:\?w=\d{1,4})?\)$/gm;

// pictureWords shows each picture line as [picture: caption], as the assistant and other programs are told it.
export function pictureWords(md: string): string {
  return md.replace(PICTURE_LINE, (_m, cap: string) => {
    const c = cap.replace(/\\(.)/g, "$1");
    return c ? `[picture: ${c}]` : "[picture]";
  });
}

// pictureChange says what a change to a note's text did to its pictures: "added a picture", "removed 2 pictures", or "" when it
// changed none (moving or resizing one is not adding or removing it).
export function pictureChange(before: unknown, after: unknown): string {
  const count = (v: unknown) => {
    const m = new Map<string, number>();
    if (typeof v === "string") for (const x of v.matchAll(PICTURE_LINE)) m.set(x[2], (m.get(x[2]) ?? 0) + 1);
    return m;
  };
  const b = count(before);
  const a = count(after);
  let added = 0;
  let removed = 0;
  for (const [id, n] of a) added += Math.max(0, n - (b.get(id) ?? 0));
  for (const [id, n] of b) removed += Math.max(0, n - (a.get(id) ?? 0));
  const part = (n: number, verb: string) => (n ? `${verb} ${n === 1 ? "a picture" : `${n} pictures`}` : "");
  return [part(added, "added"), part(removed, "removed")].filter(Boolean).join(" and ");
}

// plural counts things: "1 item", "3 items".
export function plural(n: number, one: string, many = one + "s"): string {
  return `${n} ${n === 1 ? one : many}`;
}
