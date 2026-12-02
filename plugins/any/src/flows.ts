// What the person does: Send to Any (with its supertag and properties), Import from Any, and settling a conflict.
// Every question is a form Glossa draws; nothing here makes a type, a property or an option in Any.

import { Client, Space, fail, isKind } from "./api";
import { Dir, Link, Outcome, Resolve, Sides, getLink, push, reconcile, saveLink, fromRecord } from "./core";
import { Doc, Kind, anyPrint, glossaPrint, kindWord, loadDoc, isMissing, pageText, plain } from "./items";
import { Mappable, fitting, mappable, suggest } from "./props";
import { Choices, defaultSpace, loadChoices, saveChoice, session, put, get } from "./state";

// say shows a notice in plain words: no code names, and no longer than a notice may be.
export function say(text: string): void {
  const t = String(text).replace(/_/g, " ").replace(/[<>&]/g, "").replace(/\bnull\b|\bundefined\b|\bNaN\b/g, "nothing").replace(/\s+/g, " ").trim();
  glossa.ui.notice(t.length > 200 ? t.slice(0, 199) + "…" : t);
}

const sayAll = (message: string, notes: string[]) => {
  say(message);
  for (const n of notes) say(n);
};

// supertags lists the space's own types, "Plain page" first. The system types (any, space index, type,
// collection) and Any's own built-in ones are left out.
export async function supertags(cl: Client, space: string): Promise<{ id: string; name: string }[]> {
  const page = await cl.pageType(space);
  const system = new Set(["any", "spaceIndex", "type", "collection"]);
  const mine = (await cl.types(space))
    .filter((t) => !t.builtIn && !system.has(t.id) && !system.has(t.xKey) && t.id !== page && t.name.trim())
    .map((t) => ({ id: t.id, name: plain(t.name) }))
    .sort((a, b) => a.name.localeCompare(b.name));
  return [{ id: page, name: "Plain page" }, ...mine].slice(0, 200);
}

export interface Selection { space: string; typeId: string; map: Record<string, string> }

async function askSpace(spaces: Space[], def: string): Promise<string | null> {
  const a = await glossa.ui.dialog({
    title: "Send to Any",
    intro: "Choose the space in Any to send to.",
    fields: [{ id: "space", type: "select", label: "Space", options: spaces.slice(0, 200).map((s) => ({ value: s.id, label: plain(s.name) })), default: def }],
    ok: "Next",
  });
  return a ? String(a.space) : null;
}

// askChoice is "Send to Any" the first time, and "Change supertag and properties…": the space, the supertag, and
// for that supertag each of its properties with the Glossa fields that fit it, or "Leave empty".
export async function askChoice(cl: Client, doc: Doc, link: Link | null, change = false): Promise<Selection | null> {
  const spaces = await cl.spaces();
  if (!spaces.length) throw fail("other", "it has no spaces");
  let space = link ? link.space : "";
  if (!space) {
    // The space chosen in the card is used without asking. Asking happens when none is chosen, or when the person
    // asked to change how this item is sent.
    const def = await defaultSpace(cl);
    if (spaces.length === 1) space = spaces[0].id;
    else if (def && !change) space = def.id;
    else {
      const picked = await askSpace(spaces, def ? def.id : spaces[0].id);
      if (!picked) return null;
      space = picked;
    }
  }
  const types = await supertags(cl, space);
  const saved = (await loadChoices())[space];
  const here = link && link.t && types.some((t) => t.id === link.t) ? link.t : saved?.last && types.some((t) => t.id === saved.last) ? saved.last : types[0].id;
  const a = await glossa.ui.dialog({
    title: link ? "Change supertag and properties" : "Send to Any",
    intro: `A supertag gives a page its own properties in Any. Plain page has none. This ${kindWord(doc.kind)} will be sent to the space ${plain(spaces.find((s) => s.id === space)?.name || "", 40)}.`,
    fields: [{ id: "type", type: "select", label: "Supertag", options: types.map((t) => ({ value: t.id, label: t.name })), default: here }],
    ok: "Next",
  });
  if (!a) return null;
  const typeId = String(a.type);
  const defs = typeId === types[0].id ? [] : await cl.properties(space, typeId);
  const rows: Mappable[] = mappable(defs).slice(0, 60);
  let map: Record<string, string> = {};
  if (rows.length) {
    const before = (link && link.t === typeId ? link.map : saved?.types[typeId]?.map) || {};
    const b = await glossa.ui.dialog({
      title: "Properties",
      intro: "Choose what goes in each property. Glossa only fills the ones you pick, only with what fits, and never makes new properties or options in Any.",
      fields: [{
        id: "map", type: "mapping", label: "What goes in each", emptyLabel: "Leave empty",
        rows: rows.map((m) => ({
          id: m.def.id, label: plain(m.def.name), value: before[m.def.id] ?? (Object.keys(before).length ? "" : suggest(m)),
          options: fitting(m.cls).map((f) => ({ value: f.id, label: f.label })),
        })),
      }],
      ok: "Send",
    });
    if (!b) return null;
    const got = (b.map || {}) as Record<string, string>;
    map = {};
    for (const m of rows) if (got[m.def.id]) map[m.def.id] = got[m.def.id];
  }
  await saveChoice(space, typeId, map);
  // The first space chosen becomes the default, so the next send needs no question.
  if (spaces.length > 1 && !(await get<Space>("space"))) {
    const sp = spaces.find((s) => s.id === space);
    if (sp) await put("space", { id: sp.id, name: sp.name });
  }
  return { space, typeId, map };
}

// savedChoice is what the next send uses with no question: the default space (or the only one), and the last
// supertag and properties used there.
async function savedChoice(cl: Client): Promise<Selection | null> {
  const sp = await defaultSpace(cl);
  if (!sp) return null;
  const all: Choices = await loadChoices();
  const sc = all[sp.id];
  if (!sc || !sc.last || !sc.types[sc.last]) return null;
  return { space: sp.id, typeId: sc.last, map: sc.types[sc.last].map };
}

// askConflict is the one question: what each side holds, and Glossa's, Any's, or both.
export async function askConflict(kind: Kind, state: "both_changed" | "any_changed", s: Sides): Promise<Resolve | null> {
  const what = kindWord(kind);
  const mine = plain(s.glossaExcerpt || "(empty)", 80);
  const theirs = plain(s.anyExcerpt || "(empty)", 80);
  const a = await glossa.ui.dialog({
    title: state === "any_changed" ? `The page in Any has newer changes than this ${what}` : `This ${what} changed in both Glossa and Any`,
    intro: `Nothing has been changed yet. In Glossa: ${mine} In Any: ${theirs}`.slice(0, 300),
    fields: [{
      id: "keep", type: "select", label: "Keep", default: "glossa",
      options: [{ value: "glossa", label: "Keep Glossa’s version" }, { value: "any", label: "Keep Any’s version" }, { value: "copy", label: "Keep both" }],
      help: "Keeping Glossa’s replaces the page in Any. Keeping Any’s replaces what is here. Keeping both saves Any’s version as a new note and sends Glossa’s to Any.",
    }],
    ok: "Keep", cancel: "Not now",
  });
  return a ? (String(a.keep) as Resolve) : null;
}

// settle runs reconcile and asks when both sides changed. It returns null when the person closed the question.
async function settle(cl: Client, dir: Dir, doc: Doc, link: Link): Promise<Outcome | null> {
  let out = await reconcile(cl, dir, doc, link);
  if (out.state === "both_changed" || out.state === "any_changed") {
    const choice = await askConflict(doc.kind, out.state, out.sides!);
    if (!choice) return null;
    out = await reconcile(cl, dir, doc, link, choice);
  }
  return out;
}

// sendFlow is "Send to Any" and, with change, "Change supertag and properties…".
export async function sendFlow(kind: Kind, itemId: string, change: boolean): Promise<void> {
  const doc = await loadDoc(kind, itemId);
  const link = await getLink(kind, itemId);
  const cl = await session();
  if (!link) {
    const sel = (change ? null : await savedChoice(cl)) || (await askChoice(cl, doc, null, change));
    if (!sel) return;
    const r = await push(cl, doc, sel.space, sel.typeId, sel.map, null);
    sayAll("Sent to Any.", r.notes);
    return;
  }
  const sel = change ? await askChoice(cl, doc, link) : null;
  if (change && !sel) return;
  const out = await settle(cl, "sending", doc, link);
  if (!out) return;
  if (!change) return sayAll(out.message, out.notes);
  // A new supertag or other properties: first settle the text, then set the type and the properties.
  const after = out.link || link;
  const fresh = await loadDoc(kind, itemId);
  const r = await push(cl, fresh, after.space, sel!.typeId, sel!.map, after, true);
  sayAll(out.state === "unchanged" ? "Updated in Any." : out.message, [...out.notes, ...r.notes]);
}

// importFlow is "Import from Any…": search the pages of a space, then bring one in as a note (or update the note
// it was brought in as, or the sermon it was sent from).
export async function importFlow(): Promise<void> {
  const cl = await session();
  const spaces = await cl.spaces();
  if (!spaces.length) throw fail("other", "it has no spaces");
  const def = await defaultSpace(cl);
  const first = await glossa.ui.dialog({
    title: "Import from Any",
    intro: "Find a page in Any to bring in as a note. Leave the words empty to see the newest pages.",
    fields: [
      ...(spaces.length > 1 ? [{ id: "space", type: "select" as const, label: "Space", options: spaces.slice(0, 200).map((s) => ({ value: s.id, label: plain(s.name) })), default: def ? def.id : spaces[0].id }] : []),
      { id: "query", type: "text" as const, label: "Words to find in the title or text" },
    ],
    ok: "Find pages",
  });
  if (!first) return;
  const space = spaces.length > 1 ? String(first.space) : spaces[0].id;
  // Pages of every supertag the space uses, the plain page included: the same types the send dialog offers.
  const types = await supertags(cl, space);
  const tagName = new Map(types.map((t) => [t.id, t.name]));
  const found = await cl.pages(space, String(first.query || ""), 0, 100, types.map((t) => t.id));
  if (!found.rows.length) return say("No pages found.");
  const linkBy = new Map<string, Link>();
  for (const l of await glossa.links.list()) {
    const k = fromRecord(l);
    if (k.space === space) linkBy.set(k.object, k);
  }
  const options = found.rows.slice(0, 100).map((p) => {
    const l = linkBy.get(p.id);
    // A page of a supertag shows it after its title, as "Romans 8 · Sermon notes"; a plain page shows nothing.
    const tag = p.type !== types[0].id && tagName.get(p.type) ? " · " + tagName.get(p.type) : "";
    return { value: p.id, label: plain(p.name, 56) + tag + (l ? (l.kind === "sermon" ? " (already a sermon)" : " (already a note)") : "") };
  });
  const second = await glossa.ui.dialog({
    title: "Import from Any",
    intro: found.next || found.rows.length > 100 ? "These are the first pages found. Use words to narrow the search." : `${options.length} ${options.length === 1 ? "page" : "pages"} found.`,
    fields: [{ id: "page", type: "select", label: "Page", options, default: options[0].value }],
    ok: "Bring in",
  });
  if (!second) return;
  const id = String(second.page);
  let link = linkBy.get(id) || null;
  if (link) {
    let doc: Doc | null = null;
    try {
      doc = await loadDoc(link.kind, link.id);
    } catch (e) {
      if (!isMissing(e)) throw e;
    }
    if (doc && !(await inBin(link))) {
      const out = await settle(cl, "importing", doc, link);
      if (out) sayAll(out.state === "pulled" ? "Updated from Any." : out.message, out.notes);
      return;
    }
    if (doc) return say("That note is in the bin. Restore it first, or remove its link.");
    await glossa.links.remove(link.kind, link.id); // the note was deleted in Glossa: forget the link and bring the page in afresh
    link = null;
  }
  let page;
  try {
    page = await cl.get(space, id);
  } catch (e) {
    if (isKind(e, "notFound")) return say("That page was deleted in Any.");
    throw e;
  }
  const t = pageText(page);
  const note = (await glossa.items.create("note", { title: t.title, body: t.body })) as NoteItem;
  const made = await loadDoc("note", note.id);
  await saveLink({ kind: "note", id: note.id, space, object: id, g: glossaPrint(made), a: anyPrint(page), m: page.modified, t: page.type, map: {} });
  say("Brought in from Any as a new note.");
}

async function inBin(link: Link): Promise<boolean> {
  try {
    await glossa.items.get(link.kind, link.id);
    return false;
  } catch (e) {
    return String((e as Error).message).toLowerCase().includes("bin");
  }
}

// resolveLink settles one conflict from the list the sync made.
export async function resolveLink(kind: Kind, itemId: string, choice: "glossa" | "theirs" | "both"): Promise<void> {
  const link = await getLink(kind, itemId);
  if (!link) throw fail("other", "that item is not linked to a page in Any any more");
  const cl = await session();
  const doc = await loadDoc(kind, itemId);
  const res: Resolve = choice === "theirs" ? "any" : choice === "both" ? "copy" : "glossa";
  const out = await reconcile(cl, "syncing", doc, link, res);
  if (out.state === "removed") {
    // The page is gone from Any. "Send again" makes a new page from Glossa's side; "Unlink" lets it go.
    await glossa.links.remove(kind, itemId);
    if (choice === "theirs") return;
    const r = await push(cl, doc, link.space, link.t || (await cl.pageType(link.space)), link.map, null);
    return void (r.notes.length && sayAll("Sent to Any again.", r.notes));
  }
}

