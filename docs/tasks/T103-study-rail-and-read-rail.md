# T103: Study's top bar into the rail, and Read with a hiding rail instead of Leave Focus

Brief, 14 December 2026. Builds parts 1 and 2 of the layout mock-up
([docs/mockups/T101-layout.html](https://github.com/Perlsowisdom/glossa/blob/main/docs/mockups/T101-layout.html)), with the user's
changes. Open the mock-up in a browser and read its "Proposed" Study and Read parts first.

## The user's decisions

- Study: the top bar goes; only the pane tabs stay above the panes. Its items move into the left rail, in groups, icons with hover
  tooltips (labels when the rail is Expanded), as in the mock-up, **except**: no Contents, no chapter arrows (Chapter pair) and no
  Go to passage on the rail. The passage and version buttons in a Bible tab (T59, `grid-tab-pass`, `grid-tab-ver`) already choose
  book and chapter, so those are redundant. Keyboard stays: Ctrl+L and Alt+↑ open the selected tab's passage chooser, Alt+← and
  Alt+→ still move a chapter or section (keep the existing handlers; only the buttons go).
- So the rail's Study tools are: Find in this pane (Ctrl+F), Bibles, Reading settings (Aa), Grid presets (unless the user turned
  the rail one off, as today), More (Passage report, Notes on this passage, Print or save…, Reading plans). Same popovers and
  actions as today, anchored beside the rail icon. In Read mode on a book or Bible, Aa and Find are offered the same way.
- Today's reading line (plan card) keeps working: put it at the top of the panes area or wherever it sits now without the bar;
  don't lose it.
- Read (Focus on a note or sermon): no "Leave Focus" button. The rail hides itself and slides in over the text when the pointer
  reaches the left edge, or with Alt+0 or F6 (the existing "Hide automatically" edge and reveal in
  [frontend/src/shell/rail.ts](https://github.com/Perlsowisdom/glossa/blob/main/frontend/src/shell/rail.ts) already do this; reuse
  them for Focus whatever the user's own Hide setting is). Moving away or Esc hides it again. Esc with the rail hidden still leaves
  Focus to Study as today. The text uses the full width. The sidebar stays hidden in Focus.

## Files

[frontend/src/views/reader.ts](https://github.com/Perlsowisdom/glossa/blob/main/frontend/src/views/reader.ts),
[frontend/src/shell/rail.ts](https://github.com/Perlsowisdom/glossa/blob/main/frontend/src/shell/rail.ts), `frontend/src/main.ts`
(only the focus lines), `frontend/src/style.css`, `frontend/src/shellwords.ts` and their tests. Another agent adds a Menu button at
the top of the rail at the same time (T105): don't add one; leave the top of the rail as it is.

## Checks

- vitest for touched words files; `npx tsc --noEmit`; `npm run build` must work (don't commit `frontend/dist`).
- Update the e2e checks that click top-bar items (grep `frontend/e2e` for the bar's classes and labels) so they use the rail, and
  the Focus e2e check so it uses the edge or Alt+0 instead of Leave Focus. Run only the e2e files you touch.
- Keep LF endings. Don't edit `docs/tasks/followups.md`; put anything left over in your report. Commit on your branch; don't push.
