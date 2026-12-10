# T69 and T70: Fixes from the user's bug list (build)

Brief, 9 December 2026. The items are in `docs/tasks/user-bug-list-2026-12-09.md`, under their codes (E1 to E7, N1 to N3, S1, S2, R1, R2). Two agents run at the same time in separate worktrees:
- **T69** owns the note and sermon editor and its table of contents;
- **T70** owns the notes list and folders, the Study shortcuts, the Read mode rule and the title line.

If a fix needs a file the other task owns, keep the change minimal and say so in the report.

Read first:
- `AGENTS.md`, including Testing;
- the editor entries in `docs/tasks/followups.md`. The editor has been judged to miss the mark before, so test behaviour in the real app.

## T69: Editor and table of contents (E1 to E7)

1. **E1 Tab order:** Tab from the note's title (or the last toolbar control) must reach the text and put the caret there.
   - Inside the text, Tab keeps its editor meaning: indenting a list item, or whatever it does now in lists and tables.
   - Shift+Tab goes back.
   - Toolbar buttons should not each be a Tab stop: use one stop for the toolbar, with arrow keys inside it (the roving tabindex pattern).
2. **E2 Bold in headings:** headings are styled bold by their style, not by bold marks. Pick the fix that matches word processors:
   - the Bold button shows as on in a heading (the text is bold);
   - pressing it in a heading does not try to "un-bold" the heading style.

   Say which way you chose.
3. **E3 Lists with heading style:** a list item can take a heading format, as in Word and Google Docs (for example a numbered list of Heading 2 items).
   - It keeps its list number or bullet.
   - It shows in the table of contents.
   - It survives save, reload, export (Markdown and DOCX if supported) and sync.
4. **The table of contents:**
   - **E4:** it reacts only when the pointer is over the table of contents itself, not anywhere near the left edge.
   - **E5:** it sits at the vertical middle of the editor area, and stays there while scrolling.
   - **E6:** it shows only when the note has two or more headings.
   - **E7:** it keeps a clear gap from the text column (at least 24 px), so selecting a line by dragging from its start never hits it. In a narrow window it moves out of the way rather than overlapping.
5. Tests:
   - vitest for each rule;
   - one e2e file (`userbugs-editor.e2e.mjs`) that types in the real app's editor in a scratch library and checks E1 to E7;
   - screenshots `t69-*.png`, light and dark: the table of contents shown and hidden, a heading list, and the Bold state.

## T70: Notes, Study, Read (N1 to N3, S1, S2, R1, R2)

1. **N1:** from inside an open note, the folder control (wherever "move to folder" lives in the note) offers "New folder…". It creates the folder and moves the note into it.
2. **N2:** with a folder open in My work, clicking All notes shows all notes again, every time.
3. **N3:** removing a note from a folder updates every list that shows it at once, without a reload, and the note no longer appears there after a restart. Find whether the cause is the store, the command, or a stale list in the frontend, and fix the cause.
4. **Study shortcuts:**
   - **S1:** Ctrl+Shift+T reopens the last closed tab in the pane it was closed from, keeping the last 20 closed.
   - **S2:** Ctrl+T opens a new empty tab, the same as the + button.
   - Neither may clash with an existing shortcut: list the clashes you checked.
5. **R1 Read mode:** Read mode stays for books and Bibles only.
   - For a note or sermon, the same control becomes **Focus**: only the note shows (no sidebars or other panes), still editable, and Esc or the control leaves it.
   - Update the control's label and tooltip, and any help text.
6. **R2 Title line:** the note's title sits on the same line as the "tool > folder >" path, after it. It stays bold, and it can still be renamed by clicking it.
   - A long title is cut off with an ellipsis; the full title shows on hover and when editing.
   - The header gets shorter.
7. Tests:
   - vitest where there's logic;
   - one e2e file (`userbugs-notes.e2e.mjs`) covering N1 to N3, S1, S2, R1 and R2 in a scratch library;
   - screenshots `t70-*.png`, light and dark: the header with the title inline, Focus mode, and the new-folder control.

## Rules for both

- Commit after each step with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash or switch branches.
- Don't touch the main checkout, the user's real library, `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- No new dependencies.
- Run every command in the foreground; if the harness moves a long run to the background, wait for it to finish.
- Before finishing, run:
  - `gofmt -l` and `go vet ./...` if Go changed;
  - `go test` for the Go packages you touched;
  - `npm run build` and vitest in `frontend`;
  - your one e2e file, on its own.

  The coordinator runs the full suite after merging.
