# T48: The plugin host

Brief for one agent (Sonnet), 28 November 2026. This builds the first step of ADR 0017 (Accepted): the machinery that
runs plugins and themes. **No connection is moved to a plugin in this task.** Any moves in T49, Readwise in T50,
Obsidian in T51 and device sync in T52. This task also delivers T46 part 1: menu entries for a connection appear only
when it is usable.

Read these first:
- `AGENTS.md`;
- `docs/adr/0017-plugins-and-themes.md` (the design; follow it), ADR 0009 (privacy), ADR 0010 (bin rules), ADR 0011
  (assistant) and ADR 0014 with its addenda;
- `docs/tasks/T46-any-sync.md` (part 1, and the "Shared part" of part 3);
- `internal/connect/connect.go`, `service.go`, `syncutil`, and `internal/connect/obsidian/vault.go` (the folder path
  checks);
- `internal/integrations/secrets`, `internal/command`, `internal/store` (migrations) and `internal/appdir`;
- `frontend/src/anyaction.ts`, `obsidianaction.ts`, `views/settings.ts` (Connections and Appearance), `style.css`
  (the design tokens), and every place a note's or sermon's ⋯ menu, a highlight, a book or My work adds a connection
  entry;
- `docs/ui-requirements.md` and `docs/privacy.md`.

Work in the steps below and commit after each one.

## 1. Runtime and manifest (`internal/plugin`)

- Add **goja** (MIT). Check that every new dependency it brings is under a permissive licence, and record them where
  the project lists licences.
- **`plugin.json`:** `id`, `name`, `version` (semver), `author`, `licence` (SPDX), `minGlossa`, `apiVersion` (start at
  `1`), `kind` (`connection`, `tool` or `theme`), `permissions`, and `main` (a `.js` file) or `theme` (a `.css` file),
  plus optional `icon`, `description` and `README.md`. Reject unknown kinds, unknown permissions, bad ids (lowercase,
  `a-z0-9-`, not one of the built-in ids unless it is that built-in), a `minGlossa` above the running version, and a
  missing file.
- **A `Check(dir)` function** that validates a plugin folder and returns plain-word problems. T53's assistant tool will
  reuse it, so keep it separate from installing. It includes a trial load in a runtime with no permissions.
- **One goja runtime per plugin**, on its own goroutine with a job queue. Nothing in the runtime touches files,
  network, processes or the window; it sees only a frozen `glossa` object.
  - **Promises and `async`/`await`:** check what goja supports today and build the event loop so `glossa` calls that
    wait (net, items, folder) return promises resolved on the plugin's goroutine.
  - Write the supported JavaScript level for authors in `docs/plugins.md` (for example "ES2017 plus …; bundle
    TypeScript to that level").
  - **Limits:** a time limit per call (use goja's `Interrupt`), a cap on code size, and a cap on how many calls can be
    waiting. A plugin that exceeds them is stopped and shown as "Stopped: took too long", never crashing Glossa.
  - An error thrown in a plugin becomes a plain notice naming the plugin; the stack goes to the log with no secrets.

## 2. Permissions and the `glossa` API

Each permission is enforced in Go; a call the plugin didn't declare throws "This plugin didn't ask for …".

| Permission | Build |
|---|---|
| `items.read` / `items.write` | Read notes, sermons, documents, book highlights with their notes; create and update notes and sermons, through the existing commands. **No delete, ever**, and nothing in the bin is touched. Highlights are handed over in a plain shape now; ADR 0018's Readium shape comes in its own task, so keep the highlight object behind one converter function. |
| `links` | A new `plugin_links` table (migration): plugin id, Glossa item kind and id, outside id, baseline fingerprint, extra JSON, updated time. The plugin declares `"links": "device"` or `"library"` in `plugin.json`; device links are not synced. Offer get, list, set and remove-link (removing a link never removes an item). |
| `net:<host>`, `net:loopback:<port>` | `glossa.net.fetch(url, {method, headers, body})`. HTTPS only to the exact declared hosts; plain HTTP only to `127.0.0.1`/`localhost` on a declared port. Redirects must stay inside the declared hosts. Glossa sets `User-Agent: Glossa/<version>` and applies one rate limiter per plugin. Size and time limits on responses. |
| `folder` | `glossa.folder.list/read/write` inside one folder the person picks in the plugin's settings card. Move Obsidian's path checks into a shared package and use them here (no `..`, no absolute paths, no links or junctions). No delete and no rename. |
| `secret` | `glossa.secret.get/set/clear` on one credential-store slot named for the plugin. Never in logs, settings or command results. |
| `settings` | `glossa.settings.get/set`, per device or per library as the field declares. |
| `sync` | The plugin may register a sync handler that joins "Sync now" and the sync when Glossa opens (see step 4). |
| `cite` | Reserve the name and refuse it for now ("Not yet supported"); T55 builds it. |

- Write `glossa.d.ts` (the API's types) by hand and keep it in step with the Go side; add a test that every function
  on the `glossa` object appears in it and the other way round.
- The **install screen** shows each permission in plain words (for example "Talk to api.readwise.io", "Read and change
  your notes and sermons. It can't delete anything").

## 3. The declared interface (and T46 part 1)

A plugin declares interface; Glossa draws it with its own controls. Plugins never supply HTML or scripts for the
window.

- **Menu entries** for notes, sermons, highlights, books and My work: label, where, and a `when` condition the
  plugin's code answers (`ready()`), cached and refreshed when the plugin says its state changed.
- **Settings card:** fields (text, secret, select, checkbox, folder picker), buttons and status lines.
- **Dialogs** from a small form schema: select, text, checkbox, date, and a field-mapping list (rows of "outside
  field → Glossa field", enough for T49's supertag and property mapping).
- **Notices:** short, one at a time, never blocking.
- All plugin words go through the same checks as Glossa's own (length, plain words where tests already check them).
- **T46 part 1, for the connections that exist today.** Build one shared frontend helper for "connection entries
  shown only when usable", and use it for both plugin menu entries and the current Go connections:
  - **Any:** on and paired. **Obsidian:** on, with a vault and no problem. **Readwise, Zotero:** on, with a key
    where one is needed.
  - It covers the note and sermon ⋯ menus, My work's imports ("Import from Any…" and the others), and Zotero's
    entries in the editor.
  - The menu is rebuilt when the state arrives, and when a connection is turned on or off or Any is paired or
    unpaired while a note is open, without reopening it. Remove the per-connection copies (`anyHook`,
    `obsidianHook`) in favour of the shared helper.

## 4. Shared sync runner and conflict list

Build the "Shared part" of T46 part 3 here, so T49–T52 only plug in:
- an optional `Syncer` interface in `connect` (like `DisableHook`), and a plugin `sync` handler that adapts to it;
- one runner: "Sync now" per connection, and once at the start of each session after the library loads, for each
  usable connection whose per-device switch "Sync with <name> when Glossa opens" is on (on by default). It never
  blocks start, never shows a dialog, and runs one sync per connection at a time ("Already syncing");
- one summary notice ("Synced 12 with Any: 3 updated there, 2 updated here, 1 needs you") and one conflict list with
  keep Glossa's / keep theirs / keep both, built on `syncutil`;
- tests with a fake syncer. No real connection syncs yet.

## 5. Settings → Plugins

- **Installed:** each plugin with its name, version, author, licence, kind, "Not reviewed" when installed from a
  file, an on/off switch (off after install), its settings card, its permissions, and **Remove**.
- **Remove** deletes its code, settings and secret, and asks one question: keep its links (default yes) or remove
  them. Notes it made stay as ordinary notes.
- **Included with Glossa:** built-in plugins live in an embedded folder; "Add back" reinstalls with no download. In
  this task the list is empty in the app; tests use a fixture plugin.
- **Install from file:** a folder or `.zip`. Unzip safely (no paths outside the target, size and count limits, no
  links), run `Check`, show "Not reviewed" and the permissions, and ask once. Updating a plugin that asks for more
  permissions asks again.
- Plugins are stored per device under the app's data folder (`internal/appdir`), never in the library.
- Connections in Settings → Connections stay as they are until each moves (T49–T52).

## 6. Themes

- A plugin of kind `theme` has a stylesheet that may set **only** the design tokens (the custom properties in
  `style.css`), inside `:root`, light/dark selectors, and a high-contrast selector, plus `@font-face` for fonts
  bundled in the theme.
- Parse the CSS (a permissive-licence parser or a small one of your own) and **drop everything else**: other
  selectors and properties, `@import`, any `url()` that is not a bundled font file, `expression`, and scripts. Report
  what was dropped in the install screen.
- Settings → Appearance lists the installed themes with "Glossa default" first; choosing one applies it at once and
  is saved per device.
- Write `docs/themes.md` listing every token with what it colours, and keep a test that checks the list matches
  `style.css`.

## 7. Docs

- `docs/plugins.md`: the author guide (folder layout, `plugin.json`, permissions, the API, the declared interface,
  the JS level, limits, how to install from file, a short example connection).
- `glossa.d.ts` next to it.
- `docs/privacy.md`: a Plugins section (what a plugin can and cannot reach; nothing is fetched from the store in this
  task).
- A dated "Addendum (Proposed)" to ADR 0017 with what you decided: the JS level, the limits, the CSS parser, and
  anything that differs from the ADR.

## Tests

- **Go:** manifest validation; `Check`; each permission allowed when declared and refused when not; net host and
  redirect rules against fakes on free loopback ports; folder path rules; secrets never in logs or results; links;
  no delete of items through any route; runtime limits (an endless loop is stopped); promise resolution; unzip
  safety; theme CSS filtering (with `url()`, `@import` and foreign selectors removed); the sync runner with a fake.
- **Frontend and e2e:**
  - a fixture plugin installed from file: install screen with permissions and "Not reviewed", turned on, its menu
    entry appearing only when its `ready()` says so, its settings card, a dialog with a field-mapping list, a notice,
    and Remove with the links question;
  - a fixture theme changing the window's colours, and a theme with a `url()` shown as dropped;
  - Send to Any and Send to Obsidian absent while those are off or not ready, and appearing without reopening the
    note when turned on (use the existing fakes);
  - the start-of-session sync runner with a fake connection, and its switch off;
  - screenshots at 1536×816, and one narrow (about 800 px wide) of Settings → Plugins.
- Run only the files you touch while working, then the full suite once at the end.

## Rules

- No real network; never use the user's real Glossa library, Zotero, Any or vault.
- Clean room: never decrypt or reverse-engineer Logos.
- Keys go in the credential store, never in logs.
- Permissive licences only.
- Run `npm ci` in `frontend/`; no junctions.
- Run long commands with timeouts, and close every process you start, including `glossa-e2e.exe` and e2e node
  processes.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- Don't create the `glossa-plugins` repository or fetch anything from GitHub; the store is T54.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Commit after each step.
- Use `scripts\build.ps1` for any app build.
- Plain words in the interface.
