# T80: The sync test that sometimes times out

Brief, 12 December 2026.

The follow-up is in `docs/tasks/followups.md`, under "Pictures (T72)". `TestDeviceIsListedAsSoonAsItHasJoined` is in `internal/sync/sync_test.go`, at about line 816, and runs over the plugin transport. Its record so far:

- It timed out after 214 s during one full parallel `go test ./...` on a busy machine.
- It passed when run on its own.
- The whole `internal/sync` package passed in 127 s.

## The question

Why does this test (and the sync package as a whole) take so long, and is the timeout:

- just slowness under load,
- a real wait or deadlock that load brings out,
- or something the test itself does, such as a fixed sleep, a poll with a long timeout, or a costly key derivation repeated for every device?

## Steps

1. Measure the test and the package.
   - Run the test alone with `-v -count=3`.
   - Run the package with `-v` and `-json`, and list the 10 slowest tests.
   - Run the test under load to try to reproduce the timeout. Two ways:
     - `go test -race`;
     - `-cpu 1`, with another `go test ./...` running beside it in a second terminal. Keep it to one such run, in the foreground with a timeout.
   - Report the timings.
2. Profile where the time goes, using `-cpuprofile`, or `-trace` together with `go tool trace`. Look at:
   - key derivation (scrypt or argon2 parameters in the tests);
   - the goja plugin runtime starting up for each device;
   - locks;
   - `time.Sleep` or polling in the transport.
3. Fix the cause. Things that are allowed:
   - lighter key-derivation settings **in tests only**, through an existing test hook or a new unexported one. Production settings must not change;
   - sharing an expensive fixture;
   - replacing a sleep with a signal;
   - fixing a real deadlock if you find one. If it is a real bug, say so clearly in the report.

   Never weaken sync encryption, the merge rules or the bin rules, and never change what the test checks. The `go test` timeout must not be raised as the only fix.
4. Report the time for the package and for this test, before and after.
5. Update `docs/tasks/followups.md`: move the bullet to "Fixed", with one line on what was done, and add any new follow-ups.

## Rules

- No real network.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push, don't commit `frontend/dist`, never stash, don't switch branches, and keep LF line endings.
- Don't touch `frontend/`. Another task (T79) is changing the editor at the same time.
- Run no e2e checks: this is Go only.
- Run every command in the foreground. Give long runs a timeout.
- Before finishing, run:
  - `go test ./internal/sync/...` and any other package you touched;
  - `gofmt -l app internal cmd`;
  - `go vet ./...`.
