# T74: Read aloud with the computer's own voices (build)

Brief, 10 December 2026. This is item F1 of `docs/tasks/user-bug-list-2026-12-09.md`: text to speech in the Reader. The user chose the **computer's own voices**: no cloud voices, no downloads, nothing sent anywhere.

## Approach

Use the Web Speech API (`speechSynthesis`) in the webview. It uses the system voices: WebView2 on Windows gets the Windows voices, and WKWebView on macOS gets the macOS voices. Check what WebKitGTK on Linux offers.
- If WebKitGTK offers nothing, the button says so in words ("Reading aloud needs a speech engine; this computer's webview has none") instead of failing silently.
- Don't add a Go-side speech engine unless the Web Speech API is missing on Windows or macOS. If that happens, stop and report rather than adding a dependency.

## What to build

1. **Read aloud** in the Reader and in a Study pane, for a Bible or a book:
   - a play/pause button in the pane's top bar and a keyboard shortcut;
   - it reads from the selection if there is one, else from the top of what's on screen, and carries on through the chapter or section;
   - stop, and next/previous paragraph (or verse for a Bible).
2. **Following along:** the paragraph or verse being read is highlighted and scrolled into view. Turning a page or chapter happens on its own when reading reaches the end; stop at the end of the book.
3. **Settings** (in Settings, under Reading):
   - the voice, from the system's list, grouped by language, with the book's language preferred by default;
   - the speed;
   - a "Test voice" button.

   Remember them on this device.
4. **What's read:** the text as shown, without verse numbers, footnote markers or headings' numbering. Headings are read with a short pause.
   - A note can also be read aloud from its page's "…" menu.
   - The licence gate does **not** apply: nothing leaves the computer. Say so in `docs/privacy.md`, in one line: speech is made on this computer by its own voices.
5. **Stopping:** reading stops cleanly on pane close, tab switch, app hide or a new read. No two voices at once.

## Tests and rules

- Write vitest for the text-to-utterance splitting:
  - skipping verse numbers and markers;
  - verse and paragraph boundaries;
  - resuming from a selection.
- Write one e2e file, `readaloud.e2e.mjs`. It stubs `speechSynthesis` in the page so tests don't depend on installed voices, and checks:
  - the button;
  - the spoken text, read from the stub;
  - highlight and scroll;
  - pause/resume and next;
  - moving to the next chapter;
  - stop on tab switch;
  - the settings saved;
  - the "no speech engine" message when the stub is removed.
- Also try a real voice once on this Windows machine and report whether WebView2 lists voices. Don't record audio.
- Take screenshots `t74-*.png`, light and dark: the pane with the play bar and a highlighted verse, and the settings.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash or switch branches.
- Don't touch the main checkout, the user's library or `%LOCALAPPDATA%\Temp\glossa-check`.
- No new dependencies and no real network.
- Run every command in the foreground. If the harness moves a long run to the background, wait for it.
- Before finishing, run `npm run build`, vitest and the one e2e file. If Go changed, also run `gofmt -l`, `go vet ./...` and `go test` for the touched packages.
