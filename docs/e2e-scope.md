# Scope of the real-app e2e suite

`npm run e2e` (in `frontend/`) drives the real desktop app. It is slow and depends on a real window, so it keeps
**one check per feature**, a core of 36 checks in 25 files (38 in 27 with the store check of T54a and the plugin manager check of T63a; 39 in 28 with the highlight file check of T57a; 40 in 29 with the Calibre check of T56a), and leaves logic to the Go and vitest tests. T62 (2
December 2026) cut it from 155 checks in 41 files. The rule for new checks is in `AGENTS.md`: at most one per feature,
and only for a path no other check covers.

Run options: `--shuffle` (random file order, prints the seed), `--seed=N` (repeat an order), a word to run only
files or checks that contain it. Every file starts after `t.reset()`; a failed check prints a state dump.

## The student journey (not part of `npm run e2e`)

`npm run journey` (in `frontend/`) uses the real app as a seminary student would, in one sitting on Romans 8:28-39. Run
it **on demand and before each release**, never on every push: it takes about three minutes, needs Windows and the
internet, and downloads openly licensed texts from their real sources. `e2e/journey-steps.mjs` has the nine steps:

1. an empty Glossa: install two Bibles, a Greek lexicon and a commentary, add an EPUB and a PDF;
2. read the passage, two translations side by side, in a small and a large window;
3. word study: a word, its original, the lexicon entry, other places it is used;
4. search the Bible, books and notes, with a misspelling;
5. highlight, a note on verses, a tag;
6. read the commentary and a book, quote with a citation;
7. a short paper with headings, a verse, a citation and a bibliography, exported to Word and read back;
8. a sermon made from the paper, with an outline, exported;
9. close and reopen: everything is there, in the same place.

It also runs on GitHub's Windows machines, so it needs no PC left on: Actions, "Student journey", Run workflow
(`.github/workflows/journey.yml`); the screenshots are attached to the run.

A step that cannot be done stops the run and is named. Beside the steps, every screen is checked for cut-off or
overlapping parts, the cursor for typing where it should, and waits for staying under two seconds. A screenshot of every
screen and `results.md` go to `e2e/shots/journey`; look at them, since the checks do not see everything a person does.
Bugs already found are in `KNOWN` in `e2e/journey.mjs`: they are printed and do not fail the run, a new one does, and the
run says when one looks fixed (then take it out). The journey is run to find bugs: whoever runs it passes what it
finds to the coordinator of the work, to be fixed. `--no-build` uses the last build, `--until=3` stops after step 3.

It uses a temporary library, settings and book folder (it names the folder added books are copied into, so none go to
the person's Documents), and stops if a book goes anywhere else. Not real in it: the Windows file dialogs and clipboard are
stood in for, and Word itself is not opened (the .docx is read directly, and by Pandoc when that is installed).

## Kept (40 checks)

| Area | File: check |
| --- | --- |
| Start-up | `smoke`: the real app opens a note and takes typing |
| Library | `qol6`: the library with books, the Traditions and rules fold |
| Books | `book`: an EPUB opens in Read mode, scrolls, can be selected; a PDF stacks its pages in Scroll mode and goes back to Pages. `bookscroll`: a long EPUB reads chapter to chapter in Scroll |
| Bible tabs | `bibles`: one click on a Bible swaps the version; the passage button picks a book and chapter; a click on another Bible tab, or one in another pane, only switches to it |
| Bible-type books and search | `bibles2` (4): a verse-numbered book opens at a verse, a highlight in it is linked to its verses, Search's Bible filter finds words in it, the library is put back |
| Notes and editing | `markdown`: typing `**word**` gives bold; `insert`: Insert a verse reference as a linked chip; `notetags`: × takes a note off its verses and Undo puts it back, a suggested tag is added, several notes are tagged at once and undone; `templates`: a sermon is saved as a template, changed, used, shared as a file and imported, and deleted with Undo, a note starts from a template |
| Highlights | `highlights` (2): selecting part of a verse marks those words; the Highlights tool and Documents list them. `highlightexchange` (T57a): a book's highlights export to one `.annotation` file, one is removed, the file imports and it comes back |
| Ink | `ink`: /handwriting puts an ink block in a note and a mouse draws in it; `pdfink`: Write on this PDF, draw, saved against the page |
| Notes, Study shortcuts, Focus, title line | `userbugs-notes` (T70, 4 checks): a folder made from a note and the note filed in it, All notes after a folder (every time), a note taken out of a folder leaves a Study tab, its page and the list at once and stays out after a restart; Ctrl+Shift+T and the Ctrl+T New tab page in Study (`newtab`, T77, 4 checks); Focus for a note (Esc leaves); the title on the path line |
| Study grid | `layout`: dropping a tab on a pane's edge splits it; `topbar`: two Study panes keep their reader controls in the top bar |
| Layout and Settings | `layout-sanity` (4): every main view fits at 900 x 700, light and dark; every Settings section reads well with the right sidebar open and closed |
| Console | `qol2`: loading the app logs no console error and asks for no `/favicon.ico` |
| Citations | `cite`: cite a library book and a Zotero item (the Zotero plugin, with fake Zotero), chips, bibliography, footnotes, switching style |
| Plugins | `any`: Sync with Any now (fake Any) shows one summary and Last synced, lists what needs you, the choices settle it; `plugins`: a plugin from a folder shows what it asks for, asks once, starts off, its card and key work; `readwise` (fake Readwise): Readwise is in Plugins and not Connections, token checked, Preview changes nothing, Import from Readwise now makes the notes, an edited note goes to the list that needs you and is settled; `calibre` (T56a, fake Calibre content server): Add books from Calibre lists the library and says which book has no EPUB or PDF, adding the EPUB puts the book in the library with Calibre's highlight on it; `obsidian` (a temporary vault, no fake needed): Obsidian is in Plugins and not Connections, Send to Obsidian writes a note, a note changed in both places goes to the list that needs you and is settled; `sync` (T52a, two copies of the app on one temporary folder): Folder sync is a plugin, and a note made on one app appears on the other and one made there comes back |
| Assistant | `assistantdraft` (T53a, fake local model on 127.0.0.1): a plugin the assistant wrote shows as a draft card with what it asks for and the check's findings; Install draft opens the install screen with "Not reviewed", and approving installs it turned off |
| Assistant context and the sidebar's notes | `chatcontext-sidebar` (T71, 3 checks; stand-in model on 127.0.0.1, which records what it receives): a new chat has no attachment and the request holds only the question; + attaches a note, a passage and a file and each is received, until its chip is removed; Insert into note asks which note when none is open; a licence-limited book is shortened and an over-limit file refused; the sidebar's Notes tool lists only the notes related to the open passage, book or note, says so in a line when nothing is, and its search finds any note; a pin stays on top, reorders and survives a restart |
| Store | `store` (T54a, T63a; fake store on 127.0.0.1): Find new plugins (opened from Settings → Plugins) fetches nothing until it is opened; it lists the fake store's plugin, searches, and opens a details view; Install shows the install screen without "Not reviewed", and approving installs it turned off |
| Plugin manager | `manager` (T63a): a plugin is turned on from the Installed list and opens its own page under Plugins in the Settings list; the one switch turns every plugin off (nothing runs, each switch kept) and back on |
| Sync | `sync` (T52a, T52b): two apps on one test folder sync a note both ways through the folder-sync plugin; Settings → Sync names the plugin that keeps the files |
| Storage | `storage`: two fresh apps on one test folder; a downloaded book can be freed and kept again, and an only copy or an added file cannot be removed |
| Updates | `updates` (3): the Settings section; a newer version shows the notice with Install and Later; the Help popover says which version runs and checks only when pressed |
| Other apps | `localapi` (T66a): the Settings switch starts the local API; a fake app on 127.0.0.1 asks, the window asks and Allow gives a token that opens a search; Settings lists the app, Remove ends its token, off removes the port file |
| Report a problem | `problems`: Help, Report a problem shows version, log lines and no paths, and follows the edits |

The fake servers (`fake-any`, `fake-readwise`, `fake-calibre`, `fake-zotero`, `fake-styles`, `fake-releases`, `fake-store`) and `fake-cli` (fake `claude` and
`codex` on the PATH, so the real ones never run) stay because kept checks or the app start-up use them.

## Removed in T62, with the reason

Reasons: **Go** = the same rule is covered by Go tests; **vitest** = by the interface unit tests; **dup** = another
kept check goes through the same path; **minor** = a detail of a control a kept check already uses; **lost** = no
check covers it any more (the Go side still does).

| Check or file | Reason |
| --- | --- |
| `sync` before T52a: two-app sync (7 checks: setup, wrong password, join, restart, shutdown), removed in T62 | Go (`internal/sync`); the interface path is **lost** for those seven. Its one folder-sync check is kept above |
| `m2`: the ten-step journey (passage, note with highlight, collection rule, sermon with outline, print and export, restart) | Go for each part; the end-to-end journey, Print or export and the collection rule screen are **lost** |
| `fromlogos`, `logos`, `zccel`, `zgutenberg`: From Logos list, free copies, import preview and import | Go (`internal/logosimport`, `internal/gutenberg`); these screens are **lost** |
| `assistant` (4), `qol` Assistant provider check: chat with a fake server | Go for tools and limits; the chat interface is **lost**, except the draft card for a plugin (kept in `assistantdraft`) |
| `connect`: connection cards and imports | Go; the screens are **lost** (Readwise and Obsidian are plugins now, see `readwise` and `obsidian`) |
| `any` (7 others), `plugins` (4 others): send dialog, import and conflicts, sync at start, Remove and Add back, theme plugin, migration | Go (`internal/plugin`); dup of the kept Any and plugin checks |
| `bibles` (8 others): SWORD install, tab details, narrow window, keyboard | dup of the kept version and passage checks; SWORD install is Go (`internal/bible`) and is **lost** in the interface |
| `book` (2 others), `bookscroll` (3 others): Study pane EPUB, a PDF opens, Scroll position, menu switch, PDF Scroll | dup |
| `highlights` (1), `insert` (4), `ink` (2), `pdfink` (2), `markdown` (2), `structure`, `tables`, `formats`, `spellcheck`, `chapter` | vitest (Markdown, ink engine, fold and table model) or Go; dup of the kept editing, highlight and ink checks |
| `layout` (2), `topbar` (1) | dup; layout-sanity audits long titles and the narrow bar |
| `updates` (7 others) | Go (`internal/update`); dup of the kept update checks |
| `problems` (4 others) | Go (`internal/problems`) and vitest (`problemwords.test.ts`) |
| `qol` (10), `qol2` (7), `qol3` to `qol7`, `followups`: print dialog, right sidebar, bin and delete notices, native-box ban, filters, Settings layout details, collection and plan delete | dup, **minor**, or covered by layout-sanity and the source check in vitest (`nonative.test.ts`) |
| `cite` (1 other): Settings, Citations download switch | Go (`internal/csl`) |
| Fixtures `logosfixture.mjs`, `logoslibrary-fixture.mjs` | nothing uses them any more |

Not in the real app: a Go panic that kills the process, the Save dialog (a native window), and pressing Stop part-way
through a bulk download; all are Go tests.
