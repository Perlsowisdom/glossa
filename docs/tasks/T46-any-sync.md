# T46: Any two-way sync, supertags and properties; hide Send to for connections that are off

Brief for one agent (Sonnet), 28 November 2026. **On hold:** if ADR 0017 is accepted, part 1 moves into T48 (plugin host) and parts 2 and 3 into T49 (Any as the first plugin). After T45 the user asked for three things:

1. "There shouldn't be send to options for connections that are not active."
2. "There were no properties exported or supertags applied to the sent Any page. You should give me the option to
   add a supertag to a page that's being sent, then let me connect the relevant information into the properties
   that exist in that supertag."
3. "Any's sync should be both ways too. Once a page is sent to Glossa or sent to Any, they should remain linked.
   There should be a button to manually refresh, and at the start of each session, all the linked notes are
   automatically updated."

A "supertag" is what Any's API calls a **type**: a page has one type, and the type declares its properties.

Read these first:
- `AGENTS.md`;
- ADR 0014 with all its addenda (T40c Any, T44, T45, Readwise, Obsidian);
- `docs/sources/any-api.md` and `docs/privacy.md` (the Any section);
- all of `internal/connect/any`, `internal/connect/syncutil`, `internal/connect/connect.go` and `service.go`;
- `frontend/src/anyaction.ts`, `anywords.ts`, `obsidianaction.ts`, `views/anycard.ts`, the Connections part of
  `views/settings.ts`, and every place a note's or sermon's ⋯ menu or My work adds a connection entry;
- `frontend/e2e/any.e2e.mjs`, `fake-any.mjs` and the Obsidian and Readwise e2e files.

The API description is at
`C:\Users\perlj\AppData\Local\Claude-Data\claude_pzs8sxrjxfjjc\side-session-notes\local_aaaf0e21-ee22-40b9-beab-ce8952ca21c1\any-openapi.json`.
Work from it. Don't commit it.

## 1. Connection entries only when the connection is usable

- Today `anyHook` and `obsidianHook` always add "Send to Any" and "Send to Obsidian" to the menu, and only say "not
  ready" when pressed. Instead, **leave the entry out** unless the connection is usable:
  - **Any:** on and paired.
  - **Obsidian:** on with a vault and no problem.
  - **Readwise, Zotero:** on (and, where it applies, with a key).
- The same goes for every import or connection entry elsewhere: "Import from Any…" in My work, Obsidian and
  Readwise imports, and Zotero entries in the editor.
- The menu is built at once and refreshed when the page opens. Make sure it is rebuilt after the refresh, so an
  entry appears or disappears without reopening the page. It must also change when a connection is turned on or
  off, or Any is paired or unpaired, while a note is open. Use one shared helper, not a copy per connection.
- Settings → Connections stays the place to turn a connection on.

## 2. Supertag and properties when sending to Any

**What the API offers** (confirm every detail from the description; these are the coordinator's reading):
- `GET /spaces/{spaceId}/types` returns the types. Ignore the built-in system types (any, spaceIndex, type,
  collection). Offer "Plain page" (type id `page`) plus the space's own types.
- `GET /spaces/{spaceId}/types/{typeId}/properties` returns `{properties: [PropertyDef]}`. A `PropertyDef` has `id`,
  `name`, `kind`, `scope`, `xKey`, `xFormat`, `required`, and nested `properties` or `items`.
- `POST /spaces/{spaceId}/objects` takes `type` and `initialProperties`. On creation, properties are keyed by type id,
  then property id, as in real records (`record[typeId][propId]`).
- `POST /spaces/{spaceId}/properties/{objectId}/type/{typeId}` sets the type of an existing page.
- `POST /spaces/{spaceId}/properties/{objectId}/set/{typeId}` takes `{patch: {...}}` and sets that type's properties.
- `GET /spaces/{spaceId}/properties/{objectId}` returns `{record}`.
- Write replies are `ModifyResult` with `rejections: [{opIndex, reason, ...}]`. **Check `rejections` even on a 200**,
  and show any as plain words ("Any didn't accept Passages: …"), never silently.

**What to build:**
- **Send dialog.** "Send to Any" opens a small dialog with:
  - the space (as now);
  - **Supertag:** a list of the space's types, "Plain page" first;
  - for the chosen type, its properties, each with a list of Glossa fields that fit its kind, or "Leave empty".
- **Glossa fields to offer:** title, passages (as text, e.g. "John 3:16; Rom 8:1"), tags, created, updated, and for
  a sermon: preached date, place, series, and the sermon's other details fields if they exist. Also "Link back to
  Glossa" if Glossa has such a link.
- **Fitting kinds.** Match a Glossa field to a property only when the kinds fit: text to text; dates to a date
  property; tags to a multi-select or tag property, by option name, using only options that already exist; numbers
  to number. Work out the property kinds and value shapes from the description, write them in
  `docs/sources/any-api.md`, and leave out any kind you can't map safely.
- **Never create** types, properties or select options. Never call type, property, part or dataset write routes
  (`POST`/`PATCH`/`DELETE` under `/types`, `/collections/.../properties`).
- **Remember** the choice per space and type, per device (a `connect.any.*` setting). The next send to that type is
  then prefilled and needs no dialog: "Send to Any" sends at once with the saved choice, and the dialog has a
  "Change supertag and properties…" line.
- **A linked page** keeps its type. Each update also updates the mapped properties. Changing the supertag of an
  already-linked page is allowed from the dialog: call the set-type route, then set properties.
- Record the type and the mapping in the link (extend `any_links` with a migration, per device as now).
- The title: work out from the description whether `any.name` can be set through the properties route (for example
  `set/any` with `{patch: {name}}`) without touching schema. If so, send renames, and remove the T45 "renames aren't
  sent" limit. If not, say so in the ADR addendum.

## 3. Two-way sync for linked items

- **Linked stays linked.** Every note or sermon sent to Any, and every page imported from Any, keeps its
  `any_links` row (as now) and takes part in sync.
- **Sync all.** One command, `any.sync`, goes through every link in the paired space and compares each side with
  the last sync using `syncutil`, as `any.send` and `any.import` do for one item:
  - only Glossa changed: update the page (text, mapped properties, title if possible);
  - only Any changed: update the note or sermon (text, title, and the mapped properties read back into their
    Glossa fields where that is safe: passages, tags, dates; skip what doesn't parse, and say so);
  - both changed: change nothing and add the item to a **conflict list**;
  - unchanged: nothing.
- **Conflicts.** After a sync, show one summary: "Synced 12 with Any: 3 updated in Any, 2 updated here, 1 needs
  you". "Needs you" opens a list where each item has the same three choices as today (keep Glossa's, keep Any's,
  keep both). Never one dialog per item at start.
- **Deletes are never synced.**
  - A page that is gone or in Any's bin: mark the link "Page removed in Any", and offer "Send again" or "Unlink" in
    the list. Never delete the Glossa item.
  - A Glossa item in Glossa's bin, or deleted: skip it and never touch the Any page.
- **Button.**
  - A "Sync with Any now" button in Settings → Connections → Any, showing "Last synced: …".
  - The same command in My work next to "Import from Any…", shown only when Any is usable (part 1).
- **At the start of each session**, once the app has opened and the library is loaded, run `any.sync` once in the
  background if Any is on and paired:
  - If Any isn't running, skip quietly and note it in the card ("Any wasn't open when Glossa started").
  - It must never block the start, never show a dialog, and show at most one small notice when it finishes with
    changes or conflicts.
  - Add a per-device switch, "Sync with Any when Glossa opens", **on by default**.
- **One sync at a time.** A second press while a sync runs does nothing ("Already syncing"). A note open in the
  editor that sync updates must reload its text, or, if it has unsaved changes, be treated as changed in Glossa.
- **Rate.** Go one item at a time, with the existing rate-limit handling. Fetch only what's needed: use the query's
  `modifiedAt` to skip pages unchanged since the last sync before reading their Markdown.
- **Shared part.** Build the start-of-session runner and the sync summary and conflict list so Obsidian and Readwise
  can join later through the same `connect` interface (an optional `Syncer` interface, like `DisableHook`). Don't
  add Obsidian or Readwise sync now; note it in the followups.

## Tests

- **Go:**
  - The fake Any gains types with properties of several kinds, the set-type and set-properties routes (with a way
    to return a rejection), and `GET properties/{id}`.
  - Cover:
    - sending with a type and mapped properties;
    - a kind mismatch left out;
    - a rejection shown;
    - an update re-sending properties;
    - a supertag change;
    - a rename if supported;
    - `any.sync` with each of the four cases, the conflict list, a binned page, a Glossa item in the bin, a
      skipped unchanged page;
    - sync skipped while unpaired or when Any isn't running;
    - no request ever to a type, property, part or dataset write route, `/auth`, `/shutdown` or any `DELETE`
      (extend the T45 guard test).
- **Frontend and e2e:**
  - Menus without Send to Any or Obsidian while those are off, and with them when on, changing without reopening
    the note.
  - The send dialog with supertag and properties.
  - The saved choice used on the next send.
  - "Sync with Any now" with the summary and a conflict resolved.
  - The start-of-session sync against the fake (and its switch off).
  - Screenshots at 1536×816.
- Run only the files you touch while working, then the full suite once at the end.

## Docs

- `docs/sources/any-api.md`: types, properties, kinds and value shapes, set-type and set-properties, rejections.
- `docs/privacy.md` (Any): what is sent (properties now), what is read back, and that a sync runs when Glossa opens
  unless turned off.
- A dated "Addendum (Proposed)" to ADR 0014 for this task, and a short followups note for Obsidian and Readwise sync.

## Rules

- No real network. **Never contact the user's real Any**, not even to check the API: use the saved description and
  fakes on free loopback ports. Never use the user's real Glossa library.
- Keys go in the credential store, never in logs.
- Permissive licences only.
- Run `npm ci` in `frontend/`; no junctions.
- Run long commands with timeouts, and close every process you start, including `glossa-e2e.exe` and e2e node
  processes.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist` or the API description file. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Commit after each part.
- Use `scripts\build.ps1` for any app build.
- Plain words in the interface; no blocking questions on the common path.
