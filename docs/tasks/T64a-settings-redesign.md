# T64a: Settings redesign (build)

Brief for one agent (Sonnet), 6 December 2026. The user (2 December): "The UX/UI is pretty terrible." The design was
agreed with the user on 5 and 6 December from a mock-up. **This part** builds it. **T64b** (a separate, later agent)
writes the docs.

Read these first: `AGENTS.md` (including its Testing section); `frontend/src/views/settings.ts`, `plugins.ts`,
`pluginbrowse.ts`, `pluginpage.ts`, `connections.ts`; the Settings rules in `frontend/src/style.css` (around lines
650-660 and 886-930); `docs/e2e-scope.md`; `docs/tasks/followups.md` (the T63 and T64 items).

Commit after each step.

## What is wrong now

- "General" holds 11 of 15 pages. Connections is an empty page that only points to Plugins. Book sources are split:
  the API.Bible key is on "Bibles online", the CCEL and Gutenberg switches and the Bible catalogues are on Privacy.
- Three page styles: rows in cards (Appearance, Updates), a plain stacked form (Sync), and Privacy's two-column list of
  long paragraphs with small On/Off badges.
- Page content stops at 44rem, so on a wide window two thirds of the screen is blank.
- **The 800 px jump:** a viewport `@media (max-width: 820px)` rule and a `@container settings (max-width: 640px)` rule
  both change the page list, so it changes shape twice as the window narrows.

## The agreed design

1. **The page list (nav), in five groups:**
   - **Look and reading:** Appearance, Writing, Right sidebar.
   - **Books:** Bibles online, Free books (new page), Citations.
   - **Your data:** Your data, Sync, Privacy, Assistant model (the page now called Model; its id stays `model`).
   - **Plugins:** Plugins, Find new plugins (new page), then each installed plugin's own page, as today.
   - **Advanced:** Updates, Commands, About.
2. **Every group heading folds.** The heading is a button with a chevron and `aria-expanded`. At first every group is
   open except Plugins, which starts folded. The group that holds the page being shown always opens (also when a link
   or `#settings/plugin-<id>` opens a page inside a folded group). Each group's open or folded state is kept on this
   device with the existing `loadPref`/`savePref` (`frontend/src/state.ts`).
3. **Free books** (new page, id `freebooks`): the Bible catalogues switch, CCEL and Gutenberg, moved from Privacy with
   the same commands and the same wording of what each sends, shortened where it is long.
4. **Privacy** becomes a short overview. One line says Glossa sends nothing about you and only these features use the
   internet, each off until turned on. Then one row per feature that can use the network: its name, a one-line note
   of what it reaches, an On/Off state, and a "Change" link that opens the page where it is set (Bible catalogues,
   Free books, Bibles online, Updates, Plugins, the assistant model if it calls a service, citation styles). The full
   explanations stay in `docs/privacy.md`; link to it once at the bottom if there is an existing way to open docs,
   otherwise don't. The **problem log** switch and "Report a problem…" move to **About**.
5. **Plugins page:** first the "Use plugins and themes" switch, then a row with the search box (installed plugins and
   themes) and a clear **Find new plugins** button, then Installed and "Included with Glossa". When the search finds
   nothing installed, show "Search the store for "<words>"", which opens Find new plugins with those words in its
   search.
6. **Find new plugins** (new page, id `plugins-browse`): today's Browse (search, kind filter, details, Install or
   Update), as its own page. The store is still fetched **only** when this page is opened (ADR 0009); nothing in the
   background. Keep the line that says what opening it fetches.
7. **Connections page removed.** `#settings/connections` opens Plugins. Remove `connections.ts` if nothing else uses it.
8. **One page style:** every setting is a row in a card: the label and a short hint on the left, the control on the
   right; small section headings above cards. Bring Sync, Privacy, Your data, Bibles online, Citations, Assistant
   model and About into that style. Long hints are cut to one or two plain sentences; nothing that tells people what
   is sent over the network may be lost (move it to the row's hint or to the Privacy overview).
9. **Width:** page content up to about 52rem.
10. **Narrow windows:** delete the Settings part of the `@media (max-width: 820px)` rule. Only the container query
    decides. When the Settings view is narrower than about 640px, the nav is replaced by one `<select>` above the
    page, with an `<optgroup>` per group (plugin pages under Plugins). No jump between 600 and 900 px.

## Must keep

- Every existing `#settings/<id>` link (`plugins`, `model`, `sync`, `updates`, `commands`, `plugin-<id>`, and the
  rest). Grep for `#settings` across `frontend/src` and `internal`.
- The "Use plugins and themes" switch, each plugin's page, install screen, "Not reviewed", permission approval: never
  weaken any of them.
- Updates hidden in the Microsoft Store build, as today.
- Keyboard: the nav, the fold buttons and the select work with the keyboard; focus goes to the page heading when a
  page opens, as today.
- Light and dark themes, and installed themes (use the existing CSS variables).

## Tests

- Unit tests only for logic (for example which groups are open given the stored state and the current page). No
  wording tests.
- e2e: update the checks that break (`layout-sanity`, `manager`, `store`, `plugins`, `updates`, `sync`, and any other
  that opens Settings pages by name). Run **only** the e2e files you touch, one at a time; never the full suite.
  At most one new e2e check: fold a group, reload, it stays folded; open a plugin page by link and its group opens.
- Run `go vet ./...` and `go test ./...` only if you change Go; `npm run build` and vitest in `frontend`.
- Take screenshots of the new Settings at 1536 x 816 and 900 x 700, light and dark, and at 620 px wide (the select),
  into `frontend/e2e/shots/t64a-*.png`, and list them in your report.

## Rules

- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`. No real network
  in tests. Never touch the user's real library, keys or apps.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank line,
  then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Plain words in the interface. Permissive licences only; no new dependencies unless unavoidable.
- If part of the design can't be done as written, do the rest and say what and why in the report.
