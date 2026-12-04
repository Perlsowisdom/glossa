# T55a: Zotero as a plugin

Brief for one agent (Sonnet), 4 December 2026. Step 8 of ADR 0017's order of work. The user (28 November 2026):
Zotero becomes a plugin too. ADR 0017 says: "The citation engine and styles stay in the core; the plugin supplies
sources to it through a `cite` permission, so other reference managers could do the same."

T55 is split in two. **This part** adds the `cite` permission, writes the Zotero plugin, proves it with the Zotero
connection's behaviour tests, and moves people over. **T55b** (a separate, later agent) removes
`internal/connect/zotero` and its screens and updates the docs. Don't remove the Go connection here.

Read these first:
- `AGENTS.md` (including its Testing section);
- ADR 0017 with all addenda, ADR 0009 (network), ADR 0014 (connections);
- `internal/connect/zotero` (all of it, with `zotero_test.go`), `internal/connect/csljson`, `internal/cite`
  (especially `sources.go`, `commands.go`, `markdown.go`) and migration `0015_cite_items.sql`;
- `internal/plugin` (`manifest.go`, `apis.go`, `net.go`, `loopback.go`, `prepare_readwise.go` and
  `prepare_obsidian.go` as the pattern for moving people over), `plugins/readwise/` and `plugins/any/` (a key, a local
  app on loopback), `plugins/build.mjs`; `docs/plugins.md`, `docs/glossa.d.ts`;
- `frontend/src/citepicker.ts` and `frontend/src/connectionentries.ts`.

Commit after each step.

## 1. The `cite` permission (host)

- A plugin with `cite` supplies citable sources to the core: list (a page at a time), search, collections, and one
  item as CSL-JSON. Design the calls in `glossa.d.ts`, for example a `cite` handler the plugin registers.
- **The core keeps everything about citing:** the citation engine, styles, the `cite_items` kept copies, the picker
  and the `[@prefix:key]` syntax. The plugin only answers questions.
- Every CSL-JSON a plugin returns goes through `csljson`'s checks (size limits, known fields) before the core keeps or
  renders it. A plugin cannot write to `cite_items` or anything else directly.
- **Existing documents must keep working.** Keys stay `zotero:<item key>`; kept copies in `cite_items` stay valid and
  are still used when Zotero can't be reached. A source's prefix is the plugin's id; refuse an id that clashes with the
  core's own prefixes (`lib`, `bible`, `manual`).
- `internal/cite/sources.go` asks the active `cite` plugins instead of the `zotero.*` commands. Keep its behaviour:
  kept items first, search, the "kept" mark, refresh asking only whether the library changed.
- Record it in a dated "Addendum (Proposed)" to ADR 0017.

## 2. The Zotero plugin

- TypeScript under `plugins/zotero/`, bundled into `internal/plugin/builtin/`, with the same bundle check.
- Permissions: `cite`, `secret` (the zotero.org key), `settings`, `net:api.zotero.org`, and `net:loopback:23119`
  for the Zotero app on this computer. Nothing else.
- Same behaviour as the Go connection: the local app first, then zotero.org with the key; user and group libraries;
  `Backoff` and `Retry-After` respected; the same plain error sentences; collections; paging.
- A settings card (or page, as T63a built it) with the same fields and status lines as today's Zotero card.

## 3. Moving people over

On the first start after the update: if the Zotero connection was set up, turn the plugin on with the same settings,
move the key from its credential-store name to the plugin's slot (and remove the old one), and turn the old
connection off. Kept copies stay. Safe to run twice and on every device. Follow `prepare_readwise.go`.

## Tests

- **Go:** the `cite` permission (CSL-JSON checked; no direct writes; a clashing prefix refused); the Zotero behaviour
  tests from `zotero_test.go` ported to the plugin against the same fake servers (`httptest`); a document citing
  `zotero:KEY` renders the same before and after the move, including from a kept copy with Zotero unreachable; the
  migration (set up and not, run twice). Run `go test ./internal/plugin/... ./internal/cite/...` and other packages you
  touch, not everything. Some tests skip on this PC but run on CI; don't rely on a skip.
- **e2e:** one check: with a fake Zotero, insert a citation from the picker and see it rendered. Run only that file.
- No unit tests for wording.

## Rules

- **No real network**: fake servers only; never call zotero.org or the user's real Zotero app or library. Never use
  the user's real Glossa library or keys.
- Never weaken the install screen, "Not reviewed", the permission approval or the plugin limits.
- Permissive licences only.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Run long commands with timeouts, and close every process
  you start, including `glossa-e2e.exe` and e2e node processes. One e2e process at a time. Never the full e2e suite.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist` (if an e2e build rewrites it, leave it uncommitted). Don't push. Never `git stash`.
  Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
- Finish with a short report: commits, the `cite` calls, what moves over and how, test results, differences from
  today, and what T55b must remove and document.
