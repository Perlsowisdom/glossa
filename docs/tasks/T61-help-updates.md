# T61: Updates in the Help menu

Brief for one agent (Haiku), 1 December 2026. The user: "Updates should also show up in the question section" (the
? Help button at the bottom of the rail).

Read these first, and only these unless you need more: `AGENTS.md`; `frontend/src/shell/rail.ts` (`helpContent`, near
line 230); `frontend/src/updates.ts` and `updatewords.ts` (the update check, its state and its notice); the Updates
part of `frontend/src/views/settings.ts`; the e2e file that covers updates (search `frontend/e2e` for `update`).

## What to build

- At the top of the Help popover, add one short update section that reuses the state `updates.ts` already keeps:
  - **an update is ready:** "Glossa <version> is ready", with **Install and restart** and **What's new** (the release
    page), the same actions as the update notice;
  - **otherwise:** "You have Glossa <version>" and **Check for updates**. It runs the existing check and shows the
    result in place, for example "You have the newest version" or "Couldn't check: …";
  - **updates turned off:** "Update checks are off", with a link to Settings → Updates;
  - **the Store build** (which has no updater): only the version line.
- A small dot on the ? rail button while an update is ready, with the tooltip "Help (update ready)".
- No new network use beyond the existing check, and only when the person presses Check for updates.

## Tests

- Unit tests for any new words.
- One e2e check of each state, using the existing fake update server.
- A screenshot at 1536×816 of the Help popover with an update ready.
- Run only the files you touch. Do not run the full e2e suite; the coordinator runs it after merging.

## Rules

- No real network (the e2e uses the fake update server); never use the user's real Glossa library.
- Never create, read or handle the update signing key.
- Run `npm ci` in `frontend/`; no junctions. Run long commands with timeouts, and close every process you start,
  including `glossa-e2e.exe` and e2e node processes. One e2e process at a time.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Plain words in the interface.
