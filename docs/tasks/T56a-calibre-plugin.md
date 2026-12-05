# T56a: Calibre as a plugin

Brief for one agent (Sonnet), 4 December 2026. Step 9 of ADR 0017's order of work. The user (28 November 2026):
Calibre becomes a plugin, with "books, and highlights in both directions where Calibre allows". ADR 0017: "It is
reached through Calibre's own content server (`net:loopback`) or a library folder; the details go in its brief."
T57 (highlights in the Readium Annotations format) is merged, so highlights move through that format.

T56 is split in two. **This part** builds the host additions, the plugin and its tests. **T56b** (a separate, later
agent) writes the docs.

Read these first:
- `AGENTS.md` (including its Testing section);
- ADR 0017 with all addenda (especially T57a's plugin calls `items.annotations` and `items.placeAnnotations`),
  ADR 0018, ADR 0009 (network), ADR 0007 (clean room), ADR 0003 (licences);
- `internal/plugin` (`manifest.go`, `apis.go`, `net.go`, `loopback.go`, `items.go`), `plugins/any/` and
  `plugins/zotero/` (a local app on loopback, settings, a key), `plugins/build.mjs`, `docs/plugins.md`,
  `docs/glossa.d.ts`;
- how a book is added to the library today (`internal/library`: the add-book path, formats, metadata, duplicates);
- `internal/annotations` and `internal/reader/exchange*.go`.

Commit after each step.

## How Glossa reaches Calibre

- **The content server** (Calibre → Connect/share → Start the content server; default port 8080, the person can change
  it). Read its JSON API from Calibre's own documentation (you may read calibre-ebook.com's manual; no other network
  read). Books: list, search, metadata, cover, and downloading a book file. Highlights: the annotations the Calibre
  viewer keeps, read and, where the server allows, written back. If the server asks for a user name and password,
  they go in the plugin's `secret`.
- **A library folder, read-only, books only.** Each book's folder holds its files and a `metadata.opf`; reading those
  needs no database. Glossa never writes to a Calibre library folder (Calibre owns `metadata.db`). Say plainly that
  highlights need the content server.

## 1. Host additions

- **Adding a book.** A plugin can't add books today. Add a narrow capability (for example a `books.add` permission,
  shown plainly on the install screen) that hands Glossa a downloaded book file (through a byte handle, as the sync
  kind does, never a JS string) and its metadata; Glossa adds it through the same path as adding a book by hand,
  with the same format checks, size limits and duplicate rule. A plugin cannot change or remove books.
- **Remembering which Calibre book is which library book** uses the plugin's `links`.
- Record it in a dated "Addendum (Proposed)" to ADR 0017.

## 2. The Calibre plugin

- TypeScript under `plugins/calibre/`, bundled into `internal/plugin/builtin/`, with the same bundle check.
- Permissions: `net:loopback:<port>` (the person's port; follow how Any handles a chosen port), `folder` (only if the
  person picks the folder way), `books.add`, `items.read`, `items.write`, `links`, `settings`, `secret`, `sync`.
- **Books:** browse and search Calibre's library from the plugin's page (a declared dialog), and "Add to Glossa"
  for chosen books (the EPUB or PDF Calibre has; say plainly when a book has no format Glossa reads).
- **Highlights both ways** (content server only): Calibre's viewer annotations → Readium annotations →
  `items.placeAnnotations` on the linked library book; Glossa's highlights (`items.annotations`) → Calibre, where the
  server allows writing. Join "Sync now" with the shared change rule and conflict list, like the other plugins.
  Keep each side's original colour in the plugin's link data so a round trip is exact (ADR 0018).
- Same plain error sentences as the other plugins: Calibre not running, the server off, a wrong password.

## Tests

- **Go:** `books.add` (adds through the normal path; refuses an unknown format, an oversized file and a plugin
  without the permission; can't change or remove); the plugin against a fake content server (`httptest`) that serves
  a small fixture library with one EPUB and a few annotations: list, add a book, highlights in and out, a second sync
  adds nothing, a conflict goes to the list; the folder way against a fixture folder (books only, nothing written).
  Run only the packages you touch. Make tests portable (CI runs Linux, macOS and Windows, on slower machines).
- **e2e:** one check: with the fake server, add a book from Calibre and see a Calibre highlight on it. Run only that
  file.
- No unit tests for wording. A screenshot at 1536×816 of the plugin's book list.

## Rules

- **No real network and never the user's real Calibre**: fake servers and fixture folders only. Never connect to a
  real content server on this PC (port 8080 or any other), never open the user's Calibre library folder, and never
  use the Calibre MCP tools. Never use the user's real Glossa library or keys.
- **Clean room for Calibre's code:** Calibre is GPL. Use only its documented API and file layout; don't copy or
  translate its code. Glossa stays permissive.
- Never weaken the install screen, "Not reviewed", the permission approval, the plugin limits or the bin rules.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. After changing plugin sources, run `npm run build` inside
  `plugins/`. Run long commands with timeouts, and close every process you start, including `glossa-e2e.exe` and e2e
  node processes. One e2e process at a time. Never the full e2e suite.
- `docs/plugins.md` and `docs/glossa.d.ts` feed the assistant's plugin guide, capped at 48 KB (47.0 KB now): keep
  additions to them short and run `go test ./internal/assistant/ -run TestTheGuideLoadsOnlyWhenAskedAndStaysSmall`.
- Run `go vet ./...` before you finish (it catches import cycles that a single package's tests miss).
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist` (if an e2e build rewrites it, leave it uncommitted). Don't push. Never `git stash`.
  Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
- Finish with a short report: commits, the Calibre API calls used (from its manual), the host additions, how
  highlights map each way, test results, differences from the ADR, and what T56b must document.
