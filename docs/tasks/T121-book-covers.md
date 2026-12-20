# T121: Book covers

User report (20 Dec): "none of the books have covers in the covers view, but I'm pretty sure almost all of them have
covers in calibre."

Cause: Glossa never reads cover images. `cover()` in `frontend/src/views/library.ts` draws a coloured card from the
title and type for every book.

## Go (`internal/library`, new file `covers.go`)

- New read command `library.cover {item_id, size?}`: returns a small JPEG thumbnail of the book's cover as a data URL
  (`data:image/jpeg;base64,...`), or `{"none": true}` when there is none. Default height about 300 px, under ~40 KB.
- Where a cover comes from, in this order, from the book's first file that is online:
  1. A calibre library folder: `cover.jpg` (or `cover.png`) in the same folder as the book file. Calibre keeps
     one there for every book, beside `metadata.opf`.
  2. EPUB: the OPF manifest item with `properties="cover-image"` (EPUB 3), else the item named by
     `<meta name="cover" content="ID">` (EPUB 2), else a manifest image whose id or href contains "cover". Reuse the
     zip/OPF reading in `meta.go`.
  3. DOCX: `docProps/thumbnail.jpeg|png` if present.
  4. Anything else (PDF, TXT, Markdown, HTML): none for now. PDF page rendering is a follow-up: MuPDF is not allowed
     (licence), so it needs a permissive renderer or none.
- Cache thumbnails in the data folder, `covers/<item_id>-<sha256 of the source file, first 12>.jpg`, local only and
  never synced, and cache a "none" marker the same way so a book without a cover is not reopened every time. A
  changed file (new sha) makes a new one. Removing a book (T119) or a folder can leave its thumbnail; a cheap prune
  of thumbnails whose item is gone, run after a scan, is enough.
- Decode with the standard library (`image/jpeg`, `image/png`, `image/gif`) and `golang.org/x/image/webp`; scale with
  `golang.org/x/image/draw` (BSD-3-Clause, allowed; the coordinator approves adding it to the main `go.mod`). Refuse
  images over 40 megapixels or files over 20 MB before decoding (memory, ADR 0008).
- Read only from the user's own files; no network. Add a line to `docs/privacy.md` only if that file lists what is
  stored locally per feature.
- Go tests: one per source (calibre sibling, EPUB 3, EPUB 2, none), with small fixture images made in the test; the
  cache is hit the second time (e.g. the source file removed and the cover still returned).

## Frontend (`frontend/src/views/library.ts`)

- In cover view, each tile asks for its cover lazily (IntersectionObserver, a few requests at a time) and shows the
  image in place of the drawn card, keeping the drawn card while loading and when there is none. Keep the tile size
  and aspect ratio (cover image `object-fit: cover`). Remember results for the session in a small map so scrolling back
  does not ask again.
- The detail pane shows the larger cover the same way. List view's mini cover may stay drawn.
- Keep the change to `cover()` and the tile small: T119 and T120 are changing the selection and actions in the same
  file at the same time.
- No wording tests, no new e2e.

## Rules

- Work only in this worktree; commit on branch `t121`; never push; never commit `frontend/dist`.
- `gofmt`, `go vet ./...`, `go test` for the packages you touch, and `go mod tidy` after adding x/image. You cannot run
  tsc or vitest in the worktree.
- Clean room, licence and privacy rules in AGENTS.md apply. THIRD-PARTY-NOTICES.md: add golang.org/x/image if that file
  lists Go modules.
- Report: commits, the sources supported, cache layout, test results, follow-ups.
