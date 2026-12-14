# T87: profile sync through the folder-sync plugin

## Why

T83 made each folder call cheap: `BenchmarkSyncFolderAPI` went from about 1.29 s to 0.24 s. But in `internal/sync` the pass that syncs through the folder-sync plugin still takes far longer than the same pass on a plain folder (T83 measured about 112 s against 28 s, on a busy machine). The T83 notes in `docs/tasks/followups.md` say that pass "is dominated by other work". Find that work and cut the biggest costs.

## What to do

1. **Measure where the time goes.** Write a benchmark or a focused test that runs one realistic sync (two devices, a few hundred changes, through `NewSyncTransport` with the built-in foldersync plugin) and the same sync over the plain folder transport. Profile both with `go test -cpuprofile` and, if waits matter, `-blockprofile`. Look at `go tool pprof -top` and `-list` output. Name the top costs with numbers. Likely suspects to check, not to assume:
   - goja: the plugin's `main.js` being re-run or re-compiled per call, values converted between Go and JS (`[]byte` to JS strings or arrays and back, base64), or one runtime lock serialising calls;
   - `synctransport.go`: extra list calls, a read after each write, retries, or per-call timeouts and sleeps;
   - the plugin's own JS (`plugins/` source for foldersync): work per file that a plain folder doesn't do;
   - the test helpers in `internal/sync` that only the plugin pass uses.
2. **Fix the biggest one to three costs.** Keep each fix small and keep behaviour the same. If the best fix changes the plugin API that third-party plugins see (`docs/glossa.d.ts`), stop and describe it in your report instead of making it.
3. **Report before and after numbers** for your benchmark and for `go test ./internal/sync` (both passes). Run timings at least three times and give the middle one, since this machine is noisy.

## Limits

- The safety rules from T83 stay as they are: no path leaves the chosen folder, links are never followed, `safefolder` tests pass unchanged.
- Plugin limits (time, memory, permission checks) must not be weakened. Caching or reusing things is fine; skipping a check is not.
- If you change plugin source in `plugins/`, rebuild the shipped bundle the way the repo does it, so `TestTheShippedBundleIsTheBuildOfItsSource` passes.
- No real network. No e2e runs. Don't touch `frontend/`.

## Done

- The profile findings, with the top costs and their share, written into `docs/tasks/followups.md` under a new "### T87" entry in the fixed section, with the before and after numbers. Any costs you didn't fix go in as new follow-ups.
- Tests: `go test` for `./internal/plugin/...`, `./internal/sync/...` and `./internal/safefolder/...`; then `gofmt -l app internal cmd`, `go vet ./...`, `GOOS=linux go vet ./internal/...` and `GOOS=darwin go vet ./internal/...`.

## Rules

- Work only in your worktree. Never push, never stash, never switch branches. Keep LF line endings.
- Run long commands in the foreground with a timeout.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`, ending the message with a blank line and `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Report: the top costs found (with numbers), what you changed, before and after timings, the tests run and their results, and new follow-ups.
