# T49a: Three small fixes to the Any plugin

Brief for one agent (Haiku), 1 December 2026. The user agreed to these after T49 (see `docs/tasks/followups.md`,
"Any plugin (T49)"). Keep the change small. Don't redesign anything.

Read these first, and only these unless you need more:
- `AGENTS.md`;
- `docs/plugins.md` (menus, `ready()`, `menu()`, the settings card);
- `plugins/any/src/flows.ts` (`importFlow`), `plugins/any/src/api.ts` (`types`, `pageType`) and
  `plugins/any/src/main.ts`;
- `internal/plugin/builtin/any/plugin.json`;
- `frontend/src/views/plugins.ts` (around line 106, the switch hint) and the code that draws plugin menu entries
  (search for where `when: "ready"` is checked in `frontend/src`);
- `plugins/build.mjs` and `frontend/e2e/any.e2e.mjs` with `fake-any.mjs`.

## 1. Import pages of every supertag

Today "Import from Any…" lists plain pages only, so a page with a supertag can't be imported.
- List pages of every type the space uses, leaving out only the system types the send dialog already leaves out
  (any, space index, type, collection, and built-in types other than the plain page).
- Show each page's supertag next to its title in the list (for example "Romans 8 · Sermon").
- On import, the link keeps the page's type, so a later send keeps that supertag (it must not reset it to Plain
  page).

## 2. "Update in Any" for a linked item

Today the note and sermon menu says "Send to Any" even when the item is already linked.
- Show "Update in Any" when the open note or sermon has a link, and "Send to Any" when it doesn't.
- Use the host's existing way for a plugin to word a menu entry if there is one (`menu()`); if there isn't, add the
  smallest general one (for example an optional `label` in what `menu()` returns), and add it to `docs/plugins.md`
  and `docs/glossa.d.ts`.

## 3. The card's switch hint

In Settings → Plugins, every plugin's switch says "Off until you turn it on." even while it is on.
- While on, show nothing under the switch (or "On.", whichever matches the rest of Settings).
- While off, keep "Off until you turn it on."

## Tests

- Add or extend tests only for what you change:
  - the plugin's tests (Go, against the fake Any) for import listing typed pages and keeping the type;
  - a unit test for the menu label;
  - one e2e check in `any.e2e.mjs`: a typed page appears in Import, and a linked note's menu says "Update in Any";
  - the switch hint in the plugin card, in the existing plugins e2e or a unit test.
- After changing the plugin's source, rebuild the bundle with `npm run build` in `plugins/` (run `npm ci` there first)
  so `go test ./internal/plugin` passes its bundle check.
- **Run only the test files you touch.** Do not run the full e2e suite; the coordinator runs it after merging.
- One screenshot at 1536×816 of the Import list with a typed page.

## Rules

- No real network. Never contact the user's real Any. Never use the user's real Glossa library.
- Run long commands with timeouts, and close every process you start, including `glossa-e2e.exe` and e2e node
  processes. One e2e process at a time.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Commit after each of the three parts.
- Plain words in the interface.
