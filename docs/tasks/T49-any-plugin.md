# T49: Any becomes the first plugin, with supertags, properties and two-way sync

Brief for one agent (Sonnet), 29 November 2026. This is step 2 of ADR 0017's order of work, which the user chose as
the first plugin. It also delivers parts 2 and 3 of T46 (supertag and properties, and two-way sync). The plugin host
(T48) is merged; build on it and don't rewrite it.

The user's words (28 November 2026):
- "There were no properties exported or supertags applied to the sent Any page. You should give me the option to add
  a supertag to a page that's being sent, then let me connect the relevant information into the properties that
  exist in that supertag."
- "Any's sync should be both ways too. Once a page is sent to Glossa or sent to Any, they should remain linked. There
  should be a button to manually refresh, and at the start of each session, all the linked notes are automatically
  updated."
- And for plugins: Readwise, Obsidian and Any "should be shipped with the software, but folks can delete them or add
  them back".

Read these first:
- `AGENTS.md`;
- ADR 0017 with its accepted T48 addendum, and ADR 0014 with all its addenda (T40c Any, T44, T45);
- `docs/tasks/T46-any-sync.md`: **parts 2 and 3 and its Tests section are the specification for what the person
  sees.** This brief says how to build them as a plugin; where the two differ, this brief wins;
- `docs/plugins.md`, `docs/glossa.d.ts`, all of `internal/plugin`, `internal/connect/syncutil`, `connect.go`
  (`Syncer`) and `frontend/src/connectionentries.ts`;
- all of `internal/connect/any` and its tests, `frontend/src/anyaction.ts`, `anywords.ts`, `views/anycard.ts`;
- `frontend/e2e/any.e2e.mjs`, `fake-any.mjs`, `plugins.e2e.mjs`;
- `docs/sources/any-api.md` and `docs/privacy.md` (the Any section).

The API description is at
`C:\Users\perlj\AppData\Local\Claude-Data\claude_pzs8sxrjxfjjc\side-session-notes\local_aaaf0e21-ee22-40b9-beab-ce8952ca21c1\any-openapi.json`.
Work from it. Don't commit it.

Work in the steps below and commit after each one.

## 1. What the host still needs

Add only what an Any plugin needs and the host lacks, each as a general feature any plugin could use, and add each to
`docs/plugins.md` and `glossa.d.ts`:
- **Finding a local app.** Any's address is found by trying a short list of usual addresses, or typed by the person
  (`internal/connect/any/address.go`). A plugin may reach only loopback ports it declared. Choose one plainly
  limited way to allow both, for example: the plugin declares its usual ports (`net:loopback:<port>` each), and a new
  `net:loopback:ask` lets the person type another local address in the plugin's card, after which that one port is
  allowed. Never allow any port on this computer without the person's say, and never a non-loopback address.
- **Pairing.** Any's pairing (a code shown in Any, typed in Glossa) must keep working. Its key goes in the plugin's
  `secret` slot.
- **Whatever else** the move needs (for example a way to show "Last synced", or a field-mapping list fed with live
  choices). Keep each addition small and general.

Record what you added in a dated "Addendum (Proposed)" to ADR 0017.

## 2. The Any plugin, matching today's behaviour

- Write it in TypeScript under `plugins/any/` (or the place `docs/plugins.md` suggests), bundled to one ES2020 file
  by a script in the repo, and ship the bundle as a **built-in plugin** in `internal/plugin/builtin/any/`. Add a test
  that the shipped bundle matches its source build, so the two can't drift.
- Its `plugin.json` asks for: `items.read`, `items.write`, `links` (device), the loopback ports, `secret`, `settings`
  and `sync`. The install screen and Settings → Plugins show these in plain words.
- It does everything the Go connection does today: finding Any, pairing and unpairing, choosing a space, Send to Any
  (create and update), Import from Any, the sync check for one item with keep-mine / keep-theirs / keep-both, the
  rejections check on every write, and the same words. The current Go tests describe that behaviour; port them to
  run against the plugin with `fake-any`.
- **Never** call `/auth` routes other than the pairing ones the Go code uses today, `/shutdown`, ACL, invite, delete
  or account routes, or any type, property, part or dataset write route. Extend the T45 guard test to the plugin.

## 3. Supertags and properties (T46 part 2)

Build T46 part 2 in the plugin, using the declared dialog and its field-mapping list:
- "Send to Any" opens a dialog with the space, **Supertag** (the space's types, "Plain page" first, system types
  left out), and for the chosen type its properties, each with the Glossa fields that fit its kind or "Leave empty".
- Fitting kinds, never creating types, properties or options, remembering the choice per space and type so the next
  send needs no dialog ("Change supertag and properties…" to change it), updating mapped properties on each update,
  changing the supertag of a linked page, and the title rename question: all as T46 part 2 says.
- Write the property kinds and value shapes you confirm from the description into `docs/sources/any-api.md`.

## 4. Two-way sync (T46 part 3)

Build T46 part 3 on the shared runner from T48 (`sync()` and `resolve()` in the plugin, the runner's summary and
conflict list):
- every link takes part; the four cases (only Glossa changed, only Any changed, both, neither);
- deletes never synced, and "Page removed in Any" with "Send again" or "Unlink";
- "Sync with Any now" in the plugin's card with "Last synced: …", and the same in My work when Any is usable;
- the sync when Glossa opens with its per-device switch (on by default), skipping quietly when Any isn't running;
- one item at a time, using `modifiedAt` to skip unchanged pages;
- a note open in the editor that sync updates reloads, or counts as changed in Glossa if it has unsaved edits.

## 5. Moving people over, and removing the Go connection

- **First start after the update:** install the built-in Any plugin. If the person had the Go connection on, turn the
  plugin on and carry over, in one migration:
  - the address, the space, and the pairing key (from its old credential-store name to the plugin's slot, then
    remove the old one);
  - every `any_links` row into `plugin_links` (device scope), keeping baselines so the first sync sees no false
    changes.
  It must be safe to run twice and must never lose a link. Leave `any_links` in place but unused for one release,
  and note its removal in the followups.
- Settings → Connections no longer lists Any; it is in Settings → Plugins. Remove and Add back work as T48 built
  them, and adding it back finds the same links when they were kept.
- **Then remove the Go connection** (`internal/connect/any`, its commands and its frontend files), once the ported
  tests pass against the plugin. Keep `fake-any` for tests.

## Tests

- **Go:** the host additions; the plugin's behaviour against `fake-any` on free loopback ports (everything T46's
  Tests section lists for Go, plus pairing, address finding and the typed address); the migration (with and without
  the old connection on, run twice, links and key carried over, old key removed); the guard test; the bundle check.
- **Frontend and e2e:** update `any.e2e.mjs` to the plugin, and add everything T46's Tests section lists for e2e:
  menus without Send to Any while it is off, the send dialog with supertag and properties, the saved choice, "Sync
  with Any now" with a summary and a conflict resolved, the sync when Glossa opens and its switch off, Remove and Add
  back keeping links.
- Screenshots at 1536×816 (the send dialog, the card, the summary and the conflict list), and one at about 800 px of
  the send dialog.
- Run only the files you touch while working, then the full suite once at the end. If the end run is cut off by
  time, rerun only the files that failed or weren't reached.

## Docs

- `docs/plugins.md` and `glossa.d.ts` for the host additions; the Any plugin's own `README.md`.
- `docs/privacy.md` (Any): what is sent (now properties too), what is read back, and that a sync runs when Glossa
  opens unless turned off.
- `docs/sources/any-api.md`: types, properties, kinds and value shapes, set-type and set-properties, rejections.
- The ADR 0017 addendum (Proposed), and followups for removing `any_links` and for Readwise (T50) and Obsidian (T51).

## Rules

- No real network. **Never contact the user's real Any**, not even to check the API: use the saved description and
  fakes on free loopback ports. Never use the user's real Glossa library.
- Keys go in the credential store, never in logs.
- Permissive licences only. If the bundling needs a new dev tool (for example esbuild, MIT), check its licence.
- Run `npm ci` in `frontend/` (and wherever you add a package file); no junctions.
- Run long commands with timeouts, and close every process you start, including `glossa-e2e.exe` and e2e node
  processes. Run one e2e process at a time.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist` or the API description file. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Commit after each step.
- Use `scripts\build.ps1` for any app build.
- Plain words in the interface; no blocking questions on the common path.
