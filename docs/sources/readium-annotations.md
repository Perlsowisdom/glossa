# Readium Annotations (github.com/readium/annotations)

Read on 4 December 2026 (T57a), with the GitHub API (two reads: the commit and the two documents). Licence:
BSD-3-Clause. The copy Glossa follows is the default branch `main` at commit
`2ec606fda53565aef5f9c599c538347b73b357c0` (3 September 2026). It has two documents: `README.md` (the format) and
`Selectors.md` ("New Selectors", a proposal). There is no version number, no stability label and no JSON schema
(section 5 of the README is empty). Nothing of Readium's code is used; Glossa's converter (`internal/annotations`) is
written from the text of these two documents.

## What Glossa follows

- **File.** An `AnnotationSet`: `@context` (`http://www.w3.org/ns/anno.jsonld`), `id` (a `urn:uuid:`), `type`
  `AnnotationSet`, `generator`, `generated`, `title`, `about` and `items`. Media type
  `application/rd-annotations+json`, extension `.annotation`.
- **`about`.** Dublin Core names: `dc:identifier` (an array of strings; an ISBN as `urn:isbn:...`), `dc:title`,
  `dc:creator` (an array), `dc:format`, `dc:publisher`, `dc:date` (four-digit year).
- **`generator`.** The table says an object `{id, type: "Software", name, homepage}`; the README's own sample uses a
  plain string. Glossa writes the object and reads either.
- **Annotation.** `@context`, `id` (a `urn:uuid:`), `type` `Annotation`, `motivation`, `created` (required),
  `modified`, `creator`, `target` and `body`.
  - `motivation`: the table lists "bookmarking", "hightlighting" (sic) and "commenting". Glossa writes
    `highlighting` (the W3C word) when there is no note and `commenting` when there is one, and reads both
    spellings. This is the one place Glossa does not copy the document letter for letter.
  - `target`: `source`, `selector` (an array) and `meta` (`headings`: `{level, txt}`; `page`: a string).
  - `body`: `type` `TextualBody`, `value`, `format` (`text/markdown` recommended), `color` (`pink`, `orange`,
    `yellow`, `green`, `blue`, `purple`), `highlight` (`solid`, `underline`, `strikethrough`, `outline`), `language`,
    `textDirection`, `tags`.
- **Selectors** (README 1.4.2):
  - `TextQuoteSelector` (`exact`, `prefix`, `suffix`);
  - `CssSelector` refined by `TextPositionSelector` (`start`, `end`, in Unicode code points): kept as it is and
    passed through, never written; Glossa does not resolve it and places by the other selectors and the quote;
  - `EPUBCFISelector`, `value` in the range form `P,S,E` without the part that names the chapter (the `source` does
    that), character offsets in UTF-16 code units;
  - `FragmentSelector` conforming to `http://www.idpf.org/epub/linking/cfi/epub-cfi.html` with `epubcfi(...)`:
    read only;
  - `ProgressionSelector`, `value` a decimal between 0 and 1.
- **Selectors.md proposals** Glossa uses: `SpatialSelector`, value `"x,y,width,height"` with the page in `source`.
  Glossa's PDF highlights are fractions of the page, so it writes one selector per box with the media-fragment
  prefix `percent:` (`"percent:12.5,40,30,2.2"`, as in W3C Media Fragments). On reading, plain numbers are read as
  points on the page, as the media fragment syntax says. The page is in `source` as `<file>#page=N` (read as `page=N`, then `meta.page`, then a
  trailing number).

## What Glossa adds

All names that are not Readium's start with `glossa:` and are ignored by other apps:

- `glossa:VerseSelector` (ADR 0018): `start`, `end` (OSIS, as `Isa.64.1`), `versification` (`KJV` for Glossa's own
  English numbering), and for exact words `startOffset` and `endOffset` (characters into the first and the last
  verse in the Bible named by `about`).

Fields and selectors Glossa does not know are kept as they are and written back out.

## Reread this when

- the repository gets a version tag, a JSON schema or a `SpatialSelector` for PDF in the README itself;
- the `highlight` or `color` lists change;
- Thorium Reader's behaviour (the one implementation named) changes the selectors it writes.
