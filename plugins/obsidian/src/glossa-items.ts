// Reading and writing Glossa's side, through glossa.items.

import { Item, Kind, MAX_TAGS, MAX_TAG_LEN, MAX_TITLE, FileView, cut, ownPassages, tagKey } from "./model";
import { KEY_PREACHED, KEY_PASSAGES, KEY_THEME } from "./frontmatter";

export function itemOfNote(n: NoteItem): Item {
  return {
    kind: "note", id: n.id, title: n.title || "", body: n.body || "", docKind: "", passages: n.passage ? [n.passage] : [], tags: n.tags || [],
    created: n.createdAt || 0, updated: n.updatedAt || 0, preached: "", theme: "",
  };
}

export function itemOfSermon(d: SermonItem): Item {
  return {
    kind: "sermon", id: d.id, title: d.title || "", body: d.body || "", docKind: d.docKind || "", passages: d.passages || [], tags: d.tags || [],
    created: d.createdAt || 0, updated: d.updatedAt || 0, preached: d.preachedOn || "", theme: d.theme || "",
  };
}

// isGone: the note or sermon is not there (deleted, or in the bin).
export function isGone(e: unknown): boolean {
  const m = String((e as Error)?.message || "").toLowerCase();
  return /\bbin\b/.test(m) || m.includes("no note") || m.includes("no document") || m.includes("not found") || m.includes("no such");
}

// loadItem reads one note or sermon; null when it is not there (deleted, or in the bin).
export async function loadItem(kind: Kind, id: string): Promise<Item | null> {
  try {
    return kind === "note" ? itemOfNote((await glossa.items.get("note", id)) as NoteItem) : itemOfSermon((await glossa.items.get("sermon", id)) as SermonItem);
  } catch (e) {
    if (isGone(e)) return null;
    throw e;
  }
}

const PAGE = 500;

// loadAll reads every note, and with sermons every sermon, lesson and study, newest first, page by page.
export async function loadAll(notes: boolean, sermons: boolean): Promise<Item[]> {
  const out: Item[] = [];
  for (const [want, kind] of [[notes, "note"], [sermons, "sermon"]] as const) {
    if (!want) continue;
    for (let offset = 0; offset < 50000 - PAGE; offset += PAGE) {
      const page = await glossa.items.list(kind, { limit: PAGE, offset });
      for (const it of page) out.push(kind === "note" ? itemOfNote(it as NoteItem) : itemOfSermon(it as SermonItem));
      if (page.length < PAGE) break;
    }
  }
  return out;
}

// parseable splits passages into those Glossa can read (written the way Glossa writes them) and those it cannot.
export async function parseable(list: string[]): Promise<{ ok: string[]; bad: string[] }> {
  const clean = ownPassages(list);
  const canon = clean.length ? await glossa.items.passages(clean) : [];
  const ok: string[] = [];
  const bad: string[] = [];
  clean.forEach((p, i) => (canon[i] ? ok.push(canon[i]) : bad.push(p)));
  return { ok, bad };
}

// glossaTags maps a file's tags to Glossa's: a tag that is an existing tag with its spaces turned into hyphens stays the existing one, and the
// rest are cut to what a note can hold.
export function glossaTags(file: string[], current: string[]): string[] {
  const have = new Map<string, string>();
  for (const t of current) have.set(tagKey(t), t);
  const out: string[] = [];
  for (let k of file) {
    const t = have.get(k);
    if (t !== undefined) k = t;
    if (Array.from(k).length > MAX_TAG_LEN || out.length >= MAX_TAGS) continue;
    out.push(k);
  }
  return out;
}

const fieldText = (fv: FileView, key: string) => (fv.p.fields.get(key)?.text || "").trim();

// newFrom makes a note or sermon from a file's text and returns its id, plus passages it could not attach.
export async function newFrom(fv: FileView, body: string, titleSuffix: string): Promise<{ id: string; bad: string[] }> {
  const title = cut(fv.title.trim(), MAX_TITLE) + titleSuffix;
  const { ok, bad } = await parseable(fv.passages);
  if (fv.kind === "sermon") {
    const fields: ItemFields = { title, body, passages: ok };
    if (fv.docKind === "sermon" || fv.docKind === "lesson" || fv.docKind === "study") fields.docKind = fv.docKind;
    const day = fieldText(fv, KEY_PREACHED);
    if (day.length === 10) fields.preachedOn = day;
    const theme = fieldText(fv, KEY_THEME);
    if (theme !== "") fields.theme = cut(theme, 200);
    try {
      return { id: (await glossa.items.create("sermon", fields)).id, bad };
    } catch {
      // A date or theme the document would not take: try again without the details.
      delete fields.preachedOn;
      delete fields.theme;
      return { id: (await glossa.items.create("sermon", fields)).id, bad };
    }
  }
  const fields: ItemFields = { title, body, tags: glossaTags(fv.tags, []) };
  const rest = bad.slice();
  if (ok.length) {
    fields.passage = ok[0];
    rest.push(...ok.slice(1)); // a note holds one passage
  }
  return { id: (await glossa.items.create("note", fields)).id, bad: rest };
}

// pull puts a file's text into an existing note or sermon. It returns the passages it could not attach.
export async function pull(it: Item, fv: FileView, body: string): Promise<string[]> {
  const title = cut(fv.title.trim(), MAX_TITLE);
  const { ok, bad } = await parseable(fv.passages);
  const hasPassages = fv.p.fields.has(KEY_PASSAGES);
  if (it.kind === "sermon") {
    const fields: ItemFields = { body };
    if (title !== "") fields.title = title;
    if (hasPassages) fields.passages = ok;
    await glossa.items.update("sermon", it.id, fields);
    return bad;
  }
  const fields: ItemFields = { title, body, tags: glossaTags(fv.tags, it.tags) };
  const rest = bad.slice();
  if (hasPassages) {
    let want = "";
    if (ok.length) {
      want = ok[0];
      rest.push(...ok.slice(1));
    }
    if (want !== (it.passages[0] || "")) fields.passage = want;
  }
  await glossa.items.update("note", it.id, fields);
  return rest;
}
