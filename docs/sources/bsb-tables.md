# Berean Standard Bible translation tables

Researched 18 December 2026 for T115a (brief: `docs/tasks/T115a-bsb-reverse-interlinear.md`). Public pages on berean.bible
and bereanbible.com were read, and the tables file was downloaded once to learn its layout; only a small sample (Genesis
1:1-3 and John 1:1-3) is kept, as `internal/bible/testdata/bsb_tables_sample.tsv`. Clean-room (AGENTS.md): nothing here comes
from Logos or its data. Nothing here is legal advice.

## The file

- URL: `https://bereanbible.com/bsb_tables.tsv` (an `.xlsx` of the same is at `https://bereanbible.com/bsb_tables.xlsx`). Linked
  from `https://berean.bible/downloads.htm` as "BSB Translation Tables". About 85.5 MB, 754,647 rows, tab-separated, CRLF.
- One row for each phrase of the BSB in English order. 23 columns; the ones Glossa reads: Heb Sort and Greek Sort (the word's
  place in the whole Hebrew or Greek text, the unused one is 0 or 999999), Language (Hebrew, Aramaic, Greek), the original
  word, transliteration, parsing, Str Heb, Str Grk, the verse ("Genesis 1:1", on a verse's first row only), heading,
  paragraph, text before, the BSB phrase, punctuation after, closing quote, footnote, end text. A phrase of "-", ". . ." or
  "vvv" is an original word the BSB does not translate there; a row with no original word is filler.
- Verse numbering is English (Psalm 3 has 8 verses; the title is part of verse 1).

## Licence words (read 18 December 2026)

`https://berean.bible/terms.htm`: "The Berean Bible and Majority Bible texts are officially dedicated to the public domain as
of April 30, 2023. All uses are freely permitted." Its "Clarification 12-1-26": "All files offered for download via
BereanBible.com, OpenBible.com, LiteralBible.com, InterlinearBible.com, ReadersBible.com, AnnotatedBible.com, and
MajorityBible.com are dedicated to the public domain. This includes (but is not limited to) audio files, outlines, study
resources, texts, ebooks, and translation tables. This notice replaces any copyright notices on those files."

Attribution ("appreciated but not required"): "The Holy Bible, Berean Standard Bible, BSB is produced in cooperation with Bible
Hub, Discovery Bible, OpenBible.com, and the Berean Bible Translation Committee. This text of God's Word has been dedicated to
the public domain." Glossa stores this as the module's attribution.

Derivatives: "For derivative works that vary from the official text, we respectfully request that the Berean name is not used."
The installed module keeps the BSB's wording; it leaves out the tables' square brackets round supplied words ("[the]") and the
verse-number markup. Whether that counts as varying from the official text is the publisher's call; the name is kept because
the words are the BSB's. (An open question for the owner.)

`https://berean.bible/downloads.htm` also says "All download files are now Public Domain". `https://berean.bible/licensing.htm`:
"Licensing is not required for any use."
