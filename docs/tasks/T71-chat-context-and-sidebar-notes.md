# T71: Chat context with +, and relevant, pinnable notes in the right sidebar (build)

Brief, 10 December 2026. These are items A1, B1 and B2 of `docs/tasks/user-bug-list-2026-12-09.md`. One agent does both parts, in one worktree.

Read first:
- `AGENTS.md`, including Testing;
- ADR 0011 (the assistant: what is sent, the licence gate) and `docs/privacy.md`;
- the assistant panel code in `frontend/src` (find where a chat ties itself to the open note);
- the right sidebar's notes panel.

## Part 1: Chat context (A1)

1. **No automatic tie:** a new chat starts with no context attached. Remove the automatic tie to the open or last-typed note.
   - "Insert into note" still works: it asks which note when it isn't clear, and offers the open note first.
2. **A + button** by the message box opens a menu with three choices:
   - **A note or sermon in Glossa:** search and pick.
   - **A book or Bible passage:** search and pick a book (and optionally a section or passage), or a passage reference.
   - **A file from this computer:** the system file picker. Accept text, Markdown, PDF, DOCX and EPUB, reusing the importers Glossa already has to get the text. Put a size limit on it and say what it is.
3. **What gets sent:**
   - Each attachment shows as a chip above the box, with its name and an ×.
   - What's attached is sent with the next message, and stays attached for the chat until removed.
   - Book and Bible text goes through the **licence gate** exactly as the assistant's tools do; reuse it.
   - A file from the computer is the person's own choice, so it's sent as is, within the size limit. Say in `docs/privacy.md` that an attached file's text goes to the chosen provider.
   - The chip's tooltip says how much was sent, and when the licence shortened it.
4. **"Ask about this":** where the app already offers "ask the assistant about this" (a selection, a note), it attaches that thing as a chip instead of tying the chat silently.

## Part 2: Right sidebar notes (B1, B2)

1. **Relevant only:** the notes panel shows only notes related to what is open in the focused pane:
   - for a Bible passage, notes on those verses or chapters;
   - for a book, notes made in that book, or linked to it, or to its verses if it's a Bible-type book;
   - for a note, notes it links to and notes that link to it, plus notes sharing its tags.

   With nothing related, it says so in one line, with a search box.
2. **Search:** a search box in the panel finds any note by title or text and shows it in the panel. Opening it there, or dragging it into the editor, works as cards do today.
3. **Pin:** each note card in the panel has a pin.
   - Pinned notes stay at the top of the panel whatever is open, and stay pinned after a restart.
   - Store pins in the layout/settings state on this device, not as a change to the note.
   - Unpin removes it. Pins keep their order, and the person can drag to reorder.
4. Keep the panel fast: build the relevant list from existing indexes and links, and don't scan every note on every focus change.

## Tests and rules

- Write vitest for the logic.
- Write Go tests if you add or change commands: they must be marked correctly in `internal/command/all/policy.go` and pass its test.
- Write one e2e file, `chatcontext-sidebar.e2e.mjs`, with a scratch library and the stand-in assistant provider (never a real one). It checks:
  - a new chat has no attachment;
  - + attaches a note, a passage and a file, and they are sent (check what the stand-in provider received);
  - a licence-limited book is shortened;
  - the sidebar shows only related notes;
  - search adds a note;
  - a pin survives a restart.
- Take screenshots `t71-*.png`, light and dark: the + menu with chips, and the sidebar with a pinned note and related notes.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash or switch branches.
- Don't touch the main checkout, the user's library or `%LOCALAPPDATA%\Temp\glossa-check`.
- No new dependencies and no real network.
- Run every command in the foreground. If the harness moves a long run to the background, wait for it.
- Before finishing:
  - run `gofmt -l` and `go vet ./...` if Go changed, plus `go test` for the touched packages;
  - run `npm run build` and vitest;
  - run the one e2e file on its own.
