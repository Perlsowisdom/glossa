// Front matter is the block of YAML between two "---" lines at the top of a file. This writes a small, plain subset (text, and lists as
// "- item" lines) and reads that subset plus the common ways Obsidian writes it: quoted text, "[a, b]" lists, and any other keys, which
// are kept untouched when a file is rewritten.

export const KEY_TITLE = "title";
export const KEY_ID = "glossa_id";
export const KEY_KIND = "glossa_kind";
export const KEY_DOC_KIND = "glossa_doc_kind";
export const KEY_PASSAGES = "passages";
export const KEY_TAGS = "tags";
export const KEY_CREATED = "created";
export const KEY_UPDATED = "updated";
export const KEY_PREACHED = "preached";
export const KEY_THEME = "theme";

// The keys Glossa writes itself; any other key in a file is kept as it is.
const MANAGED = new Set([KEY_TITLE, KEY_ID, KEY_KIND, KEY_DOC_KIND, KEY_PASSAGES, KEY_TAGS, KEY_CREATED, KEY_UPDATED, KEY_PREACHED, KEY_THEME]);

export interface Value {
  text: string;
  list: string[];
  isList: boolean;
}

export const textValue = (text: string): Value => ({ text, list: [], isList: false });
export const listValue = (list: string[]): Value => ({ text: "", list, isList: true });

// items is a value as a list; a text value is split at sep.
export function items(v: Value | undefined, sep: string): string[] {
  if (!v) return [];
  if (v.isList) return v.list;
  if (v.text.trim() === "") return [];
  return v.text.split(sep).map((p) => p.trim()).filter((p) => p !== "");
}

export interface Parsed {
  hasFM: boolean;
  fields: Map<string, Value>;
  extra: string; // the lines of keys Glossa does not write, as they were (each ends with a newline)
  body: string; // the text after the front matter, with line ends as \n
}

const KEY_RE = /^([A-Za-z0-9_][A-Za-z0-9_ .-]*):(?:[ \t]+(.*))?$/;

const lineEnds = (s: string) => s.replace(/\r\n/g, "\n").replace(/\r/g, "\n");

// parseFile reads a Markdown file. A file without front matter, or whose top block is not front matter, is all text.
export function parseFile(raw: string): Parsed {
  let text = raw.charCodeAt(0) === 0xfeff ? raw.slice(1) : raw;
  text = lineEnds(text);
  const none: Parsed = { hasFM: false, fields: new Map(), extra: "", body: text };
  if (!text.startsWith("---\n")) return none;
  let rest = text.slice(4);
  const block: string[] = [];
  for (;;) {
    const nl = rest.indexOf("\n");
    let line = rest;
    let after = "";
    if (nl >= 0) {
      line = rest.slice(0, nl);
      after = rest.slice(nl + 1);
    }
    const t = line.replace(/[ \t]+$/, "");
    if (t === "---" || t === "...") {
      const p = parseBlock(block);
      if (!p) return none;
      p.hasFM = true;
      p.body = after;
      return p;
    }
    if (nl < 0) return none;
    block.push(line);
    rest = after;
  }
}

interface Block {
  key: string;
  inline: string;
  lines: string[]; // the continuation lines
}

function parseBlock(lines: string[]): Parsed | null {
  const p: Parsed = { hasFM: false, fields: new Map(), extra: "", body: "" };
  const blocks: Block[] = [];
  for (const l of lines) {
    if (l.trim() === "" || l.startsWith("#")) {
      if (blocks.length) blocks[blocks.length - 1].lines.push(l);
    } else if (l[0] === " " || l[0] === "\t" || l.startsWith("- ") || l === "-") {
      if (!blocks.length) return null;
      blocks[blocks.length - 1].lines.push(l);
    } else {
      const m = KEY_RE.exec(l);
      if (!m) return null;
      blocks.push({ key: m[1].trim(), inline: (m[2] || "").trim(), lines: [] });
    }
  }
  let extra = "";
  for (const b of blocks) {
    const v = blockValue(b);
    if (v && MANAGED.has(b.key)) {
      p.fields.set(b.key, v);
      continue;
    }
    extra += b.key + ":";
    if (b.inline !== "") extra += " " + b.inline;
    extra += "\n";
    for (const l of trimBlank(b.lines)) extra += l + "\n";
  }
  p.extra = extra;
  return p;
}

function trimBlank(ls: string[]): string[] {
  let n = ls.length;
  while (n > 0 && ls[n - 1].trim() === "") n--;
  return ls.slice(0, n);
}

// blockValue reads a block's value; null for shapes this does not read (block text, nested keys).
function blockValue(b: Block): Value | null {
  const inl = b.inline;
  if (inl === "") {
    const list: string[] = [];
    for (const l of b.lines) {
      const t = l.trim();
      if (t === "" || t.startsWith("#")) continue;
      if (t === "-" || !t.startsWith("- ")) return null;
      list.push(unquote(t.slice(2).trim()));
    }
    return list.length === 0 ? textValue("") : listValue(list);
  }
  const c = inl[0];
  if (c === "|" || c === ">" || c === "{" || c === "&" || c === "*") return null;
  if (c === "[") {
    const inner = stripComment(inl).trim();
    if (trimBlank(b.lines).length > 0 || !inner.endsWith("]")) return null;
    return listValue(splitFlow(inner.slice(1, -1)));
  }
  if (trimBlank(b.lines).length > 0) return null; // a text value that goes over several lines
  return textValue(unquote(inl));
}

// stripComment removes a trailing " # comment" that is not inside quotes.
function stripComment(s: string): string {
  let q = "";
  for (let i = 0; i < s.length; i++) {
    const r = s[i];
    if (q !== "") {
      if (r === q) q = "";
    } else if (r === '"' || r === "'") {
      q = r;
    } else if (r === "#" && (i === 0 || s[i - 1] === " " || s[i - 1] === "\t")) {
      return s.slice(0, i).replace(/[ \t]+$/, "");
    }
  }
  return s;
}

function splitFlow(s: string): string[] {
  const out: string[] = [];
  let cur = "";
  let q = "";
  let esc = false;
  const flush = () => {
    const t = cur.trim();
    if (t !== "") out.push(unquote(t));
    cur = "";
  };
  for (const r of s) {
    if (q !== "") {
      cur += r;
      if (esc) esc = false;
      else if (r === "\\" && q === '"') esc = true;
      else if (r === q) q = "";
    } else if (r === '"' || r === "'") {
      q = r;
      cur += r;
    } else if (r === ",") {
      flush();
    } else {
      cur += r;
    }
  }
  flush();
  return out;
}

function unquote(raw: string): string {
  const s = raw.trim();
  if (s.length >= 2 && s[0] === '"' && s[s.length - 1] === '"') {
    try {
      return JSON.parse(s) as string;
    } catch {
      return s.slice(1, -1);
    }
  }
  if (s.length >= 2 && s[0] === "'" && s[s.length - 1] === "'") return s.slice(1, -1).replace(/''/g, "'");
  return stripComment(s);
}

// Writing ------------------------------------------------------------------------------------------------

// scalar writes text so a reader gets back exactly the same text: plain when that is safe, else in quotes.
export function scalar(s: string): string {
  if (!needsQuote(s)) return s;
  return JSON.stringify(s).replace(/\u2028/g, "\\u2028").replace(/\u2029/g, "\\u2029");
}

const NUMBER_RE = /^[-+]?(\d[\d_]*)?\.?\d+([eE][-+]?\d+)?$|^0[xo][0-9a-fA-F]+$/;
const DATE_RE = /^\d{4}-\d{2}-\d{2}/;

function needsQuote(s: string): boolean {
  if (s === "" || s !== s.trim()) return true;
  if ("-?:,[]{}#&*!|>'\"%@`".includes(s[0])) return true;
  switch (s.toLowerCase()) {
    case "true": case "false": case "yes": case "no": case "on": case "off": case "null": case "~": case "y": case "n":
      return true;
  }
  if (NUMBER_RE.test(s) || DATE_RE.test(s) || s.endsWith(":") || s.includes(": ") || s.includes(" #")) return true;
  return /[\u0000-\u001f\u007f-\u009f]/.test(s);
}

// writeKey writes one front matter key: text on the same line, a list as "- item" lines. Empty values are left out.
export function writeKey(key: string, v: Value): string {
  if (v.isList) {
    if (v.list.length === 0) return "";
    return key + ":\n" + v.list.map((it) => "  - " + scalar(it) + "\n").join("");
  }
  if (v.text === "") return "";
  const dated = key === KEY_CREATED || key === KEY_UPDATED || key === KEY_PREACHED;
  return key + ": " + (dated ? v.text : scalar(v.text)) + "\n"; // a date: Obsidian shows it as one
}
