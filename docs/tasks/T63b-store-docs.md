# T63b: Docs for the store and the plugin manager

Brief for one agent (Haiku), 3 December 2026. Start only after T54a and T63a are merged. Read both briefs and their
merge commit messages first.

Read these first: `AGENTS.md`; `docs/tasks/T54a-store.md`; `docs/tasks/T63a-plugin-manager.md`; ADR 0017's T54a
addendum; `docs/plugins.md`, `docs/themes.md`, `docs/privacy.md`, `docs/store/listing.md`, `docs/features.md`,
`docs/e2e-scope.md`, `docs/tasks/followups.md`.

## What to do

1. `docs/plugins.md` and `docs/themes.md`: the Installed list, each plugin's own page, the all-plugins-off switch,
   Browse, Install and Update from the store, and what "Not reviewed" means now that the store exists. How to submit a
   plugin or theme to the store (a short section linking to the store repository's README).
2. `docs/privacy.md`: Browse is a named network feature; it fetches the list from GitHub only when opened and sends
   nothing about the person; installs download from GitHub and are checked against the reviewed list.
3. `docs/store/listing.md` and `docs/features.md`: bring the plugin, store and assistant lines up to date (the
   follow-up from T53 says the assistant line is out of date).
4. `docs/e2e-scope.md` and `docs/tasks/followups.md`: what T54a and T63a left for later; remove the T63 entry (keep
   T64).
5. Remove any frontend code T63a's report names as no longer used, if any; nothing else.

## Rules

- Docs and help text only, apart from step 5. Don't change Go code, the host, the store or the install screen. If the
  docs can't be right without a code change, stop and say so.
- Run `npx tsc --noEmit` and `npx vitest run` if you touch frontend files. No new tests.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Plain words.
