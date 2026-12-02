# T62: Trim the test suites

Brief for one agent (Sonnet), 2 December 2026. The user: "474 is WAY too many tests."

Today there are about 470 unit tests (vitest, 51 files) and 159 e2e checks (41 files). 273 unit tests, in 31
`*words.test.ts` files, only check that a label or sentence reads as written. Several e2e files cover the same feature
two or three times. Go tests are out of scope; leave them alone.

Read these first: `AGENTS.md`; `frontend/package.json` (test scripts); the list of `frontend/src/**/*.test.ts` and
`frontend/e2e/*.e2e.mjs` files, plus the e2e runner and shared helpers. Read a test file before you cut it.

## What to do

1. **Wording tests.** Delete tests that only assert interface text: labels, sentences, plurals, titles. Keep a test
   only when it checks real logic that happens to live in a words file, such as parsing a typed reference, matching
   book names, formatting dates or counts with a rule, or choosing between states. Aim for about 20 kept in total.
   Delete a file once it is empty.
2. **Logic tests.** Merge repeats and near-duplicates across the 20 logic files (most room is in `grid.test.ts` and
   `markdown.test.ts`). Keep one test per distinct behaviour or bug fixed. Aim for about 80.
3. **e2e.** Cut to about 40 checks that cover the core paths once each: start-up and library; open and read an EPUB and
   a PDF (Pages and Scroll); Bible tabs (version and passage); notes and editing; search; highlights, notes and ink;
   study grid; Settings; sync summary; plugins (one Any check, one plugin-permission check); updates (ready and
   check); Report a problem; Help. Fold details into the core check where cheap; drop the rest. Merge or delete files
   so no feature is spread over several. Remove fixtures and helpers nothing uses any more.
4. **Rules.** Add to `AGENTS.md`, under testing:
   - No unit tests that only check interface wording.
   - At most one e2e check per feature, added or extended only when it covers a path no other check covers.
   - Unit tests are for logic: parsing, ranges, layout maths, state changes, and bugs that were fixed.
5. In your final report, list each file kept, merged or deleted with its old and new count, and say what behaviour, if
   any, lost all coverage.

## Tests

- `npx vitest run` must pass in `frontend/`.
- Run each e2e file you kept or changed once, one at a time. Do not run the e2e suite twice; the coordinator runs the
  full suite after merging.
- `npx tsc --noEmit` (or the project's typecheck script) must pass.

## Rules

- No real network; never use the user's real Glossa library.
- Don't change app code, only tests, fixtures, test helpers and `AGENTS.md`. If a test can only be kept by changing
  app code, delete it and note it.
- Run `npm ci` in `frontend/`; no junctions. Run long commands with timeouts, and close every process you start,
  including `glossa-e2e.exe` and e2e node processes. One e2e process at a time.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Use `scripts\build.ps1` for any app build.
