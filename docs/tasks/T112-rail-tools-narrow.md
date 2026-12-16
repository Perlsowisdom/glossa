# T112: Rail tools on narrow windows

Brief, 15 December 2026. Leftover from T103: at phone width (narrow windows, and a docked window), the rail's tools (Find, Aa, More
from `frontend/src/shell/railtools.ts`) are hidden, so they can't be reached.

## What to build

Check what happens to the rail at narrow widths (and a narrow docked window, about 360–420px wide) in Study, Read, Library and
Notes. Make every rail tool reachable there: for example an overflow button in the rail that opens the hidden tools as a small menu,
with the same labels, icons and shortcuts. Keyboard and screen-reader access as for the wide rail. Fix anything else at that width
that hides a control.

## Files

`frontend/src/shell/rail.ts`, `shell/railtools.ts`, a words file and test if there is pure logic, style.css (edit rail rules in place).
Another agent (T111) is changing `shell/menu.ts`, `dockstrip.ts` and `app/dock*`; don't touch those (if the Menu is the better home,
say so in your report instead). Don't touch `document/` or `views/`.

## Checks and rules

vitest for touched words files; `npx tsc --noEmit`; `npm run build`. No new e2e checks; look at screenshots at 400×800 from the e2e
harness (an existing check's shots, or one manual run) and run only the e2e files your change breaks, once. No network in tests. LF
endings. Don't edit `docs/tasks/followups.md`. Commit on your branch ending `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`;
don't push; don't commit `frontend/dist`.
