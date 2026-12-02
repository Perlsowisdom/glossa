// Readwise's own API, over glossa.net.fetch. Written from Readwise's public API documentation (https://readwise.io/api_deets):
// the token check, GET /api/v2/auth/, and the export, GET /api/v2/export/. Only these two are ever asked for, and only with GET.

export const ROOT = "https://readwise.io";
export const MAX_PAGES = 2000; // a guard: far more than anyone's library

export type Fail = "badToken" | "rateLimited" | "unreachable" | "unreadable" | "other";

// An error whose message is for the person: Glossa shows it as it is (plain = true).
export class ReadwiseError extends Error {
  kind: Fail;
  status = 0;
  plain = true;
  constructor(kind: Fail, message: string, status = 0) {
    super(message);
    this.kind = kind;
    this.status = status;
  }
}

export const isKind = (e: unknown, k: Fail): boolean => !!e && (e as ReadwiseError).kind === k;

// explain says what a failure means and what to do, in plain words.
export function explain(kind: Fail, status = 0): string {
  switch (kind) {
    case "badToken": return "Readwise did not accept this token. Copy it again from readwise.io/access_token.";
    case "rateLimited": return "Readwise asked Glossa to slow down. Try again in a minute.";
    case "unreachable": return "Glossa could not reach Readwise. Check your internet connection and try again.";
    case "unreadable": return "Readwise sent something Glossa could not read.";
  }
  return status ? `Readwise did not answer as expected (it said ${status}). Try again later.` : "Readwise did not answer as expected. Try again later.";
}

export const fail = (kind: Fail, status = 0) => new ReadwiseError(kind, explain(kind, status), status);

// A tag is an object with a name, or a bare string.
export type Tag = string | { name?: string };

export interface Highlight {
  id: number | string;
  is_deleted?: boolean;
  is_discard?: boolean;
  text?: string;
  note?: string;
  location?: number | string | null;
  location_type?: string;
  highlighted_at?: string;
  updated_at?: string;
  url?: string;
  readwise_url?: string;
  tags?: Tag[];
}

export interface Source {
  user_book_id: number | string;
  is_deleted?: boolean;
  title?: string;
  readable_title?: string;
  author?: string;
  category?: string;
  source_url?: string;
  readwise_url?: string;
  book_tags?: Tag[];
  document_note?: string;
  highlights?: Highlight[];
}

export interface Page {
  count?: number;
  nextPageCursor?: string | null;
  results?: Source[];
}

const q = (o: Record<string, string>) => Object.keys(o).map((k) => `${encodeURIComponent(k)}=${encodeURIComponent(o[k])}`).join("&");

// get makes one request. Errors never contain the token or the address.
async function get(token: string, path: string, query: Record<string, string> = {}): Promise<string> {
  const qs = q(query);
  let res;
  try {
    res = await glossa.net.fetch(ROOT + path + (qs ? "?" + qs : ""), { headers: { Authorization: "Token " + token }, waitOnLimit: true });
  } catch (e) {
    const m = String((e as Error)?.message || "").toLowerCase();
    if (m.includes("took too long") || m.includes("could not reach")) throw fail("unreachable");
    throw e;
  }
  if (res.status === 200 || res.status === 204) return res.body;
  if (res.status === 401 || res.status === 403) throw fail("badToken", res.status);
  if (res.status === 429) throw fail("rateLimited", res.status);
  throw fail("other", res.status);
}

export async function checkToken(token: string): Promise<void> {
  await get(token, "/api/v2/auth/");
}

// exportPage fetches one page of the export: every source with highlights updated after the time (all of them when it is
// empty). Deleted highlights are included so an import can take them out of their notes.
export async function exportPage(token: string, updatedAfter: string, cursor: string): Promise<Page> {
  const query: Record<string, string> = { includeDeleted: "true" };
  if (updatedAfter) query.updatedAfter = updatedAfter;
  if (cursor) query.pageCursor = cursor;
  const body = await get(token, "/api/v2/export/", query);
  try {
    const p = JSON.parse(body) as Page;
    if (!p || typeof p !== "object") throw new Error("not an object");
    return p;
  } catch (e) {
    throw fail("unreadable");
  }
}
