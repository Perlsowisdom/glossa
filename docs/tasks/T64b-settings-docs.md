# T64b: Docs for the Settings redesign

Brief for one agent (Haiku), 6 December 2026. Start only after T64a is merged. Read T64a's brief
(`docs/tasks/T64a-settings-redesign.md`) and its merge commit message first.

Read these first: `AGENTS.md`; `frontend/src/views/settings.ts` as merged; `docs/e2e-scope.md`;
`docs/tasks/followups.md`.

## What to do

1. Find every place in `docs/`, `README.md`, `plugins/*/README.md` and the frontend's help text that names a Settings
   page or path that changed ("Settings → Connections", "Privacy" switches that moved to Free books, Model now
   "Assistant model", Browse now "Find new plugins", the problem log now on About). Change each to the new name or
   place. Grep for `Settings →`, `Connections`, `Browse`, `problem log`.
2. `docs/plugins.md`: only if it names a changed page. Keep it short: the assistant's guide (`docs/plugins.md` plus
   `docs/glossa.d.ts`) must stay under 48 KB. Run `go test ./internal/assistant/ -run TestTheGuideLoadsOnlyWhenAskedAndStaysSmall`.
3. If any `plugins/*/README.md` changes, run `npm run build` inside `plugins/` and commit the rebuilt bundle (the
   READMEs are copied into `internal/plugin/builtin/`), then run `go test ./internal/plugin/ -run TestTheShippedBundleIsTheBuildOfItsSource`.
4. `docs/e2e-scope.md`: the Settings rows as T64a left them. `docs/tasks/followups.md`: close the "Settings nav at
   800 px" item and the T64 item, and add anything T64a left for later.

## Rules

- Docs and help text only. Don't change behaviour. If the docs can't be right without a code change, stop and say so.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- No new tests, no e2e runs. Plain words.
