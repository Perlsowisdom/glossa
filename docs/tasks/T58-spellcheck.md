# T58: Spellcheck in the app

Brief for one agent (Sonnet), 1 December 2026. The user: "spellcheck doesn't work on the app."

The editor root already sets `spellcheck="true"` (`frontend/src/docpage.ts`), yet the user sees no spellcheck. Find out
why on each platform and make it work in notes, sermons and other places people write prose (titles, comments in
lists). Inputs that take references, searches or addresses keep `spellcheck="false"`.

Read these first: `AGENTS.md`; `app/main.go` (the Wails options); `frontend/src/docpage.ts`, `frontend/src/editor/`
(Lexical setup) and `frontend/src/document/contextmenu.ts` (Glossa's own right-click menu); Wails v2's options for
Windows (WebView2), macOS (WKWebView) and Linux (WebKitGTK) in the Go module cache.

## What to build

- **Find the cause** and put it in a short note at the top of your report: for example the WebView2 browser
  arguments, the default context menu being off, Glossa's own context menu taking the right-click, or Lexical
  resetting the attribute.
- **Underlines:** misspelt words are underlined while typing, on Windows at least; on macOS and Linux where their web
  views allow it (say plainly where they don't).
- **Suggestions:** right-clicking a misspelt word offers suggestions and "Add to dictionary" where the platform gives
  them. If Glossa's own context menu is shown in the editor, put the suggestions at its top and keep Glossa's own
  entries. If the platform gives no access to suggestions, show the native menu for misspelt words only.
- **Language:** follow the system's language. Add "Check spelling", on by default and kept on this device, to the
  nearest existing Settings page for writing.
- No new network use: the dictionaries must be the platform's own. Update `docs/privacy.md` if anything changes.

## Tests

- Unit tests for any helper you add.
- One e2e check that the note editor and a sermon's body carry `spellcheck="true"` and that the setting turns it off.
- Check by hand in a built app on Windows that a misspelt word is underlined and gets suggestions, with a screenshot
  at 1536×816.
- Run only the files you touch. Do not run the full e2e suite; the coordinator runs it after merging.

## Rules

- No real network; never use the user's real Glossa library.
- Permissive licences only; ship no dictionary files.
- Run `npm ci` in `frontend/`; no junctions. Run long commands with timeouts, and close every process you start,
  including `glossa-e2e.exe` and e2e node processes. One e2e process at a time.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
