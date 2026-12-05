# T56b: Docs for the Calibre plugin

Brief for one agent (Haiku), 4 December 2026. Start only after T56a is merged. Read T56a's brief and its merge commit
message first.

Read these first: `AGENTS.md`; `docs/tasks/T56a-calibre-plugin.md`; ADR 0017's T56a addendum; `docs/plugins.md`,
`docs/privacy.md`, `docs/highlights.md`, `plugins/calibre/README.md`, `docs/e2e-scope.md`, `docs/tasks/followups.md`.

## What to do

1. `plugins/calibre/README.md`: how to start Calibre's content server, the two ways (server, or a library folder for
   books only), adding books, highlights both ways, and what Calibre doesn't allow.
2. `docs/privacy.md`: a Calibre section: what the plugin reaches (only Calibre on this computer, at the port the
   person gives), when, and that it never writes to a Calibre library folder.
3. `docs/plugins.md`: one line for the `books.add` permission, kept short (the assistant's guide is capped; run
   `go test ./internal/assistant/ -run TestTheGuideLoadsOnlyWhenAskedAndStaysSmall`). `docs/highlights.md`: a line
   on Calibre.
4. `docs/e2e-scope.md` and `docs/tasks/followups.md`: what T56a left for later.

## Rules

- Docs only. Don't change code or behaviour. If the docs can't be right without a code change, stop and say so.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Plain words.
