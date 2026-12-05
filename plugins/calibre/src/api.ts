// Calibre's content server over glossa.net. The only things used from the server are the ones Calibre's manual describes: its OPDS
// catalogue (/opds, as the OPDS 2.0 JSON the manual says it gives to an application that asks for application/opds+json, with
// the search link the catalogue itself offers), the download links the catalogue gives for each book, and the user name and
// password sign-in the manual describes (Basic or Digest). The one thing not in the manual is where the viewer keeps highlights:
// see ROUTES below, which is the single place that names those addresses. Nothing here ever deletes or changes a book.

import { md5, utf8 } from "./md5";

export type Fail = "notRunning" | "needsPassword" | "wrongPassword" | "unreadable" | "noHighlights" | "other";

// An error whose message is for the person: Glossa shows it as it is (plain = true).
export class CalibreError extends Error {
  kind: Fail;
  plain = true;
  constructor(kind: Fail, message: string) {
    super(message);
    this.kind = kind;
  }
}

export const isKind = (e: unknown, k: Fail): boolean => !!e && (e as CalibreError).kind === k;

export function explain(kind: Fail, detail = ""): string {
  switch (kind) {
    case "notRunning": return "Glossa couldn’t reach Calibre’s content server. Open Calibre, choose Connect/share, then Start the content server. If it uses another address, type it in this plugin’s settings.";
    case "needsPassword": return "Calibre’s content server asks for a user name and password. Add them in this plugin’s settings.";
    case "wrongPassword": return "Calibre didn’t accept the user name and password. Check them in this plugin’s settings.";
    case "unreadable": return "Calibre’s content server answered, but not in a form Glossa can read. This version of Calibre may not offer its catalogue the way Glossa asks.";
    case "noHighlights": return "This Calibre content server doesn’t share highlights, so only books come across.";
  }
  return "Calibre did not answer as expected" + (detail ? ": " + detail : ".");
}

export const fail = (kind: Fail, detail = "") => new CalibreError(kind, explain(kind, detail));

// Where the content server's own viewer keeps the highlights of a book, per library and book. These are the content server's
// addresses for it, not part of Calibre's manual: a server that answers 404 here simply doesn't share highlights.
export const ROUTES = {
  get: (lib: string, id: number, fmt: string) => `/book-get-annotations/${encodeURIComponent(lib)}/${id}-${fmt.toUpperCase()}`,
  put: (lib: string, id: number, fmt: string) => `/book-update-annotations/${encodeURIComponent(lib)}/${id}-${fmt.toUpperCase()}`,
};

interface Challenge { scheme: "digest" | "basic"; realm: string; nonce: string; opaque: string; qop: string; stale: boolean }

function parseChallenge(header: string | undefined): Challenge | null {
  if (!header) return null;
  const d = /Digest\s+([^]*)/i.exec(header);
  if (d) {
    const p: Record<string, string> = {};
    d[1].replace(/([a-z]+)\s*=\s*(?:"([^"]*)"|([^\s,]+))/gi, (_m: string, k: string, q: string, u: string) => ((p[k.toLowerCase()] = q !== undefined ? q : u), ""));
    return { scheme: "digest", realm: p.realm || "", nonce: p.nonce || "", opaque: p.opaque || "", qop: (p.qop || "").split(",")[0].trim(), stale: (p.stale || "").toLowerCase() === "true" };
  }
  if (/Basic/i.test(header)) return { scheme: "basic", realm: "", nonce: "", opaque: "", qop: "", stale: false };
  return null;
}

const b64 = (s: string): string => {
  const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  const bytes = utf8(s);
  let out = "";
  for (let i = 0; i < bytes.length; i += 3) {
    const n = (bytes[i] << 16) | ((bytes[i + 1] || 0) << 8) | (bytes[i + 2] || 0);
    out += chars[(n >> 18) & 63] + chars[(n >> 12) & 63] + (i + 1 < bytes.length ? chars[(n >> 6) & 63] : "=") + (i + 2 < bytes.length ? chars[n & 63] : "=");
  }
  return out;
};

export interface Reply { status: number; ok: boolean; headers: Record<string, string>; body: string; bytes: SyncBytes | null }

export class Client {
  private chal: Challenge | null = null;
  private nc = 0;
  private sentAuth = false;
  constructor(public root: string, private creds: string) {}

  // The Authorization header for the next request, once the server has said how it wants to be asked.
  private authorize(method: string, uri: string): string | undefined {
    const c = this.chal;
    if (!c || !this.creds) return undefined;
    const i = this.creds.indexOf(":");
    const user = i < 0 ? this.creds : this.creds.slice(0, i), pass = i < 0 ? "" : this.creds.slice(i + 1);
    if (c.scheme === "basic") return "Basic " + b64(this.creds);
    this.nc++;
    const nc = this.nc.toString(16).padStart(8, "0");
    const cnonce = glossa.sync.hash(String(Date.now()), String(this.nc), c.nonce).slice(0, 16);
    const ha1 = md5(`${user}:${c.realm}:${pass}`), ha2 = md5(`${method}:${uri}`);
    const response = c.qop ? md5(`${ha1}:${c.nonce}:${nc}:${cnonce}:${c.qop}:${ha2}`) : md5(`${ha1}:${c.nonce}:${ha2}`);
    let h = `Digest username="${user}", realm="${c.realm}", nonce="${c.nonce}", uri="${uri}", algorithm=MD5, response="${response}"`;
    if (c.qop) h += `, qop=${c.qop}, nc=${nc}, cnonce="${cnonce}"`;
    if (c.opaque) h += `, opaque="${c.opaque}"`;
    return h;
  }

  private async once(method: string, path: string, accept: string, body: string | undefined, file: boolean): Promise<Reply> {
    const headers: Record<string, string> = { Accept: accept };
    if (body !== undefined) headers["Content-Type"] = "application/json";
    const auth = this.authorize(method, path);
    this.sentAuth = !!auth;
    if (auth) headers.Authorization = auth;
    try {
      if (file) {
        const r = await glossa.net.download(this.root + path, { headers });
        return { status: r.status, ok: r.ok, headers: r.headers, body: "", bytes: r.bytes };
      }
      const r = await glossa.net.fetch(this.root + path, { method: method as "GET" | "POST", headers, body });
      return { status: r.status, ok: r.ok, headers: r.headers, body: r.body, bytes: null };
    } catch (e) {
      throw fail("notRunning");
    }
  }

  // send makes a request and answers a sign-in challenge once. A 404 is handed back for the caller to read; any other failure throws.
  async send(method: string, path: string, accept = "application/json", body?: string, file = false): Promise<Reply> {
    let res = await this.once(method, path, accept, body, file);
    if (res.status === 401) {
      const ch = parseChallenge(res.headers["www-authenticate"]);
      if (!this.creds) throw fail("needsPassword");
      if (this.sentAuth && !(ch && ch.stale)) throw fail("wrongPassword");
      if (!ch) throw fail("wrongPassword");
      this.chal = ch;
      this.nc = 0;
      res = await this.once(method, path, accept, body, file);
      if (res.status === 401) throw fail("wrongPassword");
    }
    if (!res.ok && res.status !== 404) throw fail("other", "it said " + res.status);
    return res;
  }

  async json(path: string, accept = "application/json"): Promise<any> {
    const res = await this.send("GET", path, accept);
    if (res.status === 404) throw fail("unreadable");
    try {
      return JSON.parse(res.body);
    } catch (e) {
      throw fail("unreadable");
    }
  }
}

// ---- the catalogue ------------------------------------------------------------------------------------------------------

const OPDS = "application/opds+json";

export interface Format { fmt: string; href: string }
export interface Entry {
  id: number; // Calibre's number for the book
  lib: string; // the library the content server says it is in
  title: string;
  authors: string[];
  publisher: string;
  year: number;
  isbn: string;
  series: string;
  seriesNo: string;
  language: string;
  formats: Format[];
}
export interface Listing { entries: Entry[]; next: string }

const text = (v: any): string => (typeof v === "string" ? v.trim() : typeof v === "number" ? String(v) : "");

function names(v: any): string[] {
  const list = Array.isArray(v) ? v : v === undefined || v === null ? [] : [v];
  return list.map((a: any) => (typeof a === "string" ? a : text(a && a.name))).map((s: string) => s.trim()).filter(Boolean);
}

// The format a download link is for: from the link's own type, else from the /get/<FORMAT>/ part of its address.
function formatOf(l: any): string {
  const type = text(l.type).toLowerCase();
  if (type === "application/epub+zip") return "EPUB";
  if (type === "application/pdf") return "PDF";
  const m = /\/get\/([A-Za-z0-9]+)\//.exec(text(l.href));
  return m ? m[1].toUpperCase() : "";
}

export function entryOf(p: any): Entry | null {
  const md = (p && p.metadata) || {};
  const links: any[] = Array.isArray(p && p.links) ? p.links : [];
  const acquire = links.filter((l) => /opds-spec\.org\/acquisition/.test(text(l.rel)) && text(l.href));
  let id = 0;
  let lib = "";
  const formats: Format[] = [];
  for (const l of acquire) {
    const m = /\/get\/[A-Za-z0-9]+\/(\d+)(?:\/([^/?#]+))?/.exec(text(l.href));
    if (m) {
      id = id || Number(m[1]);
      lib = lib || (m[2] ? decodeURIComponent(m[2]) : "");
    }
    const fmt = formatOf(l);
    if (fmt && !formats.some((f) => f.fmt === fmt)) formats.push({ fmt, href: text(l.href) });
  }
  if (!id || !text(md.title)) return null;
  const series = (md.belongsTo && Array.isArray(md.belongsTo.series) ? md.belongsTo.series[0] : md.belongsTo && md.belongsTo.series) || {};
  const ident = (Array.isArray(md.identifier) ? md.identifier : [md.identifier]).map(text).find((s: string) => /isbn/i.test(s)) || "";
  return {
    id, lib, title: text(md.title), authors: names(md.author), publisher: names(md.publisher)[0] || "",
    year: Number((text(md.published) || text(md.modified)).slice(0, 4)) || 0,
    isbn: ident.replace(/^urn:isbn:/i, "").replace(/^isbn:/i, ""),
    series: text(series.name), seriesNo: series.position !== undefined ? String(series.position) : "", language: names(md.language)[0] || "", formats,
  };
}

function listingOf(feed: any): Listing {
  const pubs: any[] = [];
  if (Array.isArray(feed.publications)) pubs.push(...feed.publications);
  if (Array.isArray(feed.groups)) for (const g of feed.groups) if (Array.isArray(g.publications)) pubs.push(...g.publications);
  const entries = pubs.map(entryOf).filter((e): e is Entry => !!e);
  const next = (Array.isArray(feed.links) ? feed.links : []).find((l: any) => text(l.rel) === "next");
  return { entries, next: next ? text(next.href) : "" };
}

// expand fills in the catalogue's own search link ("/opds/search{?query}" or ".../{searchTerms}").
function expand(template: string, query: string): string {
  const q = encodeURIComponent(query);
  return template
    .replace(/\{\?([^}]*)\}/g, (_m, names: string) => "?" + names.split(",").map((n) => `${n.trim()}=${q}`).join("&"))
    .replace(/\{([^}?]*)\}/g, q);
}

export class Catalogue {
  private rootFeed: any = null;
  constructor(private cl: Client) {}

  get client(): Client {
    return this.cl;
  }

  private async root(): Promise<any> {
    if (!this.rootFeed) this.rootFeed = await this.cl.json("/opds", OPDS);
    return this.rootFeed;
  }

  // Checks that Glossa can talk to the server and read its catalogue.
  async check(): Promise<void> {
    await this.root();
  }

  async page(href: string): Promise<Listing> {
    return listingOf(await this.cl.json(href, OPDS));
  }

  // The newest books: the catalogue's own list of all books, else the first list it offers.
  async newest(): Promise<Listing> {
    const root = await this.root();
    const direct = listingOf(root);
    if (direct.entries.length) return direct;
    const nav: any[] = (Array.isArray(root.navigation) ? root.navigation : []).filter((n: any) => text(n.href));
    const pick = nav.find((n) => /all books/i.test(text(n.title))) || nav.find((n) => /newest|recent|by title/i.test(text(n.title))) || nav[0];
    if (!pick) return { entries: [], next: "" };
    return this.page(text(pick.href));
  }

  async search(query: string): Promise<Listing> {
    if (!query.trim()) return this.newest();
    const root = await this.root();
    const link = (Array.isArray(root.links) ? root.links : []).find((l: any) => text(l.rel) === "search" && text(l.href));
    if (!link) throw fail("unreadable");
    return this.page(expand(text(link.href), query.trim()));
  }

  // A book file, as a handle Glossa holds.
  async file(f: Format): Promise<SyncBytes> {
    const res = await this.cl.send("GET", f.href, "*/*", undefined, true);
    if (!res.bytes) throw fail("other", "the book could not be downloaded");
    return res.bytes;
  }
}

// ---- highlights ----------------------------------------------------------------------------------------------------------

// A highlight as the content server's viewer keeps it.
export interface CalHighlight {
  type?: string;
  uuid: string;
  timestamp?: string;
  start_cfi?: string;
  end_cfi?: string;
  highlighted_text?: string;
  notes?: string;
  style?: { kind?: string; type?: string; which?: string; css?: string; [k: string]: unknown };
  spine_name?: string;
  spine_index?: number;
  toc_family_titles?: string[];
  removed?: boolean;
  [k: string]: unknown;
}

// The highlights of one book in one format; null when this server does not share them.
export async function readHighlights(cl: Client, lib: string, id: number, fmt: string): Promise<CalHighlight[] | null> {
  const res = await cl.send("GET", ROUTES.get(lib, id, fmt));
  if (res.status === 404) return null;
  let data: any;
  try {
    data = JSON.parse(res.body || "null");
  } catch (e) {
    throw fail("unreadable");
  }
  const list: any[] = Array.isArray(data) ? data : Array.isArray(data && data.highlight) ? data.highlight : Array.isArray(data && data.annotations) ? data.annotations : [];
  return list.filter((h) => h && h.type !== "bookmark" && typeof h.uuid === "string" && h.uuid);
}

// Send highlights to the server's viewer, which merges them by their uuid (a newer timestamp wins). Nothing is sent to remove one.
export async function writeHighlights(cl: Client, lib: string, id: number, fmt: string, list: CalHighlight[]): Promise<void> {
  const res = await cl.send("POST", ROUTES.put(lib, id, fmt), "application/json", JSON.stringify({ highlight: list }));
  if (res.status === 404) throw fail("noHighlights");
}
