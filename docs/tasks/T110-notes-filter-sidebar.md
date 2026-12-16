# T110: Notes filter in a sidebar, like Library

Brief, 15 December 2026. The user liked Library's filter sidebar (T104) and disliked pill-style filters. Notes still has the
older text "Filter" button with a popover and filter chips (`frontend/src/views/notes.ts`).

## What to build

Give Notes the same filter as Library: an icon-only Filter button (with the count of filters on) that opens a collapsible
sidebar of checkbox lists and choosers, built the way `views/library.ts` and `librarywords.ts` do it (reuse their pieces rather
than copying them; move shared parts to a small shared module if that is cleaner). Keep every filter Notes has today (text,
Bible passage, library book, the "on" choice, sermons in folders), keep "Clear", and keep the sidebar's open state in prefs
(`glossa.notes.filter`). Remove the chips row if the sidebar replaces it.

## Files

`frontend/src/views/notes.ts`, any new or shared words file with its test, `frontend/src/views/library.ts` / `librarywords.ts`
only to share code, a style.css section appended at the end (other agents also append; keep your section self-contained).
Don't touch `document/`, `shell/`, `app/`, `internal/`.

## Checks and rules

vitest for touched words files; `npx tsc --noEmit`; `npm run build`. No new e2e checks; if an existing notes e2e file uses the old
Filter button, update it and run only that file once. No network in tests. LF endings. Don't edit `docs/tasks/followups.md`.
Commit on your branch ending `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; don't push; don't commit `frontend/dist`.
