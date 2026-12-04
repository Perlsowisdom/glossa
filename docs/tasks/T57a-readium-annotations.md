# T57a: Highlights in the Readium Annotations format

Brief for one agent (Sonnet), 4 December 2026. ADR 0018 is the specification; read it closely. The user chose on
4 December 2026 to build this before T56 (Calibre), as ADR 0018 plans: "after the plugin host (T48) and before the
plugins that move highlights".

T57 is split in two. **This part** builds the styles, the converter, import and export, and the plugin calls.
**T57b** (a separate, later agent) writes the docs and help text.

Read these first:
- `AGENTS.md` (including its Testing section);
- ADR 0018, ADR 0017 with all addenda, ADR 0010 (the bin), ADR 0004 (change records);
- `internal/reader` (`highlights.go`, `hlrange.go`, `epub.go`, `ink.go`, `biblemap.go`) and their tests; the
  highlight tables in `internal/store/migrations`; how the library matches books (`internal/library`, and the From
  Logos matching rules in `internal/logosimport`);
- the marking toolbar and highlight drawing in `frontend/src` (search for the highlight colours and `underline`);
- `internal/plugin` (`apis.go`, `items.go`, `convert.go`), `docs/glossa.d.ts`, `docs/plugins.md`;
- the format itself: github.com/readium/annotations (you may read it; it is the one network read allowed in this task,
  and only by you, never by a test or the app). Record the date and commit you followed in a new
  `docs/sources/readium-annotations.md`, like the other files there.

Commit after each step.

## 1. Colours and styles

- Add **orange** to the colours and **strikethrough** and **outline** to the styles, in the store (a migration that
  keeps every existing highlight as it is), the reader's drawing and the marking toolbar. Use design tokens so themes
  can restyle them.

## 2. The converter (Go)

- A package (for example `internal/annotations`) that turns Glossa highlights into a Readium `AnnotationSet` and
  back, exactly as ADR 0018's Decision says: the quote selector on every highlight (about 32 characters either side),
  CFI and progression for EPUB, the proposed spatial selector for PDF, `glossa:VerseSelector` for Bible text, notes as
  Markdown in `body.value`, tags in `body.tags`, colours mapped to the nearest of the six.
- Reading: most exact selector first (verse, CFI, spatial), then the quote with its prefix and suffix. A highlight that
  can't be placed goes to a "Couldn't place" list with its text, never dropped. Unknown fields and selectors are kept,
  so a file passes through Glossa without losing anything. Accept the older CFI `FragmentSelector`.
- Matching a file's `about` to a library book: identifier (ISBN) first, then title and author with From Logos's rules;
  the first time, the person confirms the match, and Glossa remembers it.
- Importing the same file twice adds nothing twice (match on the annotation `id`, then on place and text).
- Changes go through the change records like any other edit, so they sync.

## 3. Import and export in the app

- "Export highlights" on a book (and on a Bible) writes one `.annotation` file. "Import highlights" reads one,
  shows what it will add (how many, and how many couldn't be placed), and asks once.
- A place for "Couldn't place" highlights on the book, where the person can see their text and remove them.

## 4. The plugin calls

- Plugins with `items.read` get highlights in this shape; with `items.write` they can hand Glossa an `AnnotationSet`
  (or single annotations) to place on a library book, through the same converter, matching and "Couldn't place" rules.
  Glossa does the placing; a plugin never writes highlight rows itself. Never delete: a plugin cannot remove a
  highlight (ADR 0010's bin rules stay with Glossa).
- Type it in `docs/glossa.d.ts`, keep `apiVersion` compatible, and record it in a dated "Addendum (Proposed)" to
  ADR 0017 (and a short one to ADR 0018 if you decide anything it leaves open).

## Tests

- **Go:** round trips (Glossa → file → Glossa) for EPUB, PDF and Bible highlights keep place, colour, style, note and
  tags; a file from another app (write two or three small hand-made fixtures following the format, including unknown
  fields and a `FragmentSelector`) imports and the unknown fields survive export; quote placement with a repeated
  phrase uses prefix and suffix, and fails to "Couldn't place" when it can't tell; importing twice adds nothing; the
  migration keeps old highlights; a plugin can place but not delete. Run only the packages you touch. Some tests skip
  on this PC but run on CI on Linux, macOS and Windows: make them portable.
- **e2e:** one check: export a book's highlights, remove one, import the file, and it comes back. Run only that file.
- No unit tests for wording. Screenshots at 1536×816 of the marking toolbar with the new colour and styles, and of
  the import summary.

## Rules

- No real network in tests or the app; never use the user's real library. Use test books in the repository's fixtures.
- Never weaken the bin rules, the change records or the plugin limits.
- Permissive licences only; the format is BSD-3-Clause. Write your own code; don't copy Readium's code.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. After changing plugin sources, run `npm run build` inside
  `plugins/`. Run long commands with timeouts, and close every process you start, including `glossa-e2e.exe` and e2e
  node processes. One e2e process at a time. Never the full e2e suite.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist` (if an e2e build rewrites it, leave it uncommitted). Don't push. Never `git stash`.
  Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
- Finish with a short report: commits, the format copy you followed, what each selector does on import and export,
  the plugin calls, test results, and what T57b must document.
