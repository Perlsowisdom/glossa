// Types for the glossa object that Glossa gives to a plugin (plugin API version 1).
// Keep this file in step with internal/plugin: a test checks that every function on the glossa object is
// listed here, and the other way round.
//
// A plugin is JavaScript (see docs/plugins.md for the level). It talks to Glossa only through `glossa`.
// Every call that waits returns a promise. A call the plugin did not declare in plugin.json's "permissions"
// throws an error that starts "This plugin didn't ask for".

declare const glossa: Glossa;

interface Glossa {
  /** The running Glossa's version, such as "0.7.0". */
  readonly version: string;
  /** The plugin API version, 1. */
  readonly apiVersion: number;
  /** This plugin's own id from plugin.json. */
  readonly pluginId: string;
  /** Give Glossa the functions that answer its questions. Call it once, while the code loads. */
  register(handlers: PluginHandlers): void;
  /** Write a line to Glossa's problem log (never shown, and any key you hold is blanked out). */
  log(...parts: unknown[]): void;

  /** Notes, sermons and highlights. Needs items.read (to read) or items.write (to read and change). */
  readonly items: GlossaItems;
  /** What this plugin remembers about which Glossa item matches which outside item. Needs links. */
  readonly links: GlossaLinks;
  /** Web requests to the hosts declared as net:<host>, and local programs declared as net:loopback:<port>. */
  readonly net: GlossaNet;
  /** One folder the person picks in the plugin's settings card. Needs folder. */
  readonly folder: GlossaFolder;
  /** One slot in the computer's password store. Needs secret. */
  readonly secret: GlossaSecret;
  /** The plugin's own settings, as declared in plugin.json. Needs settings. */
  readonly settings: GlossaSettings;
  /** Helpers for keeping two sides in step. Needs sync. */
  readonly sync: GlossaSync;
  /** Offering sources to cite. Not yet supported: it throws. */
  readonly cite: GlossaCite;
  /** Notices and forms, drawn by Glossa. */
  readonly ui: GlossaUi;
}

/** A thrown error whose message is for the person can say so: set `plain = true` on it and Glossa shows the message as it
 *  is, without "ran into a problem". Any other error is shown as a problem in the plugin. */
interface PlainError extends Error {
  plain: true;
}

/** Where a plugin's menu entry or button was used. Passed to the handlers. */
interface PluginContext {
  /** The kind of thing the menu was opened on: note, sermon, highlight, book or work. */
  where?: "note" | "sermon" | "highlight" | "book" | "work";
  /** The item's id, when the menu was opened on one. */
  itemId?: string;
}

/** The functions a plugin registers. Every one is optional. */
interface PluginHandlers {
  /** Answers "is this entry usable now?" for menu entries whose "when" is "ready". Return true or false. */
  ready?(): boolean | Promise<boolean>;
  /** A menu entry was chosen. An entry's label can differ for an item the plugin is linked to: see "linkedLabel" in docs/plugins.md. */
  menu?(call: { id: string } & PluginContext): unknown | Promise<unknown>;
  /** A button on the settings card was pressed. */
  button?(call: { id: string }): unknown | Promise<unknown>;
  /** Lines to show on the settings card. */
  status?(): StatusLine[] | Promise<StatusLine[]>;
  /** "Sync now", and the sync when Glossa opens. Needs the sync permission. */
  sync?(call: { reason: "now" | "start" }): SyncResult | Promise<SyncResult>;
  /** The person chose how to settle a conflict from a sync. */
  resolve?(call: { kind: ItemKind; itemId: string; choice: "glossa" | "theirs" | "both" }): unknown | Promise<unknown>;
  /** The person turned the plugin off. Forget what should not outlive that (it has a few seconds). It never stops
   *  the switch, and settings, key and links are kept as they are unless you change them here. */
  disabled?(): unknown | Promise<unknown>;
}

interface StatusLine {
  text: string;
  /** "ok", "warn" or "problem". Default "ok". */
  tone?: "ok" | "warn" | "problem";
}

type ItemKind = "note" | "sermon" | "highlight" | "book";

interface SyncResult {
  /** How many items were looked at. Optional: Glossa counts the changes if you leave it out. */
  checked?: number;
  /** How many items were brought up to date outside Glossa. */
  updatedThere: number;
  /** How many were brought up to date in Glossa. */
  updatedHere: number;
  /** Items where both sides changed (or whose outside item is gone). Glossa asks the person. */
  conflicts?: SyncConflict[];
  /** The Glossa items the sync changed, so a page the person has open can reload. */
  changed?: { kind: ItemKind; itemId: string }[];
  /** Set when nothing could be synced and that is not a failure (the other program is not open when Glossa
   *  starts). A sentence in plain words. Glossa shows no summary, and keeps the sentence on the plugin's card. */
  skipped?: string;
}

interface SyncConflict {
  kind: ItemKind;
  itemId: string;
  title: string;
  glossaExcerpt: string;
  theirsExcerpt: string;
  /** True when the outside item is gone. The person is offered "Send again" (choice "glossa") and "Unlink"
   *  (choice "theirs") instead of the usual three. Nothing is deleted. */
  removed?: boolean;
}

interface GlossaItems {
  /** List notes, sermons (every kind of document) or highlights, newest first. At most 500. */
  list(kind: "note" | "sermon" | "document" | "highlight", options?: ListOptions): Promise<Item[]>;
  /** One item. An item in the bin is refused. */
  get(kind: "note" | "sermon" | "document" | "highlight", id: string): Promise<Item>;
  /** Make a note or a sermon. Needs items.write. */
  create(kind: "note" | "sermon" | "document", fields: ItemFields): Promise<Item>;
  /** Change a note or a sermon. Needs items.write. Nothing in the bin is changed, and nothing can be deleted. */
  update(kind: "note" | "sermon" | "document", id: string, fields: ItemFields): Promise<Item>;
}

interface ListOptions {
  limit?: number;
  /** Only items on this Bible passage, such as "Rom 8:1". */
  passage?: string;
  /** Notes and highlights: only those in this library book. */
  bookId?: string;
  /** Sermons and highlights: only those with these words. */
  query?: string;
  /** Sermons: "sermon", "lesson" or "study". */
  docKind?: "sermon" | "lesson" | "study";
}

interface ItemFields {
  title?: string;
  /** The text, as Markdown. */
  body?: string;
  tags?: string[];
  /** Bible passage (a note: where it is attached; a sermon: its main passage). */
  passage?: string;
  /** Sermons only. */
  docKind?: "sermon" | "lesson" | "study";
  /** Sermons only: YYYY-MM-DD. */
  preachedOn?: string;
  /** Sermons only. */
  theme?: string;
  /** Only when creating. */
  folderId?: string;
}

type Item = NoteItem | SermonItem | HighlightItem;

interface NoteItem {
  id: string;
  kind: "note";
  title: string;
  body: string;
  tags: string[];
  passage: string;
  bookId: string;
  bookTitle: string;
  location: unknown;
  folderId: string;
  createdAt: number;
  updatedAt: number;
}

interface SermonItem {
  id: string;
  kind: "sermon";
  docKind: "sermon" | "lesson" | "study";
  title: string;
  body: string;
  tags: string[];
  passage: string;
  passages: string[];
  preachedOn: string;
  theme: string;
  folderId: string;
  createdAt: number;
  updatedAt: number;
}

interface HighlightItem {
  id: string;
  kind: "highlight";
  text: string;
  passage: string;
  style: string;
  bookId: string;
  bookTitle: string;
  location: unknown;
  /** The notes at the same place in the book. */
  notes: NoteItem[];
  createdAt: number;
}

interface LinkRecord {
  kind: ItemKind;
  itemId: string;
  outsideId: string;
  fingerprint: string;
  extra: unknown;
  updatedAt: number;
}

interface GlossaLinks {
  get(kind: ItemKind, itemId: string): Promise<LinkRecord | null>;
  list(kind?: ItemKind): Promise<LinkRecord[]>;
  /** Make or change a link. An outside item matches one Glossa item: a link that held it before is dropped. */
  set(kind: ItemKind, itemId: string, link: { outsideId: string; fingerprint?: string; extra?: unknown }): Promise<void>;
  /** Remove a link. The item stays. */
  remove(kind: ItemKind, itemId: string): Promise<void>;
}

interface FetchOptions {
  method?: "GET" | "HEAD" | "POST" | "PUT" | "PATCH" | "DELETE";
  headers?: Record<string, string>;
  /** Text to send. */
  body?: string;
}

interface FetchReply {
  status: number;
  /** True for a status from 200 to 299. */
  ok: boolean;
  /** Header names are in lower case. */
  headers: Record<string, string>;
  /** The reply as text. Use JSON.parse for JSON. */
  body: string;
}

interface GlossaNet {
  /** HTTPS to a declared host only. Plain http only to 127.0.0.1 or localhost on a declared port. */
  fetch(url: string, options?: FetchOptions): Promise<FetchReply>;
}

interface FolderEntry {
  name: string;
  /** The path inside the folder, with forward slashes. */
  path: string;
  dir: boolean;
  size: number;
}

interface GlossaFolder {
  /** The files and folders directly inside a folder ("" is the chosen folder). Links are left out. */
  list(path?: string): Promise<FolderEntry[]>;
  /** A text file (up to 5 MB). */
  read(path: string): Promise<string>;
  /** Make or replace a text file. Glossa never deletes or renames files here. */
  write(path: string, text: string): Promise<void>;
}

interface GlossaSecret {
  get(): Promise<string | null>;
  set(value: string): Promise<void>;
  clear(): Promise<void>;
}

interface GlossaSettings {
  get(key: string): Promise<unknown>;
  all(): Promise<Record<string, unknown>>;
  set(key: string, value: unknown): Promise<void>;
}

interface GlossaSync {
  /** A short fingerprint of the parts. */
  hash(...parts: string[]): string;
  /** Compare each side with its fingerprint from the last sync. "ask" means both changed. */
  decide(glossaNow: string, glossaThen: string, theirsNow: string, theirsThen: string, same: boolean): "nothing" | "keepOther" | "keepOwn" | "ask";
  /** The two texts cut where they first differ, for a conflict. */
  excerpt(glossa: string, theirs: string): { glossa: string; theirs: string };
}

interface GlossaCite {
  sources(): never;
}

interface DialogOption {
  value: string;
  label: string;
}

interface DialogField {
  id: string;
  type: "select" | "text" | "checkbox" | "date" | "mapping";
  label: string;
  help?: string;
  /** For select: the choices. For mapping: the Glossa fields each row can be matched to. */
  options?: DialogOption[];
  /** For mapping: one row for each outside field. A row's own options replace the field's list for that row,
   *  so each outside field is offered only what fits it. */
  rows?: { id: string; label: string; value?: string; options?: DialogOption[] }[];
  /** For mapping: what a row says for "match it to nothing". Default "Don’t use". */
  emptyLabel?: string;
  default?: unknown;
  required?: boolean;
}

interface DialogSpec {
  title: string;
  intro?: string;
  fields: DialogField[];
  /** The button that accepts. Default "OK". */
  ok?: string;
  /** The button that closes. Default "Not now". */
  cancel?: string;
}

interface GlossaUi {
  /** Show a short notice. It never blocks. Up to 200 characters, in plain words. */
  notice(text: string): void;
  /** Ask the person with a form drawn by Glossa. Resolves to the answers by field id, or null if closed. Only while the person is using the plugin. */
  dialog(form: DialogSpec): Promise<Record<string, unknown> | null>;
  /** Say that something ready() depends on has changed (a key was saved, a folder chosen), so Glossa asks ready() again. */
  stateChanged(): void;
}
