// The Any app's own API (Any API 1.0), over glossa.net.fetch. Written from the OpenAPI description Any publishes
// about itself; see docs/sources/any-api.md. Nothing here calls a route that changes a type, property, part or
// dataset definition, signs in or out, shuts Any down, or touches access, invites, accounts or deletes: the
// only writes are the ones listed in WRITES at the bottom, and a test fails if any other request is made.

export type Fail = "notRunning" | "notPaired" | "refused" | "different" | "notFound" | "conflict" | "rateLimited" | "other";

// An error whose message is for the person: Glossa shows it as it is (plain = true).
export class AnyError extends Error {
  kind: Fail;
  status = 0;
  plain = true;
  constructor(kind: Fail, message: string, status = 0) {
    super(message);
    this.kind = kind;
    this.status = status;
  }
}

export const isKind = (e: unknown, k: Fail): boolean => !!e && (e as AnyError).kind === k;

// say turns a failure into one plain sentence.
export function explain(kind: Fail, detail = ""): string {
  switch (kind) {
    case "notRunning": return "Glossa couldn’t find the Any app on this computer. Open Any, or type its address in this plugin’s settings.";
    case "notPaired": return "Pair Glossa with Any first. In Settings → Plugins, open Any and choose “Pair with Any”.";
    case "different": return "This is a different Any account; pair again.";
    case "refused": return "Any refused Glossa. Check Any’s own settings, then try again.";
    case "notFound": return "Any has no such page or space. It may have been deleted.";
    case "conflict": return "That page changed in Any since Glossa read it. Try again.";
    case "rateLimited": return "Any asked Glossa to slow down. Try again in a minute.";
  }
  return "Any did not answer as expected" + (detail ? ": " + detail : ".");
}

export const fail = (kind: Fail, detail = "", status = 0) => new AnyError(kind, explain(kind, detail), status);

// A record is an object's row: the built-in values sit under the owner "any" (any.name, any.type), and a
// type's values under the type's id, keyed by property id. Both the nested and the dotted form are read.
export type Rec = Record<string, any>;

export function recGet(r: Rec, owner: string, name: string): any {
  const m = r[owner];
  if (m && typeof m === "object" && name in m) return m[name];
  return r[owner + "." + name];
}

// text reads a value Any may write as a string, a number or {"$date": "…"}.
export function text(v: any): string {
  if (typeof v === "string") return v;
  if (typeof v === "number") return String(Math.trunc(v));
  if (v && typeof v === "object" && typeof v.$date === "string") return v.$date;
  return "";
}

export const recName = (r: Rec) => text(recGet(r, "any", "name")).trim();
export const recType = (r: Rec) => text(recGet(r, "any", "type"));

export function recModified(r: Rec): string {
  for (const k of ["modifiedAt", "updatedAt"]) {
    const s = text(r[k]) || text(recGet(r, "any", k));
    if (s) return s;
  }
  return "";
}

// gone: a page in the bin (a top-level "bin" value) or marked deleted, as the real Any app writes them.
export function recGone(r: Rec): boolean {
  if ("_deletedAt" in r) return true;
  if (r.bin !== undefined && r.bin !== null) return true;
  const cols = recGet(r, "any", "collections");
  return Array.isArray(cols) && cols.includes("bin");
}

export interface Space { id: string; name: string }
export interface Page { id: string; space: string; name: string; markdown: string; version: string; type: string; modified: string; rec: Rec }
export interface PageRow { id: string; name: string; type: string; snippet: string; modified: string }
export interface TypeInfo { id: string; name: string; xKey: string; builtIn: boolean }
export interface PropDef { id: string; name: string; kind: string; xFormat?: any; items?: PropDef; properties?: PropDef[] }

export const BODY = "editor_blocks"; // the editor collection that holds a page's text

const enc = encodeURIComponent;
const spacePath = (s: string) => "/v1/spaces/" + enc(s);
const objectPath = (s: string, id: string) => spacePath(s) + "/objects/" + enc(id);

// rejections lists the reasons Any gave for operations it did not accept, even on a 200.
export function rejections(data: any): { index: number; reason: string }[] {
  const out: { index: number; reason: string }[] = [];
  if (data && Array.isArray(data.rejections)) {
    for (const r of data.rejections) out.push({ index: typeof r.opIndex === "number" ? r.opIndex : -1, reason: String(r.reason || "no reason given") });
  }
  return out;
}

export class Client {
  private pageTypeIds: Record<string, string> = {};
  constructor(public root: string, public key: string) {}

  async call(method: string, path: string, body?: unknown): Promise<any> {
    const headers: Record<string, string> = { Accept: "application/json" };
    if (body !== undefined) headers["Content-Type"] = "application/json";
    if (this.key) headers.Authorization = "Bearer " + this.key;
    let res;
    try {
      res = await glossa.net.fetch(this.root + path, { method: method as any, headers, body: body === undefined ? undefined : JSON.stringify(body) });
    } catch (e) {
      throw fail("notRunning");
    }
    if (!res.ok) throw statusError(res.status, res.body);
    if (!res.body || !res.body.trim()) return {};
    try {
      return JSON.parse(res.body);
    } catch (e) {
      throw fail("other", "the answer was not understood");
    }
  }

  async spaces(): Promise<Space[]> {
    const r = await this.call("GET", "/v1/spaces");
    return Array.isArray(r.spaces) ? r.spaces.map((s: any) => ({ id: String(s.id), name: String(s.name || "") })) : [];
  }

  async health(): Promise<string> {
    const r = await this.call("GET", "/v1/health");
    return typeof r.account === "string" ? r.account : "";
  }

  async types(space: string): Promise<TypeInfo[]> {
    const r = await this.call("GET", spacePath(space) + "/types");
    return (Array.isArray(r.types) ? r.types : []).map((t: any) => ({ id: String(t.id), name: String(t.name || ""), xKey: String(t.xKey || ""), builtIn: !!t.builtIn }));
  }

  // pageType finds the id of the plain page type in a space: the type whose xKey is "page", else the one named
  // Page. Any calls a plain document "page", so that is the answer when the list has neither.
  async pageType(space: string): Promise<string> {
    if (this.pageTypeIds[space]) return this.pageTypeIds[space];
    const list = await this.types(space);
    let id = "page";
    const byKey = list.find((t) => t.xKey === "page");
    const byName = list.find((t) => t.name.toLowerCase() === "page");
    if (byKey) id = byKey.id;
    else if (byName) id = byName.id;
    this.pageTypeIds[space] = id;
    return id;
  }

  async properties(space: string, typeId: string): Promise<PropDef[]> {
    const r = await this.call("GET", spacePath(space) + "/types/" + enc(typeId) + "/properties");
    return Array.isArray(r.properties) ? r.properties : [];
  }

  async record(space: string, id: string): Promise<Rec> {
    const r = await this.call("GET", objectPath(space, id));
    return r.record && typeof r.record === "object" ? r.record : {};
  }

  async markdown(space: string, id: string): Promise<{ content: string; version: string }> {
    try {
      const r = await this.call("GET", objectPath(space, id) + "/editor/" + BODY + "/markdown");
      return { content: typeof r.content === "string" ? r.content : "", version: typeof r.version === "string" ? r.version : "" };
    } catch (e) {
      if (isKind(e, "notFound")) return { content: "", version: "" }; // an object that has no text yet
      throw e;
    }
  }

  // get fetches one page with its text. A page in the bin or deleted is "not found".
  async get(space: string, id: string): Promise<Page> {
    const rec = await this.record(space, id);
    if (recGone(rec)) throw fail("notFound");
    const md = await this.markdown(space, id);
    return { id, space, name: recName(rec), markdown: md.content, version: md.version, type: recType(rec), modified: recModified(rec), rec };
  }

  async putMarkdown(space: string, id: string, content: string, version: string): Promise<any> {
    const body: Record<string, unknown> = { content };
    if (version) body.ifVersion = version;
    return this.call("PUT", objectPath(space, id) + "/editor/" + BODY + "/markdown", body);
  }

  // updateText replaces a page's text. It reads the text's version first and sends it back, so a change made in
  // Any in between is not overwritten: that is "conflict".
  async updateText(space: string, id: string, content: string): Promise<void> {
    const md = await this.markdown(space, id);
    await this.putMarkdown(space, id, content, md.version);
  }

  // create makes a page of a type. props are the type's property values by property id (never new properties).
  async create(space: string, typeId: string, name: string, props: Record<string, unknown>, markdown: string): Promise<{ id: string; rejected: string[] }> {
    const initial: Record<string, unknown> = { any: { name } };
    if (Object.keys(props).length) initial[typeId] = props;
    const r = await this.call("POST", spacePath(space) + "/objects", { type: typeId, initialProperties: initial });
    const id = typeof r.objectId === "string" ? r.objectId : "";
    if (!id) throw fail("other", "it did not say which page it made");
    const rej = rejections(r).map((x) => x.reason);
    if (markdown.trim()) await this.putMarkdown(space, id, markdown, "");
    return { id, rejected: rej };
  }

  // setType changes the type of an existing page. Its text stays.
  async setType(space: string, id: string, typeId: string): Promise<string[]> {
    const r = await this.call("POST", spacePath(space) + "/properties/" + enc(id) + "/type/" + enc(typeId), {});
    return rejections(r).map((x) => x.reason);
  }

  // setProps sets property values of a type (the owner) on a page.
  async setProps(space: string, id: string, owner: string, patch: Record<string, unknown>): Promise<{ index: number; reason: string }[]> {
    const r = await this.call("POST", spacePath(space) + "/properties/" + enc(id) + "/set/" + enc(owner), { patch });
    return rejections(r);
  }

  // pages lists or searches the pages of one space whose type is one of types (the plain page and the space's own
  // supertags). A listing is newest change first. Any filters by one type at a time, so each type is asked for on
  // its own and the answers are put together here.
  async pages(space: string, query: string, offset: number, limit: number, types: string[]): Promise<{ rows: PageRow[]; next: number }> {
    const want = new Set(types);
    const rows: PageRow[] = [];
    if (query.trim()) {
      const r = await this.call("POST", spacePath(space) + "/search", { query, limit: Math.min(offset + limit, 100) });
      const seen = new Set<string>();
      for (const h of Array.isArray(r.hits) ? r.hits : []) {
        const id = String(h.objectId || "");
        if (!id || seen.has(id)) continue;
        seen.add(id);
        let rec: Rec;
        try {
          rec = await this.record(space, id);
        } catch (e) {
          if (isKind(e, "notFound")) continue;
          throw e;
        }
        if (recGone(rec) || !want.has(recType(rec))) continue;
        rows.push({ id, name: recName(rec), type: recType(rec), snippet: String(h.data || "").trim(), modified: recModified(rec) });
      }
      const slice = rows.slice(offset);
      return { rows: slice.slice(0, limit), next: slice.length > limit ? offset + limit : 0 };
    }
    for (const typ of types) {
      for (const rec of await this.queryType(space, typ, offset + limit)) {
        const id = text(rec.id);
        if (id && !recGone(rec)) rows.push({ id, name: recName(rec), type: typ, snippet: "", modified: recModified(rec) });
      }
    }
    rows.sort((a, b) => (a.modified < b.modified ? 1 : a.modified > b.modified ? -1 : 0));
    const slice = rows.slice(offset);
    return { rows: slice.slice(0, limit), next: slice.length > limit ? offset + limit : 0 };
  }

  // queryType asks for the newest records of one type, the first limit of them.
  private async queryType(space: string, typ: string, limit: number): Promise<Rec[]> {
    const body: Record<string, unknown> = { filter: { "any.type": typ }, sort: ["-modifiedAt"], limit, offset: 0 };
    let r: any;
    try {
      r = await this.call("POST", spacePath(space) + "/objects/query", body);
    } catch (e) {
      if ((e as AnyError).status !== 400) throw e;
      delete body.sort; // the app did not take the sort: ask again without it (the listing is sorted here)
      r = await this.call("POST", spacePath(space) + "/objects/query", body);
    }
    return Array.isArray(r.records) ? r.records : [];
  }
}

// statusError reads Any's error envelope, {"error": {"code", "message"}}.
function statusError(status: number, raw: string): AnyError {
  let code = "";
  let msg = "";
  try {
    const e = JSON.parse(raw);
    code = e?.error?.code || "";
    msg = e?.error?.message || e?.message || "";
  } catch (e) {
    /* not JSON */
  }
  if (status === 401 || status === 403) return fail("refused");
  if (status === 404 || status === 410) return fail("notFound");
  if (status === 429) return fail("rateLimited");
  if (status === 409 && String(code).startsWith("markdown.conflict")) return fail("conflict");
  return fail("other", String(status) + " " + String(msg).trim(), status);
}

// probe asks Any a cheap question with no side effects and no key: 200 with a list of spaces, or 401/403 when Any
// refuses Glossa. It is how Glossa finds out where Any is. 0 means nothing there answers like Any.
export async function probe(root: string): Promise<number> {
  try {
    const res = await glossa.net.fetch(root + "/v1/spaces", { headers: { Accept: "application/json" } });
    if (res.status === 401 || res.status === 403) return res.status;
    if (res.status === 200) {
      try {
        return Array.isArray(JSON.parse(res.body).spaces) ? 200 : 0; // some other program answered
      } catch (e) {
        return 0;
      }
    }
  } catch (e) {
    /* nothing answered */
  }
  return 0;
}

// The routes Glossa writes to, and nothing else: a page's text, a new page, a page's type and property values
// (the values of a page, never the definition of a type or property).
export const WRITES = ["PUT /editor/.../markdown", "POST /objects", "POST /properties/{id}/type/{typeId}", "POST /properties/{id}/set/{typeId}"];
