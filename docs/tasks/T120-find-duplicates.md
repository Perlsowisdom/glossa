# T120: Find duplicate books

User request (20 Dec): "there's some books that are duplicated in my library. It'd be nice to have a find duplicates
option."

Builds on T119 (`library.remove_items`, removal with Undo, removed books stay removed). Start after T119 is merged.

## Go (`internal/library`)

- New read command `library.duplicates {folder_id?, limit?, offset?}`: groups of books that look like the same book.
  Each group has a reason and its books, most likely keeper first.
  - `same_file`: files with the same SHA-256 (exact copies, in the same or different folders).
  - `same_book`: different files with the same normalised title (case, punctuation, leading "The/A/An", and a
    trailing edition or format note in brackets ignored) and the same first author, or both with no author.
    This catches an EPUB and a PDF of one book, or a re-import.
  - A book is in at most one group (exact copies first). Only books not removed (`deleted_at IS NULL`).
- For each book in a group give what helps the choice: format(s), folder name, file size, year, date added, and how
  many highlights, notes on it, reading sessions and collections refer to it (count from the tables that have an
  `item_id`; check the migrations). The keeper first: the one with the most of those, then the earliest added.
- A pure Go function does the normalising and grouping, with one table test (title variants that should and should
  not match). One command test with seeded books (same sha; EPUB+PDF of one title; two different books with the
  same title but different authors stay apart).
- Do it in SQL plus Go grouping; keep memory small (do not load book text). Fine for a library of 50,000 books.

## Frontend (`frontend/src/views/library.ts` and a pure helper file)

- A "Find duplicates" action in the library's toolbar or its "More" menu (follow where library actions live now).
- It shows the groups, one card each: "Exact copies" or "Looks like the same book", each copy on a row with its
  details and counts, the suggested keeper marked "Keep". One button per group, "Keep this one, remove the others",
  and a way to choose a different keeper (a radio per row). A group can be skipped ("Not duplicates"), remembered
  for this list only (no storage needed in this task).
- Removing uses `library.remove_items`, with the same Undo message as T119. When a removed copy had highlights or
  notes, say so in one line before the button ("The other copy has 3 highlights; they stay with it in the bin.").
  Moving highlights to the kept copy is a follow-up, not this task.
- An empty result says "No duplicates found."
- No wording tests, no new e2e. A vitest test only if there is real logic in the frontend helper.

## Rules

- Work only in this worktree; commit on branch `t120`; never push; never commit `frontend/dist`.
- `gofmt`, `go vet ./...`, and `go test` for the packages you touch. You cannot run tsc or vitest in the worktree.
- Clean room, licence and privacy rules in AGENTS.md apply. Plain words in the interface.
- Report: commits, how matching works, test results, follow-ups.
