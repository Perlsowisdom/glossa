# 0018: Highlights are exchanged in the Readium Annotations format

Status: Proposed (28 November 2026). The user chose the format; the details below are the coordinator's. Builds on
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
