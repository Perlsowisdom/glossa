# T60: Continuous scrolling when reading books

Brief for one agent (Sonnet), 1 December 2026. The user: "I'd like the option for infinite scrolling when reading
books."

Glossa already has a Scroll layout (`frontend/src/booklayout.ts`, `document/bookscroll.ts`), chosen under the reader's
Aa button ("Books: Pages / Scroll"). Either the user didn't find it or it didn't feel continuous. Make it both easy to
find and truly continuous.

Read these first: `AGENTS.md`; `frontend/src/booklayout.ts`, `bookhelpers.ts`, `document/bookpaging.ts`,
`bookscroll.ts`, `bookpos.ts`, `bookmarks.ts`, `bookink.ts`, `bookmenu.ts` and `views/reader.ts`, plus the Study-mode
Aa button; the book e2e files (search `frontend/e2e` for `scroll` and `layout`).

## What to check and fix

- **Continuous.** In Scroll, an EPUB reads from start to end with no button press:
  - the next chapter loads below before the reader reaches the end, and the previous one above when scrolling up;
  - the place doesn't jump when a chapter loads;
  - chapters far away are unloaded, so memory stays flat in a long book.

  PDFs scroll page after page the same way. Fix whatever falls short, and say what you found.
- **Place, links and marks.** These all work in Scroll as in Pages, and the place is kept when switching layout:
  - the saved place;
  - the contents list;
  - links within the book;
  - search results;
  - highlights, notes and ink.
- **Easy to find.** Add "Scroll through the book" and "Page by page" to the book's own ⋯ menu, and a "Books" row in the
  nearest Settings page for reading. It's the same setting, kept on this device. Keep the Aa control. Call it "Scroll";
  the word "infinite" isn't needed.
- Narrow screens already default to Scroll; keep that.

## Tests

- e2e:
  - a test EPUB with several chapters, scrolled from the first to the last without a click;
  - the place kept after reopening;
  - a highlight made in Scroll shown in Pages;
  - switching layout from the ⋯ menu and from Settings;
  - a PDF scrolled across pages.
- A screenshot at 1536×816 of a chapter boundary in Scroll.
- Run only the files you touch. Do not run the full e2e suite; the coordinator runs it after merging.

## Rules

- No real network; never use the user's real Glossa library; use the repository's test books.
- Run `npm ci` in `frontend/`; no junctions. Run long commands with timeouts, and close every process you start,
  including `glossa-e2e.exe` and e2e node processes. One e2e process at a time.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
