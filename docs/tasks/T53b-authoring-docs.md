# T53b: Docs for plugins and themes written by the assistant

Brief for one agent (Haiku), 3 December 2026. Start only after T53a is merged. Read T53a's brief and its merge commit
message first.

Read these first: `AGENTS.md`; `docs/tasks/T53a-assistant-authoring.md`; ADR 0017's T53a addendum; `docs/plugins.md`,
`docs/themes.md`, `docs/privacy.md` (the assistant section); the in-app help for the assistant (search `frontend/src`
for the assistant's help or keyboard text).

## What to do

1. `docs/plugins.md` and `docs/themes.md`: a short section "Asking the assistant to write one": what to ask, that the
   result is a draft, what the check looks at, and that Install draft goes through the usual install screen marked
   "Not reviewed" and lands turned off.
2. `docs/privacy.md` (assistant): when someone asks for a plugin or theme, the authoring guide is sent to the model
   they chose, along with their request; no library content is added for this.
3. The in-app help that lists what the assistant can do: one line about plugins and themes.
4. `docs/tasks/followups.md`: anything T53a's report left for later.

## Rules

- Docs and help text only. Don't change Go code, the assistant, the plugin host or the install screen. If the docs
  can't be right without a code change, stop and say so.
- Run `npx tsc --noEmit` and `npx vitest run` if you touch frontend files. No new tests.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Plain words.
