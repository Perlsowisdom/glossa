# T78: The failing "assistant drafts a plugin" check (investigate and fix)

Brief, 12 December 2026. `frontend/e2e/assistantdraft.e2e.mjs` fails on main at "nothing is installed before the person presses Install draft". It failed the same way on main before T71, so it is older than the user-bug-list work.

## The question

Either:
- the **app** installs (or registers or lists) a plugin the assistant drafted before the person presses **Install draft**. That would be a real safety bug against ADR 0017 (the install screen and person-started approval), which must never be weakened; or
- the **check** is wrong: it is stale, it reads the wrong list, or it races.

Find out which, with evidence.

## Steps

1. Run `assistantdraft.e2e.mjs` on its own in this worktree, with the stand-in assistant provider and a scratch library. Capture the exact failing assertion and what it saw.
2. Use `git log -S` and `git bisect` (in this worktree, on commits only; never switch the main checkout) to find the commit where it started failing. Read that change.
3. Read how a drafted plugin is stored:
   - where the draft lives before Install;
   - what "installed" means, as plugin rows and files;
   - what the check looks at.
4. **If the app is wrong:**
   - fix it so nothing about the draft becomes installed, enabled or runnable before the person presses Install draft and approves the install screen;
   - add a Go test for that rule;
   - say clearly in the report that it was a real bug, and since which commit and release.
5. **If the check is wrong:** fix the check so it tests the real rule (nothing installed, enabled or runnable before Install) and doesn't just get the test to pass. Explain why it was wrong.
6. Look for other e2e checks with the same stale pattern, and list them. Fix only this one unless they share the cause.

## Rules

- Never weaken the install screen, the "Not reviewed" mark, permission approval or plugin limits.
- No real AI provider, no real network, scratch libraries only.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash. Switch branches only inside this worktree, for bisecting, and end on the task branch.
- Run every command in the foreground, and never start a second e2e run while one is running.
- Before finishing:
  - run `assistantdraft.e2e.mjs` on its own, plus `plugincommands.e2e.mjs`;
  - run `go test` for touched packages and `gofmt -l` and `go vet ./...` if Go changed;
  - run `npm run build` and vitest if the frontend changed.
