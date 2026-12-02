# T52b: Settings → Sync chooses a sync plugin; tidy up

Brief for one agent (Haiku), 2 December 2026. Start only after T52a (device sync as a plugin) is merged. Read T52a's
brief and its merge commit message first.

Read these first: `AGENTS.md`; `docs/tasks/T52a-sync-plugin.md`; ADR 0017's device-sync section and its T52a
addendum; `frontend/src/views/settings.ts` (the Sync page) and the files it uses for sync; `internal/sync/commands.go`.

## Notes from T52a (merged 2 December 2026, 7dc94bf)

- The direct folder paths to remove are in `internal/sync/commands.go`: `NewFolder` in `transport()`, `setup`'s
  fallback, and `preview` of a folder not yet set up (make preview go through the plugin, read-only).
- `FolderTransport` stays as the tests' reference transport only if that is simplest; T52a runs the whole suite on
  both (`TestMain`, `GLOSSA_SYNC_TRANSPORT`). Dropping the folder pass is fine; keep the `testTransport` parameter.
- **Removing the folder-sync plugin after the move** loses its folder setting, so the next sync says it is not
  installed. Make getting back one step: Settings → Sync says so plainly and offers "Add Folder sync back and choose
  the folder" (or the same in one dialog). Password and history must still be kept.
- Settings → Privacy lists only `connection` plugins; list `sync` plugins there too.
- The "Sync" kind badge is already in `frontend/src/views/plugins.ts`.

## What to do

1. **Settings → Sync** shows which sync plugin carries the files ("Folder sync" by default) and, when more than one
   sync plugin is installed, lets the person choose one. Switching keeps the password and history, as T52a built it;
   say so in one plain line. Choosing the folder moves to the sync plugin's own settings, linked from here. Keep
   everything else on the page (password, devices, conflicts, books) where it is.
2. **Core tidy-up:** remove code paths that only the old direct folder sync used and that nothing calls any more
   (`go vet` and a search will show them). Keep `FolderTransport` if the sync tests still use it as their reference
   transport; otherwise follow T52a's report.
3. **Docs:** `docs/privacy.md` (sync: the plugin only sees encrypted files and their names), `docs/plugins.md` (the
   sync kind, if T52a left it thin), the folder-sync plugin's `README.md`, `docs/tasks/followups.md` and
   `docs/e2e-scope.md`.
4. Check: `go build ./...`, `go vet ./...`, `npx tsc --noEmit`.

## Tests

- Run `go test ./internal/sync/... ./internal/plugin/...` and `npx vitest run`. Delete tests of removed code; don't
  add wording tests.
- Run only `frontend/e2e/sync.e2e.mjs`, once. If the e2e build rewrites `frontend/dist`, leave it uncommitted.
- A screenshot at 1536×816 of Settings → Sync.

## Rules

- Don't change the sync engine, encryption, merge or bin rules, the plugin or the host. If something only works by
  changing them, stop and say so in your report.
- No real network; never use the user's real Glossa library, sync folder or password.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Close every process you start, including `glossa-e2e.exe`
  and e2e node processes.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Plain words in the interface.
