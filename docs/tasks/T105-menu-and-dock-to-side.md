# T105: A Menu button on the rail, and Dock to side (a notes strip at the screen edge)

Brief, 14 December 2026. Builds part 4 of the layout mock-up
([docs/mockups/T101-layout.html](https://github.com/Perlsowisdom/glossa/blob/main/docs/mockups/T101-layout.html)). The user: "Dock
to side … great." Open the mock-up's "Proposed" Dock to side part first, and the `menu` popover in its script.

## What to build

- **Menu button** at the top of the left rail (icon `menu`, tooltip "Menu"), opening a menu like the mock-up's: Window (Dock to
  side ▸ Left edge / Right edge, Keep on top, Full screen F11), View (Rail condensed or expanded, Hide the rail automatically),
  Document (Print or save… Ctrl+P, Passage report), then Settings… Ctrl+, , Commands, Help. Each runs what already exists in the
  app (find the existing functions: print, report, settings, command palette, rail prefs); leave out an entry whose action doesn't
  exist rather than inventing one. Keyboard: arrows move, Esc closes, focus returns to the button.
- **Dock to side**: the main window becomes a narrow strip (about 360 px wide, the full work-area height of the screen it's on) at
  the chosen edge, kept on top by default. Go side: new `app/dock.go` with bound methods (Dock(side), Undock(), SetOnTop(bool))
  using Wails v2 runtime (`ScreenGetAll`, `WindowGetPosition/Size`, `WindowSetPosition/Size`, `WindowSetAlwaysOnTop`,
  `WindowUnmaximise`); remember the full window's position, size and maximised state and restore it on Undock. Work area: the
  screen's size from ScreenGetAll; on Windows subtract the taskbar if you can get it cleanly (SystemParametersInfo SPI_GETWORKAREA
  via `golang.org/x/sys/windows` in a `_windows.go` file), otherwise use the full height. Don't reserve screen space (no AppBar):
  other windows don't make room.
- **The strip's content** (frontend, new `frontend/src/shell/dockstrip.ts`): as the mock-up: a header (Glossa notes, Move to the
  other edge, Keep on top toggle, Back to the full window), a note picker (the open note first, recent notes, New note), the note
  editor itself (reuse the existing note page/editor, not a copy), and a verse box with "Insert verse" that inserts the passage the
  way the note editor already inserts a verse. While docked the rail, sidebar and grid are hidden. Undock restores the view you were
  in. If the app is closed while docked, the next start opens as a full window.
- Tests: Go unit tests for the geometry (pure function: screen + side → rect; restore). vitest for any words file. One e2e check
  if the e2e harness can call the bound methods (the window size will change; check it is narrow and back after Undock).

## Files

New `app/dock.go` (+ `_windows.go`, tests), bind it in `app/main.go`; new `frontend/src/shell/dockstrip.ts`, a new
`frontend/src/shell/menu.ts`; a **small** hook in
[frontend/src/shell/rail.ts](https://github.com/Perlsowisdom/glossa/blob/main/frontend/src/shell/rail.ts) for the Menu button only
(another agent, T103, is changing the rail's tools at the same time: keep your rail edit to a few lines at the top of the rail);
`frontend/src/main.ts` for docked state; a new section at the end of `frontend/src/style.css`. Regenerate the Wails bindings the way
the repo does (see how `app/librarywindow.go` methods reach the frontend).

## Rules

- Don't change the library window (T99) or its files. No network. Keep LF endings. Don't edit `docs/tasks/followups.md`; put
  anything left over in your report. Commit on your branch; don't push; don't commit `frontend/dist`.
- `gofmt`, `go vet ./app/...`, `go test ./app/...`; `npx tsc --noEmit`; `npm run build` must work.
