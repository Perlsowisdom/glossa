# T88: the Commands page can still list a plugin's command just after the plugin is turned off

## The failure

`frontend/e2e/plugincommands.e2e.mjs` failed once at "still listed after turning it off" (about line 106) when it ran after the Obsidian check in `node e2e/run.mjs plugins`. It passes alone and passed in a second combined run. Follow-up in `docs/tasks/followups.md` line 276.

The check turns the plugin off on its card, waits for the card to say "once you turn the plugin on", opens `#settings/commands`, types "echo" in the filter and counts rows at once, without waiting.

## Find out which of these it is

1. **A test race:** the count runs before the Commands page has finished loading or filtering, and an older list is on screen. Fix: the check waits for the page's settled state (`t.settled()` or a wait on the list) and asserts with a retrying wait, for example `expect.poll` style or `locator.waitFor({ state: "detached" })`, with a timeout.
2. **A real app race:** the card says the plugin is off before the Go side has removed its commands from the list that `views/commands.ts` asks for, or the Commands page keeps a cached list. That would be a bug a person could hit. Fix it in the app (`frontend/src/views/commands.ts` and the Go plugin command registry under `internal/plugin`, for example `commands.go`), so turning a plugin off has removed its commands before the call that turns it off returns, and the Commands page always asks fresh.

Read the code paths for both before deciding. Try to reproduce: run `node e2e/run.mjs plugins` a few times (in the background with a timeout, it is long), and also run the check alone in a loop. Try `--shuffle` with a few seeds. Say what reproduced and how often.

If it is case 2, fix the app, and keep the check as a plain assertion so it would catch the bug. If case 1, fix only the check. If you can't reproduce it and can't find an app race by reading, make the check wait properly (case 1) and say so in the report.

## Tests

- Go tests for the files you touch in `internal/plugin` (run `npm ci` in `plugins/` first; it has been run in this worktree).
- `npx vitest run` for any frontend files you touch.
- `node e2e/run.mjs plugincommands` and `node e2e/run.mjs plugins` at least twice each at the end. No full e2e suite.

## Rules

- Work only in your worktree. Never push, never stash, never switch branches. Never commit `frontend/dist`. Keep LF line endings.
- Never touch the user's real libraries, apps or `%LOCALAPPDATA%\Programs\Glossa`. No real network in tests.
- Don't weaken the install screen, "Not reviewed", permission approval or plugin limits.
- Mark followups.md line 276 as done with a pointer to T88 and say what the cause was.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`, ending the message with a blank line and `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Report: which case it was and the evidence, how often it reproduced before and after, what you changed, the tests run with results, and any new follow-ups.
