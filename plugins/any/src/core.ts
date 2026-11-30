// Keeping one note or sermon and its page in step: the link that remembers both sides at the last sync, sending
// Glossa's side, bringing Any's in, and deciding which to do. The same code runs for "Send to Any", "Import from
// Any", the check for one item and the sync of every link.

import { Client, Page, PropDef, Rec, fail, isKind, recGone, recModified, recName, recType } from "./api";
import { Doc, Kind, anyPrint, excerpt, glossaPrint, loadDoc, pageText } from "./items";
import { Mappable, field, fitting, mappable, pullable, readBack, shape, valueOn } from "./props";
import { loadChoices } from "./state";

// A link ties one note or sermon to one page. It remembers what both sides looked like at the last sync.
export interface Link {
  kind: Kind;
  id: string; // the note's or document's id
  space: string;
  object: string; // the page
  g: string; // fingerprint of Glossa's side at the last sync
  a: string; // fingerprint of the page at the last sync
  m: string; // the page's last-change time at the last sync, as Any gave it
  t: string; // the page's type ("" when a link carried over from the first version did not say)
  map: Record<string, string>; // property id -> Glossa field id
}

export async function getLink(kind: Kind, id: string): Promise<Link | null> {
  const l = await glossa.links.get(kind, id);
  return l ? fromRecord(l) : null;
}

export function fromRecord(l: LinkRecord): Link {
  const x = (l.extra || {}) as any;
  const [s0, o0] = String(l.outsideId).split("/");
  return { kind: l.kind as Kind, id: l.itemId, space: x.s || s0 || "", object: x.o || o0 || "", g: x.g || "", a: x.a || "", m: x.m || "", t: x.t || "", map: x.map && typeof x.map === "object" ? x.map : {} };
}

export async function saveLink(l: Link): Promise<void> {
  await glossa.links.set(l.kind, l.id, {
    outsideId: l.space + "/" + l.object,
    fingerprint: (l.g + "." + l.a).slice(0, 500),
    extra: { s: l.space, o: l.object, g: l.g, a: l.a, m: l.m, t: l.t, map: l.map, at: Date.now() },
  });
}

// What Glossa's side looks like, for the fingerprint: its text, and the values of the fields mapped to properties.
// With nothing mapped it is the same print the first version kept (see anyPrint).
function glossaMapped(doc: Doc, map: Record<string, string>): string | undefined {
  const ids = Array.from(new Set(Object.values(map))).sort();
  if (!ids.length) return undefined;
  return JSON.stringify(ids.map((id) => field(id)?.get(doc) ?? null));
}

function anySnapshot(rec: Rec, typeId: string, map: Record<string, string>): string | undefined {
  const ids = Object.keys(map).sort();
  if (!ids.length) return undefined;
  return JSON.stringify(ids.map((p) => valueOn(rec, typeId, p) ?? null));
}

// buildPatch works out the property values to send: only for properties that exist now, whose kind fits, with
// only options that already exist. notes say what was left out and why.
async function buildPatch(cl: Client, space: string, typeId: string, map: Record<string, string>, doc: Doc): Promise<{ patch: Record<string, unknown>; names: string[]; notes: string[] }> {
  const out = { patch: {} as Record<string, unknown>, names: [] as string[], notes: [] as string[] };
  if (!typeId || !Object.keys(map).length) return out;
  const defs: Mappable[] = mappable(await cl.properties(space, typeId));
  for (const propId of Object.keys(map)) {
    const m = defs.find((d) => d.def.id === propId);
    const f = field(map[propId]);
    if (!m || !f || !fitting(m.cls).some((x) => x.id === f.id)) continue;
    const s = shape(m, f, doc);
    if (s.value !== undefined) {
      out.patch[propId] = s.value;
      out.names.push(m.def.name);
    }
    if (s.skip && !out.notes.includes(s.skip)) out.notes.push(s.skip);
  }
  return out;
}

function rejectionNote(rej: { index: number; reason: string }[], names: string[]): string[] {
  return rej.map((r) => `Any didn’t accept ${r.index >= 0 && names[r.index] ? names[r.index] : names.length === 1 ? names[0] : "a property"}: ${r.reason}.`);
}

export interface Pushed { link: Link; created: boolean; notes: string[] }

// push writes Glossa's side to Any (making the page when there is no link) and records the link. typeId is the
// page's type, and map says which Glossa field fills which property. retype changes the type of a linked page.
export async function push(cl: Client, doc: Doc, space: string, typeId: string, map: Record<string, string>, link: Link | null, retype = false): Promise<Pushed> {
  const built = await buildPatch(cl, space, typeId, map, doc);
  const notes = built.notes.slice();
  let id: string;
  if (!link) {
    const r = await cl.create(space, typeId, doc.title, built.patch, doc.body);
    id = r.id;
    for (const reason of r.rejected) notes.push(`Any didn’t accept the properties: ${reason}.`);
  } else {
    id = link.object;
    if (retype && typeId && typeId !== link.t) {
      for (const reason of await cl.setType(space, id, typeId)) notes.push(`Any didn’t change the supertag: ${reason}.`);
    }
    await cl.updateText(space, id, doc.body);
    if (Object.keys(built.patch).length) notes.push(...rejectionNote(await cl.setProps(space, id, typeId, built.patch), built.names));
  }
  let back = await cl.get(space, id);
  if (link && doc.title.trim() && back.name.trim() !== doc.title.trim()) {
    // The title is the page's name, set through the page's own values (never through its type's definition).
    try {
      const rej = await cl.setProps(space, id, "any", { name: doc.title.trim() });
      if (rej.length) notes.push(`Any didn’t accept the new title: ${rej[0].reason}.`);
      else back = await cl.get(space, id);
    } catch (e) {
      notes.push("Any didn’t accept the new title, so the page keeps its old one.");
    }
  }
  const l: Link = { kind: doc.kind, id: doc.id, space, object: id, g: glossaPrint(doc, glossaMapped(doc, map)), a: anyPrint(back, anySnapshot(back.rec, typeId, map)), m: back.modified, t: typeId, map };
  await saveLink(l);
  return { link: l, created: !link, notes };
}

// pull puts Any's text, and the properties that can come back, into Glossa and records the link. notes say what
// did not parse and was left alone.
export async function pull(cl: Client, doc: Doc, link: Link, page: Page): Promise<{ link: Link; notes: string[] }> {
  const { title, body } = pageText(page);
  const fields: Record<string, unknown> = { body };
  if (title) fields.title = title;
  const notes: string[] = [];
  const extra: Record<string, unknown> = {};
  const labels: Record<string, string> = {};
  if (link.t && Object.keys(link.map).length) {
    let defs: PropDef[] = [];
    try {
      defs = await cl.properties(link.space, link.t);
    } catch (e) {
      /* the properties could not be read: only the text comes back */
    }
    for (const m of mappable(defs)) {
      const fid = link.map[m.def.id];
      const f = fid ? field(fid) : undefined;
      if (!f || !fitting(m.cls).some((x) => x.id === f.id) || !pullable(f, doc.kind)) continue;
      const v = readBack(m, f, valueOn(page.rec, link.t, m.def.id));
      if (v === undefined) {
        notes.push(`Glossa left ${f.label.toLowerCase()} as it was, because ${String(m.def.name).replace(/_/g, " ")} in Any could not be read.`);
        continue;
      }
      const key = f.id === "passages" ? "passage" : f.id;
      if (f.id === "tags") extra.tags = v;
      else if (f.id === "passages") extra.passage = Array.isArray(v) ? v.join("; ") : v;
      else if (f.id === "docKind") {
        if (v === "sermon" || v === "lesson" || v === "study") extra.docKind = v;
        else notes.push("Glossa left the kind of document as it was, because Any’s value is not sermon, lesson or study.");
      } else extra[key] = v;
      labels[key === "docKind" ? "docKind" : key] = f.label.toLowerCase();
    }
  }
  const kind = doc.kind;
  try {
    await glossa.items.update(kind, doc.id, { ...fields, ...extra });
  } catch (e) {
    if (!Object.keys(extra).length) throw e;
    await glossa.items.update(kind, doc.id, fields); // a value Glossa did not accept: the text still comes in
    notes.push(`Glossa could not take ${Object.values(labels).join(", ")} from Any, so it left ${Object.keys(labels).length === 1 ? "it" : "them"} as ${Object.keys(labels).length === 1 ? "it was" : "they were"}.`);
  }
  const now = await loadDoc(kind, doc.id);
  const l: Link = { ...link, g: glossaPrint(now, glossaMapped(now, link.map)), a: anyPrint(page, anySnapshot(page.rec, link.t, link.map)), m: page.modified };
  await saveLink(l);
  return { link: l, notes };
}

export type Dir = "sending" | "importing" | "syncing";
export type Resolve = "glossa" | "any" | "copy";

export interface Sides { glossaTitle: string; glossaExcerpt: string; anyTitle: string; anyExcerpt: string }

export interface Outcome {
  state: "unchanged" | "sent" | "pulled" | "both_changed" | "any_changed" | "gone" | "removed";
  message: string;
  notes: string[];
  link?: Link;
  sides?: Sides;
  copyId?: string;
  newPage?: boolean; // the old page was gone and a new one was made
}

function sidesOf(doc: Doc, page: Page): Sides {
  const t = pageText(page);
  const diff = glossa.sync.excerpt(doc.body.trim(), t.body); // both texts cut where they first differ
  return { glossaTitle: doc.title, glossaExcerpt: excerpt(diff.glossa), anyTitle: t.title, anyExcerpt: excerpt(diff.theirs) };
}

// reconcile handles an item that is already linked to a page: it works out which side changed since the last
// sync, and either does the obvious thing or says it needs the person.
export async function reconcile(cl: Client, dir: Dir, doc: Doc, link: Link, resolve?: Resolve): Promise<Outcome> {
  let rec: Rec;
  try {
    rec = await cl.record(link.space, link.object);
    if (recGone(rec)) throw fail("notFound");
  } catch (e) {
    if (isKind(e, "notFound")) return pageGone(cl, dir, doc, link);
    throw e;
  }
  const modified = recModified(rec);
  const typeNow = recType(rec);
  const gNow = glossaPrint(doc, glossaMapped(doc, link.map));
  let page: Page | null = null;
  let aNow = link.a;
  // A page whose change time is the one saved at the last sync has not changed: its text is not even read.
  if (resolve || !modified || modified !== link.m) {
    const md = await cl.markdown(link.space, link.object);
    page = { id: link.object, space: link.space, name: recName(rec), markdown: md.content, version: md.version, type: typeNow, modified, rec };
    aNow = anyPrint(page, anySnapshot(rec, link.t, link.map));
  }
  const act = glossa.sync.decide(gNow, link.g, aNow, link.a, false);
  const base: Outcome = { state: "unchanged", message: "Already up to date.", notes: [] };
  // The person may have given the page another supertag in Any. What changed is decided against the supertag
  // the last sync saw; once it is decided, the link follows the page to its new supertag and its saved properties.
  const old = link;
  if (link.t && typeNow && typeNow !== link.t) {
    const known = (await loadChoices())[link.space]?.types[typeNow];
    link = { ...link, t: typeNow, map: known?.map || {} };
    if (act === "nothing" && page) {
      const l: Link = { ...link, g: glossaPrint(doc, glossaMapped(doc, link.map)), a: anyPrint(page, anySnapshot(rec, link.t, link.map)), m: modified };
      await saveLink(l);
      return { ...base, link: l };
    }
  }
  void old;
  if (act === "nothing") return base;
  if (act === "keepOwn" && dir === "importing" && !resolve) {
    return { ...base, message: "The page in Any has not changed. Your changes in Glossa have not been sent." };
  }
  if (act === "keepOther" && dir === "sending" && !resolve) {
    return { ...base, state: "any_changed", sides: sidesOf(doc, page!), message: "The page in Any has newer changes than Glossa. Nothing was changed." };
  }
  if (act === "ask" && !resolve) {
    return { ...base, state: "both_changed", sides: sidesOf(doc, page!), message: "This changed in both Glossa and Any since they were last in step. Nothing was changed." };
  }
  const doPush = async (): Promise<Outcome> => {
    const r = await push(cl, doc, link.space, link.t || (await cl.pageType(link.space)), link.map, link, false);
    return { state: "sent", message: "Updated in Any.", notes: r.notes, link: r.link };
  };
  const doPull = async (): Promise<Outcome> => {
    const r = await pull(cl, doc, link, page!);
    return { state: "pulled", message: "Updated from Any.", notes: r.notes, link: r.link };
  };
  switch (resolve) {
    case "any":
      return doPull();
    case "copy": {
      const t = pageText(page!);
      const copy = (await glossa.items.create("note", { title: (t.title || "Untitled") + " (from Any)", body: t.body })) as NoteItem;
      const out = await doPush();
      return { ...out, copyId: copy.id, message: "Updated in Any. Any’s version was kept as a new note." };
    }
    case "glossa":
      return doPush();
  }
  return act === "keepOwn" ? doPush() : doPull();
}

// pageGone: the page was deleted in Any, or is in its bin. Sending makes a new page; importing has nothing to
// bring in; a sync never deletes or re-sends by itself, so it says the page is removed and the person chooses.
async function pageGone(cl: Client, dir: Dir, doc: Doc, link: Link): Promise<Outcome> {
  if (dir === "sending") {
    await glossa.links.remove(link.kind, link.id);
    const r = await push(cl, doc, link.space, link.t || (await cl.pageType(link.space)), link.map, null);
    return { state: "sent", message: "The page had been deleted in Any, so a new page was made.", notes: r.notes, link: r.link, newPage: true };
  }
  if (dir === "importing") return { state: "gone", message: "That page was deleted in Any.", notes: [] };
  return { state: "removed", message: "Page removed in Any.", notes: [] };
}

