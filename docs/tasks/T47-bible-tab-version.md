# T47: Choose a Bible's version from its tab

Brief for one agent (Sonnet), 28 November 2026. The user asked: "I want the user to be able to click on the tab for a
bible and select a different version instead of the menu on the top bar."

Today a Bible tab is labelled, for example, "ESV · Isaiah 64". The version is chosen with the "ESV" button in the
pane's top bar (`biblesBtn` in `frontend/src/document/bible.ts`, passed to the bar as `tools`). That button opens
the "Bibles to show" popover: installed Bibles as toggles for reading side by side, and library books typed as
Bible.

Read these first:
- `AGENTS.md`;
- `docs/ui-requirements.md`;
- `frontend/src/document/bible.ts`, `studygrid.ts` (`tabButton`), `view.ts` (`tabLabel`) and `popover.ts`;
- `frontend/e2e/bibles.e2e.mjs`, `bibles2.e2e.mjs` and the e2e files that use tabs and panes.

## What to build

- **The tab opens the version list.**
  - On a Bible tab, the version part of the label ("ESV", or "ESV, KJV" when side by side) becomes its own small
    control inside the tab, with a ▾ after it.
  - Clicking it opens the "Bibles to show" popover anchored under the tab. It holds the same contents as today:
    the toggles, the side-by-side hint, and the library Bibles that open at the passage.
  - Clicking the rest of the tab still just selects the tab. Clicking the version part of an inactive tab selects
    the tab and opens the list.
  - Dragging, middle-click to close, the close button and the arrow keys behave as now.
- **Quick switch.**
  - Picking a single Bible in the list while one is shown **replaces** it. Today every pick is a toggle that adds a
    column, so two clicks are needed to swap ESV for KJV. Make the common case one click: in the list, a plain click
    swaps the version.
  - "Side by side" is a clear second action: a ＋ on each row, or a checkbox mode, whichever reads more plainly;
    choose one and explain it in the hint. Keep at least one Bible chosen.
  - What is chosen is saved per tab, as now (`host.tab().modules`).
- **Remove the top-bar button.**
  - Drop `biblesBtn` from the pane's bar for Bible tabs, so the tab is the one place.
  - Keyboard: when a Bible tab has focus, `Alt+↓` (or `Enter` on the version part) opens the list. Add it to the
    keyboard help and the tab's `title`.
- **Accessibility.**
  - The version part is a real `button` with `aria-haspopup` and `aria-expanded` and a label such as "Change Bible
    (ESV)".
  - Don't put a button inside the tab button (invalid HTML). Make the tab a group holding two buttons, like the
    close button today.
  - Tab order and the tablist arrow keys must still work.
- **Small screens and touch.** The control must be large enough to tap (the project's minimum target size) and
  must not make the tab grow so that the passage disappears. Shorten to the abbreviation with an ellipsis when
  space is tight.
- **Other tab kinds** are unchanged.

## Tests

- **Unit tests** for any new label or words helpers.
- **e2e** (extend `bibles*.e2e.mjs`):
  - the tab shows the version control;
  - clicking it opens the list under the tab;
  - one click swaps ESV for another installed Bible, and the text and tab label change;
  - side by side adds a column;
  - the top-bar button is gone;
  - clicking the rest of the tab only selects it;
  - an inactive tab's version part selects it and opens the list;
  - `Alt+↓` opens it;
  - dragging a tab still works.
- Screenshots at 1536×816, and one narrow (about 800 px wide).
- Run only the files you touch while working, then the full suite once at the end.

## Rules

- No real network; never use the user's real Glossa library.
- Permissive licences only.
- Run `npm ci` in `frontend/`; no junctions.
- Run long commands with timeouts, and close every process you start, including `glossa-e2e.exe` and e2e node
  processes.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Commit after each step.
- Use `scripts\build.ps1` for any app build.
- Plain words in the interface.
