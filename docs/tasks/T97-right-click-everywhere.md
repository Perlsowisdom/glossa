# T97: The right-click menu in every Study pane

Brief, 14 December 2026. Small to medium. From the user's bug list (14 December): "Study: Right click context menu."

Bibles, commentaries, bookmarks, PDF ink and the editor already have a right-click menu (`frontend/src/document/contextmenu.ts`
and its callers). Books, notes documents, lists, sermons, interlinear, the new-tab page and the tab strip do not, or not
consistently.

## What to build

1. Find every Study pane kind (`frontend/src/document/*.ts`, `studygrid.ts`, `grid.ts`) and list which open a menu on right-click.
2. Give each one that has none the shared menu, with the actions that make sense there and already exist elsewhere: Copy (with
   the licence rules the pane already uses), Look up, Highlight, Add a note, Open in new tab, Close tab. Use the existing menu code
   and words; add no new actions beyond those, except "Duplicate tab" which T98 adds (leave a clear place for it; do not build it).
3. Right-click on a tab in the tab strip: Close, Close others, Reopen closed tab (if `closedtabs.ts` supports it), Move to the other
   side (if the grid supports it).
4. Keyboard: the menu opens with Shift+F10 and the context-menu key where the pane has focus, as the existing menu does.

## Tests and rules

- tsc, the vitest files you touch (no DOM in vitest: test the item builders), and one e2e check that right-click on a book page
  shows the menu, if the e2e setup has a book fixture (otherwise list it as a follow-up).
- Licence rules for copying must not change. Keep LF line endings. Don't edit `docs/tasks/followups.md`.
- Avoid `frontend/src/document/closedtabs.ts` and the tab duplication itself: T98 changes them in parallel. If you must touch the
  tab strip file, keep the change small and say so in the report.

Done when every Study pane opens a fitting menu on right-click, targeted tests pass and the work is committed on the branch.
