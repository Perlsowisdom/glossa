# T59: Choose the book and chapter from the Bible tab

Brief for one agent (Sonnet), 1 December 2026. The user: "the book of the bible should be selected from the tab where
you can select the bible translation too."

T47 made the version part of a Bible tab ("ESV ▾") its own button that opens the Bibles list. Do the same for the
passage part ("Isaiah 64").

Read these first: `AGENTS.md`; `docs/tasks/T47-bible-tab-version.md` (follow the same patterns and accessibility);
`frontend/src/bibletabwords.ts`, `frontend/src/document/studygrid.ts` (`tabButton`), `document/bible.ts` (the place
input and how a passage is opened), `popover.ts` (`reanchorPopover`) and `shell/rail.ts` (keyboard help);
`frontend/e2e/bibles.e2e.mjs` and `bibles2.e2e.mjs`.

## What to build

- **The passage part of a Bible tab becomes a button** ("Isaiah 64 ▾", aria-label "Change passage (Isaiah 64)") beside
  the version button, in the same tab group. Clicking it opens a chooser anchored under the tab:
  - a box to type a reference at the top (the same parsing as the place input), focused when it opens;
  - the books in order, in an Old Testament and a New Testament group (and the deuterocanon when the shown Bible has
    it), with the current book marked;
  - choosing a book shows its chapters as a grid of numbers. Choosing a chapter opens it in this tab and closes the
    chooser. Esc goes back from chapters to books, then closes.
- Only books the shown Bible actually has are offered.
- Clicking the rest of the tab still only selects it. An inactive tab's passage button selects the tab and opens the
  chooser. Dragging, middle-click, close and the arrow keys behave as now.
- **Keyboard:** Alt+↑ on a Bible tab opens the passage chooser (Alt+↓ stays the version list). Add it to the keyboard
  help and the tab's title.
- **Narrow windows:** the version and passage buttons shorten with an ellipsis before the tab grows, and both stay
  large enough to tap.
- Keep the existing place input in the pane; this is a second way in, not a replacement.

## Tests

- Unit tests for new words or book-list helpers.
- e2e (extend `bibles*.e2e.mjs`):
  - the button shows, and opens the chooser under the tab;
  - choosing a book then a chapter opens it, and the tab label changes;
  - typing a reference works;
  - Esc steps back;
  - an inactive tab's button selects it;
  - Alt+↑ opens it;
  - the version button still works.
- Screenshots at 1536×816 and about 800 px wide.
- Run only the files you touch. Do not run the full e2e suite; the coordinator runs it after merging.

## Rules

- No real network; never use the user's real Glossa library.
- Run `npm ci` in `frontend/`; no junctions. Run long commands with timeouts, and close every process you start,
  including `glossa-e2e.exe` and e2e node processes. One e2e process at a time.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
