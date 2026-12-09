// BookFusion's web API over glossa.net, as written up in docs/sources/bookfusion-api.md (facts only: addresses, fields and behaviour).
// Nothing here is copied from BookFusion's own KOReader plugin, which is AGPL-3.0. Every request is HTTPS to www.bookfusion.com.

// BookFusion must issue this id to Glossa. NEVER use "koreader": that is another app's id, and Glossa must not pose as it.
// Until BookFusion confirms "glossa", real sign-in may fail; the card then says so plainly (see signIn in auth.ts).
export const CLIENT_ID = "glossa";

export const HOST = "www.bookfusion.com";
const BASE = "https://" + HOST;

export type Fail = "signedOut" | "offline" | "notEnabled" | "other";

// An error whose message is for the person: Glossa shows it as it is (plain = true).
export class BFError extends Error {
  kind: Fail;
  plain = true;
  constructor(kind: Fail, message: string) {
    super(message);
    this.kind = kind;
  }
}

export const isKind = (e: unknown, k: Fail): boolean => !!e && (e as BFError).kind === k;

export function explain(kind: Fail, detail = ""): string {
  switch (kind) {
    case "signedOut": return "BookFusion doesn’t accept this sign-in any more. Sign in to BookFusion again in this plugin’s settings.";
    case "offline": return "Glossa couldn’t reach BookFusion. Check the internet connection; it will try again later.";
    case "notEnabled": return "BookFusion hasn’t enabled Glossa yet, so signing in isn’t possible for now.";
  }
  return "BookFusion did not answer as expected" + (detail ? ": " + detail : ".");
}

export const fail = (kind: Fail, detail = ""): BFError => new BFError(kind, explain(kind, detail));

export interface Reply { status: number; ok: boolean; headers: Record<string, string>; json: any; body: string }

const parse = (body: string): any => {
  try {
    return body ? JSON.parse(body) : null;
  } catch {
    return null;
  }
};

// One request. A network failure is "offline"; a 401 on a signed-in request is "signedOut". Other statuses are handed back to the caller.
export async function request(method: string, path: string, body?: unknown, token?: string | null): Promise<Reply> {
  const headers: Record<string, string> = { Accept: "application/json; api_version=10" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (token) headers.Authorization = "Bearer " + token;
  let res: FetchReply;
  try {
    res = await glossa.net.fetch(BASE + path, { method: method as FetchOptions["method"], headers, body: body === undefined ? undefined : JSON.stringify(body), waitOnLimit: true });
  } catch (e) {
    // Glossa's own refusals (a host the plugin did not declare) are worded for the person already; a lost connection is "offline".
    const msg = String((e as Error).message || "");
    if (/didn.t ask|not allowed|only use https/i.test(msg)) throw Object.assign(new Error(msg), { plain: true });
    throw fail("offline");
  }
  if (res.status === 401 && token) throw fail("signedOut");
  return { status: res.status, ok: res.ok, headers: res.headers, json: parse(res.body), body: res.body };
}

export const authed = async (method: string, path: string, body: unknown, token: string): Promise<Reply> => request(method, path, body, token);

// An error from a reply that was not 2xx, in plain words.
export function bad(r: Reply, what: string): BFError {
  const detail = r.json && (r.json.error_description || r.json.error || r.json.message);
  return fail("other", `${what} (status ${r.status}${typeof detail === "string" && detail ? ", " + detail : ""})`);
}

// A list in a reply: a bare array, or an array under one of the usual names.
export function listOf(json: any, ...names: string[]): any[] {
  if (Array.isArray(json)) return json;
  for (const n of [...names, "data", "items", "results"]) if (json && Array.isArray(json[n])) return json[n];
  return [];
}

// Every page of a search. BookFusion pages through the headers current-page, current-per-page and total-count.
export async function searchAll(path: string, body: Record<string, unknown>, token: string, names: string[], maxPages = 20): Promise<any[]> {
  const out: any[] = [];
  for (let page = 1; page <= maxPages; page++) {
    const r = await authed("POST", path, page === 1 ? body : { ...body, page }, token);
    if (!r.ok) throw bad(r, "BookFusion didn’t give its list");
    const got = listOf(r.json, ...names);
    out.push(...got);
    const total = Number(r.headers["total-count"]);
    if (!got.length || !total || out.length >= total) break;
  }
  return out;
}

// The host of a web address (there is no URL in the plugin runtime).
export const hostOf = (url: string): string => (/^https:\/\/([^/:?#]+)/i.exec(url) || [])[1]?.toLowerCase() || "";
