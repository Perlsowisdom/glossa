# T75b: Interlinear display (build)

Brief, 11 December 2026. This is item F3 of `docs/tasks/user-bug-list-2026-12-09.md`. On 11 December the user approved the recommendation in `docs/sources/interlinear.md` section 5 ("Yes, build it"). Read that document first, especially sections 2.1, 4 and 5.

## Decisions already made

- **Data.** STEPBible TAHOT and TAGNT, which Glossa already offers as one-click downloads (`internal/bible/repos/datasets.go`).
  - Keep them as downloads; never bundle them.
  - Keep the attribution footer.
  - No other data source in this task: no SBLGNT, MorphGNT, MACULA, OpenGNT or unfoldingWord.
- **First layout:** word stacks in original word order. Reverse interlinear is a later task.
- Write one ADR, the next number, "Interlinear display", marked Proposed.

## What to build

1. **Importer (`internal/bible/step.go`).** Keep what is dropped today:
   - the transliteration;
   - the lemma or dictionary form;
   - the Hebrew prefix and suffix split (the `/` segments, with the gloss split to match).

   Store them as new attributes on the module's `<w>` words, in the same style as `s`, `m` and `g`. Choose names and record them in the ADR.
   - Bump the module format or version so Glossa can tell that an installed TAHOT or TAGNT predates this.
   - Offer a one-click **"Reinstall to get interlinear lines"** where the interlinear is opened on such a module.
   - Old modules keep working without the new lines.
2. **Interlinear view:** a display mode of an existing tagged Bible tab, not a new module kind.
   - It is turned on from the tab's menu or top bar ("Interlinear"), but only for a Bible whose words carry tags. It is remembered per tab.
   - Each word is a stack, in this order:
     - original script;
     - transliteration;
     - English gloss, with supplied words shown as in the source;
     - optional lines: Strong's number, morphology (grammar code, with a readable expansion on hover if Glossa already has a morph parser; otherwise the raw code), and lemma.
   - The line choices are in the view's settings (Aa or the pane's menu) and remembered on this device.
   - **Hebrew is right to left:**
     - each verse's run of stacks uses `dir="rtl"`, so stacks run right to left and wrap correctly;
     - transliteration and gloss inside a stack stay left to right;
     - prefix and suffix segments show joined in the stack, with the split visible in the gloss.
   - Greek is left to right.
   - Verse numbers stay visible. Copying text copies the original words.
   - **Clicking a stack** opens the existing word study for its Strong's number. Hover shows the existing quick look-up if there is one.
3. **Reader and Study.**
   - In the Reader, the default lines are original plus gloss.
   - In a Study pane, the default is all the main lines.
   - Both share the line settings once changed.
   - Read aloud (T74) reads the gloss line in interlinear mode, or is disabled there with a short reason. Choose the simpler, and say which.
4. **Performance.** A whole chapter (Psalm 119, John 6) must render and scroll smoothly. Measure, and report the time to render Psalm 119.
5. **Size.** Measure the installed module size of TAHOT and TAGNT before and after the importer change, and report it.

## Tests and rules

- **Go tests:**
  - the importer keeps transliteration, lemma and segments, using small fixture lines written for the test in the STEP format (not copied data files);
  - old-format detection;
  - the policy test if commands change.
- **Vitest:**
  - building stacks from tagged words;
  - right-to-left grouping;
  - the line settings.
- **E2e:** one file, `interlinear.e2e.mjs`, using a small test module built from fixtures (no real download). It checks:
  - turning it on;
  - Hebrew right-to-left order and Greek left-to-right;
  - line toggles;
  - clicking to word study;
  - the reinstall prompt on an old-format module;
  - restart keeps the mode.
- Take screenshots `t75-*.png`, light and dark: Genesis 1 (Hebrew) and John 1 (Greek) in a Study pane with all lines, and the Reader with original plus gloss.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash or switch branches.
- Don't touch the main checkout, the user's library or `%LOCALAPPDATA%\Temp\glossa-check`.
- No new dependencies and no real network. Don't download STEPBible data.
- Run every command in the foreground. If the harness moves a long run to the background, wait for it.
- Before finishing, run `gofmt -l`, `go vet ./...`, `go test` for touched packages, `npm run build`, vitest, and the one e2e file on its own.
