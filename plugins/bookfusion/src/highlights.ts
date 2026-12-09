// Highlights both ways for a linked book. BookFusion's highlights become Readium annotations that Glossa places on the book
// (items.placeAnnotations), with the chapter, the offsets (UTF-16 code units) and the words around the quote; Glossa's highlights are
// sent to BookFusion with the same things. Each highlight keeps a link holding what each side looked like at the last sync (its note and
// colour), so a highlight that did not change is not sent again, a change goes to the other side, and a delete goes to the bin or to
// BookFusion's trash and never further:
//  - deleted in BookFusion: the highlight goes to Glossa's bin (items.binHighlight; its history brings it back), unless Glossa changed it
//    since the last sync, in which case it is sent to BookFusion again;
//  - deleted (binned) in Glossa: deleted in BookFusion, unless BookFusion changed it since, in which case it is left there;
//  - changed on both sides: the newer change wins, and the older note is kept (Glossa's own change history for a note Glossa gives up,
//    and the link's `lost` for a note BookFusion gives up).

import { authed, bad, searchAll } from "./api";
import { colourOf, hexOf } from "./colours";
import { BookLink } from "./state";

const ANN = "urn:bookfusion:highlight:";
const MASS = 5; // more than this many deletes at once, and more than half of them, is not believed: see below

type Sel = { type: string; [k: string]: unknown };
const selectorOf = (a: Annotation, type: string): Sel | undefined => (a.target?.selector || []).find((s) => s.type === type);

const note = (s: unknown): string => String(s || "").trim();

// What a highlight looks like on either side, as far as both can say: its note and its colour.
const gPrint = (a: Annotation): string => glossa.sync.hash("hl", note(a.body?.value), String(a.body?.color || "yellow"));
const bPrint = (h: BFHighlight): string => glossa.sync.hash("hl", note(h.note), colourOf(h.color));

export interface BFHighlight {
  id: number | string;
  book_id?: number | string;
  quote_text?: string;
  chapter_title?: string;
  added_at?: string;
  updated_at?: string;
  note?: string;
  color?: string;
  chapter_index?: number;
  start_offset?: number;
  end_offset?: number;
  quote_prefix?: string;
  quote_suffix?: string;
  start_x?: number; start_y?: number; end_x?: number; end_y?: number;
}

interface Mark { ann: string; gid?: string; g: string; b: string; bc?: string; np?: boolean; gone?: boolean; lost?: { note: string; at: number }[] }

const marksOf = (rec: LinkRecord | undefined): Mark => ((rec && rec.extra) || { ann: "", g: "", b: "" }) as Mark;

const apiBook = (b: BookLink): number | string => (/^\d+$/.test(b.bfId) ? Number(b.bfId) : b.bfId);

// ---- BookFusion's highlight as a Readium annotation, and back ------------------------------------------------------------

export function toAnnotation(h: BFHighlight, fmt: "epub" | "pdf"): Annotation | null {
  const exact = String(h.quote_text || "");
  if (!exact) return null;
  const selector: Sel[] = [{ type: "TextQuoteSelector", exact, prefix: String(h.quote_prefix || ""), suffix: String(h.quote_suffix || "") }];
  if (fmt === "epub" && Number.isInteger(h.chapter_index)) {
    if (Number.isInteger(h.start_offset) && Number.isInteger(h.end_offset)) selector.push({ type: "glossa:ChapterSelector", spine: h.chapter_index, startOffset: h.start_offset, endOffset: h.end_offset });
  } else if (fmt === "pdf" && Number.isInteger(h.chapter_index) && [h.start_x, h.start_y, h.end_x, h.end_y].every((n) => typeof n === "number")) {
    const l = Math.min(h.start_x!, h.end_x!), r = Math.max(h.start_x!, h.end_x!), t = Math.min(h.start_y!, h.end_y!), bt = Math.max(h.start_y!, h.end_y!);
    selector.push({ type: "glossa:PageSelector", page: h.chapter_index, boxes: [[l, t, r, bt]] });
  }
  const n = note(h.note);
  const a: Annotation = {
    id: ANN + h.id, type: "Annotation", motivation: n ? "commenting" : "highlighting",
    target: { source: "", selector, meta: h.chapter_title ? { headings: [{ level: 1, txt: String(h.chapter_title) }] } : undefined },
    body: { type: "TextualBody", value: n, color: colourOf(h.color), highlight: "solid" },
  };
  if (h.added_at) a.created = h.added_at;
  if (n) a.body!.format = "text/markdown";
  return a;
}

// Glossa's highlight as BookFusion keeps it, or null when it lacks what BookFusion needs (the words and the place in the chapter or page).
export function fromAnnotation(a: Annotation, b: BookLink): Record<string, unknown> | null {
  const quote = selectorOf(a, "TextQuoteSelector");
  const exact = String(quote?.exact || "");
  if (!exact) return null;
  const out: Record<string, unknown> = {
    book_id: apiBook(b), quote_text: exact, quote_prefix: String(quote?.prefix || ""), quote_suffix: String(quote?.suffix || ""),
    note: note(a.body?.value), color: hexOf(String(a.body?.color || "yellow")), added_at: a.created || new Date().toISOString(),
  };
  const heads = (a.target?.meta as { headings?: unknown } | undefined)?.headings;
  if (Array.isArray(heads) && heads.length) {
    const last = heads[heads.length - 1] as { txt?: string } | string;
    out.chapter_title = String(typeof last === "string" ? last : last.txt || "");
  }
  const ch = selectorOf(a, "glossa:ChapterSelector") as { spine?: number; startOffset?: number; endOffset?: number } | undefined;
  const pg = selectorOf(a, "glossa:PageSelector") as { page?: number; boxes?: number[][] } | undefined;
  if (b.fmt === "epub" && ch && Number.isInteger(ch.spine) && Number.isInteger(ch.startOffset) && Number.isInteger(ch.endOffset)) {
    out.chapter_index = ch.spine; out.start_offset = ch.startOffset; out.end_offset = ch.endOffset;
    return out;
  }
  if (b.fmt === "pdf" && pg && Number.isInteger(pg.page) && pg.boxes && pg.boxes.length) {
    const first = pg.boxes[0], last = pg.boxes[pg.boxes.length - 1];
    out.chapter_index = pg.page; out.start_x = first[0]; out.start_y = first[1]; out.end_x = last[2]; out.end_y = last[3];
    return out;
  }
  return null;
}

// ---- reading both sides --------------------------------------------------------------------------------------------------

async function glossaHighlights(bookId: string): Promise<HighlightItem[]> {
  const out: HighlightItem[] = [];
  for (let offset = 0; offset < 5000; offset += 500) {
    const page = await glossa.items.list("highlight", { bookId, limit: 500, offset });
    out.push(...(page as HighlightItem[]));
    if (page.length < 500) break;
  }
  return out;
}

async function readGlossa(bookId: string): Promise<{ ann: Map<string, Annotation>; gid: Map<string, HighlightItem> }> {
  const ann = new Map<string, Annotation>();
  for (const a of (await glossa.items.annotations({ bookId })).set.items || []) if (a.id) ann.set(a.id, a);
  const gid = new Map<string, HighlightItem>();
  for (const h of await glossaHighlights(bookId)) if (h.annotationId) gid.set(h.annotationId, h);
  return { ann, gid };
}

const timeOf = (iso: unknown): number => {
  const t = Date.parse(String(iso || ""));
  return Number.isFinite(t) ? t : 0;
};

type SaveRow = { kind: ItemKind; itemId: string; outsideId: string; fingerprint: string; extra: unknown };
const row = (b: BookLink, bfId: string | number, m: Mark): SaveRow => ({ kind: "highlight", itemId: `${b.bookId}/${bfId}`, outsideId: `${b.bfId}/${bfId}`, fingerprint: (m.g + "." + m.b).slice(0, 500), extra: m });

export interface Counts { here: number; there: number; unsent: number }

// ---- one book --------------------------------------------------------------------------------------------------------------

export async function syncHighlights(b: BookLink, tk: string): Promise<Counts> {
  const c: Counts = { here: 0, there: 0, unsent: 0 };
  const bf = (await searchAll("/api/user/highlights/search", { book_id: apiBook(b) }, tk, ["highlights"])) as BFHighlight[];
  const bfById = new Map<string, BFHighlight>();
  for (const h of bf) bfById.set(String(h.id), h);
  let { ann, gid } = await readGlossa(b.bookId);

  const recs = new Map<string, LinkRecord>();
  for (const r of await glossa.links.list("highlight", { prefix: b.bookId + "/" })) recs.set(r.itemId.slice(b.bookId.length + 1), r);
  const annToRec = new Set<string>();
  for (const r of recs.values()) annToRec.add(marksOf(r).ann);

  const save: SaveRow[] = [];
  const drop: { kind: ItemKind; itemId: string }[] = [];
  const fresh: BFHighlight[] = [];

  // BookFusion's highlights
  for (const h of bf) {
    const id = String(h.id);
    const rec = recs.get(id);
    const m = marksOf(rec);
    const bNow = bPrint(h);
    if (!rec) {
      const g = ann.get(ANN + id);
      if (g) save.push(row(b, id, { ann: ANN + id, gid: gid.get(ANN + id)?.id, g: gPrint(g), b: bNow, bc: h.color })); // known to Glossa already: adopt it as it is
      else fresh.push(h);
      continue;
    }
    if (m.gone || m.np) continue;
    const g = ann.get(m.ann);
    if (!g) {
      // Binned or deleted in Glossa. Deleted in BookFusion too if BookFusion did not change it since; else BookFusion's change is kept there.
      if (m.b === bNow) {
        const r = await authed("DELETE", `/api/user/highlights/${encodeURIComponent(id)}`, undefined, tk);
        if (!r.ok && r.status !== 404) throw bad(r, "BookFusion didn’t delete a highlight");
        drop.push({ kind: "highlight", itemId: `${b.bookId}/${id}` });
        c.there++;
      } else {
        save.push(row(b, id, { ...m, gone: true }));
      }
      continue;
    }
    const gNow = gPrint(g);
    const act = glossa.sync.decide(gNow, m.g, bNow, m.b, gNow === bNow);
    if (act === "nothing") {
      if (m.g !== gNow || m.b !== bNow) save.push(row(b, id, { ...m, g: gNow, b: bNow, bc: h.color }));
      continue;
    }
    let toBF = act === "keepOwn";
    const gItem = gid.get(m.ann);
    if (act === "ask") {
      // both changed: the newer one wins (BookFusion's own time of the change if it gives one, else when the highlight was made)
      toBF = (gItem?.updatedAt || gItem?.createdAt || 0) >= (timeOf(h.updated_at) || timeOf(h.added_at));
    }
    if (toBF) {
      const body: Record<string, unknown> = { note: note(g.body?.value) };
      if (colourOf(h.color) !== String(g.body?.color || "yellow")) body.color = hexOf(String(g.body?.color || "yellow"));
      const r = await authed("PATCH", `/api/user/highlights/${encodeURIComponent(id)}`, body, tk);
      if (!r.ok) throw bad(r, "BookFusion didn’t take a change to a highlight");
      const lost = act === "ask" && note(h.note) && note(h.note) !== note(g.body?.value) ? [...(m.lost || []), { note: note(h.note), at: Date.now() }].slice(-3) : m.lost;
      save.push(row(b, id, { ...m, g: gNow, b: glossa.sync.hash("hl", note(g.body?.value), String(g.body?.color || "yellow")), bc: String(body.color || h.color || ""), lost }));
      c.there++;
    } else if (gItem) {
      await glossa.items.changeHighlight(gItem.id, { style: colourOf(h.color), note: note(h.note) });
      save.push(row(b, id, { ...m, g: bNow, b: bNow, bc: h.color }));
      c.here++;
    }
  }

  // highlights BookFusion no longer has
  const gone = [...recs.entries()].filter(([id]) => !bfById.has(id));
  const believe = !(gone.length > MASS && gone.length * 2 > recs.size);
  for (const [id, rec] of gone) {
    const m = marksOf(rec);
    const key = `${b.bookId}/${id}`;
    if (m.np || m.gone) { drop.push({ kind: "highlight", itemId: key }); continue; }
    const g = ann.get(m.ann);
    if (!g) { drop.push({ kind: "highlight", itemId: key }); continue; }
    if (!believe) continue; // BookFusion lost nearly all of them at once: more likely a glitch than a clean-out, so nothing is binned
    const gItem = gid.get(m.ann);
    if (gPrint(g) === m.g) {
      if (gItem) await glossa.items.binHighlight(gItem.id);
      drop.push({ kind: "highlight", itemId: key });
      c.here++;
    } else {
      // Glossa changed it since the last sync: it stays, and goes to BookFusion again
      const sent = fromAnnotation(g, b);
      drop.push({ kind: "highlight", itemId: key });
      if (sent) {
        const r = await authed("POST", "/api/user/highlights", sent, tk);
        const nid = r.ok && r.json && (r.json.id ?? (r.json.highlight && r.json.highlight.id));
        if (nid === undefined || nid === null) throw bad(r, "BookFusion didn’t take a highlight");
        save.push(row(b, nid, { ann: m.ann, gid: gItem?.id, g: gPrint(g), b: glossa.sync.hash("hl", note(g.body?.value), String(g.body?.color || "yellow")) }));
        annToRec.add(m.ann);
        c.there++;
      }
    }
  }

  // highlights only Glossa has
  for (const [annId, g] of ann) {
    if (annToRec.has(annId) || annId.startsWith(ANN)) continue;
    const sent = fromAnnotation(g, b);
    if (!sent) { c.unsent++; continue; }
    const r = await authed("POST", "/api/user/highlights", sent, tk);
    const nid = r.ok && r.json && (r.json.id ?? (r.json.highlight && r.json.highlight.id));
    if (nid === undefined || nid === null) throw bad(r, "BookFusion didn’t take a highlight");
    save.push(row(b, nid, { ann: annId, gid: gid.get(annId)?.id, g: gPrint(g), b: glossa.sync.hash("hl", note(g.body?.value), String(g.body?.color || "yellow")), bc: String(sent.color) }));
    c.there++;
  }

  // highlights only BookFusion has
  if (fresh.length) {
    const list = fresh.map((h) => toAnnotation(h, b.fmt));
    const ok = list.filter((a): a is Annotation => !!a);
    if (ok.length) await glossa.items.placeAnnotations(ok, { bookId: b.bookId });
    ({ ann, gid } = await readGlossa(b.bookId));
    for (const h of fresh) {
      const a = ann.get(ANN + h.id);
      if (a) c.here++;
      // one Glossa could not place is remembered too, so it is not tried again every sync
      save.push(row(b, String(h.id), { ann: ANN + h.id, gid: gid.get(ANN + h.id)?.id, g: a ? gPrint(a) : "", b: bPrint(h), bc: h.color, np: a ? undefined : true }));
    }
  }

  if (drop.length || save.length) {
    const kept = new Set(save.map((r) => r.itemId));
    await glossa.links.batch({ set: save, remove: drop.filter((d) => !kept.has(d.itemId)) });
  }
  return c;
}
