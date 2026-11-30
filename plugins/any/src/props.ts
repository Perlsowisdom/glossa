// Supertags and properties. A type in Any is a "supertag": it declares properties, and a page of that type has
// values for them. Glossa fills a property only when its kind fits what is sent (text to text, dates to a date,
// tags to a multi-select or tag list by option name, numbers to a number), uses only options that already exist,
// and never creates a type, a property or an option.

import { PropDef, Rec, recGet, text } from "./api";
import { Doc, plain, words } from "./items";

// What a property holds, as far as Glossa can fill it. Anything else is left out of the list.
export type Cls = "text" | "select" | "date" | "number" | "multi" | "tags";

export interface Option { id: string; name: string }

// optionsOf reads the options a property already has (xFormat.options): strings, or objects with a name.
export function optionsOf(d: PropDef | undefined): Option[] | null {
  const raw = d?.xFormat?.options;
  if (!Array.isArray(raw)) return null;
  const out: Option[] = [];
  for (const o of raw) {
    if (typeof o === "string") out.push({ id: o, name: o });
    else if (o && typeof o === "object") {
      const name = String(o.name ?? o.label ?? o.value ?? o.id ?? "");
      const id = String(o.id ?? o.value ?? name);
      if (name) out.push({ id, name });
    }
  }
  return out;
}

// classify says which kind of property this is for Glossa, or null when Glossa cannot fill it safely.
export function classify(d: PropDef): Cls | null {
  const xf = d.xFormat || {};
  if (xf.relation || xf.links) return null; // a link to other pages
  switch (d.kind) {
    case "string": return optionsOf(d) ? "select" : "text";
    case "datetime": return "date";
    case "number": return "number";
    case "array": {
      const it = d.items;
      if (!it || it.kind !== "string") return null;
      return optionsOf(d) || optionsOf(it) ? "multi" : "tags";
    }
  }
  return null;
}

// The Glossa fields a property can be filled from.
export interface GField { id: string; label: string; cls: "text" | "date" | "number" | "tags"; sermon?: boolean; get(d: Doc): string | number | string[] }

export const FIELDS: GField[] = [
  { id: "title", label: "Title", cls: "text", get: (d) => d.title },
  { id: "passages", label: "Passages", cls: "text", get: (d) => d.passages },
  { id: "tags", label: "Tags", cls: "tags", get: (d) => d.tags },
  { id: "created", label: "Date created", cls: "date", get: (d) => d.createdAt },
  { id: "updated", label: "Date changed", cls: "date", get: (d) => d.updatedAt },
  { id: "preachedOn", label: "Preached on (sermons)", cls: "date", sermon: true, get: (d) => d.preachedOn },
  { id: "theme", label: "Theme (sermons)", cls: "text", sermon: true, get: (d) => d.theme },
  { id: "docKind", label: "Kind of document (sermons)", cls: "text", sermon: true, get: (d) => d.docKind },
  { id: "words", label: "Word count", cls: "number", get: (d) => words(d.body) },
];

export const field = (id: string): GField | undefined => FIELDS.find((f) => f.id === id);

// fitting lists the Glossa fields that fit a kind of property.
export function fitting(c: Cls): GField[] {
  switch (c) {
    case "text": return FIELDS.filter((f) => f.cls === "text");
    case "select": return FIELDS.filter((f) => f.id === "docKind");
    case "date": return FIELDS.filter((f) => f.cls === "date");
    case "number": return FIELDS.filter((f) => f.cls === "number");
    case "multi":
    case "tags": return FIELDS.filter((f) => f.cls === "tags");
  }
}

export interface Mappable { def: PropDef; cls: Cls }

// mappable keeps the properties of a type Glossa can fill, in the order Any lists them.
export function mappable(defs: PropDef[]): Mappable[] {
  const out: Mappable[] = [];
  for (const def of defs) {
    const cls = classify(def);
    if (cls && def.id) out.push({ def, cls });
  }
  return out;
}

// suggest picks a field for a property from its name (a property called Passages gets the passages).
export function suggest(m: Mappable): string {
  const n = String(m.def.name || "").toLowerCase();
  const has = (id: string) => fitting(m.cls).some((f) => f.id === id);
  if (has("passages") && /passage|scripture|verse|reference/.test(n)) return "passages";
  if (has("tags") && /tag|label|categor/.test(n)) return "tags";
  if (has("title") && /^(title|name|heading)$/.test(n)) return "title";
  if (has("preachedOn") && /preach|delivered/.test(n)) return "preachedOn";
  if (has("created") && /creat|added|written/.test(n)) return "created";
  if (has("updated") && /updat|chang|modif|edited/.test(n)) return "updated";
  if (has("theme") && /theme|series|topic/.test(n)) return "theme";
  if (has("words") && /word/.test(n)) return "words";
  return "";
}

export interface Shaped { value?: unknown; skip?: string }

const iso = (ms: number) => new Date(ms).toISOString();

// shape turns a Glossa field's value into what a property of this kind takes. skip says why nothing is sent.
export function shape(m: Mappable, f: GField, doc: Doc): Shaped {
  if (f.sermon && doc.kind !== "sermon") return { skip: "" };
  const v = f.get(doc);
  switch (m.cls) {
    case "text": {
      const s = String(v ?? "").trim();
      return s ? { value: s } : { skip: "" };
    }
    case "select": {
      const s = String(v ?? "").trim().toLowerCase();
      if (!s) return { skip: "" };
      const hit = (optionsOf(m.def) || []).find((o) => o.name.toLowerCase() === s);
      return hit ? { value: hit.id } : { skip: `Any has no option called “${plain(s, 30)}” in ${plain(m.def.name, 30)}, so Glossa left it empty.` };
    }
    case "date": {
      if (f.id === "preachedOn") return v ? { value: { $date: v + "T00:00:00Z" } } : { skip: "" };
      return Number(v) > 0 ? { value: { $date: iso(Number(v)) } } : { skip: "" };
    }
    case "number":
      return { value: Number(v) };
    case "multi":
    case "tags": {
      const names = (Array.isArray(v) ? v : []).map(String).filter(Boolean);
      if (!names.length) return { skip: "" };
      const opts = optionsOf(m.def) || optionsOf(m.def.items);
      if (!opts) return { value: names };
      const have = new Map(opts.map((o) => [o.name.toLowerCase(), o.id]));
      const ids: string[] = [];
      const missing: string[] = [];
      for (const n of names) {
        const id = have.get(n.toLowerCase());
        if (id) ids.push(id);
        else missing.push(n);
      }
      const why = missing.length ? `Any has no ${missing.length === 1 ? "option" : "options"} called ${missing.map((x) => "“" + plain(x, 20) + "”").join(", ")} in ${plain(m.def.name, 30)}, so Glossa left ${missing.length === 1 ? "it" : "them"} out.` : undefined;
      return ids.length ? { value: ids, skip: why } : { skip: why };
    }
  }
}

// value of a property on a record: the nested form, then the dotted one.
export const valueOn = (rec: Rec, typeId: string, propId: string): unknown => recGet(rec, typeId, propId);

// readBack turns what a page holds for a property into a Glossa field's value, or undefined when it does not
// parse (the caller leaves that field alone and says so).
export function readBack(m: Mappable, f: GField, raw: unknown): string | string[] | undefined {
  if (raw === undefined || raw === null) return f.cls === "tags" ? [] : "";
  switch (m.cls) {
    case "text": return typeof raw === "string" ? raw : undefined;
    case "select": {
      const id = String(raw);
      const hit = (optionsOf(m.def) || []).find((o) => o.id === id || o.name === id);
      return hit ? hit.name.toLowerCase() : undefined;
    }
    case "date": {
      const s = text(raw);
      const m1 = s.match(/^(\d{4}-\d{2}-\d{2})/);
      return m1 ? m1[1] : undefined;
    }
    case "multi":
    case "tags": {
      if (!Array.isArray(raw)) return undefined;
      const opts = optionsOf(m.def) || optionsOf(m.def.items);
      const byId = new Map((opts || []).map((o) => [o.id, o.name]));
      return raw.map((x) => byId.get(String(x)) || String(x)).filter(Boolean);
    }
  }
  return undefined;
}

// What Glossa can take back into a note or a sermon from a property. A note's passage is set when it is made and
// not changed, and a sermon's tags are not kept, so those are left out.
export function pullable(f: GField, kind: Doc["kind"]): boolean {
  switch (f.id) {
    case "tags": return kind === "note";
    case "passages": return kind === "sermon";
    case "preachedOn":
    case "theme":
    case "docKind": return kind === "sermon";
  }
  return false;
}
