# T108: Reverse interlinear: the original words under your English Bible

Brief, 15 December 2026. From the user, after trying T107: "It's better, but I'd like its functionality to be closer to logos
interlinear." The coordinator read Logos's public help page on interlinears (features only; nothing of Logos's data, files or
formats is used, ADR 0007). What Logos has that Glossa lacks, in order of weight:

- **Reverse interlinear (the main gap).** You read your own English Bible, and under each English word appear the original word(s)
  it translates, with rows you choose (the English "surface", the original word, transliteration, lemma, Strong's, morphology, the
  original's gloss). Small numbers under the original words give their order in the Hebrew or Greek, since the English order differs.
  Glossa today only does the "traditional" kind: the STEPBible Hebrew or Greek text with English under it.
- A bottom pane of rows, Reader's Edition (hide the helps for frequent or known words) and word actions: these are T109, after this.

## What to build

1. **Which Bibles qualify.** Any installed Bible whose words carry Strong's numbers (`<w s="…">` in its markup; the module's
   `strongs` table is non-empty), e.g. the KJV with Strong's from CrossWire. Work it out from what is installed; don't make people
   reinstall. The module list the frontend gets should say whether a Bible is tagged.
2. **The data (Go, `internal/bible`).** A command that, for one tagged Bible and one chapter (or the range the pane has loaded), gives
   for each tagged English word the original word(s) behind it:
   - From the installed TAHOT/TAGNT verse at the same reference (use the versification map), matched by Strong's number: the nth
     use of a number in the English verse goes with the nth in the original; a word with several numbers gets several originals.
     From the match: the original surface form, transliteration, lemma, grammar, the original's gloss, and its 1-based position in the
     original verse (the word order number). Use the Nestle-Aland reading.
   - Where no original text is installed for that book, or nothing matches: from an installed Strong's dictionary (`entries` keyed
     by `strong`): lemma, transliteration, gloss. Failing that, the number alone.
   - English words with no number (supplied words, "and" folded into a Hebrew prefix) get nothing.
   Keep it fast for a chapter (one query per verse set, not per word). Unit tests with small fixtures (the existing STEPBible and
   OSIS fixtures in `internal/bible` testdata); no network.
3. **The display.** Interlinear on a tagged English Bible draws each tagged English word (or the run of words one `<w>` covers) as a
   stack: the English on top in the verse's normal order, the chosen lines under it. Lines: Original (with the word order number as a
   small subscript, its own on/off line "Word order"), Transliteration, Lemma, Strong's, Grammar, Gloss. Hebrew lines run right to
   left within the stack; the verse stays left to right. Words with no data keep their place with empty lines, so lines align. Reuse
   `document/interlinear.ts` and `interlinearwords.ts` (extend `Lines` and `LINE_LABELS`; old saved choices must still read). The
   lines bar shows only the lines that make sense for the kind of interlinear in view. A click on a stack opens the Word tool, as now.
   Copying and highlights keep working on the English text only.
4. **The Interlinear button** (T107). It now works on one tagged Bible as well as on a STEPBible original. On a tagged Bible with no
   original text installed for its book, interlinear still turns on (dictionary data) and one line offers "Get the Hebrew and Greek
   for word order and grammar" through the existing `getOriginals` flow. On a Bible without Strong's numbers, say so in one line,
   list the installed tagged Bibles to switch to, and offer the STEPBible originals as now. Read aloud reads the English only.
5. **ADR.** Add an addendum to `docs/adr/0022-interlinear-display.md` for the reverse interlinear (the English Bible's own Strong's
   tags plus TAHOT/TAGNT; no new data source), with its status **Proposed**. Don't change the ADR's own status.

## Files

`internal/bible/` (new file for the matching, plus its command in `commands.go`), `frontend/src/api.ts`, `document/bible.ts`,
`document/interlinear.ts`, `interlinearwords.ts` and its test, `frontend/src/style.css` (interlinear rules, in place), `docs/modules.md`
for the new command, the ADR addendum. Other agents may be working on `views/notes.ts`, `shell/menu.ts`, `app/dock.go`, `rail.ts`
and e2e files other than `interlinear.e2e.mjs`; don't touch them.

## Checks and rules

- `go test` for `internal/bible/...`; vitest for touched words files; `npx tsc --noEmit`; `npm run build`. Don't add new e2e checks;
  run `npm run e2e -- interlinear` once at the end and fix what your change broke. Look at a screenshot of a reverse interlinear
  verse (Genesis 1:1 and John 1:1 in the fixture's tagged Bible) to check the layout, and say in your report what it looks like.
- No network in tests. LF endings. Don't edit `docs/tasks/followups.md`; put leftovers in your report. Commit on your branch with
  `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; don't push; don't commit `frontend/dist`.
