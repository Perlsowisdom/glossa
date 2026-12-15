# T98: Duplicate tab

Brief, 14 December 2026. Small. From the user's bug list (14 December): "Study: Duplicate tab."

## What to build

- A "Duplicate tab" command that opens a copy of the current tab next to it: same document (Bible and version, book, note,
  list…), same place (verse, page or scroll position), same view settings (filters, columns, zoom) — whatever the tab already saves
  when it is closed and reopened (`frontend/src/document/closedtabs.ts` has the saved shape; reuse it).
- The new tab is independent: scrolling or changing settings in one does not change the other.
- Reach it from the command palette and a keyboard shortcut that the app doesn't use yet (check the shortcut list; suggest
  Ctrl+Shift+D if free). T97 adds right-click menus in parallel: export the action so T97 (or a follow-up) can put it in the tab's
  menu; do not edit the right-click menu code yourself.
- If a pane kind can't be duplicated (state that can't be copied), the command is disabled for it, with a plain reason.

## Tests and rules

- vitest for the copy of the saved state (no DOM); tsc. If an e2e check for tabs exists, add one duplication case.
- Keep LF line endings. Don't edit `docs/tasks/followups.md`. Avoid `contextmenu.ts` (T97).

Done when a tab can be duplicated as above, targeted tests pass and the work is committed on the branch.
