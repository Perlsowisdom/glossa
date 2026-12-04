# T55b: Remove the Go Zotero connection

Brief for one agent (Haiku), 4 December 2026. Start only after T55a (the Zotero plugin) is merged. Read T55a's brief
and its merge commit message first.

Read these first: `AGENTS.md`; `docs/tasks/T55a-zotero-plugin.md`; ADR 0017's T55a addendum; the T51b commits that
removed `internal/connect/obsidian` (`git log --oneline -- internal/connect/obsidian`), as the pattern to follow.

## What to do

1. Remove `internal/connect/zotero`, its registration in `internal/command/all/all.go`, and the `zotero.*` commands.
   Keep `internal/connect/csljson` (the core uses it), the `cite_items` table and T55a's migration code (it goes one
   release later).
2. Remove the frontend files only the Go connection used (its card, words and entries in `connections.ts`,
   `connectwords.ts`, `connectionstate.ts`, `connectionentries.ts` and anything else that imports them). If something
   shared is then used by nothing, remove it too. If Settings → Connections has nothing of its own left, make it say
   plainly that connections are plugins now, with a link to Settings → Plugins; the full Settings redesign is T64.
3. If `internal/connect` (the connection service, `syncrun`) is now used by nothing but plugins, list what could go in
   your report; remove only what nothing calls.
4. Docs: `docs/privacy.md` (the Zotero section describes the plugin: what it reaches and when), the plugin's
   `README.md` if T55a left it thin, `docs/e2e-scope.md`, and `docs/tasks/followups.md` (what T55a left; add "Remove
   T55a's migration one release after the Zotero plugin shipped").
5. Check: `go build ./...`, `go vet ./...`, `npx tsc --noEmit`.

## Tests

- Run `go test` for the packages you touched and `npx vitest run`. Delete tests of removed code; don't add new ones.
- Run only T55a's e2e file, once. If the e2e build rewrites `frontend/dist`, leave it uncommitted.

## Rules

- Don't change the plugin, the host or the citation engine. If something only works by changing them, stop and say so.
- No real network; never use the user's real Glossa library, Zotero or keys.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Close every process you start, including `glossa-e2e.exe`
  and e2e node processes.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Plain words in the interface.
