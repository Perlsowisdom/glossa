# T90: the Store e2e check that failed once

## The failure

`frontend/e2e/store.e2e.mjs`, "Find new plugins lists a fake store's plugin…", failed once in `node e2e/run.mjs plugins` on 13 December 2026. In the same run the Readwise check took 41.6 s instead of about 4 s. The next run passed. Follow-up in `docs/tasks/followups.md` (about line 280). The exact error was not kept.

## What to do

1. Read the Store check and what it depends on: the fake store server it starts, how the app is pointed at it, the Store page's loading, the install screen, and `removeAllPlugins` in `helpers.mjs`. Look for fixed short timeouts, counts read without waiting, a fake server started on a fixed port, a cache in the Store page kept from an earlier visit (T88 found the Settings pages are kept between visits; the Commands page showed its old list), or state left by the Readwise or Obsidian checks that run before it.
2. Try to reproduce: run `node e2e/run.mjs plugins` several times and `node e2e/run.mjs --shuffle plugins` with a few seeds (long runs in the background with a timeout). Also try it under load, e.g. with a CPU-heavy process running, since the failing run was slow. Say how often it failed and with what error.
3. Fix the cause. If it is the app (a person could see a wrong or stale Store list), fix the app and keep the check strict. If it is the check, make it wait for the right state rather than raising timeouts blindly.

## Tests

- `node e2e/run.mjs plugins` at least three times at the end, and once shuffled. Vitest and `npx tsc --noEmit` for any frontend source you touch; Go tests for any Go package you touch.

## Rules

- Work only in your worktree. Never push, never stash, never switch branches. Never commit `frontend/dist`. Keep LF line endings.
- Never touch the user's real libraries, apps or `%LOCALAPPDATA%\Programs\Glossa`. No real network (the store is a fake local server).
- Don't weaken the install screen, "Not reviewed", permission approval, signing or plugin limits.
- Mark the follow-up done with a pointer to T90 and the cause.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`, ending the message with a blank line and `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Report: the cause with evidence (or what you ruled out if it never reproduced), reproduction rates before and after, what changed, tests run with results, and new follow-ups.
