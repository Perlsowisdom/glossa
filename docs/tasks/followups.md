# Follow-ups found while checking screens

Small issues to fold into the next task that touches each area, or a tidy-up pass. Open items are
grouped by area; what has been fixed is listed at the end. Tidied in T39 (11 November 2026): nothing
open was dropped, duplicates were merged, and the dates of the original notes are kept in brackets.

## Open

### Plugin sign-in (T85g1)

- ADR 0024 is Proposed. The Drive plugin (T85g2) is the first user; try the flow against a real Google client by hand before accepting it (the tests use a fake provider only).
- Uninstalling a plugin clears its stored sign-in but does not revoke it at the provider. Revoke first (best effort) if that matters.
- An update that changes the declared provider or scopes keeps the old stored sign-in until the plugin asks for a new one; the update check does list the new scopes. Consider signing the person out when the provider changes.
- The assistant's plugin guide does not teach `auth:oauth` (marked guide:skip in glossa.d.ts to stay under the cap), so it will not write sign-in plugins yet.
- One sign-in per plugin, one provider; no device-code flow, no shared Glossa Google client, no Google Picker (all out of this task).
- Settings fields for the client id and secret are plain plugin settings; there is no "How do I make a Google client?" help text in the app yet (T85g2 should add it to the card).

### Editor (notes and sermons)

- The note and sermon editors have been judged to "keep missing the mark" more than once. Before
  more editor work: study the user's examples hands-on, write behaviour-level acceptance tests, and
  test typing in the real app before calling it done. [4 Nov]
- The sermon toolbar was said to duplicate verse insertion (a Verse reference and a Quote verses button),
  and the sparkle icon reads as "AI" rather than "insert reference". Check that the Insert menu settled
  this. [4 Nov]
- "Insert into note" (assistant) inserts after the block with the caret of the note or sermon last
  typed in; it does not ask which when several are open side by side. [5 Nov]
- Dragging a Related card into a note was checked with the data a card carries, not by dragging a real
  card; the scratch library has no commentary. Recheck with a commentary installed. [4 Nov]

### Books and the reader

- EPUB sections loaded while scrolling are never unloaded. [4 Nov]
- The cause of "EPUBs won't open" is not confirmed. A stuck selection toolbar covering the Library was
  fixed, which is the likely cause. Ask the user to retry. [4 Nov]
- Narrow panes (under 440px) are meant to wrap their tabs; not confirmed on screen. [3 Nov]
- The Reader shows only the verse in the passage box (Romans 8:28), not the chapter around it. Decide
  whether a passage should show the whole chapter scrolled to the verse. [3 Nov]
- Check in the real app: Study mode (the grid, drag to split, presets, resizing, Move to…, the
  right-click menu), the rail popovers, auto-hide and the right sidebar. They were only tested in a
  browser with stand-in data. [3 Nov]
- Study grid: at most 3 siblings per split and 9 panes; a drop that would break either is refused (use
  Move to… from the tab menu). "Equal sizes" evens every split. [after T38b]

### Bibles and Bible-type books

- Bible-type books (library books typed Bible), not done yet: PDF books (no map, so no verse links or
  quoting); DOCX, Markdown and plain-text Bibles are not mapped for verses (only EPUB and HTML);
  "Chapter Twelve"-style names and non-English book names (listed as unmapped by `book.bible_map`);
  a chapter that runs over more than one EPUB section has verses only in the section where it starts;
  a quotation across two chapters; reading such a book in side-by-side columns with the installed
  Bibles. [T38a, T38c]
- Verse numbers are read from `<sup>`, elements whose class or id says verse, a number alone in a
  span/b/strong/small, and digits leading a paragraph. Inline numbers mid-paragraph with no markup, and
  verses shown only as images, are not found. A chapter with no usable numbers opens at the chapter, and
  its notes and highlights link to the whole chapter. [T38c]
- A highlight or note is linked to verses when it is made. Changing a book's type to Bible later does not
  link the earlier ones, and changing it away leaves the links. [T38c]
- `highlight.list` and `note.list` `on: "verses"` mean made on Bible verses (no book anchor). A linked
  book highlight reports as "Title · Psalms 84:3". Quotations from a book give plain words (no bold
  verse numbers), a link to the passage and the book's credit. [T38c]
- Abbott-Smith's Strong's index should install its companion lexicon automatically. [29 Oct]
- A SWORD `.zip` installed with `bible.install` takes its licence from the module's `.conf`: public
  domain, Creative Commons and freely distributable stay as they say; anything unclear is a personal
  copy that keeps the credit line. (Worth a note in the user guide.) [T38a]

### Highlights

- A whole-verse highlight is never split by new words over it: the newer words are drawn over it (the old
  one becomes words around them on screen, and stays whole in the library). Picking verse numbers deletes
  ranged highlights wholly inside those verses but leaves ones that run past them. [4 Nov]
- Side by side, a whole-verse highlight is drawn on each Bible's cell rather than the whole row, and an
  empty cell is not coloured. [4 Nov]
- Ranged highlights moved by `highlight.update` have no interface yet (the command takes a range; the
  toolbar only recolours, underlines and removes). [4 Nov]
- Offsets count code points of the text as drawn from the Bible's markup. If a Bible module is reinstalled
  with different text, ranges in it may drift; they are not re-found by their words yet. [4 Nov]
- Word look-up was judged "over-aggressive" (words marked as clickable throughout); words should look like
  plain text until one is asked for. Check it still holds. [3 Nov]

### Readium Annotations (T57a, 4 December 2026)

- From Logos still maps Logos's orange highlight to yellow. Orange is a colour of its own in Glossa now; the From Logos
  rule was left as it was. [4 Dec]
- `highlight_extras` (the notes, tags and unknown fields that came in with an imported file) is not in the backup
  model, so a backup does not keep them. [4 Dec]
- Notes and tags from an imported file are shown but cannot be edited in Glossa. [4 Dec]
- Notes and tags do not follow a highlight that is split later (by design, ADR 0018 addendum; a person may want
  them copied to the pieces). [4 Dec]

### Assistant

- Claude goes through Anthropic's OpenAI-compatible endpoint: no prompt caching, extended thinking or
  citations (ADR 0011). A native adapter would make long chats cheaper. [5 Nov]
- Chats are kept for the session only and one at a time in the panel; there is no list of earlier chats
  (only "Save as note"). [5 Nov]
- References become verse chips when a reply is finished (through `book.refs`); while it streams they show
  as plain text. [5 Nov]
- Bibles and reference works are shortened to their quoting limit for every provider; only personal
  copies of library books are withheld from online providers. A personal-copy Bible is therefore sent,
  shortened, to an online provider, as it may be quoted into a note. Confirm with the user that this is
  what "personal copies of books" meant. [5 Nov]
- The licence gate limits each tool result on its own; a model that reads the same limited passage many
  times in one chat can receive more than one quoting limit in total. [5 Nov]
- The command lines for the real `claude` and `codex` (flags such as `--include-partial-messages`,
  `--allowedTools`, `--disallowedTools`, and Codex's `-c mcp_servers.glossa.*` and `--sandbox read-only`)
  were written from the tools' documented JSON output and never run against the real tools. Try each once
  by hand and adjust `CLIAgent.Args` and `streamParser` in `internal/assistant/cli.go` if a flag or event
  name differs. Check in particular that Codex runs MCP tool calls in `exec` mode without asking. [5 Nov]
- The chat is sent to the tool afresh on every question rather than resumed with the tool's own session;
  long chats cost more. [5 Nov]
- Tool lines from Claude Code and Codex use a label made from the call's arguments; the gate's own label
  and notice do not travel back through MCP. Putting them in the MCP result's structured content would let
  the chat show them. [5 Nov]
- No model chips for the two tools: they use the model set in the tool itself. A free-text model name could
  be passed with `--model` / `-m`. [5 Nov]
- Detection runs each tool with `--version` every time the Model page opens; cache it for a minute if a
  slow `claude` start-up shows. [5 Nov]
- The `mcp-assistant` mode starts the whole app executable without a window; check on macOS and Linux
  builds, where the Wails binary may need a display to start. [5 Nov]
- The Not found state is checked in e2e by hiding the fake `codex`; the install links open through
  `runtime.BrowserOpenURL`, which e2e does not click. [5 Nov]
- Writing plugins and themes (T53a) has been tested only with the fake model in e2e. Not yet tried with a real
  provider, Claude Code or Codex: whether each one calls `plugin_authoring_guide`, and writes a draft in the
  `=== path ===` format that the card reads. [3 Dec]
- The draft check (`plugin.Lint`) finds only the missing handlers and unknown `glossa` calls it can see in the code.
  A draft that passes can still fail when it runs. Nothing checks a written plugin's behaviour. [3 Dec]
- A drafted plugin's manifest can name "Glossa" as its author, so the install screen says "By Glossa" for something the assistant wrote ("Not reviewed" still shows). Mark assistant drafts plainly, for example "Written by the assistant" in place of the author. [3 Dec]
- The `plugin_authoring_guide` examples are checked by a test, but nobody has measured how well models write plugins
  from the guide, or whether the guide's 39 KB holds up on small local models. [3 Dec]

### Ink

- Not done: lasso select and move. Pen tilt is read by the browser but not used. [T37]
- A finger on an ink block never scrolls the page (`touch-action: none`); on a phone, scroll by touching
  text above or below the block. A "scroll with finger" switch in the strip would fix it. [T37]
- "New handwritten note" is in My work's New menu only; the right-sidebar notes panel and the Sermons
  list's New menu do not offer it yet (a sermon takes ink through /handwriting). [T37]
- Ink blocks do not move by dragging; cut and paste of the surrounding text moves them like a divider. [T37]
- Word exports leave ink out (it stays in Markdown and HTML copies). [T37]
- Highlighter strokes in PDF are blended with white, not transparent, so they hide whatever is under them. [T37]
- The real pen feel, the delegated ink trail on a real digitiser, and the width curve (`pressureWidth`,
  `speedWidth`) are untested by machine; they need the user's pen. If the line feels too thick or thin at
  light pressure, change the curve in `inkengine.ts` and `inkoutline.go` and refresh
  `internal/export/testdata/ink-golden.json`. [T37]
- No smoothing of the newest point; a shaky hand shows. Add a small lag-free filter only if the pen feels
  jittery. The live stroke is redrawn whole on each frame (fine for ordinary strokes). The eraser removes
  whole strokes and uses the saved points, not the outline. [T37]
- Exported HTML grows with the outline (about 2 to 3 path points per page unit of a stroke's length);
  simplifying the polygon would shrink it. [T37]
- PDF ink (stage 2): one annotation per page (a highlight row of style "ink", strokes in `anchors.locator_json`),
  so a page of ink is saved whole on every stroke; a very full page (thousands of strokes) saves slowly
  and a limit of 5,000 strokes and 200,000 points applies. Per-stroke rows would need a migration. [T37]
- PDF ink: the pointer, live-stroke and eraser code in `document/pdfink.ts` is a second copy of the one in
  `editor/inknode.ts` (the pen, palm rejection, trail and shape are shared through `editor/inkpen.ts`).
  Merge the two into one surface class when either changes again. [T37]
- PDF ink: the Hide ink choice is kept per book on this device (localStorage), not in the library. Undo and
  redo cover what was written in this pane since the book opened; another pane's changes reload the page's
  ink and keep the history. Two panes writing on the same page at once: the last save wins. [T37]
- PDF ink is not shown over a printed or exported page of the book's own text; export adds each inked
  page's ink as a drawing under "Ink · page N" (HTML SVG, PDF outline, Markdown ink block; not Word).
  A page whose text is cut by a licence limit gets its ink with the last part. [T37]
- PDF ink: a finger or the mouse wheel cannot scroll while writing (the layer takes touch); press Done to
  scroll by touch. Ink on pages that are rotated by the PDF (/Rotate) is not tested. [T37]

### Tests

- e2e: "Reading plans: Delete goes to the bin…" (`qol3.e2e.mjs`) failed once in a full run on 27 Nov ("the plan left the list", 1 !== 0) and passed alone twice; likely a wait on the list refresh after Delete. [T43 merge]
- Real-app tests stand in for the system print dialog and the save dialog (a test cannot answer them);
  printing and choosing where to save are still checked by hand. [5 Nov]
- Selecting a book's text by dragging in Read mode is unreliable as the first check of a full e2e run; the
  test retries. [4 Nov]
- e2e: "Highlights in verses: clicking a highlight selects all of it..." (a highlight box was null after recolouring)
  now waits for the mark and a settled page before taking its box. Fixed (e2e hardening, 21 Nov). [after T38b]
- e2e: `bibles2.e2e.mjs` is named to run after `bibles.e2e`, whose `form.card .hint` selector finds the
  Search view's form once it has been opened. [T38c]
- e2e: the pen, touch and palm checks send synthetic pointer events (the harness has no pen); the mouse
  checks use real `page.mouse` input. [T37]
- e2e: "EPUB opens in Read mode" has a hardened wait after the wheel scroll that was never seen to fail. [T37]
- Real-app interface tests exist (`frontend/e2e/`, `npm run e2e`): they build the desktop app, start it on a
  copy of the scratch library with a WebView2 debugging port and type into it with real key events. New
  screens should add a `*.e2e.mjs` file there. Wails clears the `WEBVIEW2_*` variables, so the test build
  (only) uses a patched copy of its WebView2 loader through a temporary `go.work`; see `e2e/app.mjs`.
  Screenshots are git-ignored (`frontend/e2e/shots/`). [4 Nov]

### Other


### Plugin store and manager (T54a, T63a, 3 December 2026)

- The store's licence list is the user's decision. `allowed-licences.json` in `Perlsowisdom/glossa-plugins` is a proposal
  (MIT, Apache-2.0, BSD-2-Clause, BSD-3-Clause, ISC, Zlib, 0BSD, Unlicense); changing it is a one-file change in that
  repository. ADR 0017, T54a addendum. [3 Dec]
- The store's list is not signed in v1. Each download is pinned by the SHA-256 in the list, which is fetched over HTTPS from
  GitHub. Signing the list is a later step. [3 Dec]
- The download hosts are fixed in the Go code (GitHub's own, and the hosts GitHub sends release files on to). If GitHub starts
  sending files to another host, those installs are refused until the list in the code changes. [3 Dec]
- Update badges come only from the list Browse fetched in this session, by design: nothing is fetched in the background. If
  people want updates without opening Browse, that is a new network decision and needs its own ADR 0009 entry. [3 Dec]
- Browse says how many of the store's listings could not be read and were left out, but not which ones. A maintainer cannot
  find a broken listing from the app. [3 Dec]
- There is no command reference in `docs/`. `plugin.all_off` and the store commands (`store.index`, `store.check`,
  `store.install`) are described in ADR 0017 and `docs/plugins.md` only. Decide whether a command list is wanted. [3 Dec]
### Settings redesign (T64a, T64b, 6 December 2026)

- Sync's card has an empty gap above "Remember on this device", and the page is narrower than the other pages. [6 Dec]
- Plugin cards put the on/off switch above the title row. Other rows put the control on the right. [6 Dec]
- The Any and Calibre rows on Privacy are three or four lines long. Shorten them to one or two plain sentences. [6 Dec]
- The Commands page is not in the row style of the other pages. [6 Dec]
- `frontend/e2e/store-shots.mjs` still opens `#settings/privacy` for the store screenshots. Privacy is now an overview, so
  decide whether the store screenshots should be taken again with the new Settings. The script was not run. [6 Dec]

### CLI and MCP (T65a, T65b, 7 December 2026)

- The plugin API keeps `itemId` in the menu handler (`menu({ id, where, itemId })`), in `plugin.invoke`'s `arg` and in
  `docs/glossa.d.ts`; only the `plugin.menu` command's parameter became `item_id`. Rename the plugin API's field with
  the plugin API task (T67). [7 Dec]
- Old command ids and the two renamed parameters stop working, with no alias, as the alpha rule says. Saved scripts,
  client setups and notes need the new names (`docs/tasks/T65a-renames.md`). Rows already in the change history keep
  the old names. [7 Dec]
- An MCP client that kept the old list of 263 tools sees the new 16 only after it reconnects. [7 Dec]
- A command that returns book or Bible text is gated over MCP only when it is marked `MarkText` in
  `internal/command/all/policy.go`. The tests check the marked ones; nothing yet finds an unmarked one. [7 Dec]
- A command that changes something but is not listed in the `MarkWrites` list reads as read-only over MCP, and a new
  command is offered unless it is listed in `MarkSecret` or `MarkInternal`. Check the lists when a command is added. [7 Dec]
- `find_command` ranks by words over ids, summaries and parameter names. It has not been checked against the questions
  people ask with a real library. [7 Dec]

### Calibre plugin (T56a, 5 December 2026)

- Highlights are not checked against a real Calibre. The viewer addresses (`ROUTES` in `plugins/calibre/src/api.ts`) come from
  Calibre's viewer, not its manual. Try both directions on a real content server (a copy of the library, never the only copy),
  then decide whether "Both ways" stays opt-in. [5 Dec]
- Only EPUB books take part in highlight sync (`syncAll` filters on EPUB); a PDF book added from Calibre is never synced.
  Decide whether PDFs should be tried; a PDF highlight needs its place on the page. [5 Dec]
- A highlight Glossa already has is never changed by a plugin, so a change made only in Calibre to it goes to the conflict
  list, and "Keep both" saves Calibre's note as a Glossa note (ADR 0017 addendum). [5 Dec]
- Calibre keeps only a highlight's colour; underline, strikethrough and outline are not sent. [5 Dec]
- The library folder way searches author by author on every search, with no index. It has not been timed on a large library. [5 Dec]
- The assistant's guide is 48913 of 49152 bytes after T56b. Any new text in `plugins.md` or `glossa.d.ts` must make room first. [5 Dec]

### Sync plugins (T52b, 2 December 2026)

- The preview of a folder that is not set up yet still reads that folder directly, read-only. Going through the plugin would
  mean writing its folder setting first, which a preview must not do. A decision for later.
- A device whose folder sync was removed before the move still syncs through the folder directly (no plugin on the device).
  That path stays until such devices are gone; the tests use the folder transport as their reference.
- Switching the sync plugin asks for the sync password once when it is not remembered: the switch does not keep the key in
  memory. Keeping it would change how the password is held, so it is left as it is.
- Network sync plugins (WebDAV and the like) need a way to send a large file's pieces over the network; `glossa.net.fetch`
  carries text only (ADR 0017's T52a addendum).

### Local API (T66a, T66b, 9 December 2026)

- A write token can run any writing command that is not secret or internal (for example `backup.create`, `export.data`),
  as MCP's `run_command` can. ADR 0019 doesn't narrow it; decide whether it should.
- A call that times out answers 504 at once, but the command keeps running until it notices its cancelled context.
- No Go test feeds real book text through the gate from the API; it only checks the gate is wired (the gate is T65c's).
- On Windows, bringing the window to the front for `/v1/open` may only flash it in the taskbar.
- `POST /v1/open` answers `{"opened":true}` for a book, note or sermon id without checking that the item exists. Only a passage
  is checked (`verse.parse`). Decide whether to check the others.
- A second app that connects under the same name replaces the first one's token at once, so both cannot stay connected.
  Decide whether to refuse that, or to key apps some other way.
- The pause after wrong tokens stops only new connection requests. Calls with a wrong token still get a 401 at full speed.
  Decide whether that is enough.


### BookFusion plugin (T68a, T68b, 9 December 2026)

- Real use needs two things from BookFusion: a client id for Glossa (the plugin uses `glossa` until they confirm one) and the host
  their book files download from (the plugin allows only www.bookfusion.com and refuses other download hosts in words).
- Sign-in asks the person to tick "I typed the code" and press Check, because plugins have no timers. A host timer (or a polling
  helper) would let Glossa notice the sign-in on its own.
- Assumed from the API note, to check against BookFusion's docs: the reading-time record shape, highlight paging and POST/PATCH body
  shape, PDF corners as page fractions, highlight `updated_at`, the signed-in name, the `formats` strings and OAuth error names.
- The reading beat sender and the follow-on-move code in `frontend/src/document/bookreading.ts` have no component or e2e test; a
  read shorter than one beat gap (about 15 s) is not recorded; a followed move lands on the paragraph, not the exact word.

### User bug list (T69 to T71, 10 December 2026)

- DONE (T91): the assistant's plugin guide was 49,086 bytes against its 48 KB cap. T91 hid the sync API (`syncFolder`, `sync`, the sync handlers and types) and the not-yet-supported `cite` API in `glossa.d.ts` with `guide:skip`, so the guide is now 40,551 bytes (target 45,000). Agents touching `glossa.d.ts` or `plugins.md` must still run `go test ./internal/assistant`.

- DONE (T86): Greek with a precomposed grave (U+1F78 ὸ, U+1F76 ὶ) draws the accent apart from its letter in the interlinear ("θεο` ν" in the T84b screenshot): the Greek font seems to lack those glyphs. Check the font stack for Greek Extended and the real TAGNT text. Cause: Georgia has no Greek Extended glyphs; fixed with a "Glossa Greek" system-font family first in `--reading` (docs/tasks/T86-greek-accent-display.md).

- DONE (T88): `plugincommands.e2e.mjs` failed once at "still listed after turning it off" when run after the Obsidian check in `node e2e/run.mjs plugins` (passes alone and in a second combined run): the Commands page can show a plugin command just after the plugin is turned off. Cause: a test race. The Go side removes a plugin's commands before the off call returns, but the Commands page is kept from the visit before and shows its old list until it has asked again; the check counted at once. The check now waits for the old row to go (T88).

- DONE (13 December 2026): The Settings pages are made once and then hidden and shown, so the Commands page shows the list from the last visit until its fresh `commands(true)` and `plugin.list` calls come back (T88): a plugin turned off a moment ago flashes in the list. Clearing the list or showing a loading state in `show()` would stop it. Fixed: `show()` drops the old list before the page is painted and shows "Loading commands…" (`aria-busy`) until both calls, now made together, come back; an overtaken `show()` throws its answer away. The plugin-off check reads the list at once again.

- DONE (T90): `store.e2e.mjs` "Find new plugins lists a fake store's plugin" failed once in `node e2e/run.mjs plugins` (T88, 13 December 2026), in a run where the Readwise check took 41.6 s instead of about 4 s. Cause: a slow machine, not the app. Alone the check takes 7 s; in 1 of 5 repeat runs of `plugins` everything was about 13 times slower (Readwise 60 s, one Plugins check 180 s), and the Store check hit its 120 s limit with the page already showing the plugin (the failure screenshot is correct); its 15 s waits were as tight. The Store page, install screen and assertions are unchanged and still strict; the check now has a 300 s limit and 45 s waits for the three steps that go to the fake store or install (docs/tasks/T90-store-check-flake.md).
- `plugins.e2e.mjs` "a plugin from a folder shows what it asks for and Not reviewed…" failed in 2 of 9 `plugins` runs during T90 (both before and after the Store change; the Store check passed in both) with `Expected values to be strictly equal … + undefined` and no message, so which assertion is not known; it passed in the other 7. The first-line error is the same each time. Give its assertions messages, then look at it.

- DONE (13 December 2026, T89): `moveSection` (dragging a heading in the strip) only looks at top-level heading blocks: a list-item heading can't be dragged, and a
  section moved past a list holding headings treats the whole list as one block. Fixing it needs list items split out of their list.
  Fixed in T89: sections are cut at list-item headings too (`$isolate` splits the lists), and the strip's names can now be dragged (there was no drag in the strip before). Check: `userbugs-editor.e2e.mjs` row T89, screenshot `t89-list-heading-drag.png`.
- DONE (13 December 2026, T89): The sermon outline of the Go side (`document.update` points) is fed by `pointsOf`; no e2e check opens a sermon with list headings.
  Covered in T89 (same row: the strip and the saved points list a list heading).
- T78: the `assistantdraft` failure could not be reproduced (passes alone, in a full run and shuffled); the app installs
  nothing before Install draft by code and Go tests. The check now fails loudly if a plugin removal fails.
- A full e2e run (12 December) failed `Problems: Help → Report a problem…` and, order-dependently, `Readwise plugin: …`.
- Ctrl+T in the Reader switches to Study and opens a New tab there (T77); the user chose to keep this on 12 December 2026.
- There is no "Ask the assistant about this" button; `sidebar().askAbout(spec)` is ready for one.
- Attached chat text is re-sent with every message while its chip is on (so removing it stops it); the chip shows the size.
- In the notes sidebar, a search result can repeat a pinned note. "Linked to a book" means notes anchored in that book only.

### Pictures (T72, 10 December 2026)

- Word and PDF export show an SVG or WebP picture as `[picture: caption]`; drawing them needs a decoder Glossa doesn't have.
- A device waiting for a picture looks again every 4 seconds and after each sync; there is no "fetch it now" button.
- `TestTheShippedBundleIsTheBuildOfItsSource` fails in a worktree where `npm ci` has not been run in `plugins/` ("run npm ci in plugins/ first"); not a bug. Worktree briefs should say to run it before `go test ./...`.

### Read aloud and interlinear (T74, T75b, 11 December 2026)

- Interlinear: spot-check the Hebrew lemma parsing (TAHOT expanded tags) and the per-part English split against the real
  TAHOT/TAGNT files; only hand-written fixture lines were tested. Measure the real installed module size after reinstall.
- Interlinear works with one Bible shown; side by side it is off. No morphology expansion on hover (raw codes), no
  pointing options, no Aa-popover entry for the lines.
- The "Reinstall to get interlinear lines" button downloads at once (its hint says so); no separate confirm.
- Reverse interlinear (English on top) is the next interlinear step; unfoldingWord data needs a ShareAlike decision.
- Read aloud: books use the app's language for "Automatic" voice (no book language).
  Linux WebKitGTK is untested; it shows a message when there is no speech engine.
- Read aloud for sermons has no unit for the "Details" block (passage, date, theme) above the text; it is not read.

## Fixed

### T84b (12 December 2026)

- The TAGNT import no longer drops about 1,000 Nestle-Aland words (Mat 3:6 "River" and others, lower-case Word Type): a Greek word is kept when its Editions column lists NA27 or NA28 (importer `step-3`). The words that come back are ones NA27/28 print, not apparatus readings (checked on the real files, read from the web and not saved in the repository): about 590 `no`, 40 other lower-case types, 320 `KO` (mostly Mark 16:9-20 and John 7:53-8:11, which NA prints in double brackets) and 45 `O` (mostly the shorter ending of Mark, also double-bracketed). No word has an NA edition without being in the Nestle-Aland text.
- The TAGNT, TAHOT, TBESG and TBESH attribution lines now carry the `STEPBible.github.io/STEPBible-Data` link, and the stored rights quote follows the current file header (including "send it to AI servers").

### T87 (13 December 2026)

- Profile of the `internal/sync` pass through the folder-sync plugin against the folder pass (`go test -cpuprofile`, each pass alone with `GLOSSA_SYNC_TRANSPORT`): folder 23.5 s, plugin 29.8 s, so the plugin costs about 6 s (25%) more, not the 4x seen in T83 (that was machine noise). Per-test, the gap is spread over the whole suite (sum of test times 42 s against 49 s), led by `TestRandomEditsConverge` (+1.7 s). About two thirds of the samples in both passes are Windows file calls (`CreateFile` 8.2 s folder, 8.9 s plugin, mostly `os.ReadFile`), so that part is shared. What only the plugin pays: `os.Lstat` 3.5 s (11%: 1.4 s in `Opener.unchanged`, 1.0 s in `Root.resolve`, 0.7 s inside `EvalSymlinks`), `EvalSymlinks` 1.9 s (6%: probes for folders that do not exist yet, `makeDirs`, first `Open`), goja about 1.5 s (5%, a call's run loop and Go/JS conversion; `main.js` is compiled once per runtime and `NewRuntime` does not show). No lock, sleep or retry shows up. A realistic sync (600 changes, 9 syncs, `TestProfileOneRealisticSync`, run with `GLOSSA_SYNC_PROFILE=1`) takes 0.5 to 1 s over both transports, because changes travel in a few files. `BenchmarkSyncFolderAPI` is bound by rename (24%), `Lstat` (23%), the `fsync` of each new file (9%) and `CreateFile` (13%).
- Fixed: `Root.resolve` now keeps what its walk saw of the target and `Read`, `Create`, `Write`, `List` and `Replace` use it instead of a second `os.Lstat` of the same path (one call fewer per operation, two for `Replace`); `Opener` looks at the chosen path once, not twice, when the path is already the real folder. Every check stays: the walk, the re-check after `MkdirAll`, the fresh `Lstat` before `Remove` and `RemoveAll`. Measured gain is below the noise of this machine (`BenchmarkSyncFolderAPI`, 5 interleaved runs each, middle: before 0.54 s, after 0.51 s; `internal/sync` pass 29.8 s before, within the same noise after), so treat it as about 5 to 10% of the Lstat share at best. The benchmark also failed on a second run of its function (file names repeated); fixed.
- Follow-up: the rest of the gap is the per-call safety walk (`Lstat` per path part, twice for `Create` with the re-check) and the `fsync` of each created file. Cutting more means weakening a check or durability, so it needs a decision: for example one `Lstat` of each folder per sync pass instead of per call, or skipping the recheck when no folder was made.
- Follow-up: `cloudfolder.Check` on every `read` is one more attribute call per file (about 1 `Lstat`-sized call); it could take the walk's `FileInfo`.

### T83 (12 December 2026)

- The folder-sync plugin no longer re-checks the whole folder path on every call. `safefolder.Opener` (kept on the plugin's runtime) keeps the opened `Root` and re-opens it unless `os.Lstat` shows the chosen path and the real folder are still ordinary folders (not links or junctions) and `os.SameFile` says they are the same folders; a swap for a link or another folder, a rename or a removal is noticed on the next call. `Resolve` skips its `EvalSymlinks` probe only when every folder down to the target's parent exists and is an ordinary folder; `Write` and `Create` re-check after `MkdirAll` with the same walk and keep the real-path check only when they made folders. Benchmark `BenchmarkSyncFolderAPI` (a list, 50 reads, 50 writes through the plugin): about 1.29 s before, 0.24 s after. The `internal/sync` plugin pass is dominated by other work and the machine was noisy (before 112 s, after 155 s on a busy machine; folder pass 28 s and 33 s), so it is no usable measure of this change.

### T82 (12 December 2026)

- Removing a plugin on Windows failed with "being used by another process" when something had one of its files open for a moment (the interface re-reading the list, a virus scanner on freshly written built-ins); the stricter T82 cleanup showed it. `removeDir` (`internal/plugin/removedir.go`) now retries the delete for up to 5 s while Windows says a file is in use; Go tests hold a file open to prove it.

- The T78 swallow-then-count pattern is gone from `plugins.e2e.mjs`, `store.e2e.mjs` and `plugincommands.e2e.mjs`: they remove leftover plugins with `removeAllPlugins` (`helpers.mjs`), which fails loudly and asserts the list is empty. The best-effort resets in `plugins.e2e.mjs` `cleanup()` keep their `.catch`, each with a reason.

### T81 (12 December 2026)

- Read aloud for sermons: the sermon page offers a `SpeechSource` (title, then each paragraph, heading and list item, via `blockUnits`) with "Read aloud" / "Stop reading aloud" in its actions menu, and a Study pane shows the speaker button and Alt+R shortcuts for it; the outline strip, details and toolbar are not read, and reading stops when the sermon closes. Sermons have no block kind that is not spoken. Check in `readaloud.e2e.mjs`, screenshot `t81-sermon-light.png`.

### T79 (12 December 2026)

- Typing `# `, `## ` or `### ` at the start of a list item makes it a heading item (`registerListHeadingShortcut`); Backspace at its start makes it plain again before leaving the list. The sermon outline (`outlineOf`, so the saved points and the older-outline migration) now counts list-item headings; the strip and table of contents already did.

- Slow sync test (T80, 12 December 2026): `TestDeviceIsListedAsSoonAsItHasJoined` takes 0.1-0.2 s alone, with no sleep,
  lock or deadlock; the package spends its time in Windows file calls (opening files, `FindFirstFile`, SQLite fsync), so a
  busy machine with a virus scanner stretches it. Each simulated device now copies one migrated `library.db` instead of
  running every migration (`migratedLibrary` in `internal/sync/helpers_test.go`); the package went from about 63 s to about 50 s.
  Not reproduced under `-race -cpu 1` plus a parallel `go test ./...` (3 s). A related follow-up is under Pictures.
- Asked for by the user, 1 December 2026, all merged: T58 spellcheck in the app (`961b321`), T59 choose the book from
  the Bible tab (`896d3a8`), T60 continuous scrolling when reading books (`e63350d`), T61 updates in the ? menu
  (`3e54b91`).
- Linux spellcheck (T58c, 7 December 2026): `app/spellcheck_linux.go` turns spell checking on in the WebKitGTK web
  context at startup (Wails v2.17.0 has no option for it); languages follow the system (`app/spelllang.go`); the .deb
  recommends a hunspell dictionary. Untested on a real Linux desktop.
- Store copy (T63b, 3 December 2026): `docs/store/listing.md` and `features.md` say the assistant can draft a plugin or theme,
  and list plugins, themes and the store. (It was: "only reads" and drafts to insert, with no mention of plugins.)
- Settings redesign (T64a, 6 December 2026): the Settings page has five folding groups, Free books and Find new plugins pages,
  Privacy as an overview with Change links, the problem log on About, one row style, and a page select when the window is narrow.
  The Connections page is gone (its links open Plugins). The Plugins section, each plugin's own page and the "Use plugins and themes"
  switch are kept. The T64 item is closed. (No "Settings nav at 800 px" item was in this file.) Docs and help text name the new places (T64b).
- Plugin docs (T63b, 3 December 2026): `docs/plugins.md` and `themes.md` describe the manager, Browse and Update; `privacy.md`
  covers Browse and installs from the store. The T63 entry above is done and removed.
- Sermons (T41): the editor shows Preached (a calendar) and Theme under Details; both are saved through `document.update`
  and kept after a reload (real-app check in `followups.e2e.mjs`, screenshot `followups-sermon-fields.png`).
- Highlights tool for a book (T41): the panel has the same search as My work's Highlights, and it also matches the notes
  listed with the highlights (their title and words). Notes have no colour, so picking a colour shows highlights only.
- Tagged words in Bibles (T41): with "Show tagged words" on, Tab enters them, the arrow keys, Home and End move between
  them, Enter or Space looks one up, and the focused word has a ring.
- Search (T41): `bible.search` over several Bibles skips one that is missing or cannot be searched (noted in the log) and
  still returns the rest; it fails only when none can be searched.
- Plans (T41): marking or unmarking a day clears the green "Started … finishing …" line.
- Ink (T41): pen, colour and width are saved on this device (`glossa.ink.pen`); a restart starts on the pen, never the eraser.
- Migrations (T41): `schema_migrations` records each applied migration with its time. A library made before the table counts
  every migration up to its `user_version` as applied; a missing middle migration is applied; `user_version` follows the
  highest number applied, for older builds.
- Audit item 32 (T41): the Look again button keeps the whole-library answer and asks `library.items` again only after the books change.
- Secondary forms (T41): the export's text size and Move to's pane choice are pills now (plan weekdays and licence choices
  already were). The long lists in filters and rule forms (types, traditions, folders, languages, Bibles catalogue licence) stay
  native selects, since they can be long.
- Content overlap and colour tokens (T41): Light and Dark screenshots of Read, Study, Library, My work, a note, a sermon,
  Settings and the right sidebar at 1536 x 816 are scanned for unreadable text and white boxes in dark
  (`followups-*-1536x816-*.png`); the right rail and auto-hide checks of `qol.e2e.mjs` cover overlap.
- Notes (checked in T41): Recently deleted is now the Bin view (it lists everything deleted and Restore stays there, with
  the notice offering Undo); the notes list's filters are one Filter button (a popup) with a count; "Notes on this passage"
  is the sidebar's own Notes tool with a compact page that saves as you type (no Save button to fall below the window).
- The pane's ⋯ menu is grouped into "This pane" and "Layout"; "Unlink" is gone (the link button does it) (checked in T41).
- No native confirm, alert or prompt box is left: `ask.ts` and notices replace them, and `nonative.test.ts` fails if one
  comes back (checked in T41; T41 adds a real-app check that hooks them to throw).
- The right sidebar has no × of its own; the top-bar toggle and Ctrl+. open and close it (checked in T41).
- Audit item 31 (stale `joined.new`): `Sync` runs `join`, which already removes leftover temporary files; T41 adds
  `TestSyncRemovesAStaleJoinedNew` to pin it.
- HTML and Word exports showed `---` dividers as text: fixed in T34e (rules in HTML, Word, PDF).
- Clicking on a verse quote's words put the caret where typing does nothing: the quote now takes the click
  and puts the caret on the line after it (followups-1).
- A personal-copy Bible's limit was checked per quotation only: `document.quote` counts a document's
  quotations from the Bible and export counts them in `copy_log` (followups-1). T39 counts them by module id
  (`([KJV](#bible/kjv))` in the credit line); older quotes with only the credit name still count.
- "Notes on this passage" showed a note from another passage: it lists the notes on the passage being read
  (followups-1).
- A new book highlight over an older one stacked the two colours: `highlight.create` for books splits the
  overlap (`internal/reader/bookrange.go`) (followups-1).
- The old local preference `glossa.assistant.provider` and its helpers are gone (followups-1).
- e2e flakes in `structure.e2e.mjs` hover checks: the checks wait for a still page, and a pane no longer
  repaints on its own announcement (followups-1).
- Read mode book toolbar: "+" hidden outside Study; the section field is sized to its number (followups-2).
- e2e: M2 step 5 clicked an off-screen verse number and the scroll closed the toolbar; step 5 and the
  "EPUB opens in Read mode" check now wait for a settled page (followups-2).
- The five T34a/T34b problems (study grid not filling the window, installed Bibles missing in panes,
  unfinished controls, light mode, tall pane headers) were fixed on 3 November (branch m2/t34-fixes).
- Markdown shortcuts in the note editor, highlights on any part of a verse, inserting a verse or a highlight
  into a note, and heading sizes in the sermon editor all exist now (T34f, T19, the Insert and toolbar work;
  covered by the real-app tests).
- Ink exports draw the same smooth variable-width outline as the screen (the Go port of the stroke engine,
  T37 stage 1b); perfect-freehand is removed. T39 pins both engines to one golden file.
- Highlights and notes made in a Bible-type book are linked to the reference (T38c); T39 replaced the
  `core.BookVerses` hook with a `command.BookLinker` the reader registers.
- Databases are closed on shutdown (T39): the Bible module library and the search indexes.
- The M2 real-app steps no longer depend on each other (T39).
- e2e: build the keep-awake request (SetThreadExecutionState with ES_DISPLAY_REQUIRED) into run.mjs on Windows. On 12 November a laptop display going to sleep during a full run made screenshots hang and the app close, failing 116 of 130; the same run passed 130 of 130 with the display kept awake.
- e2e flakiness (21 November): full runs failed 1–4 different, unrelated checks, each passing alone. Fixed in the e2e hardening pass (`m3/e2e-hardening`): each file starts after `t.reset()` (settings restored, saved layout cleared, reload on the reader); the test books open at their first page; From Logos and CCEL read their own folder by command; the Verse text, link click, ink count, highlight box and tab bar checks wait for the state they need; WebView2 gets the occlusion/background flags so a covered window no longer stalls `document.fonts.ready` (the "waiting for fonts to load" screenshot timeouts), with a DevTools capture as fallback; failed checks print a state dump; `npm run e2e -- --shuffle` (`--seed=N` repeats an order) exposes order dependence.

### Any plugin (T49)

- Remove the `any_links` table (and `any_links` from `store/remote.go`'s per-device list) one release after the Any plugin
  shipped: the plugin's own `plugin_links` rows replaced it, and nothing reads it but the migration. [29 Nov]
- Remove the `obsidian_links` table one release after the Obsidian plugin shipped. Nothing reads it but the migration into the
  plugin (`prepare_obsidian.go`), and its per-device entry in `store/remote.go` goes with it. [2 Dec]
- Remove the `readwise_sources` and `readwise_highlights` tables one release after the Readwise plugin shipped. Nothing reads them
  but the migration into the plugin (`prepare_readwise.go`). [2 Dec]
- Any's page picker lists plain pages only and shows up to 100 results with no "Show more". The host's forms have no
  searchable list. [29 Nov]
- "Update in Any" as the menu label for a linked item needs a menu label that follows the item; the plugin says "Send to Any" and
  the notice says "Updated in Any." [29 Nov]
- The real Any app has not been asked whether `set/any` renames a page, or how a date property is written. The plugin reports a
  refusal in plain words. Check against the real app with the user's go-ahead. [29 Nov]
- **Next small task (the user agreed, 29 Nov):** Import from Any lists plain pages only, so a page with a supertag can't be
  imported. Let Import list pages of every supertag the space uses (system types still left out), and give a linked item the
  label "Update in Any". Fix in the same task: Any's card says "Off until you turn it on." while the switch is on. [29 Nov]

### Zotero plugin (T55a, T55b)

- Remove the Zotero migration (`migrateZotero` in `internal/plugin/prepare_zotero.go`) one release after the Zotero plugin
  shipped. It is the only reader of `connect.zotero`, `connect.zotero.key` and the old credential name. [4 Dec]
- The source prefix list is fixed: `cite.SourcePrefixes`, the `citeRe` pattern in `internal/cite/markdown.go` and the parser
  in `frontend/src/editor/citeformat.ts` accept only `lib`, `bible`, `zotero` and `manual`. Other reference managers can't
  offer sources until the list opens, and the three places change together. [4 Dec]
- Group libraries are not browsed by the Zotero plugin (the Go connection never did either). [4 Dec]

### SBL and UBS data (T84a, T84b)

- Interlinear SBL reading (T84b): STEPBible's marks of word order ("SBL»1": the SBL edition has the word in another place) are read as "the SBL edition has the word"; the SBL word order itself is not followed. Not measured on the real data: the size of a `step-3` TAGNT module and the time to install it (only fixture lines were run); the ADR 0022 estimate of 14 MB did not include the `e` attribute (about 6 bytes on roughly 5,000 words) or the `<y>` words (about 650 words).
- In the SBL reading, exact-word highlights are not drawn or made on the 3 percent or so of verses whose words differ from the Nestle-Aland text (the stored text is the Nestle-Aland one, so character positions would not match); whole-verse highlights work. A real fix needs highlight positions that name the reading.
- One TAGNT word has Word Type `N` but no NA edition in its Editions column (`Rev.2.3#14`, editions "TR"); with the new rule it is not imported. Ask STEPBible which is right, if it matters.
- The CrossWire "SBLGNT" module in Get Bibles and the new Faithlife SBLGNT item are both Greek Bibles named "SBLGNT": consider hiding the CrossWire one (older text, narrower licence line; see `docs/sources/sbl-ubs-via-stepbible-sword.md` 2.3) or saying in its `about` that the Faithlife download is newer. The SBLGNT download has no Strong's numbers; MorphGNT (the owner's decision) would add them.
- The SBLGNT download leaves out the apparatus (`data/sblgntapp`), whose licence cover is unconfirmed (2.2); only the signs that point to it are removed from the text.
- `docs/sources/licensed-bible-data.md` 2.8 still calls the SBLGNT licence unconfirmed; Faithlife's GitHub repository has been CC BY 4.0 since January 2023 (see `docs/sources/sbl-ubs-via-stepbible-sword.md` 2.2). [12 Dec]
- UBS Dictionary of the Greek NT (Louw-Nida domains, CC BY-SA 4.0, ubsicap/ubs-open-license) is usable as a download only after the owner decides on ShareAlike data and a new ADR is written. [12 Dec]

### Cloud folders (T85b, 12 December 2026)

- Done: `docs/sync.md` is the guide for Google Drive, iCloud, OneDrive and Dropbox; Settings → Sync shows it and a one-line tip for the chosen folder (also on the plugin's folder setting and after adding a library folder). `internal/cloudfolder` recognises cloud folders (`cloud.check`) and online-only files (Windows attributes, macOS `.icloud` names); sync reads and library scans and copies refuse such a file in plain words instead of starting a download. A library folder in a cloud folder already worked through `library.add` and `library.add_folder`. Not checked against real Google Drive, iCloud, OneDrive or Dropbox installs: the tips and the paths come from the research notes and general knowledge.
- Google Drive for desktop's "Mirror files" and Dropbox's "Make available offline" wording, and the Windows virtual-drive layout (`My Drive` only), are from general knowledge; a localised Google Drive (a folder not called `My Drive`) is not recognised.
- Adding single book files from a cloud folder (`library.add` copies them) does not check for online-only files first; Windows would download them while copying.
- On macOS, a library scan does not list `.name.icloud` stand-ins as books to download; they are only counted by `cloud.check` when a folder is chosen.

- T86 follow-up: the Mac font names in the "Glossa Greek" faces (Palatino, Times, and their bold/italic PostScript names) are from memory and were not checked on a Mac (the faces try Times New Roman before Palatino and Times, since the Mac Palatino's Greek Extended coverage is unknown); confirm on macOS that a grave draws above its letter. Linux has no named fallback beyond the browser default.

### T85c (plugin uploads, 14 December 2026)

- Added: `glossa.net.fetch` takes `bodyBytes` (a handle's bytes as the whole body) or `multipart` (text parts and handle parts; Glossa writes the boundary and `Content-Type`), exclusive with `body` and with each other, not with GET or HEAD. Up to 96 MB a request, 16 parts, same hosts, redirect and 30 second rules as `fetch`; the held copy is read in pieces, never joined or turned into a string. Handles come from `net.download`, `folder.readBytes`, `syncFolder.read` and sync chunks; a handle from an earlier call or a made-up one is refused. ADR 0023 is Proposed. Code: `internal/plugin/netupload.go`.
- No API reads a book's file for a plugin, so "send a book" cannot get the file yet: that needs a `books` read call (and its own permission) in a later task.
- Resumable uploads are not done. Drive's multipart size limit is unchecked (not read from Google's documentation).
- The held copy of a file is in memory (up to 96 MB, 8 handles); only the sending is streamed. A very slow connection hits the 30 second request limit on large files.
- T85a part (a), a typed server address (`net:ask`), still waits until OPDS or WebDAV is chosen.

### Google Drive plugin (T85g2, 14 December 2026)

- Not yet tried against real Google Drive: check that a rename keeps the `modifiedTime` the plugin sets, whether a 429 carries
  Retry-After, whether Drive answers 404 under a trashed parent, and whether the "unverified app" screen shows for a personal
  `drive.file` client. Try it by hand with a real client before accepting ADR 0024.
- A 403 `rateLimitExceeded` is retried at once (plugins have no timers). Treat it as slow-down in `net.go` so the back-off waits.
- A request is capped at 30 s, so a large chunk on a slow uplink may fail; consider a longer limit for uploads.
- Run the whole `internal/sync` engine suite against the fake Drive (a third transport mode); move the fake into a shared package.
- "Add a book from Google Drive" (files the person picks) is not built.

### Drive back-off, plugins check, book files (T92, T93, T94, 14 December 2026)

- T92: a `net.download` answered with a lasting 403 rate limit shows only "Google would not let Glossa do that"; the plugin cannot
  see the body of a failed download. With no Retry-After, only one 60 s default wait fits in the 100 s cap.
- T93: other views with an async `show()` redraw may have the same last-draw-wins bug that `pluginpage.ts` had (fixed with a
  draw counter). Check them. The original `+ undefined` failure was not seen again; its cause (the mode read before it was saved)
  is inferred.
- T94: `books.file` refuses personal copies, which includes every book with no stated licence, so a person's own purchased books
  cannot be sent even to their own Drive. Allowing that needs the user's decision (perhaps a per-book confirmation). See ADR 0025.
  Bible modules, CCEL and STEPBible data are refused too.
- T94: the Google Drive, BookFusion and WebDAV plugins could declare `books.file` to offer "Send this book".
- Agents on Windows: editing files with Python text mode or some editors leaves CRLF in the working copy. Git stores LF, so
  commits are fine, but `TestGlossaDTSListsEveryFunctionAndNothingElse` fails on a CRLF working copy (it matches a line of
  exactly `}`). Make that test strip `\r`.

### Personal copies and subscriptions (T95, T96, 14 December 2026)

- T95: no e2e check yet. It needs a fake plugin with `books.file` and a personal-copy book: open the dialog, check the wording,
  Escape means "Don't send", then "Forget books you allowed". The card shows only a count of allowed books, not a list.
- T95: when the user accepts ADR 0025, fold the T95 addendum into its body (the body still says a personal copy never goes).
- T96: checked by hand on 14 December 2026 in a test build: Claude sign-in from the Model page works and shows
  "Signed in as <email>". The `subscriptionType` (plan) field is still unchecked.
- T96: the Codex commands (`codex login status`, `codex login`, `codex logout`) come from memory of Codex's docs and are tested
  only against a fake. Check them against the current Codex docs.
- T96: the real sign-in without a window was not run (the user's own sign-in must not be changed by a test). Try it by hand.
  The coordinator turned off the "prompt left standing for 3 s means it needs a terminal" rule by default, because Claude Code may
  show a paste-the-code line while it waits for the browser; the sign-in now ends when the tool exits, on Cancel, or after 5 minutes.
- T96: no e2e check of the Model page; the e2e fake CLI reads stdin first, so it needs `auth` handling before one can be written.

### From T97 to T102 (14 December 2026)

- T97: Highlight and Add a note are not offered in sermons, notes or lists (no equivalent there); "Open in new tab" on a selected
  list entry or link would need a new action. "Move to the other side" moves the tab into the next pane (grid.ts has no other-side
  operation).
- T98: a duplicated note or sermon opens a second editor on the same document, as Split right already does; block those kinds in
  `duplicateBlock` if two editors saving over each other is a problem. There is no command palette; Duplicate tab is reached by
  Ctrl+Shift+D, the pane menu and the right-click menus.
- T99 (ADR 0026, Proposed): hand test by the user still to do (steps in the T99 report: open, open a book in the main window,
  changes refresh both ways, size and place remembered, closing the main window closes it, no false "did not close properly").
  Later: bring an existing library window forward instead of opening another; drag books between windows; multi-monitor restore.
- T100: about 1,177 of 1,518 translations are hidden because their licence can't be mapped from the list alone (many point at an
  eBible.org details page; 291+ look copyleft). Reading that page, as the eBible source does, would widen the list. Decide whether
  CC BY-ND texts should stay installable (as eBible's BY-NC-ND already are). No update detection (no version in the list).
  The installed Bible's info page doesn't show its source link; Retry-After isn't honoured; Settings still says "CrossWire,
  eBible.org and others".
- T101: the layout mock-up (docs/mockups/T101-layout.html) waits for the user's choices: one "More" icon or several, the
  "1 / 21" label as a tooltip only, full-width or readable-measure text in Read, the edge trigger, the filter sidebar beside the
  collections sidebar, docking edge and behaviour, and a Menu button versus a real menu bar. New icons needed. Docking needs OS
  support on Windows (app bar), to be checked.
- T102: the e2e "isn't installed" case renames the checked-in fake `codex.cmd` for a moment; a copy of the fake-cli folder per
  run would be cleaner. Sign-in wait/cancel and Codex signed-in have no e2e coverage (Go tests cover them).
- e2e: "T59: a Bible tab has a passage button…" (bibles.e2e.mjs) fails when run together with the book and newtab checks
  (`npm run e2e -- book newtab`), waiting for `.grid-tab.on .grid-tab-pass`; it passes on its own. Same failure on the code from
  before T97 (4c25228), so it is an older order dependence, not from T97–T102.
- T113 (15 December 2026): the T59 order failure was the e2e filter matching row text ("opens the books") and so running T59
  without T47 before it; T59 now opens John 3 itself. In the agent's after-run (`npm run e2e -- book newtab`, machine loaded by four
  other agents), T77 ("a restart brings the New tab page back…") and the Plugins "Forget button goes once nothing is allowed" check
  failed; they passed in the run before the change, which touched only bibles.e2e.mjs. Probably load; check in the next full e2e run.
- T115a (18 December 2026): the owner confirmed dropping the BSB tables' square brackets is fine ("That sounds great"). In Psalm titles the tables count the title in verse 1, TAHOT in verse 0, so the BSB's word order can differ there.
- T115b: MACULA Hebrew prefixes have no STEPBible-style Strong's numbers (e.g. "0871a"), so matching uses the stem's number only. The interlinear bar's "get the Hebrew and Greek" offer still names only the STEPBible texts. The full MACULA downloads (20 MB, 20 MB, 84 MB from Git LFS) were not fetched end to end.
- T117: list rows built in `library/add.go` and `library/catalogue.go` don't carry the AI fields; the bulk and install chooser has no AI control; AI terms aren't read in `integrations/dbl`, `integrations/apibible` or `bible/sword_install.go` (check its default licence at line ~212).

## Audit fixes (ponytail audit, merged 19 Dec 2026)

- Finding 19: a new device's first sync holds every file in memory, because `pull` applies them all in one transaction so a merge is all or nothing. Changing that needs an ADR and the owner's decision.
- Finding 14 (rest): `cleanMarkerTemps` can still delete another process's in-flight temp file; that sync fails and retries, with no data loss.
- Finding 20 (rest): size helpers in `picturehost.ts`, `syncwords.ts` and `fromlogoswords.ts` left as they are; each formats for its own message.
- The six smaller findings the audit report left out are not fixed.
- T119: a removed book's file that is renamed on disk is added again by the next scan (the skip is by path). A purged book's rows in the folder's search index (`index/<folder>.db`) are not cleaned up; check search leaves them out.
- T120: moving highlights and notes from a removed duplicate to the kept copy; the duplicates panel does not refresh after Undo; matching by ISBN when titles differ.
- T121: PDF covers need a permissively licensed renderer (MuPDF is not allowed). A book added without a SHA-256 caches its cover under a `nosha` key until its next scan.
