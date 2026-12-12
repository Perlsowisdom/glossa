# T79: Typing `## ` in a list item makes it a heading

Brief, 12 December 2026. This comes from the user's bug list, and the follow-up is in `docs/tasks/followups.md`, under "User bug list". Right now, typing `## ` at the start of a list item does not turn the item into a heading: you have to use the heading menu or Ctrl+Alt+1/2/3. The follow-up also says that the sermon outline doesn't count list headings.

## What to build

1. In a list item, typing `# `, `## ` or `### ` at the very start of the item's text gives the item heading level 1, 2 or 3 and removes the typed marks. The item stays in its list and keeps its number or bullet. This should work the same way as Ctrl+Alt+1/2/3 on a list item, which uses `$setItemLevel` in `frontend/src/editor/listheading.ts`.
   - The markdown shortcuts are registered in `frontend/src/editor/index.ts` (around line 109), and the transformers live in `typing.ts`. The stock `HEADING` transformer replaces the block, which is wrong inside a list item. Either add a transformer or update listener just for list items, or put a guard in front of `HEADING`.
   - Outside lists nothing changes: `## ` in a plain paragraph still makes a heading block.
   - Pressing Backspace at the very start of a list-item heading makes it a plain item again. Check `$plainAtStart` in `typing.ts`, and keep the behaviour it already has if it already handles this.
   - Undo (Ctrl+Z) right after the shortcut gives back the typed `## `, just as it does for the other markdown shortcuts.
2. **The sermon outline and list headings.** `headingsOf` in `editor/headings.ts` already lists list-item headings, so first find out where a list heading is actually left out. Places to check:
   - the sermon outline column and its strip;
   - any count of headings or points;
   - `moveSection`, which only looks at top-level heading blocks;
   - the Go side (`internal/export`, and the sermon outline or word count if there is one).

   Fix the place where the user would see list headings missing. In the report, say exactly what was missing and what you changed. If moving a section that holds list headings would take a large redesign, leave it as it is and list it as a follow-up.
3. **Tests.**
   - A vitest test for the shortcut: `## ` in a numbered list item gives level 2 and the item stays numbered, and `## ` in a paragraph still gives a heading block.
   - A test for the outline fix.
   - If there is an e2e check that already covers list headings (search `frontend/e2e` for "list heading" or `itemHeading`), extend it to type `## ` there. Take one screenshot of a numbered list with a heading item and the sermon outline showing it, save it in the worktree under `frontend/e2e/shots/` or wherever the existing checks save theirs, and name its path in your report.
4. Move the follow-up bullet in `docs/tasks/followups.md` to "Fixed", with one line on what was done, and add any new follow-ups.

## Rules

- No real network, scratch libraries only. Never touch the user's real library, `%LOCALAPPDATA%\Programs\Glossa` or `%LOCALAPPDATA%\Temp\glossa-check`.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push, don't commit `frontend/dist`, never stash, and don't switch branches.
- Keep LF line endings.
- Run every command in the foreground, and never start a second e2e run while one is running. Don't run the full e2e suite: run only the checks you touched, plus `userbugs-notes.e2e.mjs`.
- Before finishing, run `npm run build` and `npx vitest run` in `frontend`. If Go changed, also run `go test` for the touched packages, `gofmt -l app internal cmd` and `go vet ./...`.
