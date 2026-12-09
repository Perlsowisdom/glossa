# T68: A BookFusion plugin (build)

Brief, 9 December 2026. The user asked for a BookFusion plugin that does four things:
- syncs highlights and notes both ways;
- adds books from the person's BookFusion library;
- syncs the reading position;
- reports reading time.

BookFusion's API is written up in `docs/sources/bookfusion-api.md`. It was read from their KOReader plugin, which is AGPL-3.0: **copy none of its code**, only use the facts in that note. The work runs in two parts, one after the other, because T68b needs what T68a adds:
- **T68a** adds what the plugin host lacks;
- **T68b** writes the plugin.

Read these first:
- `AGENTS.md`, including Testing;
- `docs/plugins.md` and `docs/glossa.d.ts`;
- ADR 0017 and its addenda, and ADR 0018 with the T57a addendum (highlights in the Readium format, with real EPUB CFI paths);
- `docs/adr/0009-privacy.md` and `docs/privacy.md`;
- `docs/tasks/T56a-calibre-plugin.md` and `plugins/calibre/`: the nearest model. It is a built-in plugin that adds books and uses `net`, `secret` and `links`;
- `internal/plugin/` (manifest, apis, sync helpers);
- the `book.set_position` command and where it stores the position.

Never weaken:
- the install screen, "Not reviewed", or permission approval: every new permission is shown in plain words, and an update that adds one is flagged;
- plugin limits, the licence gate, sync encryption, or the merge and bin rules.

No new Go or npm dependencies. No real network in tests: use the plugin net host map (`HostMapEnv`) and a fake BookFusion on loopback.

## T68a: What the host gains

Each addition is general, not BookFusion-only, and goes in `docs/plugins.md`, `docs/glossa.d.ts` and the d.ts parity test. Keep the assistant guide under its cap (`TestTheGuideLoadsOnlyWhenAskedAndStaysSmall`): put reference detail in a `guideSkip` section, never raise the cap. Write an ADR 0017 addendum (Proposed) for the additions, and an ADR 0009 note for reading time.

1. **Chapter offsets on highlights.** Many reading apps place an EPUB highlight by:
   - spine item (0-based);
   - start and end offsets in UTF-16 code units into the chapter's text, meaning every text node under `<body>` joined in document order, with nothing added between them;
   - a little text before and after the quote.

   Add this place to the annotations a plugin gets (`items.annotations`), and accept it in `items.placeAnnotations`. Put it in the Readium JSON as an extra selector next to the CFI and the quote, using Readium's `TextQuoteSelector` `prefix`/`suffix` and a `glossa:`-namespaced selector for spine index and offsets, as `glossa:VerseSelector` does. Where the offsets and the CFI disagree with the text, the quote decides, as T57a already does.

   For PDFs, give the page (0-based) and the box corners, which T57a already keeps as fractions.

   Test round trips on a real EPUB fixture with non-ASCII text (UTF-16 counting) and a PDF fixture.
2. **Reading position for plugins.** Add a new permission `reading` ("See and set where you are in your books, and how long you read").
   - `glossa.reading.position(bookId)` returns the stored position. For an EPUB, that is the spine index, a CFI and an updated time. For a PDF, the page.
   - `glossa.reading.setPosition(bookId, place)` moves it through `book.set_position`, logged like any change. If the book is open, the reader follows only when the person hasn't moved since the change was asked for; otherwise it is stored for next time.
3. **Reading time for plugins**, under the same `reading` permission:
   - Glossa records reading sessions locally: book, start, end and seconds, counting only while a book is open, the window has focus and the person did something in the last few minutes. Use the existing data folder; a new table needs a store migration, and say so in the report.
   - `glossa.reading.sessions({ since })` lists them.
   - A new optional handler `readingChanged(bookId)` tells a plugin that a position or session changed, so it can sync without polling. Debounce it to at most once a minute per book.
   - Nothing is sent anywhere by the host: only a plugin with `reading` that the person approved can send it.
   - Add an ADR 0009 note and a `docs/privacy.md` line: reading time is kept on this device, and leaves it only through a plugin you allowed.
4. Tests: the permission is refused without `reading`; position get and set, including the case where the reader doesn't jump; sessions are recorded and listed; `readingChanged` is debounced; the install screen wording; and the "asks for more" flag.

## T68b: The BookFusion plugin

A built-in plugin in `plugins/bookfusion/`, modelled on `plugins/calibre/`, built by `plugins/build.mjs`, and shipped like the others.

Permissions: `net:www.bookfusion.com` plus any download host the API sends files to (find it from the fake and the docs, and make it narrow), `secret`, `settings`, `links`, `items.write`, `books.add`, `reading`.

1. **Signing in** uses the OAuth device code flow in the docs note.
   - The settings card has a "Sign in" button. It opens a Glossa dialog with BookFusion's address and the code, and polls at the given interval until signed in, refused or expired.
   - The token goes in `secret` and is never logged.
   - "Sign out" clears it.
   - The client id is a constant `CLIENT_ID = "glossa"` in one place, with a comment that BookFusion must issue it: **never use `koreader`**. Until BookFusion confirms the id, real sign-in may fail. The card then says so plainly ("BookFusion hasn't enabled Glossa yet").
2. **Adding books.** A menu entry or card button "Add a book from BookFusion" lets the person search their BookFusion library, by title or author and paged. They pick a book, the plugin downloads its EPUB (or PDF), and adds it with `books.add`. It records the BookFusion id in `links` and doesn't add the same book twice.
3. **Matching other books.**
   - For a library book with no link, "Find in BookFusion" (book menu) searches by title and lets the person pick the match, or none. Never guess silently.
   - Only linked books sync.
4. **Highlights both ways** for linked books, using T68a's chapter offsets and quote context. This covers creates, colour and note changes, and deletes, in both directions. `links` keeps the highlight id map with a fingerprint, so an unchanged highlight isn't sent again.
   - Colours: map to the nearest of Glossa's six by hue, as the docs note describes.
   - A conflict where both sides changed the same note: the newer change wins, and the older text is kept in the note's history.
   - Deletes follow the existing merge and bin rules. A highlight deleted in BookFusion goes to Glossa's bin, not gone for good.
5. **Reading position** for linked books, both ways. The newer position wins, compared by `updated_at` against Glossa's time. Nothing jumps while the person is reading.
6. **Reading time.** Sessions since the last report go to `/api/user/reading/track`. A card switch "Send reading time to BookFusion" is **off until the person turns it on**, with a line saying what is sent.
7. **When it syncs:** on a "Sync now" button, when a linked book is closed, and on `readingChanged`. Never more often than once a minute per book, and never while offline (a failed call is retried on the next trigger, quietly).
8. **The card** shows: signed in as whom (if the API says), the number of linked books, the last sync time, Sync now, Sign out, and the reading-time switch.
9. **Tests** run the plugin against a fake BookFusion on loopback (through `HostMapEnv`): sign-in including pending, expired and refused; search and add; matching; highlight creates, updates and deletes both ways with UTF-16 offsets; colour mapping; conflict; position; reading time off and on; offline retry.
   - One e2e file (`bookfusion.e2e.mjs`) with screenshots `t68b-*.png` of the card, the sign-in dialog and the add-a-book search, light and dark.
   - Add `plugins/bookfusion/README.md` and a section in `docs/plugins.md` (the shipped plugins list) and `docs/privacy.md`.

## Rules for both

- Commit after each step with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash or switch branches.
- Don't touch the main checkout, `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Never contact the real bookfusion.com.
- Run every command in the foreground.
- Before finishing, run:
  - `gofmt -l`;
  - `go vet ./...`;
  - `go test ./...` (run `npm ci` in `plugins/` first);
  - `npm run build` and vitest in `frontend` if the frontend changed;
  - the one e2e file, on its own.
