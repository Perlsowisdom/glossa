# T72: Pictures in notes and sermons (build)

Brief, 10 December 2026. This is item E8 of `docs/tasks/user-bug-list-2026-12-09.md`: insert pictures, for example diagrams. The user decided pictures are **kept in the library and synced (encrypted)**, with a size limit for each picture.

Read first:
- `AGENTS.md` (Testing);
- ADR 0004 (every write is a logged command), 0005 and 0013 (sync), 0010 and 0015 (deleting);
- `docs/privacy.md`;
- the editor in `frontend/src/editor`;
- the export code in `internal/export`.

Write a short ADR (the next number, Proposed) recording how pictures are stored and synced.

## What to build

1. **Storing.**
   - A picture is stored once, by the SHA-256 of its bytes, in the library. Pick the simpler of a table or files in the library folder, and say why.
   - A note refers to it by that id, so the same picture in two notes is kept once.
   - Accept PNG, JPEG, GIF, WebP and SVG. Sanitise SVG: no scripts, no external references, no event attributes.
   - The limit is 10 MB per picture. A larger one is refused with the limit named.
   - Adding a picture is a logged command (ADR 0004).
2. **Inserting.** A picture can go into a note or sermon:
   - from a toolbar or slash-menu "Picture…" with the file picker;
   - by pasting an image;
   - by dragging an image file in.

   It shows as a block that can be resized by dragging its corner (the width is stored), with an optional caption. It can be moved like other blocks, and deleted.
3. **Sync.** Pictures travel with sync, encrypted like everything else.
   - They are sent once per id, not again for each note that uses them.
   - A device that doesn't have a picture yet shows a "picture on its way" placeholder until it arrives.
   - Respect the existing sync file limits. If a picture is over the folder-sync transport's per-file size, split it or send it as its own file. Say which in the ADR.
4. **Deleting.**
   - A picture no note uses any more is kept while any note in the bin uses it.
   - It is removed when "Delete for good" or emptying the bin leaves nothing using it, following ADR 0010 and the bin rules.
   - Never delete a picture another note still uses.
5. **Export, backup, history.**
   - Markdown export writes the pictures next to the file and links them.
   - HTML embeds them.
   - DOCX and PDF include them.
   - Backups include them.
   - A note's history shows that a picture was added or removed.
6. **Assistant and APIs.**
   - Pictures are not sent to AI providers. The text says `[picture: caption]`.
   - MCP, the local API and plugins see the same placeholder unless a later task adds more.
   - Mark any new commands correctly in `internal/command/all/policy.go`.
7. **Privacy.** Add a line in `docs/privacy.md` that pictures stay in your library and travel only through your encrypted sync.

## Tests and rules

- Go tests:
  - storing, deduplication and the limit;
  - SVG cleaning;
  - delete rules, including a picture shared by two notes with one deleted;
  - sync of a picture between two stores through the folder-sync test transport, with the placeholder before it arrives;
  - the exports.
- vitest for the editor node.
- One e2e file, `pictures.e2e.mjs`, in a scratch library: insert by the file picker and by paste, resize, caption, reload, export to Markdown, and delete to the bin then back.
- Screenshots `t72-*.png`, light and dark: a note with a picture and caption, and the placeholder.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash or switch branches.
- Don't touch the main checkout, the user's library or `%LOCALAPPDATA%\Temp\glossa-check`.
- No new dependencies. Image size checks use the Go standard library.
- No real network.
- Never weaken sync encryption or the merge and bin rules.
- A store migration is allowed; follow the existing pattern.
- Run every command in the foreground. If the harness moves a long run to the background, wait for it.
- Before finishing, run `gofmt -l`, `go vet ./...`, `go test ./...`, `npm run build`, vitest, and the one e2e file on its own.
