# 0017: Connections become plugins, with a plugin and theme store

Status: Accepted (approved by the user, 28 November 2026). Changes how ADR 0014's connections are built; 0014's rules on what each
connection sends, reads and stores stay as they are.

## Context

The user asked on 28 November 2026 for connections to "act more like plugins where they are things you can add or
remove from the program, but are not baked into the code". In the user's words:
- Readwise, Obsidian and Any should ship with Glossa, but people can delete them or add them back.
- There should be a separate repository for Glossa plugins, so others can write them.
- That "store" should also hold themes, for people who want to restyle Glossa.

Today each connection is Go code in `internal/connect/<name>` plus TypeScript in `frontend/src`, wired into menus
by hand. Glossa runs on Windows, macOS and Linux (Wails), with Android and iOS planned through `gomobile`
(ADR 0008). Plugins must work on all of them, keep ADR 0009's privacy promises, and be safe when written by
strangers.

## Decision

### What a plugin is

- **A folder or `.zip`** holding:
  - `plugin.json`: `id`, `name`, `version`, `author`, `licence`, `minGlossa`, `kind` (`connection`, `tool` or
    `theme`), `permissions`, and `main` (for code) or `theme` (for CSS);
  - the code or the stylesheet;
  - an optional icon and `README.md`.
- **Plugin code is JavaScript run inside the Go core** by goja (MIT, pure Go). Each plugin gets its own runtime,
  with no file system, network, processes or DOM. It sees only a `glossa` object.
  - This runs the same way on desktop and on mobile, where the core is built with gomobile.
  - It runs without the window, so a sync when Glossa opens works.
  - Authors can write TypeScript and bundle it.
  - The first task checks goja's support for promises and `async`/`await`, and states the supported JavaScript
    level for authors.
- **Rejected alternatives:**
  - Web Workers in the web view: tied to the interface, and different on each mobile shell.
  - WebAssembly through wazero: safe, but harder for most authors.
  - Separate processes: not possible on phones.
  - Go plugins: Linux and macOS only, and unsafe.

### What a plugin can do: permissions

Each permission is declared in `plugin.json`, shown in plain words when the plugin is installed, and enforced in
Go. Anything not declared is refused.

| Permission | What it allows |
|---|---|
| `items.read`, `items.write` | Read notes, sermons, documents, book highlights and their notes; create and update notes and sermons. Never delete; the bin rules of ADR 0010 stay with Glossa. |
| `links` | A per-plugin table of links (Glossa item ↔ outside id, baseline fingerprints, extra JSON). This replaces `any_links`, `obsidian_links` and the Readwise tables. It is per device or synced, as the plugin declares. |
| `net:<host>` | HTTPS requests to the named hosts only, with Glossa's rate limiting and `User-Agent: Glossa`. `net:loopback:<port>` covers local apps such as Any. No other host, ever. |
| `folder` | One folder the person picks. Every path goes through Obsidian's existing checks: no `..`, no absolute paths, no links or junctions. Glossa never deletes or renames files there. |
| `secret` | One credential-store slot for the plugin. It never appears in logs or settings. |
| `settings` | The plugin's own settings, per device or per library. |
| `sync` | Joins "Sync now" and the sync when Glossa opens, using the shared change rule (`syncutil`) and the shared conflict list. |

**The interface is declared, not drawn.** A plugin cannot add HTML or scripts to the window. It declares:
- menu entries for notes, sermons, highlights, books and My work, with a condition such as "shown only when
  ready";
- a settings card built from fields, buttons and status lines;
- dialogs built from a small form schema: select, text, checkbox, date, and a field-mapping list (enough for
  T46's supertag and property mapping);
- notices.

Glossa draws them with its own controls. Plugins can't inject HTML, they follow the theme, they work with touch on
phones, and their words go through the same plain-words review.

### Themes

- A theme is a plugin of kind `theme`. Its stylesheet may set only Glossa's design tokens (the CSS custom
  properties in `frontend/src/style.css`, listed in a new `docs/themes.md`), plus fonts bundled in the theme.
  Glossa removes everything else on load.
- Remote `url()`, `@import` and scripts are refused, so a theme sends nothing anywhere.
- Light, dark and high-contrast versions can live in one theme.
- Settings → Appearance lists the installed themes.

### Shipped plugins, removing and adding back

- Readwise, Obsidian and Any ship inside the app as built-in plugins, and so does folder sync (as the built-in sync plugin, T52).
  They are installed on first start, and each stays off until turned on, as today.
- **Remove** deletes the plugin's code, settings and secret. The person chooses whether to keep its links
  (kept by default, so adding it back finds the same pages). Notes it made stay as ordinary notes.
- **Add back** is under Settings → Plugins → "Included with Glossa", with no download.
- **Zotero becomes a plugin too (the user, 28 November 2026)** (T55). The citation engine and styles stay in the core;
  the plugin supplies sources to it through a `cite` permission, so other reference managers could do the same.

### The store

- A public repository, `Perlsowisdom/glossa-plugins`. It holds an `index.json` listing each plugin and theme:
  - id, name, kind, version, author and licence;
  - the permissions;
  - the download URL of a release asset and its SHA-256;
  - the minimum Glossa version.
- **Submissions** come by pull request. A free GitHub Actions check validates `plugin.json`, the licence, the hash
  and the permissions. The maintainer reviews and merges, and nothing is listed without that review.
- **In Glossa,** Settings → Plugins → "Browse plugins and themes" fetches `index.json` only when opened. That makes
  it a named network feature under ADR 0009, off until used, and it sends nothing about the person.
  - Installing downloads the zip, checks its SHA-256 against the index, shows the permissions, and asks once.
  - Updates are checked against the same index when the store is opened. A new version that asks for more
    permissions asks again.
- **Install from file** (for authors) shows "Not reviewed" and the same permission list.
- **Licences.** The built-in plugins and Glossa's own code stay permissive (ADR 0003). The store lists only
  plugins under an OSI-approved licence, and permissive is preferred; this is an open decision for the user.
- **No signing key in v1.** Each download is pinned by the SHA-256 in the reviewed index, which is fetched over
  HTTPS from GitHub. The app's update key is never used for plugins. Signing the index is a later step.

### Device sync is a plugin too (the user, 28 November 2026)

The user asked for sync to be a plugin, "so if other folks want to develop a separate sync system they can".

- A plugin of kind `sync` is a **transport**. It provides the five operations `internal/sync` already uses: `List`,
  `Read`, `Create`, `Remove` and `RemoveAll`, over whatever it reaches with its permissions: a `folder`, or `net:`
  hosts.
- **Glossa's core keeps everything that protects the library:**
  - the change records (ADR 0004);
  - the encryption and password (ADR 0013);
  - the merge rules (ADR 0005);
  - the bin rules (ADR 0010).
  A sync plugin only ever sees encrypted files and their names. It cannot read notes, and it needs no `items`
  permission.
- **Folder sync** becomes the built-in sync plugin. It can be removed and added back like the others. Another
  author could write, for example, a WebDAV or any-sync transport.
- **One sync plugin is active at a time.** Switching transports keeps the library's sync password and history.

### The assistant can write plugins and themes (the user, 28 November 2026)

- The in-app assistant (ADR 0011) gets built-in authoring context. It is loaded when the person asks for a plugin
  or theme, so ordinary chats aren't made longer. It includes:
  - `docs/plugins.md` and `docs/themes.md`;
  - the `glossa` API's type definitions (`glossa.d.ts`);
  - the list of permissions;
  - the design tokens;
  - the built-in plugins' source as examples.
- It gets one tool that checks a draft: `plugin.json`, the permissions, a trial load in a runtime with no
  permissions, and a theme's stylesheet against the allowed tokens. The tool doesn't install anything.
- As with everything the assistant writes (ADR 0011), the result is a **draft**. The person presses "Install
  draft". That goes through "Install from file" with "Not reviewed" and the permission list, and the person
  approves it. The assistant never installs, enables or grants permissions itself.

### Order of work

1. **T48: plugin host.**
   - goja runtime, `plugin.json`, the permissions and the `glossa` API;
   - the declared interface: menus with "shown only when ready" (this delivers T46 part 1), cards, forms and
     notices;
   - the shared sync runner and conflict list;
   - Settings → Plugins (installed, included, install from file);
   - theme loading and `docs/themes.md`;
   - an author guide, `docs/plugins.md`, and `glossa.d.ts`.
2. **T49: Any as the first plugin**, which the user chose, with T46 included:
   - the supertag and property mapping;
   - two-way sync, Sync now, and the sync when Glossa opens.
   The Go code is removed once the plugin passes the same tests, with `any_links` moved into the plugin's links
   table.
3. **T50: Readwise as a plugin.**
4. **T51: Obsidian as a plugin.**
5. **T52: device sync as a plugin.** This adds the `sync` kind and turns folder sync into the built-in sync plugin.
6. **T53: the assistant writes plugins and themes.** This adds the authoring context, the check tool and
   "Install draft".
7. **T54: the store.** The `glossa-plugins` repository with its index, its check workflow and a sample theme, plus
   the store screen in Glossa. Creating the repository needs the user's go-ahead.

8. **T55: Zotero as a plugin** (asked for by the user on 28 November): the connection moves out, and citations
   stay in the core behind the `cite` permission.
9. **T56: Calibre as a plugin** (asked for by the user on 28 November): books, and highlights in both
   directions where Calibre allows. It is reached through Calibre's own content server (`net:loopback`) or a
   library folder; the details go in its brief.

T46 is folded into T48 (part 1) and T49 (parts 2 and 3). Building it in Go first would mean writing it twice.

## Consequences

- Connections are rewritten in JavaScript against a stable API. That is a large one-time cost, but afterwards
  anyone can add one without changing Glossa.
- The `glossa` API becomes a promise to authors: it is versioned (`apiVersion` in `plugin.json`), and breaking
  changes need a new version.
- A safe API limits what plugins can do: no custom drawing, no arbitrary file access, no hosts that aren't
  declared. This is deliberate.
- Some of Glossa's code is now JavaScript in the core. Tests run plugins against fakes as before, with no real
  network.
- The store needs a maintainer to review pull requests.

## Addendum, 28 November 2026: what T48 decided (Accepted by the user, 29 November 2026)

Status: Accepted (approved by the user, 29 November 2026). It records what the plugin host (T48) does, and where that
differs from the text above.

- **JavaScript level.** goja (`github.com/dop251/goja`, MIT) runs ES2020 and most of ES2022: `async`/`await`,
  `Promise` (all, allSettled), classes with private fields, optional chaining, spread, `replaceAll` and `at`. It has
  no modules, timers, `fetch`, `URL`, `TextEncoder`, `structuredClone`, `Intl` or DOM. Authors bundle TypeScript to
  ES2020 in one file. The glossa object's calls that wait return promises that settle on the plugin's own goroutine;
  goja runs promise jobs when a call returns, so the host drains them after each settle.
- **Dependencies.** goja and what it brings: `github.com/dlclark/regexp2/v2` (MIT), `github.com/go-sourcemap/sourcemap`
  (BSD-2-Clause), `github.com/google/pprof` (Apache-2.0, only as a build dependency of goja) and a newer
  `golang.org/x/text` (BSD-3-Clause). All are permissive. Glossa keeps no central list of dependency licences yet, so this
  paragraph is where they are recorded.
- **Limits.** 5 seconds of JavaScript without waiting (goja `Interrupt`), 2 minutes for a call that shows nothing and
  does not finish, 10 minutes for a question to the person, 16 calls waiting at once, 1 MB of code, 8 MB and 30 seconds
  for a reply, 5 requests a second. Past a limit the plugin is stopped ("Stopped: took too long") until turned off and
  on. The stack of an error goes to the log, with the plugin's key blanked out.
- **Declared interface.** Menus, the settings card and the permission list are in `plugin.json`; code answers with
  `ready()`, `menu()`, `button()`, `status()`, `sync()` and `resolve()`. Dialogs and notices are asked from code
  (`glossa.ui`), only while the person is using the plugin. A hidden settings field holds a value for the plugin.
  `glossa.ui.stateChanged()` says that `ready()` should be asked again.
- **Items.** The plugin API reaches a fixed list of commands (note and document create, update, get, list;
  highlight list). Highlights go through one converter function so ADR 0018's shape can replace it.
- **Links.** One table, `plugin_links` (migration 0020), keyed by scope (`device` or `library`), plugin, kind and item.
  Device rows are per device like `any_links`; library rows sync. Plugin settings are `plugin.settings.<id>` (per
  library) and `plugin.device.<id>` (per device).
- **Folder paths.** Obsidian's path checks moved to `internal/safefolder`, which Obsidian and the `folder` permission
  both use.
- **CSS parser.** Written for this task (about 300 lines in `internal/plugin/themes.go`), not a library: it fails
  closed and keeps only the token names listed in `docs/themes.md`. The high-contrast selector is
  `:root[data-contrast="more"]` and `@media (prefers-contrast: more)`; Glossa has no high-contrast mode yet, so
  they take effect only once it does. Fonts bundled in a theme are inlined as `data:` URLs when the theme is served.
- **Differs from the ADR text.**
  - A theme is installed turned on (it runs no code), so it appears at once in Settings → Appearance.
  - The `sync` kind and the built-in plugins are not here: the embedded folder for built-ins exists and is empty.
  - Zotero's entries in the editor only change their wording (the search hint) when Zotero is not usable.
  - The sync when Glossa opens is started by the interface at boot (`connect.sync.start`, once per session), which
    keeps the notice from being missed; the app itself runs nothing at start.

## Addendum, 29 November 2026: what T49 decided (Accepted by the user, 29 November 2026)

Status: Accepted (approved by the user, 29 November 2026). It records what the first plugin (Any, T49) needed from the host, and what it changed.

### What the host gained (step 1)

Each addition is general, not Any's alone, and is in `docs/plugins.md` and `docs/glossa.d.ts`.

- **A program on this computer found at usual addresses, or typed.** Any is found by trying a short list of
  addresses, or at an address the person types. The plugin declares each usual port as `net:loopback:<port>`, and a
  new permission, `net:loopback:ask`, lets the person type one more address in the plugin's card. The card draws it
  as a new field type, `loopback`. Glossa refuses anything not on this computer (only `127.0.0.1` and `localhost`;
  every other loopback address is read as `127.0.0.1`), requires a port, saves `host:port` as a setting the plugin
  can read but not change, and allows that one port for as long as the address stays. Typing another address moves
  the allowance, clearing it closes the port, an update of the plugin keeps it, and Remove forgets it. Never any
  port without the person's say, and never a non-loopback address.
- **Buttons with a condition.** A card button can say `"when": "ready"` or `"notReady"`, so a card shows "Pair with
  Any" only before pairing and "Unpair" only after.
- **A menu entry that syncs.** `"action": "sync"` (My work only, for a plugin with `sync`) runs the same sync as the
  card's button and shows its summary, so "Sync with Any now" can sit beside "Import from Any…" and show only when
  Any is usable.
- **Per-row choices in a field mapping.** A mapping row can carry its own `options`, so each outside property is
  offered only the Glossa fields that fit its kind, and `emptyLabel` words "match it to nothing" ("Leave empty").
- **More in a sync result.** `skipped` (a sentence; the sync could not run and that is not a failure, so no
  summary is shown and the card keeps the sentence), `changed` (the Glossa items it changed, so an open page can
  reload) and, on a conflict, `removed` (the outside item is gone: the list offers "Send again" and "Unlink" and
  nothing is deleted). The runner keeps "Last synced" per device.
- **`sends`.** A manifest can carry one plain sentence saying exactly what the plugin sends and where. Settings →
  Privacy shows it.

### Pairing

The brief spoke of a code shown in Any and typed in Glossa. The Go connection did not do that any more (T45
replaced it with a per-device approval in Glossa, checked in Go, plus a check of the account that is open in Any),
and neither does the plugin: it keeps the same approval and account check. The key slot (`secret`) is kept for a
credential Any may one day issue, and carries over any key the old connection held.

### Supertags and properties (step 3, T46 part 2)

Built in the plugin, on the host's dialog and its field-mapping list. `docs/sources/any-api.md` has the kinds and value
shapes read from the description.

- **The form is a few forms in a row, not one.** A form's fields cannot change when another field does, and the properties
  depend on the supertag chosen. So "Send to Any" asks, in turn: the space (only when no space was chosen in the card and
  there is more than one), the supertag ("Plain page" first; the space's own types; system and built-in types left out),
  and, for that supertag, one list of its properties, each with only the Glossa fields that fit its kind, or "Leave empty".
  A supertag with nothing Glossa can fill skips the last form.
- **Fitting kinds only.** Text to text; dates to a date; tags to a multi-choice or tag list, by option name, only with options
  that already exist; a number (the word count) to a number; a sermon's kind to a single choice. Booleans, objects and links
  to other pages are never offered. The plugin never creates a type, a property or an option, and a test fails on any request
  that would.
- **Remembered.** The choice is kept per space and supertag (a hidden, per-device setting), and the last one used is the
  default of the space. The next send needs no form; "Change supertag and properties…" asks again, and for a linked page it
  settles the text first, then sets the type and the properties.
- **Updates and the title.** Each update re-sends the mapped properties. A rename is sent as `set/any` with `{patch: {name}}`
  (a value on the page, not a definition); the description suggests it works but does not confirm it, so a refusal is shown
  plainly and does not stop the text from being sent. This removes the T45 "renames aren't sent" limit.
- **Coming back.** When only Any changed, the properties that can come back are read into Glossa: a note's tags, and a
  sermon's passages, preached date, theme and kind. A note's passage is set when the note is made and a sermon's tags are
  not kept, so those stay as they are. What does not parse is left alone and said so.
- **Left out.** "Link back to Glossa": Glossa has no link to an item that Any could open. A sermon's place and series: Glossa's
  documents have no such fields (they have a preached date and a theme).

### Two-way sync (step 4, T46 part 3)

Built in the plugin's `sync()` and `resolve()`, on the shared runner from T48.

- **Every link takes part, one at a time, oldest first.** For each link the plugin compares Glossa's side and the page with
  what each looked like at the last sync (`glossa.sync.decide`): only Glossa changed, the page is updated; only Any changed,
  the note or sermon is updated (and the properties that can come back); both changed, nothing is changed and the item goes
  to the list; neither, nothing. A page whose change time has not moved is not read. A sync that has run 100 seconds stops
  and leaves the rest for the next (a plugin call may not run on past two minutes).
- **Deletes are never synced.** A page that is gone from Any or in its bin is listed as "Page removed in Any" with "Send
  again" or "Unlink". A note or sermon in Glossa's bin or deleted is skipped and its page is never touched.
- **The button and the switch.** "Sync with Any now" is in the plugin's card (with "Last synced", kept per device) and in
  My work next to "Import from Any…", shown only while Any is usable. The sync when Glossa opens has the per-device switch
  from T48, on by default, and skips quietly when Any is not open, with the sentence kept on the card.
- **Pages that are open.** Before a sync the interface saves what the person has typed in open notes and sermons, so a sync
  works from what they see and an unsaved edit counts as a change in Glossa. After it, the open pages the sync changed reload.
  The summary has a "Review" button that opens the list in a dialog, with the same list in Settings → Plugins.
- **Differs from T46.** The "Page removed" choices and the "needs you" list are the host's, shared with the other plugins to
  come. The menu says "Send to Any" for a linked item too ("Update in Any" would need a menu label that follows the item); the
  notice after says "Updated in Any".

### Moving people over, and removing the Go connection (step 5)

- **First start after the update.** The plugin host installs what ships with Glossa the first time a library is used in a
  session (any plugin command, and the runner's sync at start), once per device. A plugin the person removes stays removed
  (a small file, `builtin-seen.json`, remembers what was offered) until they add it back under "Included with Glossa".
  Everything installs turned off.
- **One migration for Any.** It runs once per library (a per-device marker, so it is safe to run twice) when the Any plugin
  is installed. It carries over:
  - the address: one the person typed, or one Glossa found on a port the plugin does not declare, becomes the typed address
    (and its port is allowed); a usual one becomes the remembered address;
  - the chosen space and the pairing (with its account), so a paired Glossa stays paired;
  - the key, from its old credential-store name (`connect.any.key`) to the plugin's slot, with the old one removed (and a key in
    the old pairing record, if there was one);
  - every `any_links` row into `plugin_links` (device scope), with the same two baselines. The plugin hashes a note and a
    page exactly as the Go connection did when nothing is mapped, so the first sync sees no false change;
  - the plugin turned on, when the connection was on.
- **Never loses a link.** A link the plugin already has is never overwritten, a setting it already has is kept, the marker is
  written last (so a run that stopped half way is run again), and `any_links` is left in place, unused, for one release. Its
  removal is in `docs/tasks/followups.md`.
- **Removed and added back.** Settings → Connections no longer lists Any; it is in Settings → Plugins. Remove keeps the links by
  default, and adding the plugin back finds the same pages (the migration does not run again).
- **The Go connection is gone** (`internal/connect/any` and its frontend files), once the ported tests passed against the
  plugin. The fake Any stays, as `e2e/fake-any.mjs` for the interface checks and as a Go test helper for the plugin's tests.
- **Differs from the Go connection.** Turning the switch off unpairs, as before, through a `disabled()` handler the host now
  calls. The menu says "Send to Any" for a linked item too. The page picker is two forms (search words, then the page) in place
  of one list with a search box and "Show more". Import lists plain pages only.

## Addendum, 2 December 2026: what T50a decided (Accepted)

Status: Accepted (accepted by the user on 13 December 2026). It records what the second plugin (Readwise, T50a) needed from the host, and how people move over. The Go
connection and its card stay until T50b.

### What the host gained (step 1)

Each addition is general, and is in `docs/plugins.md` and `docs/glossa.d.ts`.

- **The library's books, and a note on a book.** `glossa.items.books({ limit, offset, query })` lists the library's books with
  only their title, subtitle and authors, so a plugin can match an outside item to one (it reads the catalogue, never a book's
  contents; it needs `items.read` or `items.write`, whose install-screen sentence now says so). `glossa.items.create("note",
  { bookId })` makes a note on that book as a whole (the first section, where the book's notes panel lists it).
- **Links in batches and by prefix.** `glossa.links.batch({ set, remove })` writes up to 2000 link changes in one step, all or
  none, and `glossa.links.list(kind, { prefix })` reads only the links whose item id starts with the prefix. A plugin that keeps
  many small records as links (Readwise keeps each highlight) needs both: a source's changes land together, and one source's
  highlights are read without reading every highlight. Links of the library scope were already synced; nothing was needed there.
- **Waiting out "slow down".** `net.fetch(url, { waitOnLimit: true })`: on a 429 with a `Retry-After` of up to 90 seconds, Glossa
  waits and asks again (3 times and 100 seconds in all), then hands over the last reply. A plugin has no timers.
- **A host a test can point at a fake.** `GLOSSA_PLUGIN_HOSTS=readwise.io=127.0.0.1:<port>` sends a host the plugin declared to a
  program on this computer. Only an address on this computer is accepted (the same check as a typed address), the plugin must
  have declared the host, and nothing else is changed; it replaces `GLOSSA_READWISE_URL`, with the same guarantee that a token can
  never be sent anywhere but this computer by it.
- **Words for a connection that only brings things in.** A manifest `sync` block sets the card's button ("Import from Readwise
  now") and the switch ("Import from Readwise when Glossa opens"), and `onOpen: false` starts that switch off (the runner's
  `SyncSource.OnOpenOff`). A card button can say `"action": "syncAll"`: it runs the sync with the new reason `"all"` ("look at
  everything again") and shows the same summary. A conflict can carry `choices`, the words of its three choices.

### The plugin (step 2)

- `plugins/readwise` (TypeScript, built into `internal/plugin/builtin/readwise`), asking for `net:readwise.io`, `secret`,
  `settings`, `links` (library), `items.read`, `items.write` and `sync`. It makes only two requests, both GET: the token check and
  the export.
- It does what the Go connection did, with the same words: the token check; the preview and the import (one note per source,
  on the library book when the title and authors agree, the matching ported as it was, ambiguous cases left alone); incremental
  imports by `updatedAfter`; "Import everything again", which also takes out highlights deleted in Readwise; a note edited in
  Glossa is never overwritten (it goes to the shared list with *Use Readwise's text*, *Keep mine* (and stop updating) and *Keep
  both*); a note the person deleted is not made again; "Last imported" and the status without the network.
- **How it is kept.** A source is a link of kind `note` (the item is the note; the extra holds the state, the book, the details to
  rebuild the note and whether a conflict is waiting; the fingerprint is the hash of the note as Glossa wrote it). A highlight is a
  link of kind `highlight` whose item id is `<source id>/<highlight id>` (Glossa has no highlight item for it). Both are of the
  library scope, so a second device finds the same notes. The time of the last import and what is left of an import that ran long
  are per-device settings.
- **Differs from the Go connection.**
  - It joins the shared runner: "Import from Readwise now" has the runner's one summary ("Synced 4 with Readwise: 4 updated here"),
    "Last synced" and the list that needs you. The sync when Glossa opens starts **off**, as importing always was a thing the
    person did.
  - The card's Preview writes its sentences as lines on the card; an import does too.
  - A note waiting for a decision is listed when an import finds it (and again by the next import, until settled), not when the card
    opens: the runner's list is what the latest sync found.
  - An import that runs past about a minute and a half stops, remembers where, and the next one carries on (a plugin call may not
    run past two minutes); the last-import time moves only when an import reaches the end.
  - A reply from Readwise bigger than 8 MB (the host's limit on a reply) fails with a plain sentence; the Go connection read up to 64 MB.

### Moving people over (step 3)

One migration per device, run by the same first-start step that installs the built-in plugins (it never blocks start, and it runs
again next time if it failed). When the Readwise plugin is installed it carries over the token (from `connect.readwise.key` to the
plugin's slot, the old one removed), the last import time, and every `readwise_sources` and `readwise_highlights` row into links
(state, note hash, highlight text and the book kept, so the first import sees no false change and a note kept or deleted stays
so). It turns the plugin on and the old connection off when the connection was on, so two importers never make two notes. It
never overwrites or displaces a link the plugin already has, and the marker is written last, so it is safe to run twice and on two
devices. `readwise_sources` and `readwise_highlights` stay, unused, for one release. Settings → Connections no longer lists a
connection once a plugin with its id is installed.

## Addendum, 2 December 2026: what T51a decided (Accepted)

Status: Accepted (accepted by the user on 13 December 2026). It records what the third plugin (Obsidian, T51a) needed from the host, and how people move over. The Go
connection and its card stay until T51b.

### What the host gained (step 1)

I compared the Go connection with the `folder` permission as it was. The vault is one folder and the subfolder is a path inside it,
reading and writing text files and making folders already work, the Go connection never renamed or deleted a file, and listing a
folder to import from is `folder.list`, walked folder by folder. Five things were missing; each is general, and is in
`docs/plugins.md` and `docs/glossa.d.ts`. The folder limits are unchanged: nothing outside the chosen folder, no delete, no rename.

- **`glossa.folder.info()`.** Says whether a folder is chosen, its path and name, and `problem`, a sentence when it is gone or
  Glossa may not write in it (the Go card's "Ready" check). To know that, the host makes one empty file in the folder and removes
  it at once; the plugin itself still cannot delete. It also returns an `id` that is the same for the same folder and different for
  another. The Go connection forgot its links when the vault changed; the plugin cannot read the folder setting, so it keeps the
  `id` and compares.
- **A note's passage through `items.update`.** A note's `passage` moves the note (`note.move`, which is allowed only here) and `""`
  frees it. A sermon takes `passages`, all of them in order, on create and update. The Go connection did both.
- **`glossa.items.passages(texts)`.** Gives each text as Glossa writes the passage it names (`"Jn 3:16"` is `"John 3:16"`), or
  `""` for one Glossa cannot read. The fingerprint of a note includes its passages as Glossa writes them, so a file that says
  `Jn 3:16` is the same note as one that says `John 3:16`. It reads nothing and changes nothing.
- **`offset` in `items.list`.** The commands have none, so the host asks for everything up to the end of the page and cuts the
  front off (offset and limit together stay under 50,000). "Export all notes" goes through every note, not the newest 500.
- **What did not need adding.** Renaming a file (the Go connection never did: a file renamed in Obsidian is found again by its
  `glossa_id`, and Glossa leaves the name it chose), reading file times (never used), and the vault plus a subfolder (the plugin's
  own setting, checked to stay inside the vault).

### The plugin (step 2)

- `plugins/obsidian` (TypeScript, built into `internal/plugin/builtin/obsidian`), asking for `folder`, `settings`, `links` (device:
  a vault path belongs to one computer), `items.read`, `items.write` and `sync`. Its `sends` sentence says nothing leaves this
  computer, and it has no network permission.
- It does what the Go connection did, with the same words: the vault and the folder in it (default "Glossa", a dot for the vault);
  notes and sermons as Markdown with the same front matter and file names; import from the folder, another folder or the whole
  vault (wikilinks to words, embeds left as text, front matter used when present); "Send to Obsidian" / "Update in Obsidian" in a
  note's and sermon's menu; both sides compared with what each was at the last sync; the conflict list with *Use Obsidian's text*,
  *Keep Glossa's text* and *Keep both*; the card's status without the network.
- **How it is kept.** A note or sermon with a file is a link of kind `note` or `sermon` (device scope): the outside id is the file's
  path in the vault, the fingerprint is what Glossa's side said at the last sync, and the extra holds what the file said. The folder
  in the vault, the id of the vault the links belong to, and the last export and import are per-device settings.
- **Differs from the Go connection.**
  - It joins the shared runner. "Sync with Obsidian now" brings in new and changed files from the folder, then goes through every
    note that has a file; the sync when Glossa opens starts **off**, as nothing in Obsidian ran by itself before. "Export all notes
    and sermons" is the runner's "look at everything again": it also sends sermons, and brings in changes it finds.
  - "Choose what to export…" is a form (notes, sermons or both, and words in the title) in place of a list with check boxes: a form
    has at most 12 fields.
  - A note that changed on both sides is listed by a sync, not by opening the card; Send to Obsidian asks at once, as before.
  - A link (shortcut or junction) in the vault is left out without a line saying so; the host never shows links.
  - A file whose note was deleted is left alone only while the plugin still has its link; the host cannot tell a note in the bin from
    one that never existed. A file from another library with the same id is made into a note, as before.
  - A folder with more than 5000 entries shows its first 5000 to a plugin.

### Moving people over (step 3)

One more migration in the same first-start step. When the Obsidian plugin is installed it carries over the vault and the folder in
it, the last export and import, and every `obsidian_links` row into device links (path, the hash of Glossa's side, and the hash of
the file), plus the id of the vault so the plugin does not forget them. It turns the plugin on and the old connection off when the
connection was on. It never overwrites or displaces a link the plugin already has, the marker is written last, so it is safe to run
twice, and `obsidian_links` stays, unused, for one release. Settings → Connections already hides a connection once a plugin with its
id is installed.

## Addendum, 2 December 2026: what T52a decided (Accepted)

T52a is the first half of step 5 of the order of work: the `sync` kind, folder sync as the built-in sync plugin, and moving people over. T52b removes what the core no longer needs and updates Settings → Sync and the docs.

### What the host gained (step 1)

- **The `sync` kind.** A plugin with `"kind": "sync"` is a transport. It answers six handlers, the calls of `Transport` in `internal/sync/transport`: `list`, `read`, `create`, `replace` (rename over an existing file, which the engine's join marker needs; the text above said five), `remove` and `removeAll`, with the same meanings and errors (`ErrNotExist`, `ErrExists`, `ErrFolderMissing`; `ErrDiskFull` too). An error it throws can carry a `code` (`not_exist`, `exists`, `folder_missing`, `disk_full`), which the host maps to those errors; any other failure is shown as a problem in the plugin. A Go adapter, `plugin.SyncTransport`, turns a running sync plugin into a `sync.Transport`. It serialises calls, checks every name before the plugin sees it (the folder transport's rules: no `..`, no backslash, never the sync root for `RemoveAll`) and every answer before the engine does (names in a listing are plain names).
- **`Transport` and its errors moved to `internal/sync/transport`.** The plugin host implements the interface without importing the engine, and the engine's tests can import the plugin host. `internal/sync` re-exports the same types and values.
- **What a sync plugin never gets.** It cannot ask for `items.read`, `items.write`, `links`, `sync`, `cite` or the plain `folder` permission (the manifest check says so in words), and the runtime drops them anyway and gives the plugin no items or links, whatever its files say. It sees names below the sync root and encrypted bytes. The encryption, the password, the change records, the merge rules and the bin rules stay in `internal/sync`; the password is never given to a plugin, and the sync engine still refuses any file whose contents do not check out, so a plugin that lies cannot put text into the library.
- **A narrow permission, `folder:sync`.** Only a sync plugin may ask for it. It gives `glossa.syncFolder`: make a file that is not there (through a temporary file renamed into place, so a reader never sees half of it), replace one by renaming over it, read, list, delete a file and delete a folder with what is in it, all in the folder the person picked, through `safefolder` (no `..`, no drive or stream names, no folder on the way that is a link, no link ever followed, a link met while deleting is removed and not followed, never the chosen folder itself). `safefolder.Write`, which the plain `folder` permission uses, is unchanged, so that permission still cannot delete or rename. The install screen says: "Keep Glossa's encrypted sync files in one folder you choose: make, replace and delete them there. It sees only their names and scrambled contents, and nothing outside that folder."
- **One sync plugin is active at a time.** The device keeps the id of the one in use in `sync_state` ("transport"); empty means the folder is used directly. Switching changes only that: the sync password, the keys, the device id and the history are the library's and are kept. Where the plugin looks is the plugin's own folder setting on this device, which the sync commands read each time, so choosing another folder in the plugin's settings makes the next sync open that folder, where the password is checked against its key file before anything is written. (Settings → Sync and a way to pick another sync plugin are T52b's.)

### Large files (step 1)

Sync carries books and modules as chunks of 4 MB (at most 64 MB). They do not pass through JavaScript strings. A file that is read is held by the host and the plugin is given a handle (`{handle, size}`); a file to make is given the same way. The plugin passes handles on, in its answer to `read` and as the argument of `glossa.syncFolder.create`, and cannot look inside them: the contents are encrypted and are all a transport needs not to see. The host holds at most 8 handles and 256 MB for a plugin, and lets go of them when the call ends. Measured for 50 MB, created and read back, with the folder-sync plugin: about 50 MB of heap above the start in 0.24 s as a handle, against 531 MB in 1.4 s as one base64 string through JavaScript (`TestFiftyMegabytesAsAHandleOrAsAString`). A whole 50 MB book synced between two devices peaks at 25 MB (upload) and 17 MB (download) above the start on both transports.

The cost of this design: a sync plugin that must put bytes on the network cannot, yet, because `glossa.net.fetch` carries text bodies of up to 5 MB and there is no way to turn a handle into pieces. A network transport (WebDAV, any-sync) needs that, and is a later step.

### The plugin (step 2)

`plugins/foldersync` is built into `internal/plugin/builtin/foldersync` like the others, with the same bundle check. It asks only for `folder:sync` (not `settings`: its one field is a folder field, which `folder:sync` covers). Its settings card has one field, the folder. Its `sends` sentence says nothing leaves this computer through Glossa. It puts the files under `Glossa Sync` inside that folder, and each handler is one call to `glossa.syncFolder` with the name below `Glossa Sync`. The errors are the same as the folder transport's: a folder that is gone (a USB drive unplugged, a cloud folder not yet synced) or not chosen is `ErrFolderMissing`.

**Proof.** Every test in `internal/sync` runs twice, on `FolderTransport` and on the plugin (the test transport is a parameter, chosen in `TestMain`; `GLOSSA_SYNC_TRANSPORT=folder` or `plugin` runs one). Every one passes on both. A test with one library on each transport over the same folder syncs both ways, compacts and carries on. The plugin makes the suite about three times slower (88 s against 26 s). One e2e check runs two copies of the app on one test folder through the plugin.

### Moving people over (step 3)

- On the first start after the update the plugin is installed (turned off). If folder sync was set up, the same step points the plugin at the same folder, turns it on and records it as the transport: same folder, password, device id and history, nothing uploaded again. It runs before the first sync command and from `plugin.list`, and is safe to run twice and on every device. A folder that is not there at that moment is kept as it is and sync shows its usual "folder missing" state; nothing is reset. A device whose plugin the person removed before that step is left syncing through the folder directly, and is moved if the plugin is added back. If it is removed afterwards, the next sync says the plugin is not installed and that it can be added back in Settings → Plugins; its folder setting went with it, so the folder is chosen again there (T52b should make this one step).
- `sync.setup` now sets the plugin up and turns it on (so setting sync up for the first time works as before), and puts everything back if setup fails. `sync.stop` forgets the transport as well as the folder.

### Differences from today

- Syncing goes through a plugin the person can turn off in Settings → Plugins. With it off, a sync says so in words and keeps every setting; turning it on again carries on.
- A sync plugin that stops responding is stopped by the host; a call may take up to 10 minutes, against 2 for other plugins, because a 64 MB piece may be going to a slow drive.
- `sync.preview` of a folder not yet set up reads that folder directly, read-only; every write goes through the plugin.
- `FolderTransport` stays in `internal/sync`, used when this device has no folder-sync plugin and by the tests.

### What T52b must know

- Remove `FolderTransport` and the direct paths in `internal/sync/commands.go` (`NewFolder` in `engine`, `transport` and `setup`, and `sync.preview` of a new folder) once nothing needs them; the tests' `folderTransport` and the first pass of `TestMain` go with them (the `testTransport` parameter stays).
- Settings → Sync still asks for a folder, because `sync.setup` still does. The plugin's folder is the one that counts: `sync.status` reports it. Offering a choice of sync plugins, and the plugin's own card, belongs in Settings → Sync.
- Settings → Privacy lists only `connection` plugins; a sync plugin that uses the network will need to be listed there when one exists. The kind badge for `sync` is "Sync".
- `docs/plugins.md` and `docs/glossa.d.ts` document the kind, the permission and `glossa.syncFolder` (done here); `docs/glossa.d.ts` is checked against the glossa object by a test.

## Addendum, 3 December 2026: what T53a decided (Accepted)

T53a is the first half of step 6 of the order of work: the assistant writes plugins and themes as drafts. T53b writes the docs and the help text.

### How the authoring context is loaded

- **A tool the model calls, `plugin_authoring_guide` (kind `plugin` or `theme`).** Not a switch in the chat and not a keyword match on the question. Why: it needs no change to what an ordinary chat sends (the system prompt gains one sentence, about 200 characters, saying to call the tool when asked for a plugin or theme); it works the same for every provider, because the tool list is the one list that the API-key and local-model providers send and that the Claude Code and Codex tools get through `glossa mcp-assistant`; and the model decides from the person's own words, in any language, where a keyword list would miss. The cost is one extra round trip, and the two new tool definitions (about 1.1 KB) go with every chat request.
- **What it returns, embedded in the binary.** `docs/plugins.md` without the parts that do not help (the plugins that ship with Glossa, sync plugins, testing by hand, the privacy promise), `docs/glossa.d.ts`, the permission list built from the host's own constants and the install screen's words (`plugin.DescribePerm`), a small example plugin; for a theme, `docs/themes.md`, the token list from `plugin.ThemeTokens` and a small example theme. The examples live in `internal/assistant/authoring/` and a test runs them through the install check, so they cannot go stale. `docs/embed.go` embeds the three guides; nothing reads the repository at run time.
- **Size.** Measured: 39 KB for a plugin (about 10,000 tokens), 8 KB for a theme. A test keeps each under 48 KB and says to trim the examples first. The guide is a tool result, so it is shown to the person as a line that opens to exactly what was sent, like every tool result (ADR 0011).

### The check tool, `check_plugin_draft`

It takes the draft's files and returns plain findings: it writes them to a temporary folder, runs `plugin.Check` (the manifest, the permissions in plain words, a trial load of the code with no permissions, a theme's stylesheet against the allowed tokens, with what the filter would drop reported as problems) and removes the folder. It uses no network and installs nothing; it never calls a command. One addition to the host: `plugin.Lint`, which the install screen does not use, reports what a trial load cannot show: a handler the manifest needs (`menu`, `button`, `sync`, the six of a sync plugin) that the code did not register, and a call to part of `glossa` that does not exist (found by reading the code with comments and quoted text left out, against what the runtime's `glossa` object really holds). The test runs it over every shipped plugin and finds nothing.

### Drafts

- **Format.** One fenced block, ```` ```plugin ````, holding every file, each starting with a line `=== path ===` and then the file exactly as it is. A plugin and a theme are the same block; the card reads the kind from `plugin.json`. A file containing a line of three backticks is handled by opening the block with four. It streams well (the card shows "Draft (being written)…" and fills in), and nothing needs escaping, which JSON would.
- **Paths and size.** The draft is cleaned in Go before anything is written (`CleanDraft`): the install code's own rule for a name (`plugin.SafeEntryName`: no `..`, drive, backslash, stream name or leading slash), no Windows reserved names or trailing dots, no repeated name in another case, and the install limits (200 files, 5 MB a file, 20 MB).
- **The card.** Name, kind, what it asks for in plain words, the files folded, the check's findings, and **Install draft**, **Save as…** (a folder or a `.zip`) and **Copy**. The card calls `assistant.draft.check`, the same function the tool uses.
- **Install draft** writes the files to a temporary folder (`assistant.draft.stage`) and passes its path to the existing Install from file path: `plugin.check_file`, the install screen with "Not reviewed" and the permission list, and `plugin.install` only after the person presses Install. It lands turned off (a theme is on, as any theme is). The folder is removed afterwards (`assistant.draft.discard`, which only removes folders `stage` made). The install screen is the same function Install from file uses (`installFromPath`, moved out of Settings → Plugins). Only its last sentence takes the source: for a draft it says "The assistant wrote it, so nobody at Glossa has reviewed it" where a file says "It comes from a file". "Not reviewed", the permission list, the problems and the Install button are the same.
- **What the assistant cannot do.** No tool runs a command, so none can install, turn on or grant anything. A test fails if a tool is named like an install, if a plugin tool runs any command, or if a tool the registry shows writes.

### What T53b must document

The trigger and why; the draft format; that a check is the install check plus `Lint`; the limits; that the guide is a tool result the person can open; where Save as and Install draft go; and that the assistant only writes drafts.

## Addendum, 3 December 2026: what T54a decided (Accepted)

T54a is the first part of the store (step 7 of the order of work): the store's core in Glossa and the contents of the store repository. T63a builds the plugin manager screens, including Browse, on top of it; Settings → Plugins has one plain "Browse plugins and themes" button until then.

### The index format

`index.json` in `Perlsowisdom/glossa-plugins` (kept next to `index.schema.json`, which the pull request check validates it against):

```json
{ "format": 1, "plugins": [ { "id", "name", "kind", "version", "author", "licence", "description",
  "permissions": [], "url", "sha256", "size", "minGlossa" } ] }
```

- `format` is a number. Glossa reads format 1 and refuses a list in any other format with a message that says to update Glossa; a change older versions cannot read raises it, a new optional field does not.
- `kind` is `connection`, `tool`, `sync` or `theme`. `permissions` is the list from the plugin's own `plugin.json`, and a theme's is empty. `description` is one line, up to 300 characters.
- `url` is a `.zip` attached to a GitHub release (`https://github.com/<owner>/<repo>/releases/download/<tag>/<file>.zip`), `sha256` is the file's SHA-256 in lower-case hex, and `size` is its size in bytes (at most 20 MB). `size` is an addition to the list in "The store" above: Glossa stops reading after that many bytes, so a file that is longer than the index says is never taken in full.
- The zip holds the plugin's files at its top level (or in one folder); `scripts/pack.mjs` makes it the same way every time.
- Glossa skips and reports an entry that does not parse or breaks a rule (an id that belongs to a built-in plugin, a duplicate id, an unknown permission, a download address that is not allowed). One bad entry never hides the rest.

### The hosts and the limits

- **Only HTTPS, and only GitHub:** `raw.githubusercontent.com` for the list, `github.com` for a release file, and the hosts GitHub sends a release file on to (`objects.githubusercontent.com`, `release-assets.githubusercontent.com`, `github-releases.githubusercontent.com`). A redirect is followed at most five times and only to one of those hosts; an address with a user name or an unusual port is refused. A test build can point the list at a fake on this computer (`GLOSSA_STORE_INDEX_URL`, `http://` and loopback only, the same rule as the update test addresses); anything else in that variable is ignored, so a release build cannot be sent elsewhere.
- **Limits:** the list up to 2 MB and 30 seconds; a download up to 20 MB (the most an installed plugin may hold) and 5 minutes; no cookies; one GET with `User-Agent: Glossa` and nothing about the person (no library data, no ids). Listed in `docs/privacy.md`.
- **A named network feature (ADR 0009), off until used:** nothing is fetched until the person presses Browse; Glossa does not check the store in the background. Install and Update fetch the list again and then the file.

### Checking and installing

- `store.index` returns each entry with what this Glossa knows: installed (and which version), an update is listed, the update's new permissions in plain words, and whether it needs a newer Glossa (a development build counts as newest).
- `store.check` downloads the file, checks its size and SHA-256 against the index **before opening it**, unpacks it with the same safe unzip as Install from file, runs the same check, and refuses a plugin whose id, kind, version or permissions differ from the entry's. `store.install` repeats all that, requires `approved: true` and the SHA-256 the person was shown (so approval is for exactly that file, even if the list changes in between), and installs through the same path as Install from file. Any refusal says plainly that nothing was installed and leaves no files.
- **How "reviewed" is recorded.** `install.json` already holds `not_reviewed`. A file, a folder and an assistant draft set it; a store install does not, so it shows no "Not reviewed" badge. Nothing is recorded about the store as a source, and the badge is a statement about this install, not about the plugin: a plugin installed from a file and later updated from the store is reviewed, and the reverse is not. The install screen's text for a store install says a person at Glossa reviews every listing and that Glossa checked the file is the one reviewed. Everything else is unchanged: the permission list, the person's approval, and a plugin lands turned off (a theme is on, as any theme is).
- **Updates.** An update is offered when the listed version is newer than the installed one; the same or an older version is refused. When it asks for more, the install screen asks again and shows only what is new. An update keeps the plugin's settings, key and links, and keeps it on or off as it was; the approved permissions become the new list.

### The store repository

`index.json`, `index.schema.json`, `allowed-licences.json` (the one place the licence list lives), `themes/sample-slate/`, `scripts/pack.mjs` and `scripts/check.mjs`, `README.md` and `LICENSE` (MIT). `.github/workflows/check.yml` runs on every pull request on a standard GitHub-hosted runner, with no secrets and nothing paid: the checker's tests, then the index against the schema, the licence list, the permissions, each download's size and SHA-256, and each zip's `plugin.json` against its entry.

### Open decision: which licences the store lists

The list in `allowed-licences.json` is a proposal, permissive licences only: MIT, Apache-2.0, BSD-2-Clause, BSD-3-Clause, ISC, Zlib, 0BSD, Unlicense. ADR 0017 says OSI-approved with permissive preferred. Whether to also list weak-copyleft licences (MPL-2.0, LGPL) or strong copyleft (GPL) is the user's decision; changing it is a one-file change in the store repository, with no change to Glossa.

### What T63a must know

- The commands are `store.index`, `store.check` and `store.install`; the interface in `frontend/src/views/plugins.ts` (`openStore`, `fromStore`) is a placeholder to replace. `installScreen` shows "Not reviewed" unless the check says `not_reviewed: false`, and shows only the new permissions for a reviewed update.
- Call `store.index` only when Browse is opened. Show `skipped` if you want to; show `needs_newer_glossa` as a reason Install is not offered.
- Errors have the codes `store_unavailable` (no network, bad answer, list too big or in a newer format), `store_mismatch` (size, hash, id, kind, version or permissions differ) and `store_changed` (the listing changed after the person looked); all carry plain sentences.

## Addendum, 3 December 2026: what T63a decided (Accepted)

T63a turns Settings → Plugins into the manager the user asked for ("plugin management like Obsidian's"). The store (T54a) is unchanged.

### The master switch

- `plugin.all_off` (`off: true` or `false`) turns every plugin and theme off at once and back on. It is the safe way out if a plugin misbehaves.
- It is kept in the host, in a marker file `all-off` in the plugins folder on this device, so it survives a restart. It does not touch any plugin's own switch (`install.json`): turning it back on puts everything as it was, and a plugin turned on or off while it is set keeps that choice.
- While it is set the host starts no plugin code: `runtime()` refuses with a plain sentence, running plugins are closed without calling their `disabled()` handler, `plugin.menu` and `plugin.themes` return nothing, and sync through a plugin does not run (`SyncSources` is empty, so Sync now has no plugin source; a device whose files are kept by the Folder sync plugin does not sync until the switch is back on). `plugin.list` says `all_off`.
- The switch is a single place for the interface to ask: it is not a per-device setting in the library, and it is not synced.

### The screens

- **Installed** lists every plugin and theme in one list with kind, version, a short description, badges ("Not reviewed", "Included", "Update available") and a switch, a search box that filters as the person types, and the plugins that come with Glossa in their own group, where a removed one shows "Add back" (no download). Install from file is as before.
- **Each plugin's own page.** An installed plugin that has settings gets a page in the Settings list, under a "Plugins" heading below Glossa's own pages (address `#settings/plugin-<id>`). It holds what the card held (fields, key, buttons, status lines, Sync now and the items that need the person), what the plugin can do in plain words, Update when known, the switch, and Remove. A plugin that is off still has its page, with a line saying so. A plugin with no settings has no page; its row in Installed carries Remove.
- **Browse** is opened from Installed; it fetches the store's list only then, after one line saying so. It has search, a filter by kind, a details view (author, licence, version, what it asks for, the Glossa it needs) and Install or Update. "An update is known" means Browse showed one this session; nothing is fetched in the background to find out.
- The install screen, "Not reviewed", the permission approval and the plugin limits are unchanged; the install code only moved to its own file.

### What T63b must document

The master switch and what it stops; Installed, its search and the group of included plugins with Add back; a plugin's own page and where it is in Settings; Browse, its details view and the one line about fetching; that Update appears after Browse has been opened; and `plugin.all_off` for the command reference.

## Addendum, 4 December 2026: what T55a decided (Accepted)

Status: Accepted (accepted by the user on 13 December 2026). It records how Zotero became a plugin (T55a) and what the host gained to make that possible: the `cite` permission. The Go
connection and its card stay until T55b. ADR 0017 said: "The citation engine and styles stay in the core; the plugin supplies sources to it
through a `cite` permission, so other reference managers could do the same."

### The `cite` permission (step 1)

- **What a plugin does.** A plugin with `cite` registers one handler, `cite(call)`, and answers four questions (`docs/glossa.d.ts`):
  `{ op: "items", query?, collection?, start?, limit }` (a page of its sources, or those that match words in a title, author or year),
  `{ op: "collections" }`, `{ op: "item", key }` (one source as CSL-JSON) and `{ op: "changed", keys, since }` (has the library moved on since
  the version Glossa kept a copy at? Answer `{ notModified: true }`, or send what is still there). Every source is `{ key, csl }`. A plugin that
  does not know a source throws an error with `code` "not_found"; one that wants the person to read a sentence throws with `plain = true`. The
  old `glossa.cite.sources()` stub is gone.
- **The core keeps everything about citing**: the engine, the styles, the picker, the `[@prefix:key]` syntax and the `cite_items` kept copies. The
  plugin is only asked. It cannot write to `cite_items` or anything else through this permission, and with only `cite` it cannot reach items, links
  or the network either. `internal/cite` calls the active plugins through a small `Provider` interface (`cite.SetProviders`, set by the plugin
  host when it is registered, so any registry that holds both finds them); the resolver in `internal/export` shares it.
- **Every item is checked.** What a plugin returns goes through `csljson.Sanitize` before it is kept or drawn: more than 64 KB, no id, or a type
  that is not lower-case words with dashes refuses the item; text is cut (2,000 characters, 20,000 for an abstract or note), a list of names is cut
  to 200, and fields CSL-JSON does not know are dropped. The id is always made `<plugin id>:<key>` by the core, whatever the plugin wrote, and a key
  must be letters, digits, `_`, `.` and `-` (up to 64). An item that fails is left out and the rest of the page is used. A whole answer over 8 MB is refused.
- **Keys and prefixes.** A source's prefix is the plugin's id, so documents keep citing `[@zotero:ABCD2345]`. A plugin whose id is one of the core's
  prefixes (`lib`, `bible`, `manual`) is refused with a plain sentence at install, and the ids of the built-in plugins stay reserved to them as
  before. Glossa's writing format reads only the prefixes it knows, so that ordinary text such as `[@note:3]` stays text (an existing test keeps
  that); `cite.SourcePrefixes` lists them (only `zotero` now). A plugin with another id that asks for `cite` is refused ("cannot offer sources yet")
  until its prefix is added to that list, `internal/cite/markdown.go` and `frontend/src/editor/citeformat.ts`: one reviewed change, so a plugin
  cannot put its own markers into people's documents.
- **`internal/cite/sources.go` asks the active plugins** instead of the `zotero.*` commands, with the same behaviour: kept copies first, then the
  plugin's own list or search; the "kept" mark; a note in plain words when a plugin cannot be reached (and the kept copies still shown); `cite.keep`
  keeps a copy when a citation is added and leaves an existing copy alone if the plugin cannot be reached; a document renders from the kept copy
  with the plugin off or unreachable. New: `cite.refresh` (was `zotero.refresh`) updates the kept copies of every active plugin, asking only
  whether its library changed (`changed`, with the version each copy was taken at).
- **The install screen** says, for `cite`: "Offer sources for you to cite in your writing. It tells Glossa about them and can't change anything
  else." Nothing about "Not reviewed", the approval or the limits changed.

### The plugin (step 2)

- `plugins/zotero/` (TypeScript, bundled into `internal/plugin/builtin/zotero/` and checked against its source like the others) asks for
  `cite`, `secret`, `settings`, `net:api.zotero.org` and `net:loopback:23119`, nothing else. It asks the Zotero app on this computer first
  (`localhost:23119`), then zotero.org with the key. Its card has the same key field, "Test connection" button and status lines as the Go
  connection's, with the same plain error sentences. All requests wait for `Backoff` and `Retry-After`.
- **Host change.** `Backoff` and `Retry-After` are now waited out by the host per host (up to 90 seconds, three retries; a longer wait comes back
  as a 429 with `retry-after`), and a 503 with `Retry-After` counts as a 429; a 503 without one reads "slow down". For tests of the whole app,
  `GLOSSA_PLUGIN_HOSTS` accepts `localhost:23119=<address on this computer>`; the plugin must still have declared the port.

### Moving people over (step 3)

On the first start after the update (`migrateZotero`, in `Prepare`, once per device): if the Zotero connection was on, the plugin is turned on
and the connection's setting becomes `{"enabled": false}`. The zotero.org key moves from the credential `connect.zotero.key` to the plugin's slot
(`plugin.zotero.secret`), and the old one is removed only when the slot holds the same value; a different key already in the slot is never
replaced and the old key stays. The marker is written last, so a failure runs again safely. Kept copies in `cite_items` and `[@zotero:KEY]`
in documents are not touched.

### Differences from today

- Group libraries are still not browsed (the Go connection never did either, ADR 0014); the brief's "user and group libraries" is not met.
- Backoff waits are done by the host (90 seconds, three retries) instead of 30 seconds and two.
- "Zotero is not running" is told apart by the host's "could not reach" error text.
- The status line is a live check each time the card opens.
- `zotero.refresh` is now `cite.refresh`; the `zotero.*` commands of the Go connection still exist until T55b.
- A `cite` plugin other than `zotero` is refused until its prefix is added to `cite.SourcePrefixes` and the two parsers.

### What T55b must know

Remove `internal/connect/zotero`, its registration in `internal/command/all/all.go`, the `zotero.*` commands, the Go-connection parts of the
frontend (`connectwords.ts`, `connectionstate.ts`, `connectionentries.ts`) and the e2e/fake hooks `GLOSSA_ZOTERO_*`. Keep `csljson`,
`cite_items` and the migration (for one more release). Document: `privacy.md` (Zotero section), the plugin README, `e2e-scope.md`, `followups.md`
(the `SourcePrefixes` follow-up and group libraries).

## Addendum, 4 December 2026: what T57a decided about highlights (Accepted)

Status: Accepted (accepted by the user on 13 December 2026). ADR 0018 said plugins with `items.read` get highlights in Readium's shape and plugins with `items.write` can hand Glossa
annotations to place. This records the two calls (`docs/glossa.d.ts`); `apiVersion` stays 1, because they are additions.

- **`glossa.items.annotations({ bookId })` or `({ bible })`** (`items.read` or `items.write`) returns `{ set, count, quotesLeftOut }`: the same Readium
  `AnnotationSet` that "Export highlights" writes, as data, never as a file. It runs `highlight.export` with no path. The licence rule is the
  app's: if the book's licence does not allow that much of its text in a file, the quotes are left out and only places are given.
- **`glossa.items.placeAnnotations(data, { bookId?, bible?, preview? })`** (`items.write`) takes a set, one annotation or a list (an object or the
  file's text) and runs `highlight.import`. Glossa places them by the same converter, matching and "Couldn't place" rules as the app; the plugin
  never writes a highlight row. It gets back only counts (`added`, `alreadyThere`, `couldntPlace`, `notHighlights`), the book's id and
  `needsBook`.
- **What a plugin cannot do.** `highlight.export` joins the read allow-list and `highlight.import` the write allow-list; `highlight.create`,
  `highlight.update`, `highlight.delete`, `highlight.unplaced` and `highlight.unplaced.remove` stay out, so a plugin cannot delete a highlight or empty
  the Couldn't place list. The host never forwards a `path` (a plugin cannot read a file from the disk through this) and never sets `remember`:
  only the person's own confirmation makes Glossa remember which book a file belongs to. Without a `bookId` and with no remembered match, nothing is
  added and `needsBook` is true. An import only adds: highlights already in the book are never changed, split or removed (`highlight.create` would
  split them, so import cuts the new highlight around the old ones instead).
- **`items.list("highlight")` keeps its plain shape** so that earlier plugins keep working, and gains `tags` and `importedNote`. The Readium shape is
  `items.annotations`; `highlightForPlugin` stays as the one place the plain shape is made.
- **Tests.** A plugin can place but not delete (`TestAPluginCanPlaceHighlightsButNeverDeleteOrWriteRows`), and the existing allow-list test still
  refuses any command with delete, restore or purge in it.

## Addendum, 4 December 2026: what T56a decided (Accepted)

Status: Accepted (accepted by the user on 13 December 2026). It records what the Calibre plugin (T56a) needed from the host. `apiVersion` stays 1:
everything here is an addition. T56b writes the documents.

### What the host gained

- **`books.add` and `glossa.books.add({ file, name, title?, authors?, ... })`.** A plugin hands Glossa the bytes of one book as a handle (from `net.download`
  or `folder.readBytes`, never as a path) and a file name; Glossa adds it by the person's own path: the file is copied into the library folder and
  scanned (`library.add_files`), so the format check and the duplicate rule (the same file, by its sha256, is the same book) are the app's. The
  extension names the format (EPUB, PDF, Word, HTML, Markdown, plain text) and the bytes must look like it. A file over 96 MB (what a plugin can hold) or an
  unknown format is refused with a plain sentence. The details (title, authors, publisher, year, ISBN, series, language) fill in only a book this call
  added; a book the library already had is left exactly as it is and the plugin is told (`alreadyThere`). There is no call to change or remove a book,
  and `library.update_item` is used only by the host, on the book it has just added.
- **`net.download(url, { headers })`.** A GET, to the same declared hosts and loopback ports as `net.fetch`, that answers `{ status, ok, headers, bytes }`.
  `bytes` is a handle to the file (up to 96 MB) when the status is 2xx, otherwise `null`. A handle lives until the call that made it ends, then is dropped.
- **`folder:read` and `folder.readBytes(path)`.** A plugin that only reads may ask for `folder:read` instead of `folder`: `info`, `list`, `read` and
  `readBytes` work, `write` is refused, and the folder is not tested for writing. The install screen says "Read the files in one folder you choose. It can't
  change, delete or rename them." `readBytes` gives a handle to a file of any kind up to 96 MB. The settings "folder" field type works with either permission.
- **Links.** A plugin remembers Calibre's books and highlights with the existing store: a `book` link (library book id to `<library>/<Calibre id>`, with the
  format) and a `highlight` link per highlight (`<bookId>/<uuid>`), whose `extra` holds each side's fingerprint at the last sync and Calibre's own style, so a
  colour goes round and comes back the same (ADR 0018).
- **Tests and the test folder.** `Manager.BooksInto` (and the `GLOSSA_PLUGIN_BOOKS_INTO` variable, for tests of the whole app) names the folder books a plugin adds
  are copied into, so a test never writes in Documents.

### Differences from what ADR 0017 and the brief said

- **`folder:read` instead of `folder`** for the folder way. The brief listed `folder`; a plugin that must never write should not be able to, so the narrower
  permission was added. The plugin does not ask for `folder` at all.
- **Calibre has no documented highlight address.** Calibre's manual describes the content server's OPDS catalogue, its download links and its sign-in, and
  `calibredb annotations` (not reachable by a plugin). It does not describe where the viewer keeps highlights over HTTP. The plugin uses the two addresses
  the viewer itself uses (`/book-get-annotations/...` and `/book-update-annotations/...`), kept in one table (`ROUTES` in `plugins/calibre/src/api.ts`) so a
  change in Calibre is a one-line fix. A server that answers 404 there simply does not share highlights, and the plugin says so in plain words. This part
  has only been checked against a fake server; it needs a look against a real Calibre before it is called finished.
- **Sending Glossa's highlights to Calibre is off by default** ("Bring Calibre's highlights into Glossa" is the default; "Both ways" is a choice), because
  of the point above.
- **OPDS 2 JSON**, asked for with `Accept: application/opds+json`, is the book list (the manual says the server gives it to a client that asks). Library and book
  numbers come from the catalogue's own download links (`/get/<FORMAT>/<id>/<library>`).
- **A highlight Glossa already has is never changed by a plugin** (`placeAnnotations` only adds). A change made only in Calibre to such a highlight is
  therefore offered on the conflict list, with "Keep both" saving Calibre's note as a Glossa note, not silently lost or silently copied.

### How highlights map

- Calibre to Glossa: `highlighted_text` becomes the TextQuoteSelector, `start_cfi` and `end_cfi` become one EPUBCFISelector range `P,S,E` inside the chapter,
  `spine_name` the target source, `notes` the note, and the style the colour (built-in yellow, green, blue and purple by name, red to pink, any colour code to the
  nearest of the six). The annotation id is `urn:uuid:<Calibre uuid>`, which Glossa keeps, so Glossa's own export names the same highlight.
- Glossa to Calibre (only with "Both ways"): the quote, the range split back to two paths, the note and the colour; Calibre's uuid is the annotation id without
  `urn:uuid:`. Highlights with no quote or no EPUB range are not sent. Calibre keeps no "look", so underline and strikethrough stay in Glossa.
- The change rule is the shared one (`glossa.sync.decide`) over a fingerprint of note and colour. Deletes are never synced.

### What T56b must know

- The documents (`docs/plugins.md`, `docs/glossa.d.ts`) are near the assistant guide's 48 KB cap (about 230 bytes of headroom): write compactly or shorten
  elsewhere, and run `TestTheGuideLoadsOnlyWhenAskedAndStaysSmall`.

## Addendum, 9 December 2026: reading text and opening places, T67a (Accepted)

Status: Accepted (accepted by the user on 13 December 2026). `apiVersion` stays 1: both are additions.

- **`text.read` and `glossa.text.passage(ref, { bible? })`, `glossa.text.book(bookId, { section?, query? })`.** A plugin reads Bible and book text only after the result
  has passed `assistant.TextGate`, the licence gate MCP and the local API use. `internal/plugin` cannot import `internal/assistant` (the assistant imports the plugin
  host), so the gate is a function the manager is given when the registry is built (`Manager.TextGate`, set in `internal/command/all`). With no gate a plugin gets no
  text. A text a licence refuses is a plain error, never the text; a limited one is shortened with the gate's `notice`; a call returns at most 60,000 characters. The
  permission is shown on the install screen in plain words, a sync plugin may not ask for it, and an update that adds it is listed as asking for more.
- **`glossa.ui.open(target)`**, no permission. It goes through the local API's open (`localapi.Service.OpenPlace`: the same checks of references and ids, the same event),
  not a second route, and only while the person is using the plugin (the rule `ui.dialog` follows), so a plugin cannot move the window by itself.

## Addendum, 9 December 2026: reading position, reading time and highlight places, T68a (Accepted)

Status: Accepted (accepted by the user on 13 December 2026). `apiVersion` stays 1: all of it is additions. It gives a plugin what a reading-app plugin such as BookFusion's needs and nothing
BookFusion-specific. The host-side facts are in `docs/plugins.md` ("Reading position and time") and `docs/glossa.d.ts`.

- **Highlight places.** `items.annotations` gives each EPUB highlight a `glossa:ChapterSelector` (`spine`, 0-based, and `startOffset`/`endOffset`) and each PDF highlight a
  `glossa:PageSelector` (`page`, 0-based, and `boxes` as `[left, top, right, bottom]` fractions), as extra selectors beside the TextQuoteSelector (its `prefix` and `suffix`
  are the 32 characters either side that ADR 0018 already writes), the EPUBCFISelector and the SpatialSelector. `items.placeAnnotations` accepts them, by the same rule as every
  other selector: the most exact one that agrees with the quoted words places the highlight, and where they disagree the words decide. Offsets are UTF-16 code units into the
  chapter's text, meaning every text node under `<body>` in document order with nothing added between them (script, style, head and title text is not counted). The reader
  records each text run's place in that text while it already follows the element tree for CFIs (`textRun.Raw`), so the offsets and the CFI come from the same walk. They go
  into every exported `.annotation` file too; other apps keep selectors they do not know.
- **`reading` permission** ("See and set where you are in your books, and how long you read."). It is shown on the install screen in plain words, a sync plugin and a theme
  cannot ask for it, an update that adds it is listed as asking for more and asks again, and a plugin's commands count as writing when it has it (it can move the place).
  - `glossa.reading.position(bookId)` gives `{ bookId, format, spine?, cfi?, page?, updatedAt }` or null. `setPosition(bookId, { spine, cfi } | { page })` goes through the
    reader's own `book.set_position` (logged like any change, shown in the book's history). The reader follows a move to an open book only when the person has not moved
    since the plugin asked (the request time travels with the `book:moved` event); otherwise it is saved for the next time the book opens.
  - `glossa.reading.sessions({ since, limit })` lists sessions. A plugin with `reading` is the only way the data leaves this device.
  - The optional handler `readingChanged(bookId)` says a position or a session changed. It is called at most once a minute per book and plugin: the first change at once, and
    changes inside the minute as one call at its end, so the last change is never lost. The plugin that made a move is not called for it.
- **How the host hears.** The reader's commands are the one source of truth (`book.set_position`, `book.set_place`, `book.reading_beat`); `command.Registry.AfterRun` lets
  the plugin manager hear of them without the reader importing the plugin host. The four reader commands that serve this (`book.place`, `book.set_place`, `book.reading_beat`,
  `book.reading_sessions`) are marked internal, so other apps, MCP and the assistant never see reading time.
- **Reading sessions** are recorded by the reader, not by a plugin (migration 0022, table `reading_sessions`). See the ADR 0009 note below.
- **Not changed:** the install screen, "Not reviewed", permission approval, plugin limits, the licence gate, sync encryption and the merge and bin rules. The assistant's guide is
  kept under its cap by marking this reference detail in `glossa.d.ts` (`// guide:skip` … `// guide:end`) and in `plugins.md` (a `guideSkip` section), never by raising the cap.

### What T68b must know

- A highlight's text is looked for through the quote, with the offsets and CFI as the most exact aids; send BookFusion's `quote_prefix`/`quote_suffix` as the selector's
  `prefix`/`suffix` and its `chapter_index`/`start_offset`/`end_offset` as the `glossa:ChapterSelector`. A PDF's corners map to `boxes`.
- Positions are 0-based for chapters and pages, as BookFusion's `chapter_index` is.
- `readingChanged` may arrive while a sync is running; keep the plugin's own once-a-minute rule too (it is cheap).

## Addendum, 9 December 2026: the BookFusion plugin and `highlights.edit`, T68b (Accepted)

Status: Accepted (accepted by the user on 13 December 2026). `apiVersion` stays 1.

- **A new permission, `highlights.edit`** ("Change the colour and the note of your highlights, and move a highlight to the bin, where you can bring it back. It can't erase one for good."). T68a gave
  a plugin `items.placeAnnotations`, which only adds, so a plugin could not keep a highlight's colour or note in step with another app, or follow a delete. `items.changeHighlight(id, { style, note })` and
  `items.binHighlight(id)` run `highlight.update`, the new `highlight.set_note` and `highlight.delete` (a delete is the bin: the row stays and the history brings it back). It is not part of `items.write`,
  whose words say it never deletes, so no installed plugin gains it; it is shown on the install screen, an update that adds it is flagged, a sync plugin and a theme cannot ask for it, and its commands count as
  writing. The commands are checked again where they run, so `items.write` alone never reaches them. Highlights now list `annotationId` (the id in the `items.annotations` set) and `updatedAt` (when the note was set).
- **BookFusion** (`plugins/bookfusion`, facts from `docs/sources/bookfusion-api.md`, nothing from BookFusion's AGPL plugin). One host, `www.bookfusion.com`; the download address BookFusion gives must be on it, or the plugin says so in
  words. Sign-in is the device code flow with `CLIENT_ID = "glossa"`, one constant; a plugin has no timers, so each press of "Check" asks once and never sooner than BookFusion's interval. Highlights carry the
  chapter, UTF-16 offsets and the words around the quote both ways; the newer change wins when both changed; a delete never overrides a change on the other side; a sudden loss of nearly every highlight is not believed.
  Reading time is off until the person turns on its switch, and only reading after that is sent.
