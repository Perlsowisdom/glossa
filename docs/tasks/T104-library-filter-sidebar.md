# T104: Library filters in a collapsible sidebar, as a list

Brief, 14 December 2026. Builds part 3 of the layout mock-up
([docs/mockups/T101-layout.html](https://github.com/Perlsowisdom/glossa/blob/main/docs/mockups/T101-layout.html)), with the user's
change. Open the mock-up's "Proposed" Library part first.

## The user's decisions

- The Filter button becomes an icon-only button (filter icon, tooltip and aria-label "Filter", with the chosen count as today).
  It opens and closes a second sidebar between the rail and the books, holding today's filters (Type, Tradition, Author, Era,
  Licence, and any other facet there today, including collections and folders if the popover has them). The books stay visible
  and update as you tick. The sidebar has a heading "Filter books", Clear all, a close button, and "N of M books shown" at the
  bottom. Open or closed is remembered (prefs) between visits.
- **Not chips.** The user doesn't like the pill chips: inside the sidebar each facet is a plain vertical list, one row per value:
  checkbox, name, count on the right. Facets can collapse (a disclosure per heading); a long facet (Author) shows the first 8 with
  "Show all N". Zero-count values are dimmed as today. Keyboard: Tab through, Space ticks.
- The removable active-filter chips in the tools row can stay (they show what is on when the sidebar is closed).
- The library window (T99, `Glossa --window library`) uses the same view, so it gets the sidebar too; check it still fits.

## Files

[frontend/src/views/library.ts](https://github.com/Perlsowisdom/glossa/blob/main/frontend/src/views/library.ts),
[frontend/src/facets.ts](https://github.com/Perlsowisdom/glossa/blob/main/frontend/src/facets.ts), `facetwords.ts`,
`librarywords.ts`, `frontend/src/style.css` (add a new section; other agents edit style.css too, so don't reorder existing rules)
and their tests. Don't touch `shell/rail.ts` or `views/reader.ts`.

## Checks

- vitest for touched words files; `npx tsc --noEmit`; `npm run build` must work (don't commit `frontend/dist`).
- Update the e2e checks that use the filter popover (grep `frontend/e2e` for `filter-btn`) and run only those files.
- Keep LF endings. Don't edit `docs/tasks/followups.md`; put anything left over in your report. Commit on your branch; don't push.
