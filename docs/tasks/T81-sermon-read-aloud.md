# T81: Read aloud for sermons

Brief, 12 December 2026.

T74 added read aloud for Bibles, books and notes. Sermons were left out. The follow-up is in `docs/tasks/followups.md`, under "Read aloud and interlinear":

> Read aloud: sermons are not covered (notes are).

## What to build

1. **A Read aloud entry for sermons.** Copy how notes do it in `frontend/src/notepage.ts`, at about line 185:
   - a `SpeechSource` whose units are the title, then each paragraph, heading and list item, using `blockUnits` from `readaloud.ts`;
   - a "Read aloud" / "Stop reading aloud" entry in the sermon's actions menu.

   The sermon page is `frontend/src/sermonpage.ts`. Find where its pane view is built and offer `speech` there, the same way a note does. Then the pane's speaker button and the existing shortcuts work for sermons too: Alt+R to read, Alt+Shift+R to stop, Alt+Shift+Up/Down to move between units.
2. **What gets read.** Read the sermon text, the part the preacher says, in order. Leave out:
   - the outline column and strip;
   - the toolbar, and any sidebar.

   Notes to the preacher, if sermons have a kind of block that isn't spoken, should be left out too. If there is no such block, say so in your report. Reference chips and verse quotes inside the text are read as the words they show, the same as in notes.
3. **Highlighting and stopping.** These must behave as they do for a note:
   - the unit being read is highlighted and scrolled into view;
   - reading stops when the sermon is closed, its tab is hidden or another thing starts reading.
4. **Tests.**
   - Extend `frontend/e2e/readaloud.e2e.mjs` with a sermon: open one, start Read aloud, check that it reads the title and then the first block (the existing check has a stand-in for speechSynthesis; reuse it), and check that the outline is not read.
   - Take one screenshot of a sermon being read with the current unit highlighted, in light mode, and say its path in your report.
   - Add a vitest test if you add any pure logic.
5. **Follow-ups file.** Move the sermon part of that bullet in `docs/tasks/followups.md` to "Fixed", with one line on what was done. Leave the book-language part where it is. Add any new follow-ups.

## Rules

- No real network. Use scratch libraries only. Never touch the user's real library, `%LOCALAPPDATA%\Programs\Glossa` or `%LOCALAPPDATA%\Temp\glossa-check`. Use no real system voice: the e2e check uses its stand-in.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash. Don't switch branches. Keep LF line endings.
- Run every command in the foreground, and never start a second e2e run while one is running. Don't run the full e2e suite: run `readaloud.e2e.mjs` and any other check you touched.
- Before finishing, run `npm run build` and `npx vitest run` in `frontend`.
