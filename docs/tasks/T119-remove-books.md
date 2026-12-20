# T119: Remove books from the library, and select several in cover view

User report (20 Dec): "I'm unable to remove books from my library, either individually or bulk. Also I cannot
select multiple books in the library with cover view."

Cause: there is no command to remove a book (only `library.remove_folder`), and the tick boxes and selection bar in
`frontend/src/views/library.ts` exist only in list view.

## Go (`internal/library`, `internal/folder` bin, one migration)

- New write command `library.remove_items {item_ids}`: removes books from the library. Files on disk are left alone.
  Soft delete (items and their files rows get `deleted_at`), so it is logged and restorable.
- Removed books must never come back from a scan while their files are still in a library folder. Today
  `scanner.applyOne` revives a deleted file row (`k.deleted`). Add a mark that a removal was the user's choice
  (migration `0027_*.sql`, e.g. a `removed_by_user` column on `files`, or a table of ignored files; your call, keep it
  small) and make the scan skip those files: not revived, not re-created as new items, not counted as moved.
- Removed books show in the bin: `bin.list` / `bin.count` list them (kind "book", title), `bin.restore` brings the book
  and its files back and clears the mark, `bin.purge` deletes it for good (ADR 0010) and a later scan still does not
  re-add the file (keep whatever tombstone the scan needs; it holds no book text).
- Collections, search index rows, highlights etc. keep working through `deleted_at` as they do for a vanished file;
  check `library.items` and `collection.items` leave removed books out.
- Policy: mark the new command as a write wherever commands are classed (grep how `library.remove_folder` is listed
  in `internal/assistant` / MCP policy) and make sure the MCP server does not let an agent remove books without the
  same approval other destructive writes need.
- Go tests (one per behaviour): remove then rescan does not revive; restore brings it back and a rescan keeps it;
  purge then rescan does not re-add; bin lists the book.

## Frontend (`frontend/src/views/library.ts`, `librarywords.ts`)

- Detail pane: a "Remove from library" button. Bulk: a "Remove" button in the selection bar. No question first: remove,
  then show a message "Removed N books. Undo" where Undo calls `bin.restore` (follow how notes deletion does it, if it
  has an undo; otherwise a plain message with an Undo button). Say once that files on disk are kept.
- Cover view gets multi-select like list view: a tick box on each tile (shown on hover, on focus, and on every tile
  once anything is ticked), Ctrl/Cmd-click toggles a tile, Shift-click ticks the range from the last ticked tile.
  The selection bar and its bulk actions (licence, add to collection, type and tradition, remove) show in both views
  (`selection.hidden = ... || mode !== "list"` is the reason it is hidden now). Plain click still opens the detail.
- Put the range logic in a pure function in `librarywords.ts` with one vitest test. No wording tests, no new e2e.
- Plain words: "Remove from library", not "delete item".

## Rules

- Work only in this worktree; commit on branch `t119`; never push; never commit `frontend/dist`.
- `gofmt`, `go vet ./...`, and `go test` for the packages you touch. Frontend: you cannot run tsc or vitest in the
  worktree (no node_modules); keep the TypeScript simple and say so in your report. The coordinator runs them after
  the merge.
- Clean room, licence and privacy rules in AGENTS.md apply.
- Report: commits, what the migration adds, how the scan skip works, and anything left for a follow-up.
