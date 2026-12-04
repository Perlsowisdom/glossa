# T57b: Docs for highlight import and export

Brief for one agent (Haiku), 4 December 2026. Start only after T57a is merged. Read T57a's brief and its merge commit
message first.

Read these first: `AGENTS.md`; `docs/tasks/T57a-readium-annotations.md`; ADR 0018 and T57a's addenda;
`docs/plugins.md`, `docs/glossa.d.ts`, `docs/privacy.md`, the help text for highlights in `frontend/src`,
`docs/e2e-scope.md`, `docs/tasks/followups.md`.

## What to do

1. A short user guide section (where highlights are documented today, or a new `docs/highlights.md`): the six
   colours and four styles, Export highlights and Import highlights, what "Couldn't place" means and what to do about
   it, and that a file can go to and from other reading apps that use the format.
2. `docs/plugins.md`: how a plugin reads highlights in this shape and hands them to Glossa to place, with a short
   example matching `glossa.d.ts`.
3. `docs/privacy.md`: import and export are files the person chooses; nothing is sent anywhere.
4. The in-app help for highlights: one line about Export and Import.
5. `docs/e2e-scope.md` and `docs/tasks/followups.md`: what T57a left for later; remove the T57 entry.

## Rules

- Docs and help text only. Don't change Go code or behaviour. If the docs can't be right without a code change, stop
  and say so.
- `docs/plugins.md` and `docs/glossa.d.ts` are sent to the assistant as its plugin-writing guide, which must stay under
  48 KB (it was 46.5 KB on 4 December). Keep what you add to them short, and run
  `go test ./internal/assistant/ -run TestTheGuideLoadsOnlyWhenAskedAndStaysSmall`. The user guide for highlights can
  be as long as it needs, in its own file.
- Run `npx tsc --noEmit` and `npx vitest run` if you touch frontend files. No new tests.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Plain words.
