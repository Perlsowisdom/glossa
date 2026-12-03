# T63a: Plugin management like Obsidian's

Brief for one agent (Sonnet), 3 December 2026. Start only after T54a (the store) is merged; read its brief and merge
commit message first. The user (2 December 2026): "I really like obsidian's plugin management system, and would like
something like that implemented to manage plugins." Built together with the store.

Read these first:
- `AGENTS.md` (including its Testing section);
- ADR 0017 with all addenda (including T54a's); `docs/tasks/T54a-store.md`; the T63 entry in `docs/tasks/followups.md`;
- `frontend/src/views/settings.ts` (the page list and how pages are made), `frontend/src/views/plugins.ts` (cards,
  Install from file, the install screen), the store commands T54a added, and `internal/plugin/manager.go`.

Commit after each step.

## What to build

1. **Settings → Plugins becomes the manager.**
   - "Installed": one row per plugin and theme with its name, kind, version, a short description, badges
     ("Not reviewed", "Included") and a switch. A search box filters the list as you type.
   - The plugins that come with Glossa in their own group, with "Add back" for removed ones (no download).
   - One switch at the top that turns all plugins off (themes too) and back on as they were. It is remembered across
     restarts and is the safe way out if a plugin misbehaves. Implement it in the host (Go), not only the screen, so
     no plugin code runs while it is off.
   - Install from file stays, as it is.
2. **Each plugin's own page.** Every installed plugin that has settings gets its own page in the Settings list, under a
   "Plugins" heading below Glossa's own pages, instead of stacked cards. The page holds what its card holds today
   (fields, key, buttons, status lines), plus what it asks for in plain words, Update when one is known, and Remove.
   A plugin that is off still has its page, with a line saying it is off.
3. **Browse** (replaces T54a's plain list): search, and filter by kind; a details view with the description, author,
   licence, version, what it asks for and the minimum Glossa version; Install, or Update when an installed one is
   older. It fetches only when opened and says so in one line, as T54a built it.

Keep Settings' other pages as they are; the full Settings redesign is T64, later.

## Tests

- Go: the all-plugins-off switch (no plugin runs while it is off; switches come back as they were). Run only the
  packages you touch.
- Keep `npx tsc --noEmit` and `npx vitest run` passing. Unit tests only for logic (for example the search filter or
  ordering), none for wording.
- **e2e:** one check: turn a plugin on from the Installed list and open its own page in Settings. Update T54a's store
  e2e if the screen changed. Run only those files.
- Screenshots at 1536×816 and at 800 px wide: Installed, a plugin's page, Browse, and a details view.

## Rules

- No real network: use T54a's fake index. Never use the user's real library or keys.
- Never weaken the install screen, "Not reviewed", the permission approval or the plugin limits.
- Permissive licences only.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Run long commands with timeouts, and close every process
  you start, including `glossa-e2e.exe` and e2e node processes. One e2e process at a time. Never the full e2e suite.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist` (if an e2e build rewrites it, leave it uncommitted). Don't push. Never `git stash`.
  Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
- Finish with a short report: commits, what changed on screen, test results, and what T63b must document.
