# T93: The flaky "a plugin from a folder…" e2e check

Brief, 14 December 2026. Small. Follow-up logged during T90.

`frontend/e2e/plugins.e2e.mjs`, the check "a plugin from a folder shows what it asks for and Not reviewed…", failed in 2 of 9
`plugins` runs with `Expected values to be strictly equal … + undefined` and no message, so which assertion broke is not known.
See the entry in `docs/tasks/followups.md` (line about `plugins.e2e.mjs`).

## What to do

1. Give **every** assertion in that check a message that says what was expected (for example "the install screen lists net:example.com").
2. Run the check repeatedly to reproduce: `node e2e/run.mjs plugins --shuffle` (from `frontend/`; build once, then use `--no-build`),
   at least 10 runs, and also a few runs with the machine busier (for example two runs at once) if it does not fail otherwise.
3. If it fails, find the cause from the message. Fix a **test race** in the test (wait for the state, never a fixed sleep). If the
   cause is a real app bug (a value read before it is ready, a stale list), fix it in the app and say so plainly in the report.
4. If it never fails in your runs, keep the messages, say how many runs you did, and stop: do not guess at a fix.

## Rules

- Use only the e2e harness's own temporary places. Never touch the user's real libraries, `%LOCALAPPDATA%\Programs\Glossa`,
  `%LOCALAPPDATA%\Temp\glossa-check` or `xegesis-check`.
- Do not weaken the check (no longer timeouts unless a wait is the cause, no removed assertions).
- Do not edit `docs/tasks/followups.md`; put follow-ups in your report.

## Done when

The check has messages, the runs and their results are reported, any fix is explained, the other checks in `plugins.e2e.mjs` still
pass, and the work is committed on the task branch.
