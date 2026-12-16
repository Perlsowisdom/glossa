# T109: Interlinear pane, Reader's Edition and word actions

Brief, 15 December 2026. The second half of the user's request to bring the interlinear closer to Logos's (after T108, the reverse
interlinear, now on main). From Logos's public help page (features only, nothing of its data or formats, ADR 0007): a pane of rows
under the Bible as well as inline display; hiding the helps for words you know; doing things with a word.

## What to build

1. **Interlinear pane.** A second way to show interlinear on a Bible tab: a pane along the bottom of the Bible text, instead of the
   lines under each word. It works for both kinds (STEPBible originals and the reverse interlinear on a tagged Bible).
   - Row headings down the left (the lines the kind has: English/surface, Original with word order, Transliteration, Lemma,
     Strong's, Grammar, Gloss), one column per word, for the verse at the top of the view; it follows as you scroll.
   - Clicking a word in the Bible text highlights it and its column (and shows that verse); clicking a column highlights the word
     in the text. A column's own click opens the Word tool, as a stack does now.
   - Right-click (or the keyboard's context-menu key) on a row heading: a checkbox menu of the rows. Same choice as the inline lines.
   - The pane's height can be dragged and is remembered; a long verse scrolls sideways (drag or wheel).
   - Choosing: the Interlinear button gets a small menu: Off / Inline / Pane. Alt+I toggles inline as now; Alt+Shift+I toggles the
     pane. The choice is per tab, like `interlinear` is now.
2. **Reader's Edition.** In the interlinear lines bar (or its options), "Hide helps for words I know": hide the lines under a word
   (keep the word itself) when its Strong's number occurs more than N times in this book (N chosen, e.g. 30, 50, 100, 200), and/or when
   it is in one of the person's chosen word lists (lists of kind `words`, `internal/lists`; check what an item stores and match by
   Strong's number or lemma). Works inline and in the pane. Counting must be quick (once per book, cached).
3. **Word actions.** Right-click a word stack (inline) or a pane column: Look up (Word tool), Search this Bible for the Strong's
   number (the existing search, `strong` param), Add to a word list (choose the list; uses the existing list commands), Copy the word,
   Copy the lemma. Use the existing `document/contextmenu.ts`.

## Files

`frontend/src/document/bible.ts`, `document/interlinear.ts`, a new `document/ilpane.ts`, `interlinearwords.ts` (or a new words file)
with tests, `document/studygrid.ts` only for the Interlinear button's menu, `document/contextmenu.ts` if needed, `frontend/src/api.ts`,
style.css (interlinear rules in place). Go only if a small command is needed for the book counts (`internal/bible`), with a unit test.

## Checks and rules

Go tests for touched packages; vitest for touched words files; `npx tsc --noEmit`; `npm run build`. Don't add new e2e checks; run
`npm run e2e -- interlinear` once at the end and fix what your change broke; look at a screenshot of the pane (Genesis 1 in the
fixture's tagged Bible `kjvs`, and John 1 in TAGNT) and describe it in your report. No network in tests. LF endings. Don't edit
`docs/tasks/followups.md`. Commit on your branch ending `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; don't push;
don't commit `frontend/dist`.
