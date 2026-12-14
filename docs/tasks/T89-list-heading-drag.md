# T89: drag a list-item heading in the sermon outline

## The gap

Since T79 a list item can be a heading (typing `## ` at its start; `li[data-hl]`). The sermon outline strip and the table of contents show these headings, but `moveSection` in `frontend/src/editor/headings.ts` (line 40) only looks at top-level heading blocks:

- a list-item heading can't be dragged;
- a section moved past a list that holds headings treats the whole list as one block.

Follow-up in `docs/tasks/followups.md` (the `moveSection` bullet, about line 282). The next bullet notes that no e2e check opens a sermon with list headings; cover that too.

## What to do

1. Read `headings.ts`, `listheading.ts`, `sermonwords.ts` (`outlineOf`, its own `moveSection` on levels), the outline strip code and the T79 brief `docs/tasks/T79-list-heading-shortcut.md`.
2. Decide the model: a section is a heading and everything after it down to the next heading of the same or higher level, where list-item headings count as headings. Moving a section that starts at, or crosses, a list item needs the list split: items before stay in the first list, the moved items go into a list of the same type at the new place, and items after stay in a list. Empty lists left behind are removed. Nested lists keep their nesting.
3. Make `moveSection` work for a list-item heading being dragged, and for any section moved past a list with headings, as one undo step (`HISTORY_PUSH_TAG` as T79 used, or the editor's usual way).
4. Keep top-level heading moves exactly as they are.

## Tests

- Vitest for `moveSection` on: a list-item heading moved before a top-level heading; a top-level section moved past a list holding headings; a section inside one list moved into another list's place; undo restores the document. Look at how existing editor tests make a headless Lexical editor (`listheadingshortcut.test.ts`).
- An e2e check, in the sermon e2e file that has the outline strip checks: open a sermon with a list that has a heading item, check the strip lists it and the Go side's points (`document.update` / `pointsOf`) include it, drag it in the strip, and check the document order after the drag. Screenshot to `%TEMP%`.
- Run only the vitest files you touch, the frontend type check (`npx tsc --noEmit`), and the e2e files you touch.

## Rules

- Work only in your worktree. Never push, never stash, never switch branches. Never commit `frontend/dist`. Keep LF line endings.
- Never touch the user's real libraries, apps or `%LOCALAPPDATA%\Programs\Glossa`. No real network.
- Mark the two follow-up bullets done with a pointer to T89.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`, ending the message with a blank line and `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Report: the model you chose, what changed, tests run with results, the screenshot path, and new follow-ups.
