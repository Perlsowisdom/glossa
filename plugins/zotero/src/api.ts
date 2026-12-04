// Zotero's own APIs, over glossa.net.fetch. Written from Zotero's public documentation
// (https://www.zotero.org/support/dev/web_api/v3/basics and https://www.zotero.org/support/dev/zotero_7_for_developers):
// the local API of the Zotero 7 app on this computer, and the web API (v3) with the person's own key. It only ever
// reads, and only with GET: nothing here changes a Zotero library. Glossa waits out "slow down" (Retry-After and
// Backoff) for the plugin: waitOnLimit.

export const LOCAL = "http://localhost:23119";
export const WEB = "https://api.zotero.org";
const PAGE_LIMIT = 100; // the web API's most per request

export type Fail = "notRunning" | "localOff" | "badKey" | "rateLimited" | "notFound" | "other";

// An error whose message is for the person: Glossa shows it as it is (plain = true).
export class ZoteroError extends Error {
  kind: Fail;
  code?: string;
  plain = true;
  constructor(kind: Fail, message: string) {
    super(message);
    this.kind = kind;
    if (kind === "notFound") this.code = "not_found"; // Glossa's words for "that source is not there"
  }
}

export const isKind = (e: unknown, k: Fail): boolean => !!e && (e as ZoteroError).kind === k;

// explain says what a failure means and what to do, in plain words.
export function explain(kind: Fail, detail = ""): string {
  switch (kind) {
    case "notRunning": return "Zotero is not running. Open Zotero on this computer, or add a Zotero key to use zotero.org instead.";
    case "localOff": return "Zotero is open but is not letting other programs in. In Zotero, open Settings → Advanced and tick “Allow other applications on this computer to communicate with Zotero”, or add a Zotero key to use zotero.org instead.";
    case "badKey": return "zotero.org did not accept this key. Check that it was copied whole and that it may read your library.";
    case "rateLimited": return "zotero.org asked Glossa to slow down. Try again in a minute.";
    case "notFound": return "Zotero has no such item.";
  }
  return "Zotero did not answer as expected" + (detail ? ": " + detail : ".");
}

export const fail = (kind: Fail, detail = "") => new ZoteroError(kind, explain(kind, detail));

// Where an answer came from, as the person would say it.
export const VIA_APP = "the Zotero app on this computer";
export const VIA_WEB = "zotero.org";

// A place to read a library from: the app on this computer, or one user's library on zotero.org.
export interface Source {
  local: boolean;
  root: string;
  library: string; // "/api/users/0" locally, "/users/<id>" on the web
  key: string;
}

export const localSource = (): Source => ({ local: true, root: LOCAL, library: "/api/users/0", key: "" });
export const webSource = (key: string, userId: string): Source => ({ local: false, root: WEB, library: "/users/" + encodeURIComponent(userId), key });

interface Reply {
  body: string;
  total: number; // Total-Results, or -1
  version: number; // Last-Modified-Version, or 0
  notModified: boolean;
  linkNext: boolean;
}

const q = (o: Record<string, string>) => Object.keys(o).map((k) => `${encodeURIComponent(k)}=${encodeURIComponent(o[k])}`).join("&");
const clip = (s: string, n: number) => (s.length > n ? s.slice(0, n) : s);
const num = (s: string | undefined, d: number) => {
  const n = parseInt(s || "", 10);
  return isNaN(n) ? d : n;
};

// get makes one request. Errors never contain the key or the address.
async function get(s: Source, path: string, query: Record<string, string> = {}, since = 0): Promise<Reply> {
  const headers: Record<string, string> = { "Zotero-API-Version": "3" };
  if (s.key) headers["Zotero-API-Key"] = s.key;
  if (since > 0) headers["If-Modified-Since-Version"] = String(since);
  const qs = q(query);
  let res;
  try {
    res = await glossa.net.fetch(s.root + path + (qs ? "?" + qs : ""), { headers, waitOnLimit: true });
  } catch (e) {
    const m = String((e as Error)?.message || "").toLowerCase();
    if (m.includes("could not reach")) throw s.local ? fail("notRunning") : fail("other", "could not reach zotero.org");
    if (m.includes("took too long")) throw fail("other", s.local ? "the Zotero app took too long to answer" : "zotero.org took too long to answer");
    throw e;
  }
  switch (res.status) {
    case 200: return { body: res.body, total: num(res.headers["total-results"], -1), version: num(res.headers["last-modified-version"], 0), notModified: false, linkNext: (res.headers["link"] || "").includes('rel="next"') };
    case 304: return { body: "", total: -1, version: num(res.headers["last-modified-version"], 0), notModified: true, linkNext: false };
    case 404: throw fail("notFound");
    case 429:
    case 503: throw fail("rateLimited");
    case 401:
    case 403: throw s.local ? fail("localOff") : fail("badKey");
  }
  throw fail("other", `server said ${res.status} ${clip(res.body.trim(), 200)}`.trim());
}

// Entry is one item with its Zotero key.
export interface Entry {
  key: string;
  csl: CslItem;
}

// Zotero's IDs depend on where it was asked ("2/ABCD2345", or a URL for the local app); Glossa's are "zotero:<key>", the same
// wherever the item came from, so a citation finds it again.
export function toEntry(it: Record<string, unknown>): Entry {
  let key = String(it.id ?? "");
  const i = key.lastIndexOf("/");
  if (i >= 0) key = key.slice(i + 1);
  if (key.startsWith("zotero:")) key = key.slice("zotero:".length);
  const title = typeof it.title === "string" ? it.title.trim() : it.title;
  return { key, csl: { ...it, id: "zotero:" + key, title } as CslItem };
}

// parseItems reads a CSL-JSON answer: an array of items, or {"items": [...]}. Items with no id or no type are left out.
function parseItems(body: string): Entry[] {
  let v: unknown;
  try {
    v = JSON.parse(body);
  } catch (e) {
    throw fail("other", "it sent something Glossa could not read");
  }
  const list = Array.isArray(v) ? v : v && typeof v === "object" && Array.isArray((v as { items?: unknown }).items) ? (v as { items: unknown[] }).items : null;
  if (!list) throw fail("other", "it sent something Glossa could not read");
  const out: Entry[] = [];
  for (const it of list) {
    if (it && typeof it === "object" && (it as Record<string, unknown>).id && (it as Record<string, unknown>).type) out.push(toEntry(it as Record<string, unknown>));
  }
  return out;
}

export interface ItemsQuery {
  collection?: string; // a collection key; empty for the whole library
  query?: string; // quick search: titles, creators and years
  keys?: string[];
  start?: number;
  limit?: number; // at most 100
  sinceVersion?: number; // ask for nothing when the library has not changed since that version
}

export interface ItemsPage {
  items: Entry[];
  total: number; // -1 when the server did not say
  nextStart: number; // where the next page starts; 0 when this was the last
  version: number;
  notModified: boolean;
}

// items lists regular items (books, articles, ...; not notes or attachments) as CSL-JSON.
export async function items(s: Source, o: ItemsQuery): Promise<ItemsPage> {
  const limit = !o.limit || o.limit <= 0 || o.limit > PAGE_LIMIT ? PAGE_LIMIT : o.limit;
  const start = o.start && o.start > 0 ? o.start : 0;
  const v: Record<string, string> = { format: "csljson", limit: String(limit) };
  if (start > 0) v.start = String(start);
  if (o.query) v.q = o.query;
  let path = s.library + "/items/top";
  if (o.keys && o.keys.length) {
    path = s.library + "/items";
    v.itemKey = o.keys.join(",");
  } else if (o.collection) {
    path = s.library + "/collections/" + encodeURIComponent(o.collection) + "/items/top";
  }
  const r = await get(s, path, v, o.sinceVersion || 0);
  if (r.notModified) return { items: [], total: -1, nextStart: 0, version: r.version, notModified: true };
  const list = parseItems(r.body);
  const next = start + limit;
  return { items: list, total: r.total, nextStart: (r.total >= 0 && next < r.total) || (r.total < 0 && r.linkNext) ? next : 0, version: r.version, notModified: false };
}

// item fetches one item by key.
export async function item(s: Source, key: string): Promise<{ entry: Entry; version: number }> {
  const r = await get(s, s.library + "/items/" + encodeURIComponent(key), { format: "csljson" });
  const list = parseItems(r.body);
  if (!list.length) throw fail("notFound");
  return { entry: list[0], version: r.version };
}

// Collection is a folder of items in Zotero.
export interface Collection {
  key: string;
  name: string;
  parent: string; // key of the collection this one is inside; empty at the top
  items: number; // how many items are directly in it
}

// collections lists every collection (up to 5,000).
export async function collections(s: Source): Promise<Collection[]> {
  const out: Collection[] = [];
  for (let start = 0; start < 5000; start += PAGE_LIMIT) {
    const r = await get(s, s.library + "/collections", { format: "json", limit: String(PAGE_LIMIT), start: String(start) });
    let raw: { key?: string; data?: { name?: string; parentCollection?: unknown }; meta?: { numItems?: number } }[];
    try {
      raw = JSON.parse(r.body);
      if (!Array.isArray(raw)) throw new Error("not a list");
    } catch (e) {
      throw fail("other", "it sent something Glossa could not read");
    }
    for (const x of raw) {
      out.push({ key: String(x.key ?? ""), name: String(x.data?.name ?? ""), parent: typeof x.data?.parentCollection === "string" ? x.data.parentCollection : "", items: x.meta?.numItems ?? 0 });
    }
    if (raw.length < PAGE_LIMIT && !r.linkNext) break;
  }
  return out;
}

// lookupUser asks zotero.org which user a key belongs to (GET /keys/<key>).
export async function lookupUser(key: string): Promise<string> {
  let r: Reply;
  try {
    r = await get({ local: false, root: WEB, library: "", key }, "/keys/" + encodeURIComponent(key));
  } catch (e) {
    if (isKind(e, "notFound")) throw fail("badKey");
    throw e;
  }
  let id = "";
  try {
    id = String((JSON.parse(r.body) as { userID?: unknown }).userID ?? "");
  } catch (e) {
    throw fail("badKey");
  }
  if (id === "" || id === "0" || id === "undefined") throw fail("badKey");
  return id;
}
