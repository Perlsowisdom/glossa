// The only way the interface does anything: the commands bound by the desktop app
// (app/main.go). Every feature is a registered command; the interface has none of its own.

import { CommandError, Schema, errorText, parseError } from "./helpers";
import { h } from "./dom";
import type { CloudCheck } from "./cloudwords";
import type { QuotePart, VerseRange } from "./verserange";

export interface CommandInfo {
  id: string;
  summary: string;
  writes: boolean;
  params: Schema | null;
  result?: Schema | null;
}

interface Bound {
  Commands(): Promise<CommandInfo[]>;
  Run(id: string, params: string): Promise<string>;
  PickFile?(title: string): Promise<string>;
  PickFiles?(title: string): Promise<string[] | null>;
  PickPicture?(title: string): Promise<string>;
  PickDocument?(title: string): Promise<string>;
  PickFolder?(title: string): Promise<string>;
  SaveFile?(title: string, name: string, format: string): Promise<string>;
  OpenFile?(path: string): Promise<void>;
  OpenReportURL?(url: string): Promise<void>;
  OpenLogFolder?(): Promise<void>;
  Mode?(): Promise<string>;
  OpenInMain?(spec: string): Promise<void>;
  OpenLibraryWindow?(): Promise<void>;
  OpenWebBrowser?(): Promise<void>;
  // Dock to side (app/dock.go)
  Dock?(side: string): Promise<void>;
  Undock?(): Promise<void>;
  SetOnTop?(on: boolean): Promise<void>;
  Docked?(): Promise<string>;
}

export function bound(): Bound | null {
  const w = window as unknown as { go?: { main?: { App?: Bound } } };
  return w.go?.main?.App ?? null;
}

export class RunError extends Error {
  constructor(public info: CommandError) {
    super(errorText(info));
  }
}

let pending = 0;
function busy(delta: number) {
  pending += delta;
  document.body.classList.toggle("busy", pending > 0);
  document.body.setAttribute("aria-busy", String(pending > 0));
}

// Commands after which what menus offer may have changed (a connection turned on or paired, a plugin changed).
const CHANGES_CONNECTIONS = /^(connect\.(enable|disable|set_key|clear_key)|any\.(pair|unpair)|plugin\.(enable|disable|install|add_back|remove|set_setting|set_secret|clear_secret|invoke|reply))$/;
const commandListeners = new Set<(id: string) => void>();
// afterCommand runs fn after a command that may change what menus offer has finished.
export function afterCommand(fn: (id: string) => void): void { commandListeners.add(fn); }

// run calls a command and returns its parsed result. Failures throw RunError.
export async function run<T = unknown>(id: string, params: object = {}): Promise<T> {
  const app = bound();
  if (!app) throw new RunError({ code: "unavailable", message: "the Glossa app is not connected" });
  busy(1);
  try {
    const out = await app.Run(id, JSON.stringify(params));
    if (CHANGES_CONNECTIONS.test(id)) setTimeout(() => commandListeners.forEach((f) => f(id)), 0);
    return (out ? JSON.parse(out) : null) as T;
  } catch (e) {
    throw e instanceof RunError ? e : new RunError(parseError(e));
  } finally {
    busy(-1);
  }
}

// runQuiet is run without the busy indicator, for background reads such as covers loading as you scroll.
export async function runQuiet<T = unknown>(id: string, params: object = {}): Promise<T> {
  const app = bound();
  if (!app) throw new RunError({ code: "unavailable", message: "the Glossa app is not connected" });
  try {
    const out = await app.Run(id, JSON.stringify(params));
    return (out ? JSON.parse(out) : null) as T;
  } catch (e) {
    throw e instanceof RunError ? e : new RunError(parseError(e));
  }
}

// runRaw passes JSON text through unchanged, for the command console.
export async function runRaw(id: string, params: string): Promise<string> {
  const app = bound();
  if (!app) throw new RunError({ code: "unavailable", message: "the Glossa app is not connected" });
  busy(1);
  try {
    return await app.Run(id, params);
  } catch (e) {
    throw new RunError(parseError(e));
  } finally {
    busy(-1);
  }
}

let cached: CommandInfo[] | null = null;
// fresh asks again: a plugin's commands come and go while Glossa runs.
export async function commands(fresh = false): Promise<CommandInfo[]> {
  const app = bound();
  if (!app) return [];
  if (fresh) cached = null;
  cached ??= await app.Commands();
  return cached;
}

// paramEnum reads an allowed-values list from a command's schema, so forms follow the core.
export async function paramEnum(id: string, param: string): Promise<string[]> {
  const c = (await commands()).find((c) => c.id === id);
  return c?.params?.properties?.[param]?.enum ?? [];
}

// pick opens a native file or folder dialog; it returns "" when cancelled.
export async function pick(kind: "file" | "folder", title: string): Promise<string> {
  const app = bound();
  const fn = kind === "file" ? app?.PickFile : app?.PickFolder;
  if (!app || !fn) throw new RunError({ code: "unavailable", message: "file dialogs need the desktop app" });
  return (await fn.call(app, title)) ?? "";
}

// checkCloud asks whether a folder is inside Google Drive, iCloud Drive, OneDrive or Dropbox, and whether some of its files
// are only in the cloud. It reads names and attributes only. A failed check is no answer, never an error for the person.
export async function checkCloud(path: string): Promise<CloudCheck | null> {
  if (!path.trim()) return null;
  try { return await run<CloudCheck>("cloud.check", { path }); } catch { return null; }
}

// pickDocument opens a native dialog for one file to attach to the AI chat; it returns "" when cancelled.
export async function pickDocument(title: string): Promise<string> {
  const app = bound();
  const fn = app?.PickDocument ?? app?.PickFile;
  if (!app || !fn) throw new RunError({ code: "unavailable", message: "file dialogs need the desktop app" });
  return (await fn.call(app, title)) ?? "";
}

// pickFiles opens a native dialog for several files; it returns [] when cancelled.
export async function pickFiles(title: string): Promise<string[]> {
  const app = bound();
  if (!app?.PickFiles) throw new RunError({ code: "unavailable", message: "file dialogs need the desktop app" });
  return (await app.PickFiles(title)) ?? [];
}

// onEvent listens to an event the desktop app emits, such as files dropped on the window.
export function onEvent(name: string, fn: (...data: unknown[]) => void): void {
  const rt = (window as unknown as { runtime?: { EventsOn?(n: string, f: (...d: unknown[]) => void): void } }).runtime;
  rt?.EventsOn?.(name, fn);
}

// Message is a status line under a form: errors are announced assertively, other news politely.
export class Message {
  el = h("p", { class: "msg", "aria-live": "polite" });

  ok(text: string) {
    this.el.className = "msg ok";
    this.el.setAttribute("role", "status");
    this.el.textContent = text;
  }
  info(text: string) {
    this.el.className = "msg";
    this.el.setAttribute("role", "status");
    this.el.textContent = text;
  }
  error(e: unknown) {
    const err = e instanceof RunError ? e.info : parseError(e);
    this.el.className = "msg error";
    this.el.setAttribute("role", "alert");
    this.el.replaceChildren(h("span", {}, errorText(err)), " ", h("code", {}, err.code));
  }
  clear() {
    this.el.className = "msg";
    this.el.textContent = "";
  }

  // attempt runs fn and shows its failure here; it returns undefined on failure.
  async attempt<T>(fn: () => Promise<T>): Promise<T | undefined> {
    try {
      const r = await fn();
      if (this.el.classList.contains("error")) this.clear();
      return r;
    } catch (e) {
      this.error(e);
      return undefined;
    }
  }
}

// Types of the results the interface reads.

export interface LicenceKind {
  kind: "free" | "open" | "read" | "personal";
  name: string;
  sentence: string;
  tags: string[];
  ai?: "allowed" | "local" | "none"; // the rule for sending the text to an AI model
  ai_line?: string; // "AI: may be sent", "AI: only to a model on this computer" or "AI: never sent"
  ai_words?: string; // the words about AI in the rights text, word for word
  ai_confirmed?: string; // the date the person confirmed permission from the rights holder
  ai_cap_percent?: number; // the most of the work, in percent, that may go to online models; absent when the work has no cap
  ai_cap_days?: number;
}

export interface Licence {
  type: string;
  spdx?: string;
  rights_holder?: string;
  attribution?: string;
  url?: string;
  commercial_allowed?: boolean;
  share_allowed?: boolean;
  store_allowed?: boolean;
  confirmed_by_user?: boolean;
  origin?: string;
  ai_use?: "allowed" | "local" | "none";
  ai_words?: string;
  ai_confirmed?: string;
  print_limit?: { pages?: number; percent?: number } | null;
  export_limit?: { pages?: number; percent?: number } | null;
}

export interface Module {
  id: string;
  kind: string;
  name: string;
  abbreviation: string;
  language: string;
  versification: string;
  version: string;
  verse_count: number;
  books: string[];
  licence: Licence;
  licence_kind?: LicenceKind;
  source: string;
  editions?: string; // "ready" for a STEPBible Greek text that records the SBL edition, "old" for one installed before it
  interlinear?: string; // "ready" for a STEPBible text with transliteration and lemma, "old" for one installed before them
  tagged?: boolean; // a Bible whose words carry Strong's numbers: it can be shown as a reverse interlinear (bible.reverse)
}

// bible.reverse: for each tagged English word of a verse, the original words behind it (internal/bible/reverse.go).
export interface ReverseOriginal {
  strong: string;
  text?: string; // the original word as written; empty when only a dictionary entry or the number is known
  translit?: string;
  lemma?: string;
  morph?: string;
  gloss?: string;
  order?: number; // 1-based place in the original verse; absent when there is no original text
}
export interface ReverseWord {
  index: number; // which <w> of the verse's markup (every <w>, outside notes and headings, counting from 0)
  originals: ReverseOriginal[];
}
export interface ReverseVerse {
  id: number;
  original?: string; // the module the original words come from; absent when none has this verse
  words: ReverseWord[];
}
export interface ReverseResult {
  module: string;
  ref: string;
  verses: ReverseVerse[];
}

export interface Ref {
  display: string;
  osis: string;
  start: number;
  end: number;
}

export interface Note {
  id: string;
  title: string;
  body: string;
  ref?: Ref | null;
  item_id?: string;
  item_title?: string;
  locator?: Record<string, unknown> | null;
  tags: string[];
  folder_id?: string;
  created_at: number;
  updated_at: number;
  deleted_at?: number;
}

export interface TagCount {
  tag: string;
  count: number;
}

export interface Highlight {
  id: string;
  style: string;
  ref?: string;
  verse_start?: number;
  verse_end?: number;
  created_at?: number;
  // A highlight on exact words: where they start and end, the Bible they were chosen in, and
  // the words themselves.
  range?: VerseRange;
  module?: string;
  text?: string;
  parts?: QuotePart[];
}

export interface SavedList {
  id: string;
  kind: "verses" | "words" | "excerpts";
  name: string;
  count: number;
  created_at: number;
  updated_at: number;
}

export interface ListEntry {
  id: string;
  position: number;
  ref?: Ref | null;
  word?: string;
  strong?: string;
  lemma?: string;
  language?: string;
  item_id?: string;
  title?: string;
  locator?: Record<string, unknown> | null;
  text?: string;
  attribution?: string;
  note?: string;
  already?: boolean;
}

export interface Change {
  id: string;
  op: string;
  field: string;
  before: unknown;
  after: unknown;
  command: string;
  created_at: number;
}

export interface Folder {
  id: string;
  label: string;
  path: string;
  online: boolean;
  last_seen_at: number;
}

export interface Facet {
  facet: string;
  value: string;
  origin?: string;
  reason?: string;
  confidence?: number;
}

export interface ItemSummary {
  id: string;
  kind: string;
  title: string;
  subtitle?: string;
  year?: number;
  language?: string;
  authors: string[];
  status: string;
  licence: string;
  licence_name?: string;
  licence_kind?: LicenceKind;
  licence_origin?: string;
  suggested_licence?: Licence | null;
  type?: string;
  type_by?: "auto" | "user";
  type_reason?: string;
  tradition?: string;
  tradition_by?: "auto" | "user";
  tradition_reason?: string;
}

export interface Vocabulary {
  types: string[];
  traditions: string[];
}

export interface Rule {
  id: string;
  field: "author" | "publisher" | "series" | "folder";
  text: string;
  value: string;
}

// The result of library.add and library.add_files.
export interface AddResult {
  added: number;
  copied: number;
  folders: Folder[];
  since: number;
  errors: { rel_path: string; error: string }[];
  summary: string;
}

export interface Item {
  id: string;
  kind: string;
  title: string;
  subtitle: string;
  year: number;
  language: string;
  publisher: string;
  series: string;
  series_no: string;
  isbn: string;
  status: string;
  people: { id: string; name: string; role: string }[];
  facets: Facet[];
  files: { id: string; folder_id: string; path: string; rel_path: string; format: string; size: number; online: boolean }[];
  licence?: Licence | null;
  licence_name?: string;
  licence_kind?: LicenceKind;
  suggested_licence?: Licence | null;
}

// An item from the Bible catalogues (bible.available).
export interface CatalogueItem {
  source: string;
  source_name: string;
  id: string;
  name: string;
  abbreviation?: string;
  language: string;
  language_name: string;
  kind: string;
  version?: string;
  size?: number;
  licence: Licence;
  licence_kind?: LicenceKind;
  licence_clear: boolean;
  rights: string;
  about?: string;
  locked: boolean;
  supported: boolean;
  reason?: string;
  origin: string;
  installed: boolean;
  module?: string;
  update_available?: boolean;
  duplicate_of?: { source: string; source_name?: string; id: string };
}

// Collections: collection.list returns one tree of built-in groupings and the user's own.
export interface CollectionRule {
  version?: number;
  type?: string;
  tradition?: string;
  author?: string;
  text?: string;
  language?: string;
  year_from?: number;
  year_to?: number;
  folder_id?: string;
  licence?: string;
  licence_kind?: string;
}

export interface CollectionNode {
  id: string;
  name: string;
  kind: "builtin" | "manual" | "rule";
  count: number;
  parent_id?: string;
  rule?: CollectionRule;
  children?: CollectionNode[];
  has_children?: boolean;
}

export interface RulePreview {
  count: number;
  examples: { id: string; title: string; authors: string[]; year?: number }[];
}

// openFile opens a PDF in the system's viewer (where it can be printed); it throws when it cannot.
export async function openFile(path: string): Promise<void> {
  const app = bound();
  if (!app?.OpenFile) throw new RunError({ code: "unavailable", message: "opening files needs the desktop app" });
  await app.OpenFile(path);
}

// saveFile opens the native save dialog for an export; it returns "" when cancelled.
export async function saveFile(title: string, name: string, format: string): Promise<string> {
  const app = bound();
  if (!app?.SaveFile) throw new RunError({ code: "unavailable", message: "file dialogs need the desktop app" });
  return (await app.SaveFile(title, name, format)) ?? "";
}
