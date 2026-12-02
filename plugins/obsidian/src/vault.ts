// The vault is the one folder this plugin reads and writes, through glossa.folder: nothing outside it, no delete, no rename. Folders whose
// name starts with a dot (.obsidian, .git, .trash) are not entered, and links are not shown by Glossa at all.

import { cleanRel, fold } from "./names";

export const MAX_FILES = 20000; // files looked at in one import
const MAX_FOLDERS = 5000;

// Skip is a file that was left out, and why.
export interface Skip {
  path: string;
  reason: string;
}

export type FileProblem = "missing" | "tooBig" | "notText" | "notFile" | "outside" | "denied" | "other";

// FileError is a failure on one file, with what it means.
export class FileError extends Error {
  constructor(public problem: FileProblem, message: string) {
    super(message);
  }
}

function classify(e: unknown): FileError {
  const m = String((e as Error)?.message || e);
  const lower = m.toLowerCase();
  let p: FileProblem = "other";
  if (lower.includes("no such file") || lower.includes("not a folder") || lower.includes("cannot find") || lower.includes("not exist")) p = "missing";
  else if (lower.includes("bigger than 5 mb")) p = "tooBig";
  else if (lower.includes("not text")) p = "notText";
  else if (lower.includes("ordinary file")) p = "notFile";
  else if (lower.includes("outside") || lower.includes("link")) p = "outside";
  else if (lower.includes("denied") || lower.includes("permission")) p = "denied";
  return new FileError(p, m);
}

export const isMissing = (e: unknown): boolean => e instanceof FileError && e.problem === "missing";

// explainFile says in words why a file could not be used.
export function explainFile(e: unknown): string {
  if (e instanceof FileError) {
    switch (e.problem) {
      case "tooBig": return "it was left alone because it is bigger than 5 MB.";
      case "notText": return "it was left alone because it is not valid UTF-8 text.";
      case "notFile": return "it was left alone because it is not an ordinary file (it may be a link).";
      case "outside": return "that path is outside the vault, so it was not used.";
      case "denied": return "Glossa is not allowed to change it.";
      case "missing": return "it is not there.";
    }
  }
  return String((e as Error)?.message || e);
}

interface Entry {
  name: string;
  path: string;
  dir: boolean;
}

export class Vault {
  // The files and folders of each folder looked at, by lower-case name (case-insensitive disks), kept for one run.
  private dirs = new Map<string, Map<string, Entry>>();

  async list(rel: string): Promise<Map<string, Entry>> {
    const key = fold(rel);
    let have = this.dirs.get(key);
    if (have) return have;
    have = new Map();
    try {
      for (const e of await glossa.folder.list(rel)) have.set(fold(e.name), { name: e.name, path: e.path, dir: e.dir });
    } catch {
      /* a folder that is not there is empty */
    }
    this.dirs.set(key, have);
    return have;
  }

  // exists tells whether anything is at rel (a file or folder), case-insensitively.
  async exists(rel: string): Promise<boolean> {
    const slash = rel.lastIndexOf("/");
    const dir = slash < 0 ? "" : rel.slice(0, slash);
    return (await this.list(dir)).has(fold(rel.slice(slash + 1)));
  }

  async read(rel: string): Promise<string> {
    try {
      return await glossa.folder.read(rel);
    } catch (e) {
      throw classify(e);
    }
  }

  async write(rel: string, text: string): Promise<void> {
    try {
      await glossa.folder.write(rel, text);
    } catch (e) {
      throw classify(e);
    }
    const slash = rel.lastIndexOf("/");
    this.dirs.delete(fold(slash < 0 ? "" : rel.slice(0, slash))); // the listing of that folder is out of date
  }

  // isFolder: whether rel is a folder that is there.
  async isFolder(rel: string): Promise<boolean> {
    if (rel === "") return true;
    const slash = rel.lastIndexOf("/");
    const e = (await this.list(slash < 0 ? "" : rel.slice(0, slash))).get(fold(rel.slice(slash + 1)));
    return !!e && e.dir;
  }

  // scan lists the Markdown files under rel (a folder in the vault; "" is the whole vault), as paths relative to the vault.
  async scan(rel: string): Promise<{ files: string[]; skips: Skip[] }> {
    const clean = cleanRel(rel);
    if (clean === null) throw new FileError("outside", "that path is outside the vault");
    const skips: Skip[] = [];
    if (!(await this.isFolder(clean))) {
      const slash = clean.lastIndexOf("/");
      const e = (await this.list(slash < 0 ? "" : clean.slice(0, slash))).get(fold(clean.slice(slash + 1)));
      if (e && !e.dir) throw new Error("That is not a folder.");
      return { files: [], skips }; // not there yet: nothing to read
    }
    const files: string[] = [];
    const todo = [clean];
    let full = false;
    while (todo.length && !full) {
      const dir = todo.shift()!;
      let entries: { name: string; path: string; dir: boolean }[];
      try {
        entries = await glossa.folder.list(dir);
      } catch {
        skips.push({ path: dir, reason: "it could not be read" });
        continue;
      }
      for (const e of entries) {
        if (e.dir) {
          if (!e.name.startsWith(".")) todo.push(e.path);
        } else if (e.name.toLowerCase().endsWith(".md") && !e.name.startsWith(".")) {
          if (files.length >= MAX_FILES) {
            full = true;
            break;
          }
          files.push(e.path);
        }
      }
    }
    files.sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
    if (full) skips.push({ path: clean, reason: `only the first ${MAX_FILES} files were looked at` });
    return { files, skips };
  }

  // folders lists the folders of the vault (not those starting with a dot), for choosing one to import from.
  async folders(limit: number): Promise<string[]> {
    const out: string[] = [];
    const todo = [""];
    while (todo.length && out.length < Math.min(limit, MAX_FOLDERS)) {
      const dir = todo.shift()!;
      let entries: { name: string; path: string; dir: boolean }[];
      try {
        entries = await glossa.folder.list(dir);
      } catch {
        continue;
      }
      for (const e of entries) {
        if (e.dir && !e.name.startsWith(".")) {
          out.push(e.path);
          todo.push(e.path);
        }
      }
    }
    return out;
  }
}
