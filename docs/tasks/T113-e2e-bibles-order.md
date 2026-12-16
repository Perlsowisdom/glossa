# T113: The T59 Bible tab check fails after the book and new-tab checks

Brief, 15 December 2026. From `docs/tasks/followups.md`: the e2e check "T59: a Bible tab has a passage button…"
(`frontend/e2e/bibles.e2e.mjs`) fails when run after the book and newtab checks (`npm run e2e -- book newtab bibles`), waiting for
`.grid-tab.on .grid-tab-pass`; it passes on its own. Same failure on code from before T97, so it is an older order dependence.

## What to do

Find the cause by reading the harness (`frontend/e2e/`) and the checks: what state the earlier files leave behind (open tabs,
layout, prefs, Read mode, a different active tab) that the T59 check assumes away. Fix it at the cause: preferably the check sets
up the state it needs, or the harness resets state between files; if it is a real app bug (a Bible tab opened while some other
state is active doesn't get its passage button), fix the app instead and say so. Run the failing combination once to see it, and
once after the fix. Don't rerun repeatedly; read the failure output and screenshots in `e2e/shots`.

## Files

`frontend/e2e/` (harness and `bibles.e2e.mjs`; the book and newtab files only if they are what leaves the state). App code only if
it is an app bug, and then only `document/` files other than `bible.ts` and `interlinear.ts` (T108 is changing those; if the fix
must be there, describe it in your report instead).

## Checks and rules

No new checks. No network. LF endings. Don't edit `docs/tasks/followups.md`. Commit on your branch ending
`Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; don't push; don't commit `frontend/dist`.
