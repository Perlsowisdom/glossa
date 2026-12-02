# T50b: Remove the Go Readwise connection

Brief for one agent (Haiku), 2 December 2026. Start only after T50a (the Readwise plugin) is merged. Read T50a's
brief and its merge commit message first.

Read these first: `AGENTS.md`; `docs/tasks/T50a-readwise-plugin.md`; the T49 commit that removed
`internal/connect/any` (search `git log --oneline -- internal/connect/any`), as the pattern to follow.

## What to do

1. Remove `internal/connect/readwise` and its registration, and the `readwise.*` commands. Keep the `readwise_sources`
   and `readwise_highlights` tables and migration 0018 (they go one release later).
2. Remove the frontend Go-connection files: `frontend/src/views/readwisecard.ts`, `readwisewords.ts` and its test, and
   their entries in `connectionentries.ts` and anywhere else that imports them. The plugin's card replaces them.
3. Update docs:
   - `docs/privacy.md`: the Readwise section now describes the plugin (what is sent: the token; what is read: highlights;
     that it runs only when the person imports);
   - `plugins/readwise/README.md` if T50a left it thin;
   - `docs/tasks/followups.md`: remove the Readwise line under "Any plugin (T49)" and add "Remove the
     `readwise_sources` and `readwise_highlights` tables one release after the Readwise plugin shipped."
4. Check nothing else refers to the removed code: `go build ./...`, `go vet ./...`, `npx tsc --noEmit`.

## Tests

- Run `go test` for the packages you touched and `npx vitest run`. Delete tests of removed code; don't add new ones.
- Run only the e2e file T50a added or changed for Readwise, once.

## Rules

- Don't change the plugin or the host. If something only works by changing them, stop and say so in your report.
- No real network; never use the user's real Glossa library.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Close every process you start, including `glossa-e2e.exe`
  and e2e node processes.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
