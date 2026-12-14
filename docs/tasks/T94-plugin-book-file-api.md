# T94: A plugin API that reads a book's file

Brief, 14 December 2026. Medium. Follow-up from T85c: "send a book" (to Google Drive, BookFusion, a WebDAV server) needs the book's
file, and no plugin API gives it.

Read first: `docs/glossa.d.ts` (`GlossaBooks`, `GlossaText`, `SyncBytes`), `internal/plugin/apis.go` (how `books.add` and
`text.book` are wired, and how the runtime holds bytes: `r.held`), ADR 0017 and its addenda (permissions), ADR 0023 (uploads),
`docs/plugins.md`, and how the library stores book files and their licences (find it from `books.add` and `text.book`).

## What to build

1. **`glossa.books.file(bookId)`** returns `{ file: SyncBytes, name, size, format }`: a handle to the book's original file as the
   library holds it, which the plugin can pass to `net.fetch` (`bodyBytes`, `multipart`) but never read as text.
2. **A new permission, `books.file`**, shown on the install screen in plain words ("Read your books' files, to send them
   somewhere"). It is separate from `books.add` and `text.read`.
3. **Licences come first.** A book whose licence or source does not allow a copy to leave the computer is refused with a plain
   error, the same rule `text.book` uses for text or stricter (find the licence check and reuse it; do not write a second one).
   Books from sources Glossa ships (for example the Bible modules, CCEL, STEPBible data) follow their own licence terms. A book the
   person added themselves is allowed. If the licence rule for some kind of book is unclear, refuse it and list it in the report.
4. **Limits:** the same 96 MB held-file cap and 8-handle limit as `net.download`. A bigger book gives a plain error.
5. **Docs:** `docs/glossa.d.ts` (mark `guide:skip` if the assistant guide would pass its cap; run the assistant tests),
   `docs/plugins.md` (permission and limits), and a new **ADR 0025, Proposed**, "Plugins can read a book's file", with the licence
   rule written out. Add its row to `docs/adr/README.md` at the end of the table.

## Tests (no real network)

- A book the person added: the handle's bytes equal the file; it can be sent with `net.fetch` `bodyBytes` to an `httptest` server.
- A book whose licence refuses: plain error, no handle.
- No `books.file` permission: refused. Unknown book id: plain error. Too big: plain error.
- The install screen wording for `books.file`.

## Do not edit

`docs/tasks/followups.md` (other tasks are editing it; put follow-ups in your report). Do not touch `internal/plugin/net.go` or the
Google Drive plugin (T92 is changing them), or `frontend/e2e/plugins.e2e.mjs` (T93).

## Done when

Targeted tests pass (`gofmt`, `go vet`, `go test ./internal/plugin/... ./internal/assistant/...` and any package you touch,
`GOOS=linux`/`darwin` `go vet ./internal/...`), docs and ADR 0025 (Proposed) are written, and the work is committed on the task branch.
