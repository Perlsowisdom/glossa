// SPDX-License-Identifier: Apache-2.0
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

  /** Notes, sermons and highlights, and the titles and authors of the library's books. Needs items.read (to read) or items.write (to read and change). */
  readonly items: GlossaItems;
  /** Add a book to the library (books.add), or get a book's file to send somewhere (books.file). */
  readonly books: GlossaBooks;
  /** Bible and book text from the library, within each book's licence. Needs text.read. */
  readonly text: GlossaText;
  /** What this plugin remembers about which Glossa item matches which outside item. Needs links. */
  readonly links: GlossaLinks;
  /** Web requests to the hosts declared as net:<host>, and local programs declared as net:loopback:<port>. */
  readonly net: GlossaNet;
  /** One folder the person picks in the plugin's settings card. Needs folder, or folder:read to only read. */
  readonly folder: GlossaFolder;
  // guide:skip
  /** The encrypted sync files in one folder the person picks, for a plugin of kind "sync". Needs folder:sync. */
  readonly syncFolder: GlossaSyncFolder;
  // guide:end
  // guide:skip (signing in to an online account: the assistant's guide leaves it out to stay small; see docs/plugins.md)
  /** Sign in to the one provider plugin.json declares, and send requests signed in. Needs auth:oauth. */
  readonly auth: GlossaAuth;
  // guide:end
  /** One slot in the computer's password store. Needs secret. */
  readonly secret: GlossaSecret;
  /** The plugin's own settings, as declared in plugin.json. Needs settings. */
  readonly settings: GlossaSettings;
  // guide:skip
  /** Helpers for keeping two sides in step. Needs sync. */
  readonly sync: GlossaSync;
  // guide:end
  /** Notices and forms, drawn by Glossa. */
  readonly ui: GlossaUi;
  // guide:skip (the assistant's guide leaves out what it does not write plugins for, to stay small)
  /** Where the person is in their books, and how long they read. Needs reading. */
  readonly reading: GlossaReading;
  // guide:end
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
  // guide:skip
  /** "Sync now", and the sync when Glossa opens. Needs the sync permission. */
  sync?(call: { reason: SyncReason }): SyncResult | Promise<SyncResult>;
  /** The person chose how to settle a conflict from a sync. */
  resolve?(call: { kind: ItemKind; itemId: string; choice: "glossa" | "theirs" | "both" }): unknown | Promise<unknown>;
  /** A plugin of kind "sync" answers these six, and only these: they are the places Glossa keeps its encrypted sync files. Names are
   *  slash-separated paths below the sync root. Throw the error glossa.syncFolder threw, or one with `code` set to "not_exist",
   *  "exists", "folder_missing" or "disk_full", so Glossa knows what happened; any other error is shown as a problem in the plugin. */
  list?(call: { dir: string }): SyncEntry[] | Promise<SyncEntry[]>;
  /** The file, as the handle glossa.syncFolder.read gave you. Throw code "not_exist" when there is no such file. */
  read?(call: { name: string }): SyncBytes | Promise<SyncBytes>;
  /** Make a new file all at once, so nobody ever sees half of it. Throw code "exists" when one is there already. */
  create?(call: { name: string; data: SyncBytes }): unknown | Promise<unknown>;
  /** Rename a file, replacing the file at the new name in one step. Throw code "not_exist" when `from` is missing. */
  replace?(call: { from: string; to: string }): unknown | Promise<unknown>;
  /** Delete a file. A file that is not there is not an error. */
  remove?(call: { name: string }): unknown | Promise<unknown>;
  /** Delete a folder and everything in it. */
  removeAll?(call: { dir: string }): unknown | Promise<unknown>;
  /** Answers the questions the citation picker and the citation engine ask about this plugin's sources. Needs the cite permission, and
   *  a plugin id that is not one Glossa uses for its own sources (lib, bible, manual). A source's key in a document is `<plugin id>:<key>`
   *  (`zotero:ABCD2345`), so a key stays the same whatever Glossa version asks. The plugin only answers: Glossa keeps the copies, draws
   *  the citations and checks every item you send (up to 64 KB each; text is cut and fields CSL-JSON does not know are dropped).
   *  Throw an error with `plain = true` to give the person a sentence ("Zotero is not running."). Throw one with `code` set to "not_found"
   *  when the source is not there. */
  cite?(call: CiteCall): CiteReply | Promise<CiteReply>;
  // guide:end
  /** Runs a command declared in plugin.json's "commands" when another app runs it. `args` is already checked. Return `{ text, data }` or a string (the text).
   *  Nobody is using the plugin then, so glossa.ui.dialog and glossa.ui.open throw. */
  command?(id: string, args: Record<string, unknown>, context: { via: "command" }): CommandResult | string | void | Promise<CommandResult | string | void>;
  /** The person turned the plugin off. Forget what should not outlive that (it has a few seconds). It never stops
   *  the switch, and settings, key and links are kept as they are unless you change them here. */
  disabled?(): unknown | Promise<unknown>;
  // guide:skip
  /** A book's saved position or a reading session changed (needs reading). Sync what you need to. Glossa calls it at most once a minute for a book: a change inside
   *  the minute is delivered when it ends. It is not called for a move this plugin made itself. `bookId` is the library book. */
  readingChanged?(bookId: string): unknown | Promise<unknown>;
  // guide:end
}

/** What a command gives back: `text` to read, `data` for a program. */
interface CommandResult {
  text?: string;
  data?: unknown;
}

// guide:skip
/** What Glossa asks of a plugin that offers sources to cite. */
type CiteCall =
  /** A page of sources, newest or best first as you like, or those that match `query` (words in titles, authors and years). `collection`
   *  limits it to one of your collections. `limit` is at most 100; `start` is where this page starts (the `nextStart` of the last one). */
  | { op: "items"; query?: string; collection?: string; start?: number; limit: number }
  /** Your collections, if you have them. Answer `{ collections: [] }` if you don't. */
  | { op: "collections" }
  /** One source. */
  | { op: "item"; key: string }
  /** Whether sources Glossa keeps copies of have changed since `since` (the `version` you sent with them): answer `{ notModified: true }`,
   *  or send the ones that are still there with a new `version`. A source you leave out is kept as it is. */
  | { op: "changed"; keys: string[]; since?: number };

type CiteReply = CiteItemsReply | CiteCollectionsReply | CiteItemReply | CiteChangedReply;

/** A source as CSL-JSON (https://citeproc-js.readthedocs.io/en/latest/csl-json/markup.html): the fields Glossa knows are used, others dropped. */
interface CslItem {
  /** Any text; Glossa makes it `<plugin id>:<key>`. */
  id: string;
  /** A CSL type such as "book", "chapter", "article-journal", "webpage". */
  type: string;
  title?: string;
  author?: CslName[];
  editor?: CslName[];
  issued?: { "date-parts"?: (number | string)[][]; literal?: string };
  [field: string]: unknown;
}

interface CslName {
  family?: string;
  given?: string;
  literal?: string;
  [part: string]: unknown;
}

interface CiteItemsReply {
  /** Each source with the key you know it by (letters, digits, `_`, `.` and `-`; up to 64). */
  items: { key: string; csl: CslItem }[];
  /** How many there are in all, when you know. */
  total?: number;
  /** Where the next page starts; leave out on the last page. */
  nextStart?: number;
  /** Where the answer came from, in plain words ("the Zotero app on this computer"). */
  via?: string;
}

interface CiteCollectionsReply {
  collections: { key: string; name: string; parent?: string; items?: number }[];
  via?: string;
}

interface CiteItemReply {
  csl: CslItem;
  /** The version of your library this was taken at; Glossa sends it back with `changed`. */
  version?: number;
  via?: string;
}

interface CiteChangedReply {
  notModified?: boolean;
  version?: number;
  items?: { key: string; csl: CslItem }[];
  via?: string;
}

/** Why a sync runs: "now" (the person pressed Sync now), "start" (Glossa opened) or "all" (a button the plugin declared with
 *  `"action": "syncAll"`: look at everything again, not only what changed since the last sync). */
type SyncReason = "now" | "start" | "all";
// guide:end

interface StatusLine {
  text: string;
  /** "ok", "warn" or "problem". Default "ok". */
  tone?: "ok" | "warn" | "problem";
}

type ItemKind = "note" | "sermon" | "highlight" | "book";

// guide:skip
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
  /** Words for the three choices, when the usual ones ("Keep Glossa's", "Keep <name>'s", "Keep both") don't fit. Keys are
   *  "glossa", "theirs" and "both". A label is up to 40 characters and a hint up to 200. */
  choices?: Partial<Record<"glossa" | "theirs" | "both", { label: string; hint?: string }>>;
  /** True when the outside item is gone. The person is offered "Send again" (choice "glossa") and "Unlink"
   *  (choice "theirs") instead of the usual three. Nothing is deleted. */
  removed?: boolean;
}
// guide:end

interface GlossaItems {
  /** List notes, sermons (every kind of document) or highlights, newest first. At most 500. */
  list(kind: "note" | "sermon" | "document" | "highlight", options?: ListOptions): Promise<Item[]>;
  /** The library's books by title, with only what tells one book from another. Catalogue details only, never a book's contents. */
  books(options?: { limit?: number; offset?: number; query?: string }): Promise<BookItem[]>;
  /** One item. An item in the bin is refused. */
  get(kind: "note" | "sermon" | "document" | "highlight", id: string): Promise<Item>;
  /** Make a note or a sermon. Needs items.write. */
  create(kind: "note" | "sermon" | "document", fields: ItemFields): Promise<Item>;
  /** Change a note or a sermon. Needs items.write. Nothing in the bin is changed, and nothing can be deleted. A note's `passage` moves it to
   *  that passage; `""` frees it, so it belongs to no passage. */
  update(kind: "note" | "sermon" | "document", id: string, fields: ItemFields): Promise<Item>;
  /** Each text as Glossa writes the passage it names ("Jn 3:16" becomes "John 3:16"), or "" where Glossa cannot read it as a passage. Up to 200 at a
   *  time. Changes nothing. */
  passages(texts: string[]): Promise<string[]>;
  /** A book's highlights (`bookId`) or a Bible's (`bible`, a module id) as a Readium Annotations set, the file Glossa's "Export highlights" writes (ADR 0018).
   *  Reads only. If the book's licence does not allow its words in a file, the quotes are left out (`quotesLeftOut`) and only places are given. */
  annotations(options: { bookId: string } | { bible: string }): Promise<AnnotationsResult>;
  /** Hand Glossa an AnnotationSet, one annotation or a list (as an object or the file's text) to place on a library book (`bookId`) or a Bible (`bible`), by the rules of
   *  "Import highlights": the most exact selector first, then the quote with its words around it. What it cannot place goes to the book's "Couldn't place" list, the same
   *  file twice adds nothing, and highlights already there are never changed or removed. Without a `bookId`, a book Glossa remembers from the person's earlier confirmation
   *  is used, else nothing is added and `needsBook` is true. With `preview` only the counts come back. Needs items.write. A plugin cannot delete a highlight. */
  placeAnnotations(data: AnnotationSet | Annotation | Annotation[] | string, options?: { bookId?: string; bible?: string; preview?: boolean }): Promise<PlaceResult>;
  // guide:skip
  /** Change a highlight's colour (`style`: yellow, green, blue, pink, purple or orange) and/or the note kept with it (Markdown; "" clears it). `id` is the highlight's id from
   *  `items.list("highlight")`. Needs highlights.edit. A highlight in the bin is refused. */
  changeHighlight(id: string, fields: { style?: "yellow" | "green" | "blue" | "pink" | "purple" | "orange"; note?: string }): Promise<{ id: string; style: string; note: string }>;
  /** Move a highlight to the bin, as the person deleting it does; its history can bring it back. Needs highlights.edit. It cannot erase one for good, and one already in
   *  the bin is not an error (`binned` is false). */
  binHighlight(id: string): Promise<{ binned: boolean }>;
  // guide:end
}

interface AnnotationsResult {
  /** A Readium AnnotationSet (https://github.com/readium/annotations): each highlight has a TextQuoteSelector and, by format, an EPUBCFISelector with a
   *  ProgressionSelector, SpatialSelector boxes (PDF) or a glossa:VerseSelector (Bible); `body` has the note (Markdown), `tags`, `color` and `highlight`. */
  set: AnnotationSet;
  count: number;
  quotesLeftOut: boolean;
}

// guide:skip
/** The two places Glossa adds to an annotation's selectors, next to the TextQuoteSelector (whose prefix and suffix give about 32 characters either side), the
 *  EPUBCFISelector and the SpatialSelector. `items.annotations` gives them and `items.placeAnnotations` accepts them. Where they disagree with the quoted words,
 *  the words decide.
 *
 *  EPUB: `{ type: "glossa:ChapterSelector", spine, startOffset, endOffset }`. `spine` counts the book's reading order from 0. The offsets are UTF-16 code units
 *  (what JavaScript's `string.length` and `slice` count) into the chapter's text: every text node under `<body>` in document order, joined with nothing between
 *  them; text in script, style and head is not part of it. `endOffset` is one past the last unit.
 *
 *  PDF: `{ type: "glossa:PageSelector", page, boxes }`. `page` counts from 0. Each box is `[left, top, right, bottom]`, fractions of the page from 0 to 1. */
interface GlossaPlaceSelectors {
  chapter: { type: "glossa:ChapterSelector"; spine: number; startOffset: number; endOffset: number };
  page: { type: "glossa:PageSelector"; page: number; boxes: [number, number, number, number][] };
}
// guide:end

interface AnnotationSet {
  type: "AnnotationSet";
  about?: { [name: string]: unknown };
  items: Annotation[];
  [name: string]: unknown;
}

interface Annotation {
  id?: string;
  type: "Annotation";
  created?: string;
  motivation?: string;
  target?: { source?: string; selector?: { type: string; [name: string]: unknown }[]; meta?: { [name: string]: unknown } };
  body?: { type?: "TextualBody"; value?: string; format?: string; color?: "pink" | "orange" | "yellow" | "green" | "blue" | "purple" | string; highlight?: "solid" | "underline" | "strikethrough" | "outline" | string; tags?: string[] };
  [name: string]: unknown;
}

interface PlaceResult {
  /** Highlights added (with `preview`, that would be added). */
  added: number;
  /** Highlights the book already had. */
  alreadyThere: number;
  /** Highlights that could not be placed and went to the Couldn't place list. */
  couldntPlace: number;
  /** Annotations that mark no words (bookmarks), which are left out. */
  notHighlights?: number;
  /** The book they went on. */
  bookId: string;
  /** True when Glossa did not know which book: nothing was added. Ask for a `bookId` (from `items.books`). */
  needsBook: boolean;
}

interface ListOptions {
  limit?: number;
  /** Skip this many of the newest first, to read on past one page (the offset and the limit together stay under 50,000). */
  offset?: number;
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
  /** Sermons only: all its passages, in order (instead of `passage`); `[]` clears them. */
  passages?: string[];
  /** Sermons only. */
  docKind?: "sermon" | "lesson" | "study";
  /** Sermons only: YYYY-MM-DD. */
  preachedOn?: string;
  /** Sermons only. */
  theme?: string;
  /** Only when creating. */
  folderId?: string;
  /** Notes only, and only when creating: a library book (from `items.books`) to put the note on as a whole. A note is on a book or on a
   *  passage, not both. */
  bookId?: string;
}

type Item = NoteItem | SermonItem | HighlightItem;

interface BookItem {
  id: string;
  kind: "book";
  title: string;
  subtitle: string;
  /** The people credited as authors, in the order the catalogue has them. */
  authors: string[];
}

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
  /** A note that came with a highlight imported from a file, as Markdown, and its tags. */
  importedNote?: string;
  // guide:skip
  /** The id this highlight has in the set `items.annotations` gives (the one it came with from a file, else the one Glossa makes), to tell which is which. */
  annotationId?: string;
  /** When the note kept with the highlight was last set (milliseconds since 1970), if it has one. */
  updatedAt?: number;
  // guide:end
  tags?: string[];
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
  /** Every link, or those of one kind. `prefix` keeps only links whose item id starts with it. */
  list(kind?: ItemKind, options?: { prefix?: string }): Promise<LinkRecord[]>;
  /** Make, change and remove several links in one step (up to 2000 changes): all of them or none. As with `set`, an outside item
   *  matches one Glossa item. */
  batch(changes: { set?: { kind: ItemKind; itemId: string; outsideId: string; fingerprint?: string; extra?: unknown }[]; remove?: { kind: ItemKind; itemId: string }[] }): Promise<void>;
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
  /** The whole body is this handle's bytes (from net.download, folder.readBytes, syncFolder.read or a sync transport chunk), read from Glossa's copy in pieces
   *  and never as a string. Up to 96 MB. Set `Content-Type` in `headers`. Not with `body` or `multipart`; not with GET or HEAD. */
  bodyBytes?: SyncBytes;
  /** A multipart body Glossa writes from text parts and handle parts (for example Google Drive's metadata part, then the file part). Glossa writes the
   *  boundary and the `Content-Type` header (`multipart/related` unless `type` says otherwise). Up to 16 parts and 96 MB of data. Not with `body` or `bodyBytes`. */
  multipart?: { type?: "related" | "form-data" | "mixed"; boundary?: string; parts: Array<{ headers?: Record<string, string>; text?: string; bytes?: SyncBytes }> };
  /** When the service answers 429 (slow down), 503 with a Retry-After, or 403 with a JSON error reason of `rateLimitExceeded` or
   *  `userRateLimitExceeded` (Google's way), with a wait of up to 90 seconds (60 when none is named), Glossa waits and asks again, up to
   *  3 times and 100 seconds in all, and then gives you the last reply as it is. Any other 403 is returned at once. A plugin has no
   *  timers, so this is how it waits. */
  waitOnLimit?: boolean;
  /** Send the request signed in: Glossa adds `Authorization: Bearer ...` from the plugin's sign-in (glossa.auth), refreshing the access token first when it has
   *  run out, and once more after a 401. You never see the token, and an Authorization header you set is dropped. Needs auth:oauth, a signed-in plugin, and an
   *  https address at one of the hosts `oauth.apiHosts` names in plugin.json. If the provider no longer accepts the sign-in, Glossa clears it and the call throws
   *  a plain error (code `auth_expired`: "Sign in to Google again."); not signed in is code `auth_needed`. */
  auth?: boolean;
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
  /** HTTPS to a declared host only. Plain http only to 127.0.0.1 or localhost on a declared port. Send a file with `bodyBytes` or `multipart`. */
  fetch(url: string, options?: FetchOptions): Promise<FetchReply>;
  /** A GET for a file: `bytes` is a handle to it (up to 96 MB, until the call ends), when the status is 200 to 299. */
  download(url: string, options?: { headers?: Record<string, string>; auth?: boolean; waitOnLimit?: boolean }): Promise<{ status: number; ok: boolean; headers: Record<string, string>; bytes: SyncBytes | null }>;
}

interface GlossaBooks {
  /** Add a book as if the person had: same format check and duplicate rule. `file` is a handle (net.download, folder.readBytes), `name` its file name.
   *  The details fill in a book this call added; one the library already had is left as it is (`alreadyThere`). Cannot change or remove a book. */
  add(book: { file: SyncBytes; name: string; title?: string; subtitle?: string; authors?: string[]; publisher?: string; year?: number; isbn?: string;
    series?: string; seriesNo?: string; language?: string }): Promise<{ bookId: string; added: boolean; alreadyThere: boolean }>;
  // guide:skip (sending a book's file: the assistant's guide leaves it out to stay small; see docs/plugins.md)
  /** The original file of a library book, as a handle for `net.fetch` (`bodyBytes`, `multipart`); the plugin cannot read it. Needs books.file.
   *  A personal copy whose licence allows keeping a copy goes only after the person confirms in a dialog Glossa draws (T95): `e.code` is `"needs_confirmation"` when nobody was there to ask
   *  (a sync run, a command) and `"declined"` when the person said no; neither says which book. Throws a plain error for a book whose licence does not let a copy leave the computer, anything that is not a book file in the
   *  library (a Bible module, a note), a file over 96 MB, and when 8 handles are already held (ADR 0025). */
  file(bookId: string): Promise<{ file: SyncBytes; name: string; size: number; format: string }>;
  // guide:end
}

/** Text that has passed the licence check other programs go through: a book whose licence refuses text gives an error, never
 *  the text. Up to 60,000 characters; `notice` says when text was cut short. */
interface GlossaText {
  /** A passage from one of the person's Bibles; `bible` is its id or abbreviation (default: the first whose licence allows keeping a copy). */
  passage(ref: string, opts?: { bible?: string }): Promise<{ ref: string; bible: string; text: string; verses: { ref: string; text: string }[]; attribution?: string; notice?: string }>;
  /** Section `section` (from 1, default 1) of a library book, or with `query` the best matches inside it (not both). */
  book(bookId: string, opts?: { section?: number; query?: string }): Promise<{ bookId: string; title: string; section: number; sections: number; text: string; notice?: string } |
    { bookId: string; hits: { heading: string; text: string }[]; notice?: string }>;
}

interface FolderEntry {
  name: string;
  /** The path inside the folder, with forward slashes. */
  path: string;
  dir: boolean;
  size: number;
}

interface FolderInfo {
  /** False until the person has picked a folder. */
  chosen: boolean;
  /** The folder, as a full path on this computer. */
  path: string;
  /** The folder's own name. */
  name: string;
  /** A short name for this folder: the same folder gives the same id, and another folder another. Compare it with the one you kept to notice
   *  that the person chose a different folder. */
  id: string;
  /** Empty when the folder can be used. Otherwise a sentence for the person: the folder is gone, or Glossa may not write in it. */
  problem: string;
  // guide:skip
  /** The cloud service the folder is inside ("Google Drive", "iCloud Drive", "OneDrive" or "Dropbox"), or empty. */
  cloud: string;
  /** One line for the person about keeping that service's files on this computer, or empty. */
  cloudTip: string;
  // guide:end
}

interface GlossaFolder {
  /** Which folder is chosen, and whether it can be used. It never throws for a folder that is missing or not writable: see `problem`. */
  info(): Promise<FolderInfo>;
  /** The files and folders directly inside a folder ("" is the chosen folder). Links are left out. */
  list(path?: string): Promise<FolderEntry[]>;
  /** A text file (up to 5 MB). */
  read(path: string): Promise<string>;
  /** A file of any kind (up to 96 MB) as a handle, for `books.add`. */
  readBytes(path: string): Promise<SyncBytes>;
  /** Make or replace a text file. Needs folder (not folder:read). Glossa never deletes or renames files here. */
  write(path: string, text: string): Promise<void>;
}

// guide:skip
interface SyncEntry {
  name: string;
  dir: boolean;
  size: number;
}
// guide:end

/** The contents of a sync file. They are encrypted, large, and Glossa keeps them: a plugin holds only this handle, passes it on
 *  (from read() to the answer, from create()'s argument to glossa.syncFolder.create) and cannot look inside it. */
interface SyncBytes {
  handle: string;
  size: number;
}

// guide:skip
interface GlossaSyncFolder {
  /** Which folder is chosen, and whether it can be used. It never throws for a folder that is missing or not writable: see `problem`. */
  info(): Promise<FolderInfo>;
  /** The files and folders directly inside a folder ("" is the chosen folder). Links are left out; a folder that is not there is empty.
   *  Throws code "folder_missing" when the chosen folder is gone. */
  list(dir?: string): Promise<SyncEntry[]>;
  /** A file. Throws code "not_exist" when there is none. */
  read(name: string): Promise<SyncBytes>;
  /** Make a new file through a temporary one, so nobody sees half of it. Throws code "exists" when one is there. */
  create(name: string, data: SyncBytes): Promise<void>;
  /** Rename a file over the one at the new name in one step. Throws code "not_exist" when `from` is missing. */
  replace(from: string, to: string): Promise<void>;
  /** Delete a file. A file that is not there is not an error. */
  remove(name: string): Promise<void>;
  /** Delete a folder and everything in it (never the chosen folder itself). */
  removeAll(dir: string): Promise<void>;
}
// guide:end

// guide:skip
/** The result of signing in, and of asking. Never holds a token. */
interface AuthStatus {
  signedIn: boolean;
  /** The scopes the provider granted. */
  scopes: string[];
  /** When the current access token runs out, in milliseconds since 1970 (0 when signed out). Glossa refreshes it by itself. */
  expiresAt: number;
}

interface GlossaAuth {
  /** Open the person's web browser at the provider's sign-in page and wait (up to 5 minutes) for them to finish. Only while the person is using the plugin
   *  (a button or menu entry). Glossa runs the whole flow (a listener on 127.0.0.1 for this one sign-in, PKCE, the code exchange) and keeps the tokens in the
   *  computer's password store. `scopes` must be among those declared in plugin.json (default: all of them). `offline` asks for a refresh token, so the sign-in
   *  lasts. The client id is the one the person pasted in the plugin's settings (or the one plugin.json ships). Errors are plain, with a code: auth_cancelled
   *  (the person said no, or it was stopped), auth_timeout, auth_failed. */
  signIn(options?: { scopes?: string[]; offline?: boolean }): Promise<AuthStatus>;
  /** Ask the provider to revoke the sign-in (best effort, when plugin.json gives a revokeUrl) and clear it from the password store. */
  signOut(): Promise<{ signedIn: false; revoked: boolean }>;
  /** Whether the plugin is signed in. Never goes to the network. */
  status(): Promise<AuthStatus>;
}
// guide:end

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

// guide:skip
interface GlossaSync {
  /** A short fingerprint of the parts. */
  hash(...parts: string[]): string;
  /** Compare each side with its fingerprint from the last sync. "ask" means both changed. */
  decide(glossaNow: string, glossaThen: string, theirsNow: string, theirsThen: string, same: boolean): "nothing" | "keepOther" | "keepOwn" | "ask";
  /** The two texts cut where they first differ, for a conflict. */
  excerpt(glossa: string, theirs: string): { glossa: string; theirs: string };
}
// guide:end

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

/** Where `ui.open` shows. `bible` is accepted, but the window uses the Bible the person is reading. */
type OpenTarget = { kind: "passage"; ref: string; bible?: string } | { kind: "book"; bookId: string; place?: { file?: string; spine?: number; page?: number; para?: number; offset?: number } } |
  { kind: "note" | "sermon"; id: string } | { kind: "search"; query: string };

// guide:skip
/** Where a book is saved to open. Chapters and pages count from 0. */
interface ReadingPosition {
  bookId: string;
  format: "epub" | "pdf" | "other";
  /** EPUB: the chapter's place in the reading order. */
  spine?: number;
  /** EPUB: the place as an EPUB CFI with the chapter's own part, such as `epubcfi(/6/4[ch2]!/4/10/1:0)`. */
  cfi?: string;
  /** PDF: the page. */
  page?: number;
  /** When Glossa saved it, in milliseconds since 1970 (what `Date.now()` counts). */
  updatedAt: number;
}

/** Where to move to. Give `spine` (and a `cfi`, to find the paragraph) for an EPUB, or `page` for a PDF. A CFI that does not fit the chapter moves to the chapter. */
interface ReadingPlace {
  spine?: number;
  cfi?: string;
  page?: number;
}

/** One stretch of reading: a book open, the window in front, and the person doing something in the last few minutes. */
interface ReadingSession {
  /** Stays the same while the session grows, so you can tell one you have reported from a longer version of it. */
  id: string;
  bookId: string;
  /** Milliseconds since 1970. */
  start: number;
  end: number;
  /** The time that counted. */
  seconds: number;
}

interface GlossaReading {
  /** Where the book is saved to open, or null if it has never been opened. */
  position(bookId: string): Promise<ReadingPosition | null>;
  /** Move the saved position, as turning to that place would (logged like any change). If the book is open, the reader follows only when the person has not moved since you
   *  asked; otherwise the place is kept for the next time the book opens. Resolves to the new position. */
  setPosition(bookId: string, place: ReadingPlace): Promise<ReadingPosition>;
  /** The reading sessions that ended at or after `since` (milliseconds since 1970; default all), oldest first, up to `limit` (default 1000, at most 5000). The last one may still grow. */
  sessions(options?: { since?: number; limit?: number }): Promise<ReadingSession[]>;
}
// guide:end

interface GlossaUi {
  /** Show a short notice. It never blocks. Up to 200 characters, in plain words. */
  notice(text: string): void;
  /** Ask the person with a form drawn by Glossa. Resolves to the answers by field id, or null if closed. Only while the person is using the plugin. */
  dialog(form: DialogSpec): Promise<Record<string, unknown> | null>;
  /** Show a place in Glossa's window. No permission, but like `dialog` only while the person is using the plugin (menu entry, button, form answered); else it throws, and never inside a command. */
  open(target: OpenTarget): Promise<void>;
  /** Say that something ready() depends on has changed (a key was saved, a folder chosen), so Glossa asks ready() again. */
  stateChanged(): void;
}
