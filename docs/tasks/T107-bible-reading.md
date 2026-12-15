# T107: Bible reading that works: continuous scrolling, centred text, interlinear you can find

Brief, 15 December 2026. From the user: "the bible reading experience sucks. There isn't any way to use interlinear, there's no
scrolling, the bibles weirdly stick to the left of the screen. I'm sure there's more, but those are what I'm currently seeing."

What the coordinator found (check it yourself first):
- **Left:** `.bible-text` has `max-width: 46rem` (`frontend/src/style.css`) but is only centred in Read mode
  (`.reader[data-mode="read"] .bible-text { margin: 0 auto; }`). In Study panes it sits against the left edge.
- **No scrolling:** a Bible pane renders one chapter (`frontend/src/document/bible.ts`); reaching its end does nothing. Books already
  read on through chapters with no click and unload far ones (see the book Scroll mode and its e2e check "Scroll: a book with several
  chapters reads from the first to the last with no click"). Bibles never got this.
- **Interlinear:** it exists (`document/interlinear.ts`, `interlinearwords.ts`) but is only an item in the pane's ⋯ menu, disabled
  with "(needs one TAHOT or TAGNT Bible)" until the STEPBible data is installed, and nothing tells you how to get it.

## What to build

1. **Centre** the Bible text in every pane and mode (and keep `data-width="wide"`, parallel and interlinear full width). Check books
   and notes for the same problem and fix them the same way if they have it.
2. **Continuous scrolling** for Bibles: scrolling past the end of a chapter loads the next (and before the start, the previous) in the
   same pane, across book boundaries, keeping the scroll position steady when content is added above; far chapters are unloaded as
   books do. The tab's passage label (`grid-tab-pass`) and the chapter shown follow what is at the top of the pane; Alt+← / Alt+→ and
   the passage chooser still jump. Reuse the book scroller's approach rather than writing a second one if you can. Verse links,
   highlights, notes markers, read aloud (it turns chapters already) and linked panes keep working.
3. **Interlinear you can find:** an "Interlinear" toggle visible on a Bible tab (beside the version and passage buttons, icon + tooltip,
   Alt+I or another free key). When the data is missing, clicking it explains in one line and offers "Get the Hebrew and Greek
   interlinear data (STEPBible, CC BY 4.0)" which installs TAHOT and TAGNT through the existing install flow (`installFlow` in
   `frontend/src/views/bibles.ts`, source `stepbible`), then turns interlinear on. Keep the pane-menu item.
4. **More:** read a Bible in Study and in Read in the e2e harness (screenshots at 1536×816 and 900×700, light and dark) and fix other
   obvious problems you see (spacing, verse numbers, headings, the empty state when no Bible is installed). List what you fixed and
   what you saw but left.

## Files

`frontend/src/document/bible.ts`, `document/interlinear.ts`, `document/studygrid.ts` (only the Bible tab buttons), words files with
tests, `frontend/src/style.css` (edit Bible rules in place; another agent is appending a section for Get Bibles at the end at the same
time, so don't touch the end of the file). Don't edit `frontend/src/views/bibles.ts` or `internal/bible/repos/` (T106 is changing them);
call `installFlow` as it is.

## Checks and rules

- vitest for touched words files; `npx tsc --noEmit`; `npm run build`. Add e2e checks: centred text, scroll from John 1 into John 2
  and back with the tab label following, the interlinear toggle (with the fixture's STEPBible data, and the "get it" offer without).
  Run only the e2e files you touch (likely `bibles`, `interlinear`).
- No network in tests. LF endings. Don't edit `docs/tasks/followups.md`; put leftovers in your report. Commit on your branch; don't
  push; don't commit `frontend/dist`.
