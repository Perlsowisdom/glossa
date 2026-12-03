// One run: the vault, the folder in it, the links, and what has been taken so far. Export, import and settling a conflict are methods of it.
//
// Every note and sermon that has a file has one link. Each side is compared with what it looked like at the last sync:
//   only Glossa changed -> the file is rewritten        only the file changed -> the note is updated
//   both changed        -> nothing is changed; it goes to the list that needs the person
//   neither             -> nothing
// A file is never deleted, and never written outside the vault.

import { FileView, Item, Kind, Targets, convertLinks, fileHash, itemHash, normBody, render, view } from "./model";
import { Link, Links, itemKey, plain, subfolderOf, get } from "./state";
import { FileError, Vault, explainFile, isMissing } from "./vault";
import { fold, safeName } from "./names";
import { loadItem, newFrom, pull } from "./glossa-items";

// Conflict is a note or sermon that changed both in Glossa and in its file since they last matched.
export interface Conflict {
  kind: Kind;
  id: string;
  path: string;
  title: string;
  obsidianTitle: string;
  yourExcerpt: string;
  obsidianExcerpt: string;
}

function detail(title: string, passages: string[], tags: string[]): string {
  const parts = ["Title: " + title];
  if (passages.length) parts.push("Passages: " + passages.join("; "));
  if (tags.length) parts.push("Tags: " + tags.join(", "));
  return parts.join("\n");
}

export function conflictOf(it: Item, fv: FileView, path: string): Conflict {
  const x = glossa.sync.excerpt(normBody(it.body), fv.body);
  let mine = x.glossa;
  let theirs = x.theirs;
  if (mine.replace(/^… /, "").trim() === "" && theirs.replace(/^… /, "").trim() === "") {
    // Only the title, passages or tags differ: say so in words.
    mine = detail(it.title, it.passages, it.tags);
    theirs = detail(fv.title, fv.passages, fv.tags);
  }
  return { kind: it.kind, id: it.id, path, title: it.title, obsidianTitle: fv.title, yourExcerpt: mine, obsidianExcerpt: theirs };
}

// States of an exported item.
export type ExportState = "written" | "updated" | "unchanged" | "pulled" | "obsidian_newer" | "conflict";

export interface ExportItem {
  kind: Kind;
  id: string;
  title: string;
  path: string;
  state: ExportState;
}

export type ImportState = "created" | "updated" | "unchanged" | "glossa_newer" | "conflict" | "skipped";

export interface ImportCounts {
  created: number;
  updated: number;
  unchanged: number;
  glossaNewer: number;
  links: number; // [[wikilinks]] turned into plain text
  embeds: number; // ![[embeds]] left as text
  notes: string[];
  ids: { kind: Kind; id: string }[]; // the notes and sermons that were made or changed
}

export const newCounts = (): ImportCounts => ({ created: 0, updated: 0, unchanged: 0, glossaNewer: 0, links: 0, embeds: 0, notes: [], ids: [] });

const sameFold = (a: string, b: string) => fold(a) === fold(b);

// The words of a file that was left alone because its note was deleted.
export const DELETED_IN_GLOSSA = "it was deleted in Glossa, so it is left alone";

export class Run {
  private claimed = new Set<string>();
  private index: Map<string, string> | null = null; // glossa_id of a file in the subfolder -> its path; built when first needed

  constructor(public vault: Vault, public links: Links, public sub: string, public shown: string) {}

  // ids lists the files in the subfolder that Glossa wrote, by the id in their front matter.
  private async ids(): Promise<Map<string, string>> {
    if (this.index) return this.index;
    const index = new Map<string, string>();
    this.index = index;
    const { files } = await this.vault.scan(this.sub).catch(() => ({ files: [] as string[] }));
    for (const rel of files) {
      let raw: string;
      try {
        raw = await this.vault.read(rel);
      } catch {
        continue;
      }
      const fv = await view(rel, raw);
      if (fv.id === "") continue;
      if (!index.has(itemKey(fv.kind, fv.id))) index.set(itemKey(fv.kind, fv.id), rel);
    }
    return index;
  }

  // readLinked reads the file a link points to. When it is not there any more it looks for the file that carries the same glossa_id (it was
  // renamed or moved in Obsidian). It returns null when there is none. A moved file changes the link's path (not saved here).
  async readLinked(l: Link): Promise<FileView | null> {
    try {
      return await view(l.path, await this.vault.read(l.path));
    } catch (e) {
      if (!isMissing(e)) throw e;
    }
    const rel = (await this.ids()).get(itemKey(l.kind, l.itemId));
    if (rel !== undefined && rel !== l.path) {
      const fv = await view(rel, await this.vault.read(rel));
      l.path = rel;
      return fv;
    }
    return null;
  }

  // writeItem writes the file for it and returns what the file now says.
  async writeItem(it: Item, rel: string, extra: string): Promise<FileView> {
    const content = render(it, extra);
    await this.vault.write(rel, content);
    return view(rel, content);
  }

  // newPath picks a free path in dir for a file called name: "dir/name.md", then "dir/name (2).md" and so on. A path is taken when something is
  // on disk there (any case) or another item in this run has it.
  async newPath(dir: string, name: string): Promise<string> {
    for (let n = 1; ; n++) {
      const base = n > 1 ? `${name} (${n})` : name;
      const rel = (dir !== "" ? dir + "/" : "") + base + ".md";
      if (!this.claimed.has(fold(rel)) && !(await this.vault.exists(rel))) {
        this.claimed.add(fold(rel));
        return rel;
      }
    }
  }

  private save(it: Item, rel: string, gh: string, fh: string): Promise<void> {
    return this.links.save({ kind: it.kind, itemId: it.id, path: rel, glossaHash: gh, fileHash: fh });
  }

  // export writes one note or sermon to its file. With pullNewer, a file that changed when the note did not is brought into the note (the sync
  // does that); without it the file is left for an import.
  async export(it: Item, pullNewer: boolean): Promise<{ out: ExportItem; conflict?: Conflict; bad?: string[] }> {
    const out: ExportItem = { kind: it.kind, id: it.id, title: it.title, path: "", state: "unchanged" };
    let l = this.links.ofItem(it.kind, it.id);
    let link: Link | undefined = l ? { ...l } : undefined;
    let fv: FileView | null = null;
    if (link) {
      try {
        fv = await this.readLinked(link);
      } catch (e) {
        throw withPath(link.path, e);
      }
    } else {
      const rel = (await this.ids()).get(itemKey(it.kind, it.id));
      if (rel !== undefined) {
        // Glossa wrote this file before, and the link is gone (another vault setting, or a copy of the library).
        link = { kind: it.kind, itemId: it.id, path: rel, glossaHash: "", fileHash: "" };
        try {
          fv = await view(rel, await this.vault.read(rel));
        } catch (e) {
          throw withPath(rel, e);
        }
      }
    }
    const gh = itemHash(it);
    if (!fv) {
      let rel = link ? link.path : await this.newPath(this.sub, safeName(titleOrFirstLine(it))); // it was there once: write it back
      let w: FileView;
      for (let tries = 0; ; tries++) {
        try {
          w = await this.writeItem(it, rel, "");
          break;
        } catch (e) {
          // A link the folder listing leaves out can sit on a new file's name: never write through it, take the next free name instead.
          if (link || tries >= 20 || !(e instanceof FileError && e.problem === "notFile")) throw withPath(rel, e);
          rel = await this.newPath(this.sub, safeName(titleOrFirstLine(it)));
        }
      }
      out.path = rel;
      out.state = "written";
      await this.save(it, rel, gh, fileHash(w));
      return { out };
    }
    out.path = fv.rel;
    const fh = fileHash(fv);
    const l0 = link!;
    switch (glossa.sync.decide(gh, l0.glossaHash, fh, l0.fileHash, gh === fh)) {
      case "nothing":
        out.state = "unchanged";
        if (l0.glossaHash !== gh || l0.fileHash !== fh || l0.path !== fv.rel || !l) await this.save(it, fv.rel, gh, fh);
        break;
      case "keepOwn": {
        let w: FileView;
        try {
          w = await this.writeItem(it, fv.rel, fv.p.extra);
        } catch (e) {
          throw withPath(fv.rel, e);
        }
        out.state = "updated";
        await this.save(it, fv.rel, gh, fileHash(w));
        break;
      }
      case "keepOther":
        if (pullNewer) {
          const body = convertLinks(fv.body, new Map()).out;
          const bad = await pull(it, fv, body);
          const now = await loadItem(it.kind, it.id);
          out.state = "pulled";
          await this.save(it, fv.rel, now ? itemHash(now) : gh, fh);
          return { out, bad };
        }
        out.state = "obsidian_newer";
        if (l0.path !== fv.rel || !l) await this.save(it, fv.rel, l0.glossaHash, l0.fileHash);
        break;
      default:
        out.state = "conflict";
        return { out, conflict: conflictOf(it, fv, fv.rel) };
    }
    return { out };
  }

  // Import ---------------------------------------------------------------------------------------------

  // matchFile finds the link a file belongs to, if it has one: by its glossa_id, else by its path, else (a file renamed in Obsidian that has no
  // id) by the text it had when last synced. It returns a reason when the file is to be left alone.
  async matchFile(fv: FileView): Promise<{ link?: Link; why?: string }> {
    if (fv.id !== "") {
      const present = await loadItem(fv.kind, fv.id);
      if (!present && this.links.ofItem(fv.kind, fv.id)) return { why: DELETED_IN_GLOSSA }; // it was linked once, and the note is gone
      if (present) {
        const l = this.links.ofItem(fv.kind, fv.id);
        if (!l) return { link: { kind: fv.kind, itemId: fv.id, path: fv.rel, glossaHash: "", fileHash: "" } }; // found by its id: no baseline yet
        const own = { ...l };
        if (!sameFold(own.path, fv.rel)) {
          if (await this.vault.exists(own.path)) return { why: `it has the same Glossa id as ${own.path} (a copy?), so it is left alone` };
          own.path = fv.rel; // renamed or moved in Obsidian
        }
        return { link: own };
      }
    }
    const byPath = this.links.ofPath(fv.rel);
    if (byPath) return { link: { ...byPath } };
    if (fv.id === "") {
      const h = fileHash(fv);
      for (const c of this.links.all()) {
        if (c.fileHash !== "" && c.fileHash === h && !(await this.vault.exists(c.path))) return { link: { ...c, path: fv.rel } };
      }
    }
    return {};
  }

  async importFile(fv: FileView, tg: Targets, n: ImportCounts): Promise<{ state: ImportState; id?: string; conflict?: Conflict; why?: string }> {
    const m = await this.matchFile(fv);
    if (m.why) return { state: "skipped", why: m.why };
    const l = m.link;
    const conv = convertLinks(fv.body, tg);
    const body = conv.out;
    if (!l) {
      const made = await newFrom(fv, body, "");
      const it = await loadItem(fv.kind, made.id);
      if (!it) throw new Error("the new note could not be read back");
      n.created++;
      n.links += conv.links;
      n.embeds += conv.embeds;
      n.ids.push({ kind: fv.kind, id: made.id });
      noteUnattached(n, fv.rel, made.bad);
      await this.save(it, fv.rel, itemHash(it), fileHash(fv));
      return { state: "created", id: made.id };
    }
    const it = await loadItem(l.kind, l.itemId);
    if (!it) return { state: "skipped", id: l.itemId, why: DELETED_IN_GLOSSA };
    const gh = itemHash(it);
    const fh = fileHash(fv);
    switch (glossa.sync.decide(gh, l.glossaHash, fh, l.fileHash, gh === fh)) {
      case "nothing":
        n.unchanged++;
        if (l.glossaHash !== gh || l.fileHash !== fh || l.path !== fv.rel || !this.links.ofItem(it.kind, it.id)) await this.save(it, fv.rel, gh, fh);
        return { state: "unchanged", id: it.id };
      case "keepOther": {
        const bad = await pull(it, fv, body);
        const now = await loadItem(it.kind, it.id);
        n.updated++;
        n.links += conv.links;
        n.embeds += conv.embeds;
        n.ids.push({ kind: it.kind, id: it.id });
        noteUnattached(n, fv.rel, bad);
        await this.save(it, fv.rel, now ? itemHash(now) : gh, fh);
        return { state: "updated", id: it.id };
      }
      case "keepOwn":
        n.glossaNewer++;
        if (l.path !== fv.rel) await this.save(it, fv.rel, l.glossaHash, l.fileHash);
        return { state: "glossa_newer", id: it.id };
    }
    return { state: "conflict", id: it.id, conflict: conflictOf(it, fv, fv.rel) };
  }

  // resolveOne settles a conflict. It returns the id of the new note (with "both") and a sentence.
  async resolveOne(kind: Kind, id: string, choice: "glossa" | "theirs" | "both"): Promise<{ copyId: string; message: string }> {
    const l0 = this.links.ofItem(kind, id);
    if (!l0) throw plain("That note is not linked to a file.");
    const l = { ...l0 };
    const it = await loadItem(kind, id);
    if (!it) throw plain("That note is not there any more.");
    let fv: FileView | null;
    try {
      fv = await this.readLinked(l);
    } catch (e) {
      throw plain(`${l.path}: ${explainFile(e)}`);
    }
    if (!fv) throw plain(`The file ${l.path} is not in the vault any more.`);
    const body = convertLinks(fv.body, new Map()).out;
    if (choice === "theirs") {
      await pull(it, fv, body);
      const now = await loadItem(kind, id);
      await this.save(it, fv.rel, now ? itemHash(now) : itemHash(it), fileHash(fv));
      return { copyId: "", message: "The note now has the text from Obsidian." };
    }
    let copyId = "";
    if (choice === "both") {
      copyId = (await newFrom({ ...fv, kind: "note" }, body, " (from Obsidian)")).id; // the copy is a note whatever the original was
    }
    let w: FileView;
    try {
      w = await this.writeItem(it, fv.rel, fv.p.extra);
    } catch (e) {
      throw plain(`${fv.rel}: ${explainFile(e)}`);
    }
    await this.save(it, fv.rel, itemHash(it), fileHash(w));
    return { copyId, message: copyId ? "Glossa’s text is in the file, and the text that was in the file is in a new note." : "The file now has Glossa’s text." };
  }
}

// withPath says which file an error is about.
function withPath(path: string, e: unknown): Error {
  const err = new Error(`${path}: ${explainFile(e)}`);
  (err as Error & { path?: string; inner?: unknown }).path = path;
  (err as Error & { path?: string; inner?: unknown }).inner = e;
  return err;
}

export const pathOf = (e: unknown, fallback: string): string => ((e as { path?: string })?.path ?? fallback);
export const reasonOf = (e: unknown): string => {
  const inner = (e as { inner?: unknown })?.inner;
  return explainFile(inner ?? e);
};

function noteUnattached(n: ImportCounts, rel: string, bad: string[]): void {
  if (bad.length && n.notes.length < 20) {
    n.notes.push(`${rel}: ${bad.length === 1 ? "1 passage was" : bad.length + " passages were"} not attached (a note holds one passage that Glossa can read)`);
  }
}

// titleOrFirstLine is what an untitled note is called in a file name: its first line of words.
function titleOrFirstLine(it: Item): string {
  const t = it.title.trim();
  if (t !== "") return t;
  for (const line of it.body.split("\n")) {
    const l = line.trim().replace(/^[#>\-*0-9. ]+/, "").trim();
    if (l !== "") return Array.from(l).slice(0, 60).join("");
  }
  return "Untitled " + it.kind;
}

// openRun makes a run for the vault chosen in the plugin's settings. It forgets the links when the vault is not the one they were made in.
export async function openRun(): Promise<Run> {
  const info = await glossa.folder.info();
  if (!info.chosen) throw plain("Choose your Obsidian vault folder first, in this plugin’s settings.");
  if (info.problem) throw plain(info.problem);
  const sub = subfolderOf(await get<string>("subfolder"));
  const links = await Links.load();
  const kept = await get<string>("vaultId");
  if (kept && kept !== info.id) await links.forget(); // choosing another vault forgets which notes were linked to files
  if (kept !== info.id) await glossa.settings.set("vaultId", info.id);
  return new Run(new Vault(), links, sub.rel, sub.shown);
}

