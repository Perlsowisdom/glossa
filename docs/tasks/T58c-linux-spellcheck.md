# T58c: Spellcheck on Linux

Brief for one agent (Sonnet), 7 December 2026. T58 (merged 1 December) turned spellcheck on in notes, sermons, titles
and the chat box: `frontend/src/spellcheck.ts` sets the `spellcheck` attribute, and `app/main.go` keeps the native
right-click menu for writing fields. On Windows (WebView2) it works. On Linux it does nothing, because WebKitGTK only
checks spelling once its web context has spell checking turned on, and Wails v2.17.0 has no option for that.

Read these first: `AGENTS.md` (including its Testing section); `docs/tasks/T58-spellcheck.md`; `frontend/src/spellcheck.ts`;
`app/main.go`; `scripts/package-linux.sh`; the Linux parts of `.github/workflows/ci.yml`; and, in the Go module cache,
how Wails v2.17.0 creates the WebKitGTK view on Linux (`internal/frontend/desktop/linux/`, its cgo `pkg-config` lines
and its `webkit2_41` build tag).

Commit after each step.

## What to do

1. **Turn spell checking on in WebKitGTK at startup**, in a Linux-only Go file in `app/` with cgo
   (`//go:build linux`). Call `webkit_web_context_set_spell_checking_enabled(ctx, TRUE)` and
   `webkit_web_context_set_spell_checking_languages` on the web context Wails's view uses (check which one: most
   likely `webkit_web_context_get_default()`). Do it on the GTK main thread and before or as the view is created, so
   the first page already has it (for example from `OnStartup` through `g_idle_add`, or another hook that runs on the
   main thread; say which and why in the report).
   - **Languages follow the system:** take them from `g_get_language_names()` (or `LANG`/`LANGUAGE`), turned into
     names like `en_US`, dropping `C` and `POSIX`. If none are left, fall back to `en_US`. Keep the language-list logic
     in plain Go so it can have a unit test without GTK.
   - **pkg-config:** match Wails's tags. With the `webkit2_41` tag (what CI and the release use) link
     `webkit2gtk-4.1`; without it, `webkit2gtk-4.0`, as Wails does. Two small files with build tags are fine.
   - If a dictionary is missing, WebKitGTK just doesn't underline. Never crash or log a warning at every start for it.
2. **The "Check spelling" switch** (Look and reading → Writing) must still turn it off on Linux. It works through the
   `spellcheck` attribute; check that nothing in step 1 overrides it. Leave Windows and macOS alone.
3. **Packaging:** if the `.deb` needs a hint for dictionaries, add `Recommends: hunspell-en-us | hunspell-dictionary`
   (or the right enchant-provider equivalent) in `scripts/package-linux.sh`, and make sure `scripts/check-linux.sh`
   still passes in your reading of it. Don't add a hard dependency.
4. **Docs:** one line in `README-linux.txt` (or wherever Linux notes live) that spellcheck uses the system's
   dictionaries (hunspell) and how to add a language; one line in `docs/tasks/followups.md` closing "Linux
   spellcheck", saying it is untested on a real Linux desktop. In the same file move T58, T59, T60 and T61 out of
   "Asked for by the user, 1 December 2026" into the Fixed list (they were merged on 1 and 2 December as `961b321`,
   `896d3a8`, `e63350d` and `3e54b91`).

## Tests

- This PC is Windows. The Linux file can't be built here: run `go vet ./...` and `go test ./app/ ./internal/...` for
  what does build, and cross-check the Linux file by reading. CI's Linux build (`ubuntu-24.04` with `webkit2_41`) and
  the `linux-package` job (which opens the app on a virtual screen) are the real check; the coordinator watches them.
- One unit test for the language list (plain Go, no build tag that stops it running on Windows). No e2e changes.
- `npm run build` in `frontend` only if you touch the frontend (you shouldn't need to).

## Rules

- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`. No real network
  in tests. Never touch the user's real library, keys or apps.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank line,
  then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Permissive licences only; no new Go modules. Don't update Wails.
- If part of this can't be done as written, do the rest and say what and why in the report.
