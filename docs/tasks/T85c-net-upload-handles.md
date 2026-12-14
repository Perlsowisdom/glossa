# T85c: plugins can upload a file handle over the network

## Why

The user chose a Google Drive plugin with the `drive.file` permission (T85g, `docs/sources/online-book-hosting.md` plan step 6, decision recorded 13 December 2026). A sync transport and a "send a book" action must upload whole files (4 MB sync chunks, book files up to tens of MB). Today `glossa.net.fetch` only sends a text `body`, and `glossa.net.download` already returns a file handle (`SyncBytes`). This task adds the other direction. Part (a) of the T85a plan (a typed server address, `net:ask`) is **not** in this task; it waits until OPDS or WebDAV is chosen.

## What to add

1. **A handle as the body.** `FetchOptions` gains a way to send a handle's bytes as the request body, read from the file in pieces (never a JS string of the whole file). Suggested shape (adjust if the code suggests a better one, and say why):
   - `bodyBytes?: SyncBytes` — the whole body is that handle's bytes; with `headers["Content-Type"]` as the plugin sets it.
   - `multipart?: { boundary?: string; parts: Array<{ headers: Record<string,string>; text?: string; bytes?: SyncBytes }> }` — a `multipart/related` (or `form-data`) body made by Glossa from text parts and handle parts, for Google Drive's multipart upload (JSON metadata part, then the file part) and similar APIs. Glossa writes the boundary and the `Content-Type` header.
   - `body`, `bodyBytes` and `multipart` are mutually exclusive; using more than one is an error.
2. **Where a handle can come from.** Any handle the plugin already has: `net.download`, `folder.readBytes`, the sync transport's chunk handles, and a book's file if there is a read-a-book-file API (check `glossa.d.ts`; if there isn't one, don't add it here; say so in the report). Handles stay valid only for the call that made them, as now.
3. **Limits stay.** The same host rules as `fetch` (declared `net:<host>` only, HTTPS; loopback as now). A size cap on uploads equal to the download cap (96 MB) unless the code has a reason for another. Upload time counts against the plugin's existing time limits; check how `download` handles long transfers and do the same.
4. **Resumable uploads are out of scope.** Note it as a follow-up; Drive's multipart upload covers files up to 5 MB and its simple/multipart limit is fine for sync chunks; books above that may need resumable uploads later (do not guess Google's limits from memory: say "unchecked" if you did not read their docs).

## Files

`internal/plugin/net.go` (and its tests), `apis.go` if the binding lives there, `docs/glossa.d.ts` (new fields, with short comments), `docs/plugins.md`, `internal/plugin/lint.go` if it checks fetch options. Keep `apiVersion` at 1: these are additions.

## ADR

Write `docs/adr/0023-plugin-uploads.md`, **Status: Proposed** (the user accepts ADRs; don't mark it accepted): what a plugin can upload, from which handles, to which hosts, the size cap, and that nothing is uploaded without a declared host the person approved at install. Add it to `docs/adr/README.md` as Proposed.

## Tests

- Go tests with a local `httptest` TLS server (no real network): body from a handle arrives byte for byte; a multipart body parses with Go's `mime/multipart` into the right parts and headers; using two body kinds is an error; an undeclared host is refused; a handle from another call or a made-up handle is refused; the size cap is enforced; a large handle (say 20 MB) is not read into memory at once (check with a reader that counts, or by design).
- `go test ./internal/plugin/...` (npm ci in `plugins/` has been run), `go test ./internal/assistant/...` (the plugin guide has a size cap: T91, running now in another worktree, is making room; if your additions push it over, wrap the new text's longer comments in `// guide:skip` … `// guide:end` and report the size), `gofmt -l app internal cmd`, `go vet ./...`, and `GOOS=linux go vet ./internal/...` and `GOOS=darwin go vet ./internal/...`.

## Rules

- Work only in your worktree. Never push, never stash, never switch branches. Never commit `frontend/dist`. Keep LF line endings. Don't touch `frontend/`.
- No real network in tests; never contact Google.
- Don't weaken the install screen, permission approval, host rules or plugin limits.
- Add a `### T85c` entry to `docs/tasks/followups.md` with what was added and the follow-ups.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`, ending the message with a blank line and `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Report: the API shape and why, limits, tests with results, guide size, and follow-ups.
