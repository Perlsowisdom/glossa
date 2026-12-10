# T73: Separate Reader and Study icons on the left bar (build)

Brief, 10 December 2026. This is item F2 of `docs/tasks/user-bug-list-2026-12-09.md`: give the Reader and Study their own icons on the left bar.

Today one left-bar icon covers the reading area, and the Reader and Study modes are switched inside it. Find where that happens (`frontend/src/main.ts`, the shell/left bar code and the study grid) and reproduce it in a scratch copy of the app before changing anything.

## What to build

1. **Two icons.**
   - **Reader** opens the reading view: one book or Bible at a time, the Reader layout.
   - **Study** opens the study grid: panes, tabs, the right sidebar.
   - Each has its own icon, tooltip and accessible name, and shows as active when its view is showing.
   - Keep the current icon set's style (`icons.ts`). Use the open-book icon for Reader and a split-panes icon for Study if one fits; otherwise draw one in the same style.
2. **Each view keeps its own place.** Switching between them doesn't lose what was open in either: the Reader's book and position, and Study's panes and tabs. Opening a book from the library or search still goes to whichever view the person used last, unless the action names one.
3. **Remove the old toggle** that switched between the two inside the reading area. Keep any keyboard shortcut working and give each view its own, matching the existing scheme for left-bar items. Add them to the shortcuts help.
4. **Links and the command palette.** Hash routes, saved layouts, the local API's `open` and plugin `glossa.ui.open` all land in the right view. Add a "Go to Reader" and a "Go to Study" command if the palette has similar commands for other left-bar items.
5. **Layout state** from before this change loads cleanly. Someone who was in Study mode opens in Study.

## Tests and rules

- Write vitest for any routing or state logic you add.
- Write one e2e file, `reader-study-icons.e2e.mjs`, in a scratch library. It checks:
  - both icons exist with accessible names and switch views;
  - each view keeps its place when you switch back and forth;
  - opening a book goes to the last-used view;
  - the keyboard shortcuts work;
  - a restart returns to the same view.
- Take screenshots `t73-*.png`, light and dark: the left bar with Reader active and with Study active.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash or switch branches.
- Don't touch the main checkout, the user's library or `%LOCALAPPDATA%\Temp\glossa-check`.
- No new dependencies and no real network.
- Run every command in the foreground. If the harness moves a long run to the background, wait for it.
- Before finishing:
  - run `gofmt -l` and `go vet ./...`, plus `go test` for the touched packages, if Go changed;
  - run `npm run build` and vitest;
  - run the one e2e file on its own, plus any existing e2e file that clicks the old toggle (update it).
