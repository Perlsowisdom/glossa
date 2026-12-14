# 0018: Highlights are exchanged in the Readium Annotations format

Status: Accepted (approved by the user, 28 November 2026). Builds on
ADR 0017 (plugins).

## Context

Calibre, Zotero, KOReader, Readwise and Glossa each store highlights differently. The user wants highlights to move
between them, and chose **Readium Annotations** (github.com/readium/annotations, by EDRLab; BSD-3-Clause) on
28 November 2026, preferring it because it is open source.

The format is a profile of the W3C Web Annotation Data Model, made for moving annotations between reading apps.
Its main points, as read on 28 November 2026:

- **Files.** An `AnnotationSet` with these fields:
  - `@context` (`http://www.w3.org/ns/anno.jsonld`);
  - `id` and `type`;
  - `about`: the book, in Dublin Core: `dc:identifier` (an ISBN preferred), `dc:title`, `dc:creator`, `dc:format`,
    `dc:publisher` and `dc:date`;
  - optionally `generator`, `generated` and `title`;
  - `items`.

  The media type is `application/rd-annotations+json` and the extension is `.annotation`.
- **Each annotation** has these fields:
  - `id`: a URN UUID;
  - `created` and `modified`;
  - `creator`;
  - `motivation`;
  - `target`:
    - `source`: the resource within the book;
    - `selector`: a list;
    - `meta`: `headings`, and `page`, a free-form string;
  - `body`: a `TextualBody` holding:
    - the note text and its format (Markdown is recommended);
    - `color`: `pink`, `orange`, `yellow`, `green`, `blue` or `purple`; other colours map to the nearest;
    - `highlight`: `solid`, `underline`, `strikethrough` or `outline`;
    - `tags` and `language`.
- **Selectors:**
  - `TextQuoteSelector` (`exact`, `prefix`, `suffix`);
  - `CssSelector` refined by `TextPositionSelector`;
  - `EPUBCFISelector`;
  - the older CFI `FragmentSelector`;
  - `ProgressionSelector`.

  A proposed `SpatialSelector` (x, y, width and height, with the page given by `source`) is meant for PDFs and
  images.
- **Missing pieces.** The format has no version or stability label yet, and no JSON schema. Thorium Reader is the
  one named implementation. It covers EPUB and web publications; PDF is only proposed, and Bible verses aren't
  covered.

## Decision

- **Glossa's highlight exchange format is Readium Annotations.**
  - "Export highlights" writes one `.annotation` file per book.
  - "Import highlights" reads them.
  - Every plugin that moves highlights converts to and from this format. The plugin API in ADR 0017 hands plugins
    highlights in this shape, so each app needs only one converter.
- **What Glossa writes for each highlight:**
  - **Every highlight carries a `TextQuoteSelector`**, with the exact words plus about 32 characters before and
    after. It is the fallback that every app can match: Readwise, KOReader, or a different edition.
  - **EPUB:** also an `EPUBCFISelector` (Glossa already stores CFIs) and a `ProgressionSelector`.
  - **PDF:** the proposed `SpatialSelector`, with the page in `source` and in `meta.page`.
  - **Bible text:** a Glossa extension selector, `{"type": "glossa:VerseSelector", "start": "Isa.64.1", "end":
    "Isa.64.3", "versification": "KJV"}`, together with the quote.
    - The `about` record names the Bible: its module abbreviation as `dc:identifier`, and its title.
    - Other apps can ignore the extension and still find the passage by its quote.
  - **Notes** go in `body.value` as Markdown. **Tags** go in `body.tags`.
- **Reading:**
  - Glossa tries the most exact selector first: the verse, the CFI, then the spatial selector. It then falls back
    to the quote.
  - A highlight that can't be placed is kept in a "Couldn't place" list with its text, never dropped.
  - Fields and selectors Glossa doesn't know are kept as they are, so a file can pass through Glossa without
    losing anything.
- **Colours and styles match the format exactly.**
  - Glossa adds **orange** to its five colours (yellow, green, blue, pink, purple).
  - Glossa adds **strikethrough** and **outline** to its styles (solid and underline), so nothing is lost either
    way.
  - Colours from other apps, such as Zotero's free colours, are mapped to the nearest of the six when written to
    this format. The plugin keeps the original colour in its own link data, so a round trip back to that app is
    exact.
- **Matching books:**
  - Glossa matches a file's `about` record to a library book by ISBN or other identifier first, then by title and
    author, using From Logos's rules.
  - The first time, Glossa asks the person to confirm the match, and then remembers it.
- **Tracking the format.** The format has no version yet. Glossa records the date of the copy it follows in
  `docs/sources/readium-annotations.md`, writes only what that copy defines (plus the clearly named `glossa:`
  extension), and accepts the older CFI `FragmentSelector` on import.

## Consequences

- **What each app gets:**
  - **Calibre and Zotero (EPUB):** exact positions in both directions, through CFIs.
  - **Zotero (PDF):** exact positions through the spatial selector.
  - **Readwise and KOReader:** placed by quote. This is reliable, except when the same words appear more than once
    in a book; then the words before and after decide, and failing that the highlight goes to "Couldn't place".
- **Work to add:**
  - the marking toolbar gains orange, strikethrough and outline (with migrations, so old styles keep working);
  - import and export of `.annotation` files;
  - the converter API for plugins.

  This becomes its own task, after the plugin host (T48) and before the plugins that move highlights.
- **Readium might change the format.** Because Glossa keeps unknown fields and records which copy it follows, a
  change means updating one converter, not every plugin.

## Addendum, 4 December 2026: what T57a decided (Accepted)

Status: Accepted (accepted by the user on 13 December 2026). These are the points the decision left open. The copy of the format followed is recorded in `docs/sources/readium-annotations.md`.

- **CFIs are real paths, not chapter-level.** Glossa stores only a chapter-level CFI with each highlight, so the sanitiser follows the document's own
  elements (as the raw XHTML tokens give them: even step an element, odd step the text between elements) and keeps, for every run of text, its
  path next to the paragraph and offset the reader uses. A highlight is written as an `EPUBCFISelector` range in the form `P,S,E` without the part
  that names the chapter (`/2/4/1,:4,:33`), in UTF-16 units. On import the path is turned back into a paragraph position and used only when the
  words it covers are the words the file quotes; otherwise the quote decides. The older `FragmentSelector` with `epubcfi(...)` is read, never written.
- **PDF.** Glossa keeps boxes as fractions of the page, so it writes one `SpatialSelector` per box with the `percent:` prefix
  (`percent:12.5,40,30,2.2`, as in W3C Media Fragments), the page in the `source` as `<file>#page=N` and in `meta.page`. Plain numbers read from
  another app are points on the page. A PDF cannot be searched for the quote, so a PDF highlight without boxes goes to Couldn't place.
- **`glossa:VerseSelector`**: `start`, `end` (OSIS, `Isa.64.1`; the end of a whole chapter is written `Isa.64`), `versification` (`KJV` means Glossa's
  English numbering) and, for exact words, `startOffset` and `endOffset`. The offsets count in the Bible the file's `about` names, so they are used
  only when the person picks that Bible; any other Bible gets the whole verses (and the quote, searched in the source chapter, when the verses are
  not in the selector).
- **`motivation`** is written `highlighting` (no note) or `commenting` (a note), and both spellings of the format's list, including its typo
  "hightlighting", are read.
- **Licence.** A book or Bible whose licence does not allow that much of its text in a file is exported without quotes (places only), and the
  person is told. The check is the one `book.copy` uses.
- **Notes and tags** that come in with a highlight are kept in their own table (`highlight_extras`) with the annotation as it arrived, so unknown
  fields and selectors pass back out; a note a person wrote in Glossa at the same place in the book travels in the same annotation. A highlight that
  is split later does not carry them to its pieces.
- **Import never changes what is there.** A new highlight is cut around existing ones, the same annotation `id` or the same place and text adds
  nothing, and highlights that cannot be placed are listed (`unplaced_highlights`) with their words, once. Removing an entry from the list is the
  one hard delete, and only of that list.
- **Matching.** A file's `about` is matched by ISBN, then by title and authors with the From Logos rules (`logosimport.MatchAll`). A match Glossa
  only guessed is confirmed by the person first, and then remembered (`annotation_matches`).
- **Colours.** The six colours in the file map from the nearest of the colours Glossa has; orange is a colour of its own. From Logos still reads
  Logos's orange as yellow; that is left as it was.
