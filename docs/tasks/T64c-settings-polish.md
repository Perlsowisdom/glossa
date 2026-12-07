# T64c: Settings polish

Brief for one agent (Sonnet), 7 December 2026. T64a (the Settings redesign) and T64b (its docs) are merged. The
coordinator's review of T64a's screenshots found five small things left. Fix them, nothing else.

Read these first: `AGENTS.md` (including its Testing section); `docs/tasks/T64a-settings-redesign.md` (the agreed design:
one style, every setting a row in a card, label and short hint on the left, control on the right, small section headings
above cards, content up to about 52rem); `frontend/src/views/settings.ts`, `sync.ts`, `plugins.ts`, `commands.ts`; the
Settings rules in `frontend/src/style.css`.

Commit after each step.

## What to fix

1. **Sync page:** there is an empty gap above "Remember on this device", and the card is narrower than the cards on
   the other pages. Make it the same width as the rest and remove the gap. Keep every control, the wording about
   encryption, and the order of the steps.
2. **Plugin cards** (Plugins page, Installed and "Included with Glossa"): the on/off switch sits above the title row.
   Put it on the right of the title row, like every other row's control. The "Not reviewed" mark, the permissions
   line and the buttons stay as they are; never hide or weaken any of them.
3. **Privacy page:** the Any and Calibre rows (and any other row) run to three or four lines. Cut each row's note to
   one line at the 1536 px width (a second line at 900 px is fine). Nothing that says what is sent or reached over the
   network may be lost: if a note can't be shortened without that, keep the key part and leave the rest to the page the
   "Change" link opens.
4. **Commands page:** bring it into the row-in-card style: each command a row with its name and short hint on the
   left and its control (button or switch) on the right. Keep every command and what it does.
5. **`frontend/e2e/store-shots.mjs`:** it still shoots `#settings/privacy` where it means the book switches, which
   moved to Free books (`#settings/freebooks`). Point each shot at the page that now holds what it means to show.

## Tests

- No new tests; no wording tests. Run only the e2e files you touch (likely `manager` or `layout-sanity` if a selector
  moved), one at a time; never the full suite. `npm run build` and vitest in `frontend`.
- Screenshots of Sync, Plugins, Privacy and Commands at 1536 x 816 (light) and 900 x 700 (dark), into
  `frontend/e2e/shots/t64c-*.png`, listed in your report.

## Rules

- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`. No real network
  in tests. Never touch the user's real library, keys or apps.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank line,
  then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use the existing CSS variables (light, dark and installed themes). Plain words. No new dependencies.
- If something can't be done as written, do the rest and say what and why in the report.
