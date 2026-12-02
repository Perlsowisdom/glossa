# T51b: Remove the Go Obsidian connection

Brief for one agent (Haiku), 2 December 2026. Start only after T51a (the Obsidian plugin) is merged. Read T51a's brief
and its merge commit message first.

Read these first: `AGENTS.md`; `docs/tasks/T51a-obsidian-plugin.md`; the T50b commits that removed
`internal/connect/readwise` (search `git log --oneline -- internal/connect/readwise`), as the pattern to follow.

## What to do

1. Remove `internal/connect/obsidian`, its registration in `internal/command/all/all.go`, and the `obsidian.*`
   commands. Keep the `obsidian_links` table and its migration, and the T51a migration code (they go one release
   later).
2. Remove the frontend Go-connection files: `frontend/src/views/obsidiancard.ts`, `obsidianaction.ts`,
   `obsidianwords.ts` and any test of them, and their entries in `connections.ts`, `connectwords.ts`,
   `connectionstate.ts` and anywhere else that imports them. If something shared (such as `excerpt.ts`) is then used
   by nothing, remove it too.
3. Update docs:
   - `docs/privacy.md`: the Obsidian section now describes the plugin (nothing leaves this computer; it reads and
     writes only the chosen vault folder; it runs only when the person sends or syncs);
   - `plugins/obsidian/README.md` if T51a left it thin;
   - `docs/tasks/followups.md`: remove the Obsidian line about joining the sync runner, and add "Remove the
     `obsidian_links` table one release after the Obsidian plugin shipped."
   - `docs/e2e-scope.md` if it still names the Go connection.
4. Check nothing else refers to the removed code: `go build ./...`, `go vet ./...`, `npx tsc --noEmit`.

## Tests

- Run `go test` for the packages you touched and `npx vitest run`. Delete tests of removed code; don't add new ones.
- Run only `frontend/e2e/obsidian.e2e.mjs`, once. If the e2e build rewrites `frontend/dist`, leave it uncommitted.

## Rules

- Don't change the plugin or the host. If something only works by changing them, stop and say so in your report.
- No real network; never use the user's real Glossa library or Obsidian vault.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Close every process you start, including `glossa-e2e.exe`
  and e2e node processes.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
