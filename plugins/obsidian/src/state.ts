// What this plugin remembers, all of it on this computer (the vault is a folder here): the subfolder, which vault the links belong to, when
// notes were last exported and imported, and one link for each note or sermon that has a file.
//
//   a link   kind note or sermon; the item is the note or sermon; the outside id is the file's path in the vault; the fingerprint is what
//            Glossa's side said at the last sync (a hash), and the extra holds what the file said (f).

import { Kind } from "./model";
import { cleanRel, fold, safeName } from "./names";

export const plain = (text: string): Error => Object.assign(new Error(text), { plain: true as const });

export const DEFAULT_SUBFOLDER = "Glossa";

export const get = <T>(key: string): Promise<T | null> => glossa.settings.get(key) as Promise<T | null>;
export const put = (key: string, value: unknown): Promise<void> => glossa.settings.set(key, value);

export interface Last {
  at: string; // when it finished (UTC)
  written?: number; // export: files written or updated
  created?: number; // import: notes made
  updated?: number; // import: notes updated
  unchanged: number;
}

export interface Link {
  kind: Kind;
  itemId: string;
  path: string;
  glossaHash: string;
  fileHash: string;
}

export const linkOf = (r: LinkRecord): Link => ({
  kind: r.kind as Kind, itemId: r.itemId, path: r.outsideId, glossaHash: r.fingerprint || "", fileHash: ((r.extra || {}) as { f?: string }).f || "",
});

export const linkSet = (l: Link): { kind: ItemKind; itemId: string; outsideId: string; fingerprint: string; extra: unknown } =>
  ({ kind: l.kind, itemId: l.itemId, outsideId: l.path, fingerprint: l.glossaHash, extra: { f: l.fileHash } });

export const itemKey = (kind: string, id: string) => kind + "\0" + id;

// Links is every link, by item and by path (case-insensitively), kept in step as links are saved.
export class Links {
  private byItem = new Map<string, Link>();
  private byPath = new Map<string, Link>();

  static async load(): Promise<Links> {
    const out = new Links();
    for (const rec of await glossa.links.list()) {
      if (rec.kind !== "note" && rec.kind !== "sermon") continue;
      out.keep(linkOf(rec));
    }
    return out;
  }

  private keep(l: Link): void {
    const old = this.byItem.get(itemKey(l.kind, l.itemId));
    if (old) this.byPath.delete(fold(old.path));
    const taken = this.byPath.get(fold(l.path));
    if (taken && (taken.kind !== l.kind || taken.itemId !== l.itemId)) this.byItem.delete(itemKey(taken.kind, taken.itemId)); // the host drops it too
    this.byItem.set(itemKey(l.kind, l.itemId), l);
    this.byPath.set(fold(l.path), l);
  }

  ofItem(kind: string, id: string): Link | undefined {
    return this.byItem.get(itemKey(kind, id));
  }

  ofPath(rel: string): Link | undefined {
    return this.byPath.get(fold(rel));
  }

  all(): Link[] {
    return [...this.byItem.values()].sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0));
  }

  async save(l: Link): Promise<void> {
    await glossa.links.set(l.kind, l.itemId, { outsideId: l.path, fingerprint: l.glossaHash, extra: { f: l.fileHash } });
    this.keep({ ...l });
  }

  // forget drops every link (they point into a vault that was replaced). The files stay where they are.
  async forget(): Promise<void> {
    const all = this.all();
    for (let i = 0; i < all.length; i += 1500) {
      await glossa.links.batch({ remove: all.slice(i, i + 1500).map((l) => ({ kind: l.kind as ItemKind, itemId: l.itemId })) });
    }
    this.byItem.clear();
    this.byPath.clear();
  }
}

// The subfolder ---------------------------------------------------------------------------------------------

// subfolder is the folder of the vault that notes and sermons go to: the default when none was chosen, "" for the vault itself.
export function subfolderOf(setting: string | null): { rel: string; shown: string } {
  const s = (setting || "").trim();
  if (s === "") return { rel: DEFAULT_SUBFOLDER, shown: DEFAULT_SUBFOLDER };
  if (s === ".") return { rel: "", shown: "(the vault itself)" };
  const rel = cleanRel(s);
  if (rel === null) throw plain("The folder in the vault must be inside the vault, for example “Glossa” or “Notes/Glossa”.");
  if (rel === "") return { rel: "", shown: "(the vault itself)" };
  for (const p of rel.split("/")) {
    if (p.startsWith(".") || safeName(p) !== p) throw plain(`“${p}” cannot be used as a folder name. Choose a plain name.`);
  }
  return { rel, shown: rel };
}
