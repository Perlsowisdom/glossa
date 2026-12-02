# T50a: Readwise as a plugin

Brief for one agent (Sonnet), 2 December 2026. Step 3 of ADR 0017's order of work. The plugin host (T48) and the Any
plugin (T49, T49a) are merged; follow the Any plugin's layout and build, and don't rewrite the host.

T50 is split in two. **This part** builds the plugin, ports the behaviour tests and moves people over. **T50b**
(a separate, later agent) removes the Go connection and its frontend files and updates the docs. Don't remove
`internal/connect/readwise` or the Readwise card here.

Read these first:
- `AGENTS.md` (including its Testing section);
- ADR 0017 with its accepted T48 and T49 addenda; ADR 0014's Readwise parts;
- `docs/plugins.md`, `docs/glossa.d.ts`, `internal/plugin` (manager, commands, manifest, `builtin/`), `plugins/any/`
  and `plugins/build.mjs`, `internal/connect/connect.go` (`Syncer`);
- all of `internal/connect/readwise` and its tests, `internal/store/migrations/0018_readwise.sql`,
  `frontend/src/views/readwisecard.ts`, `readwisewords.ts`;
- the T49 migration code for Any (how `any_links` moved into `plugin_links`) as the pattern for step 3.

Commit after each step.

## 1. What the host still needs

Readwise is reached at `https://readwise.io` with a token. Check what the host already gives (`net:<host>`, `secret`,
`settings`, `links`, `items.read`/`items.write`, `sync`, forms, notices) and add only what is missing, as a general
feature any plugin could use, in `docs/plugins.md` and `glossa.d.ts`. Likely candidates, only if truly missing:
- honouring `Retry-After` (a plugin timer or a host-side wait on 429);
- a way for tests to point a declared host at a fake on loopback, never reachable from outside tests (today's
  `GLOSSA_READWISE_URL` is loopback-only; keep that guarantee);
- `links` in **synced** scope (Readwise links sync between devices today, unlike Any's).

Record what you added in a dated "Addendum (Proposed)" to ADR 0017. If nothing was needed, say so in one line there.

## 2. The Readwise plugin, matching today's behaviour

- TypeScript under `plugins/readwise/`, bundled by `plugins/build.mjs` into `internal/plugin/builtin/readwise/`, with
  the same shipped-bundle-matches-source check as Any.
- `plugin.json` asks for: `net:readwise.io`, `secret` (the token), `settings`, `links` (synced), `items.read`,
  `items.write` and `sync`. It says in its `sends` sentence that only the token is sent, and highlights are read.
- It does everything the Go connection does today, with the same words:
  - the token check;
  - the preview (counts, matches, notes to make or update) and the import, one note per source, attached to the library
    book when title and author match (port `match.go` faithfully, including the ambiguous case);
  - incremental imports using `updatedAfter`, and "Import everything again", which also takes out highlights deleted in
    Readwise;
  - a note edited in Glossa is never overwritten: it goes to the conflict list with Use Readwise's text / Keep mine
    (stop updating) / Keep both;
  - a note the person deleted is not made again;
  - "Last imported" and the status, without the network.
- Join the shared sync runner: "Import from Readwise now" in the plugin's card uses the runner's one summary, "Needs
  you" list and "Last synced". Readwise is import-only, so the runner never sends anything to Readwise.
- Port the Go tests in `readwise_test.go` and `match_test.go` to run against the plugin with a fake Readwise on a free
  loopback port. Keep the cases that test behaviour; drop ones that only repeat another.

## 3. Moving people over

On the first start after the update, the built-in Readwise plugin is installed. If the person had the Go connection
on, turn the plugin on and carry over, in one migration:
- the token (from its old credential-store name to the plugin's `secret` slot, then remove the old one);
- the last-import time;
- every `readwise_sources` row and its `readwise_highlights` rows into `plugin_links` (synced), keeping `state`,
  `body_hash` and the highlight blocks, so the first import sees no false changes and kept/removed notes stay so.

It must be safe to run twice, on two devices that both have the synced tables, and must never lose a link. Leave the
old tables in place, unused, for one release. Settings → Connections no longer lists Readwise once the plugin is
installed; it appears in Settings → Plugins.

## Tests

- **Go:** the host additions; the plugin against the fake (the ported cases); the migration (connection on and off,
  run twice, token moved and old one removed, kept and removed states carried); the bundle check. Run only the
  packages you touch.
- **e2e:** one check in the existing `plugins` or a new `readwise` file: turn Readwise on, enter a token, import from a
  fake Readwise, see the summary, settle one conflict. The old `fake-readwise.mjs` was deleted in T62; restore it from
  git history if useful. Run only that file.
- No unit tests for wording. A screenshot at 1536×816 of the card with a summary and a conflict.

## Rules

- No real network: never contact readwise.io; use fakes on free loopback ports. Never use the user's real Glossa
  library or token.
- Keys go in the credential store, never in logs.
- Permissive licences only.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Run long commands with timeouts, and close every process
  you start, including `glossa-e2e.exe` and e2e node processes. One e2e process at a time.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
- Finish with a short report: commits, what the host gained, what moved, and anything T50b must know to remove the Go
  connection.
