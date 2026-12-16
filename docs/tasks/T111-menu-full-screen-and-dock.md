# T111: Menu: Full screen, docking errors shown, docking on other monitors and scaled screens

Brief, 15 December 2026. Leftovers from T105 (Menu and Dock to side).

## What to build

1. **Full screen** item in the Menu (`frontend/src/shell/menu.ts`), with F11, using the Wails runtime (WindowFullscreen /
   WindowUnfullscreen / WindowIsFullscreen). Leaving full screen restores the earlier window; full screen while docked undocks first
   (or is disabled while docked; choose and say which).
2. **Docking errors** are only logged today (`app/dock.go`). When docking fails, show a one-line message to the person (the app's
   usual message, `msg` in the frontend) saying what failed, and leave the window as it was.
3. **Other monitors and scaled screens.** Docking should go to the edge of the monitor the window is on, using that monitor's work
   area (taskbar excluded), and get the sizes right when Windows display scaling is 125%/150% and when monitors have different
   scaling. Check `app/dock_windows.go` (SPI_GETWORKAREA gives only the primary monitor's work area; MonitorFromWindow +
   GetMonitorInfo gives the window's own) and the DPI handling of Wails' WindowSetPosition/Size. Unit-test the pure parts (the
   rectangle maths) in `app/dock_test.go`.

## Files

`app/dock.go`, `app/dock_windows.go`, `app/dock_other.go`, `app/dock_test.go`, `frontend/src/shell/menu.ts`,
`frontend/src/shell/dockstrip.ts`, `dockwords.ts` and its test, `frontend/src/main.ts` only for dock/full-screen wiring. Another agent
(T112) is changing `shell/rail.ts` and `shell/railtools.ts`; don't touch those. Don't touch `document/` or `views/`.

## Checks and rules

`go test ./app`, gofmt, go vet; vitest for touched words files; `npx tsc --noEmit`; `npm run build`. No new e2e checks; run
`npm run e2e -- dock` once at the end. You can't test real multiple monitors; say in your report what is untested. No network in
tests. LF endings. Don't edit `docs/tasks/followups.md`. Commit on your branch ending
`Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; don't push; don't commit `frontend/dist`.
