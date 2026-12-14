# T92: Treat Google's 403 "rate limit exceeded" as slow-down

Brief, 14 December 2026. Small. Follow-up from T85g2.

Google Drive often answers a rate limit with **403** and an error reason of `rateLimitExceeded` or `userRateLimitExceeded`
instead of 429. Glossa's `net.fetch` waits and retries only on 429 and on 503 with a Retry-After (`slowDown` in
`internal/plugin/net.go`). Plugins have no timers, so the Google Drive plugin (`plugins/googledrive/src/main.ts`) can only retry at
once, three times, and then gives up.

## What to do

1. In `internal/plugin/net.go`, make `slowDown` also treat a **403** as slow-down when the reply's JSON body has an error reason of
   `rateLimitExceeded` or `userRateLimitExceeded` (Google's error shape: `{"error":{"errors":[{"reason":"…"}],…}}`; also accept
   `{"error":{"status":"RESOURCE_EXHAUSTED"}}` if you find it documented). Only when the plugin asked for `waitOnLimit`, as now.
   A 403 for any other reason (permission, quota `storageQuotaExceeded`) must **not** be retried. With no Retry-After, use the
   existing default wait, and keep the existing caps (3 retries, 100 seconds in all). Read the body only up to a small limit
   (for example 64 KB) for this check, and leave the reply the plugin gets unchanged.
2. In the Google Drive plugin, drop its own instant 403 retries and rely on `waitOnLimit`. Keep the plain-words error when the
   wait runs out ("Google asked Glossa to slow down…"). Rebuild the built-in bundle in `internal/plugin/builtin/googledrive/` the
   way the other built-in plugins are built.
3. Update the `WaitOnLimit` comment in `net.go`, the waitOnLimit line in `docs/glossa.d.ts` and the limits text in
   `docs/plugins.md`.

## Tests (no real network)

- `httptest` server: 403 `rateLimitExceeded` then 200 → one wait (make the wait injectable or use the existing test hook), 200 returned.
- 403 `storageQuotaExceeded` → returned at once, no retry. 403 with a non-JSON body → returned at once.
- Without `waitOnLimit`, a 403 rate limit is returned as it is.
- The Drive plugin test for the rate limit still passes (update it to the new behaviour).

## Do not edit

`docs/tasks/followups.md` (other tasks are editing it; put follow-ups in your report). Do not touch the files of T93 or T94.

## Done when

Targeted tests pass: `gofmt`, `go vet ./internal/plugin/...`, `go test ./internal/plugin/...`, the plugins build and `npm run types`
in `plugins/`. Committed on the task branch.
