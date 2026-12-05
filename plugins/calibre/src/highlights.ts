// Highlights both ways, for books on the content server. Calibre's highlights become Readium annotations that Glossa places on the
// linked book (items.placeAnnotations, which only adds), and Glossa's highlights are sent to Calibre when the person turned that on.
// Each highlight keeps a link: the print of each side at the last sync, and the colour Calibre gave it, so a highlight goes round
// and comes back the same. Deletes are never synced: a highlight gone from one side is left alone on the other.

import { CalHighlight, Client, explain, fail, isKind, readHighlights, writeHighlights } from "./api";
import { Highlights } from "./state";

export const FORMAT = "EPUB"; // highlights are kept for the EPUB of a book

// ---- colours -----------------------------------------------------------------------------------------------------------

const RGB: Record<string, [number, number, number]> = {
  yellow: [255, 212, 0], orange: [241, 152, 55], pink: [229, 110, 238], green: [95, 178, 54], blue: [46, 168, 229], purple: [162, 138, 229],
};
const CALIBRE_NAMES: Record<string, string> = { yellow: "yellow", green: "green", blue: "blue", purple: "purple", red: "pink" };
const TO_CALIBRE: Record<string, string> = { yellow: "yellow", green: "green", blue: "blue", purple: "purple", pink: "red" };

function nearest(css: string): string {
  const m = /^#?([0-9a-f]{6})$/i.exec(css.trim()) || /^#?([0-9a-f])([0-9a-f])([0-9a-f])$/i.exec(css.trim());
  if (!m) return "yellow";
  const hex = m.length === 2 ? m[1] : m[1] + m[1] + m[2] + m[2] + m[3] + m[3];
  const v = parseInt(hex, 16), r = (v >> 16) & 255, g = (v >> 8) & 255, b = v & 255;
  let best = "yellow", bd = Infinity;
  for (const k of Object.keys(RGB)) {
    const d = (RGB[k][0] - r) ** 2 + (RGB[k][1] - g) ** 2 + (RGB[k][2] - b) ** 2;
    if (d < bd) { best = k; bd = d; }
  }
  return best;
}

// The Readium colour for Calibre's style: a built-in colour by its name, any other colour to the nearest of the six.
export function colourOf(style: CalHighlight["style"]): string {
  if (!style) return "yellow";
  if (style.type === "builtin" || style.which) return CALIBRE_NAMES[String(style.which)] || "yellow";
  if (style.css) return nearest(String(style.css));
  return "yellow";
}

// Calibre's style for a Readium colour. Orange has no built-in colour in Calibre, so it goes as a colour code.
export function styleFor(colour: string): NonNullable<CalHighlight["style"]> {
  if (TO_CALIBRE[colour]) return { type: "builtin", kind: "color", which: TO_CALIBRE[colour] };
  const c = RGB[colour] || RGB.yellow;
  return { type: "css", kind: "color", css: "#" + c.map((n) => n.toString(16).padStart(2, "0")).join("") };
}

// ---- places ------------------------------------------------------------------------------------------------------------

const clean = (cfi: string | undefined): string => String(cfi || "").trim().replace(/^epubcfi\(/, "").replace(/\)$/, "").replace(/^.*!/, "");

// Calibre keeps a highlight's start and end as two paths inside the chapter; the Readium selector holds one range, "P,S,E": the
// steps both share, then the rest of each.
export function toRange(start?: string, end?: string): string {
  const a = clean(start), b = clean(end);
  if (!a || !b) return "";
  const parse = (s: string): { steps: string[]; off: string } => {
    const i = s.lastIndexOf(":");
    const path = i >= 0 && !s.slice(i + 1).includes("/") ? s.slice(0, i) : s;
    return { steps: path.split("/").filter(Boolean).map((x) => "/" + x), off: i >= 0 && !s.slice(i + 1).includes("/") ? s.slice(i + 1) : "0" };
  };
  const x = parse(a), y = parse(b);
  let k = 0;
  while (k < x.steps.length && k < y.steps.length && x.steps[k] === y.steps[k] && k < Math.min(x.steps.length, y.steps.length) - 1) k++;
  if (!k) return "";
  return x.steps.slice(0, k).join("") + "," + x.steps.slice(k).join("") + ":" + x.off + "," + y.steps.slice(k).join("") + ":" + y.off;
}

// A Readium range back to Calibre's two paths.
export function fromRange(value: string): { start: string; end: string } | null {
  const parts = clean(value).split(",");
  if (parts.length === 3) return { start: parts[0] + parts[1], end: parts[0] + parts[2] };
  if (parts.length === 1 && parts[0]) return { start: parts[0], end: parts[0] };
  return null;
}

// ---- the two shapes ---------------------------------------------------------------------------------------------------

const idOf = (uuid: string): string => "urn:uuid:" + uuid;
const uuidOf = (id: string): string => String(id).replace(/^urn:uuid:/, "");

export function toAnnotation(c: CalHighlight): Annotation {
  const selector: { type: string; [k: string]: unknown }[] = [];
  if (c.highlighted_text) selector.push({ type: "TextQuoteSelector", exact: c.highlighted_text });
  const range = toRange(c.start_cfi, c.end_cfi);
  if (range) selector.push({ type: "EPUBCFISelector", value: range });
  const note = (c.notes || "").trim();
  const a: Annotation = {
    id: idOf(c.uuid), type: "Annotation", motivation: note ? "commenting" : "highlighting",
    target: { source: String(c.spine_name || ""), selector },
    body: { type: "TextualBody", value: note, color: colourOf(c.style), highlight: "solid" },
  };
  if (c.timestamp) a.created = c.timestamp;
  if (note) a.body!.format = "text/markdown";
  return a;
}

const selectorOf = (a: Annotation, type: string): { [k: string]: unknown } | undefined => (a.target?.selector || []).find((s) => s.type === type);

// Glossa's highlight as Calibre's viewer keeps it, or null when it lacks what Calibre needs (the words and the place in the chapter).
export function fromAnnotation(a: Annotation, keep?: CalHighlight["style"]): CalHighlight | null {
  const exact = String((selectorOf(a, "TextQuoteSelector") || {}).exact || "");
  const range = fromRange(String((selectorOf(a, "EPUBCFISelector") || {}).value || ""));
  const source = String(a.target?.source || "");
  if (!a.id || !exact || !range || !source) return null;
  const colour = String(a.body?.color || "yellow");
  return {
    type: "highlight", uuid: uuidOf(a.id), timestamp: new Date().toISOString(), start_cfi: range.start, end_cfi: range.end, highlighted_text: exact,
    notes: String(a.body?.value || "").trim(), style: keep && colourOf(keep) === colour ? keep : styleFor(colour), spine_name: source, toc_family_titles: [],
  };
}

// ---- fingerprints --------------------------------------------------------------------------------------------------------

// What a highlight looks like on either side, as far as both can say: its note and its colour.
const glossaPrint = (a: Annotation): string => glossa.sync.hash("highlight", String(a.body?.value || "").trim(), String(a.body?.color || "yellow"));
const calibrePrint = (c: CalHighlight): string => glossa.sync.hash("highlight", String(c.notes || "").trim(), colourOf(c.style));

// ---- the links ---------------------------------------------------------------------------------------------------------

export interface BookLink { bookId: string; lib: string; id: number; fmt: string; title: string }

export function bookLink(rec: LinkRecord): BookLink | null {
  const x = (rec.extra || {}) as { lib?: string; id?: number; fmt?: string; t?: string; via?: string };
  const id = Number(x.id);
  if (!id || x.via === "folder") return null; // a book added from the library folder has no highlights to sync
  return { bookId: rec.itemId, lib: String(x.lib || ""), id, fmt: String(x.fmt || FORMAT).toUpperCase(), title: String(x.t || "") };
}

interface Mark { g: string; a: string; cs?: CalHighlight["style"]; np?: boolean }
const marks = (rec: LinkRecord | null | undefined): Mark => ((rec && rec.extra) || { g: "", a: "" }) as Mark;

function saveMark(b: BookLink, uuid: string, m: Mark): { kind: ItemKind; itemId: string; outsideId: string; fingerprint: string; extra: unknown } {
  return { kind: "highlight", itemId: b.bookId + "/" + uuid, outsideId: `${b.lib}/${b.id}/${uuid}`, fingerprint: (m.g + "." + m.a).slice(0, 500), extra: m };
}

export const plain = (s: string, max = 70): string => {
  const t = String(s || "").replace(/_/g, " ").replace(/[<>&]/g, "").replace(/\s+/g, " ").trim() || "(untitled)";
  return t.length > max ? t.slice(0, max - 1) + "…" : t;
};

const describe = (note: string, colour: string): string => (note ? colour + ", note: " + note : colour + ", no note");

// ---- one book --------------------------------------------------------------------------------------------------------------

export interface BookOutcome { noHighlights: boolean }

export async function syncBook(cl: Client, b: BookLink, mode: Highlights, out: SyncResult): Promise<BookOutcome> {
  if (b.fmt !== FORMAT) return { noHighlights: false };
  const cal = await readHighlights(cl, b.lib, b.id, FORMAT);
  if (cal === null) return { noHighlights: true };
  const exported = await glossa.items.annotations({ bookId: b.bookId });
  const there = new Map<string, Annotation>();
  for (const a of exported.set.items || []) if (a.id) there.set(uuidOf(a.id), a);
  const recs = new Map<string, LinkRecord>();
  for (const r of await glossa.links.list("highlight", { prefix: b.bookId + "/" })) recs.set(r.itemId.slice(b.bookId.length + 1), r);
  const calByUuid = new Map<string, CalHighlight>();
  for (const c of cal) if (!c.removed) calByUuid.set(c.uuid, c);

  const fresh: CalHighlight[] = [];
  const toSend: CalHighlight[] = [];
  const save: ReturnType<typeof saveMark>[] = [];
  out.checked = (out.checked || 0) + 1;

  for (const c of calByUuid.values()) {
    const g = there.get(c.uuid);
    const rec = recs.get(c.uuid);
    if (!g) {
      if (!rec) fresh.push(c); // a highlight Glossa has never seen; one the person removed from Glossa is not brought back
      continue;
    }
    const gNow = glossaPrint(g), cNow = calibrePrint(c), m = marks(rec);
    const act = glossa.sync.decide(gNow, m.g, cNow, m.a, gNow === cNow);
    if (act === "nothing") {
      if (!rec || m.g !== gNow || m.a !== cNow) save.push(saveMark(b, c.uuid, { ...m, g: gNow, a: cNow, cs: m.cs || c.style }));
      continue;
    }
    if (act === "keepOwn" && mode === "both") {
      const sent = fromAnnotation(g, m.cs);
      if (sent) {
        toSend.push({ ...c, ...sent });
        save.push(saveMark(b, c.uuid, { g: gNow, a: calibrePrint(sent), cs: sent.style }));
        out.updatedThere++;
      }
      continue;
    }
    if (act === "keepOwn") continue; // only Glossa changed, and sending highlights to Calibre is off
    // Calibre changed it (Glossa cannot take a change to a highlight it has: a plugin only adds highlights), or both did
    const note = String(g.body?.value || "").trim();
    out.conflicts!.push({
      kind: "highlight", itemId: b.bookId + "/" + c.uuid, title: plain(`${b.title}: ${c.highlighted_text || "a highlight"}`, 100),
      glossaExcerpt: describe(note, String(g.body?.color || "yellow")), theirsExcerpt: describe(String(c.notes || "").trim(), colourOf(c.style)),
      choices: {
        glossa: { label: "Keep Glossa’s", hint: "Send this highlight as it is in Glossa to Calibre." },
        theirs: { label: "Keep Calibre’s", hint: "Leave Glossa’s highlight as it is. Glossa can’t change a highlight it has, so nothing is copied." },
        both: { label: "Keep both", hint: "Also save Calibre’s note as a new note in Glossa." },
      },
    });
  }

  // highlights only Glossa has: sent to Calibre when the person chose that, never when one was removed in Calibre
  if (mode === "both") {
    for (const [uuid, g] of there) {
      if (calByUuid.has(uuid) || recs.has(uuid)) continue;
      const sent = fromAnnotation(g);
      if (!sent) continue;
      toSend.push(sent);
      save.push(saveMark(b, uuid, { g: glossaPrint(g), a: calibrePrint(sent), cs: sent.style }));
      out.updatedThere++;
    }
  }

  if (fresh.length) {
    const res = await glossa.items.placeAnnotations(fresh.map(toAnnotation), { bookId: b.bookId });
    out.updatedHere += res.added;
    if (res.added) out.changed!.push({ kind: "book", itemId: b.bookId });
    const now = new Map<string, Annotation>();
    for (const a of (await glossa.items.annotations({ bookId: b.bookId })).set.items || []) if (a.id) now.set(uuidOf(a.id), a);
    for (const c of fresh) {
      const g = now.get(c.uuid);
      // one Glossa could not place is remembered too, so it is not tried again every sync
      save.push(saveMark(b, c.uuid, { g: g ? glossaPrint(g) : "", a: calibrePrint(c), cs: c.style, np: g ? undefined : true }));
    }
  }

  if (toSend.length) {
    try {
      await writeHighlights(cl, b.lib, b.id, FORMAT, toSend);
    } catch (e) {
      if (isKind(e, "noHighlights")) {
        out.updatedThere -= toSend.length;
        return { noHighlights: true };
      }
      throw e;
    }
  }
  if (save.length) await glossa.links.batch({ set: save });
  return { noHighlights: false };
}

// ---- settling a conflict --------------------------------------------------------------------------------------------------

export async function resolveHighlight(cl: Client, b: BookLink, uuid: string, choice: "glossa" | "theirs" | "both"): Promise<void> {
  const cal = await readHighlights(cl, b.lib, b.id, FORMAT);
  if (cal === null) throw fail("noHighlights");
  const c = cal.find((h) => h.uuid === uuid);
  const g = ((await glossa.items.annotations({ bookId: b.bookId })).set.items || []).find((a) => a.id && uuidOf(a.id) === uuid);
  if (!c || !g) throw fail("other", "that highlight is not on both sides any more");
  const m = marks(await glossa.links.get("highlight", b.bookId + "/" + uuid));
  let sentPrint = calibrePrint(c);
  if (choice === "glossa") {
    const sent = fromAnnotation(g, m.cs);
    if (!sent) throw fail("other", "Glossa can’t send this highlight, because it has no place in the chapter");
    await writeHighlights(cl, b.lib, b.id, FORMAT, [{ ...c, ...sent }]);
    sentPrint = calibrePrint(sent);
    m.cs = sent.style;
  } else if (choice === "both") {
    const note = String(c.notes || "").trim();
    await glossa.items.create("note", { title: plain("Calibre note: " + (c.highlighted_text || b.title), 80), body: (c.highlighted_text ? "> " + c.highlighted_text.replace(/\n/g, "\n> ") + "\n\n" : "") + (note || "(no note)") });
  }
  await glossa.links.batch({ set: [saveMark(b, uuid, { ...m, g: glossaPrint(g), a: sentPrint })] });
}

export { explain };
