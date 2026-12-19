# 0022: Interlinear display is a mode of a tagged Bible tab, built on STEPBible's TAHOT and TAGNT

Status: Accepted (accepted by the user on 12 December 2026; the user's request, bug list of 9 December 2026, item F3; research in `docs/sources/interlinear.md`, approved on
11 December 2026; built in T75b). Builds on ADR 0003 (permissive licences) and ADR 0007 (clean room).

## Context

The user wants to read the Hebrew and Greek with the English under each word. Glossa already installs STEPBible's TAHOT
(Hebrew Old Testament) and TAGNT (Greek New Testament) as one-click downloads, and keeps on each word its Strong's number,
morphology and English gloss. The importer dropped the transliteration, the lemma, and the split of a Hebrew word into its
prefixes and suffixes, and the reader had no right-to-left handling.

## Decision

**Data.** TAHOT and TAGNT only, as they are offered today: downloaded by the user from STEPBible's GitHub, never bundled (their
headers ask that copies not be posted elsewhere), with the attribution line the item already carries. No other source is used.
Data under a ShareAlike licence (unfoldingWord) is not used; if it is ever wanted, that is a decision for the owner and a new ADR.

**New attributes on a module's `<w>` words.** Written by `InstallSTEP`, in the style of `s`, `m` and `g`. They are never written
when empty.

| Attribute | Holds | Example |
| --- | --- | --- |
| `t` | transliteration, as the source gives it | `be./re.Shit`, `archē` |
| `l` | lemma or dictionary form (TAHOT: from the expanded tags; TAGNT: the dictionary form) | `רֵאשִׁית`, `ἀρχή` |
| `u` | a Hebrew word with prefixes or suffixes, split at each part with `/` (only then) | `בְּ/רֵאשִׁית` |
| `p` | the Strong's number of each part, `/` joined, extended letter dropped (only with `u`) | `H9003/H7225` |

`s` stays the main number, so searching, the Word tool and old readers are unchanged. The text of the word (`<w>…</w>`) is still
the original with the `/` taken out, so verse text, search and highlights are unchanged. `g` already keeps the source's own split
(`in/ beginning`) and supplied words (`[the]`, `<obj.>`); it is shown as it is.

**Telling an old install.** The module file format (`PRAGMA user_version`) is not changed: that would refuse every installed
module. The STEP importer sets the module's `version` to `step-2` (`bible.StepVersion`); a module installed before has none. When a
module is opened, `Meta.Interlinear` (not stored; in the JSON of `bible.modules`) is `ready` for `step-2`, `old` for any other Bible
whose source is STEPBible, and empty otherwise. An old module keeps working exactly as before. Where interlinear is opened on one,
the bar says the transliteration and lemma lines are empty and offers **Reinstall to get interlinear lines**, which runs the
existing `bible.get` for the same item and module ID with `replace` (a download of the STEPBible files, as the first install was).
No command is added or changed.

**The view.** Interlinear is a way of drawing a tab's Bible, not a module kind: no new storage, sync or command.
- It is turned on from the pane's ⋯ menu ("Interlinear"), in Study and in the Reader, only while one Bible whose words carry the
  original is shown (`Meta.Interlinear` set). The choice is the tab's (`interlinear` in the saved grid), so it is kept across a
  restart and is separate for each tab.
- A word is a stack, in the order of the original: the original script, then the lines the person has chosen: transliteration,
  English gloss, Strong's number (each part's, for a split word), grammar code (raw, as there is no morphology parser yet) and lemma.
- Lines: Reader default is original and English; a Study pane's default is the main lines (original, transliteration, English).
  Once a person changes a line, the choice is kept on this device (`glossa.interlinear.lines`) and both modes use it.
- The lines under the original are drawn from `data-text` with CSS, so the verse's text is the original words alone: selecting,
  copying (through the licence check), highlighting and the character counts of highlights work as in the ordinary Bible text.
- **Right to left.** Each verse's run of stacks has `dir="rtl"` when the module's language is Hebrew or Aramaic (`he`, `hbo`, `arc`;
  with no language, when every word is tagged with a Hebrew number), so the first word and the verse number are at the right and the
  run wraps leftward; the transliteration, English, number and grammar lines stay left to right and only the original and the
  lemma take the direction of the script. Greek is left to right. Arrow keys move among stacks in reading order, so Left is
  forward in Hebrew.
- A click, or Enter, on a stack opens the Word tool for its Strong's number (no setting needed). Hover and a screen reader get
  the original, English, transliteration, numbers, grammar and lemma, and for a split word its parts. Glossa has no hover quick
  look-up today, so hover is a plain tooltip.
- **Read aloud (T74)** reads the English line, in English, a verse at a time (the simpler choice: the original needs a Hebrew or
  Greek voice most computers lack). Supplied words are read, markers for an untranslated word (`<obj.>`) are not.

**Size.** The new attributes add about 60 bytes a word to Hebrew and 35 to Greek in the module file (measured on test lines, not on the
real downloads, which were not fetched): TAHOT about 28 MB to 47 MB and TAGNT about 10 MB to 14 MB by estimate. The download is
unchanged.

**Not decided here.** A reverse interlinear (English spine, original beneath) needs an alignment and is a later task. Morphology
expansions (STEP's TEHMC/TEGMC) and pointing options are later too.

## Consequences

- Existing TAHOT and TAGNT installs keep working and show the original, English, Strong's and grammar; they are offered a
  reinstall for the transliteration and lemma lines.
- A module installed by the importer has a `step-2` version, which `bible.updates` may compare with a catalogue version; the
  STEPBible items have none, so nothing changes there.
- The module list's JSON gains an optional `interlinear` field; the Local API and MCP see it and nothing else changes.

## Amendment, 12 December 2026 (T84b): the Greek words an interlinear shows

Status stays Accepted. The importer version is now `step-3` (`bible.StepVersion`); `step-2` modules still read and still show the
transliteration and lemma lines (`Meta.Interlinear` is `ready` for both).

- **Which Greek words are kept.** A TAGNT word is kept when its Editions column lists NA27 or NA28, not when its Word Type has a capital
  `N`. That adds about 1,000 words that STEPBible's Nestle-Aland text has with a lower-case type (Mat 3:6 "River"). Where the column is empty
  the Word Type decides, as before.
- **The SBL edition.** A word the SBL edition lacks is written `e="N"`; a word only the SBL edition has is a `<y>` element (same
  attributes as `<w>`), in the markup only, so the verse text, search, Strong's index and copy are the Nestle-Aland ones, and every reader that
  does not ask for the SBL reading skips `<y>`. The Greek interlinear bar offers "Nestle-Aland (NA27/28)" or "SBL (Holmes 2010): words as
  STEPBible marks them, in NA28 spelling"; it is not the SBLGNT text. The choice is kept on this device (`glossa.interlinear.edition`,
  beside `glossa.interlinear.lines`) and shared by the Reader and Study. `Meta.Editions` (not stored) is `ready` for a `step-3` TAGNT, `old`
  for an older one, which hides the choice and offers "Reinstall to choose the SBL edition".

## Addendum, 15 December 2026 (T108): reverse interlinear

Status: **Accepted** (this addendum; Accepted 18 December 2026 (the user: "I think you can accept any outstanding ADRs")). The user, after trying the original-spine interlinear, asked
for it to be closer to the reverse interlinear of other Bible software: read your own English Bible, with the original words under each
English word. Only the feature (what a reverse interlinear is) was taken from the public help of such software; none of its data, files or
formats is used (ADR 0007).

- **No new data source.** The English words come from an installed Bible whose words already carry Strong's numbers (`<w s="…">`, for example
  the KJV with Strong's from CrossWire). The original words come from the installed STEPBible TAHOT and TAGNT of this ADR. Nothing is downloaded
  or bundled beyond what is there today.
- **Which Bibles.** `Meta.Tagged` (not stored; in the JSON of `bible.modules`) is true for a Bible with rows in its `strongs` table that is not
  itself a STEPBible TAHOT or TAGNT. It is worked out when the module is opened, so existing modules need no reinstall.
- **The match, by a new command `bible.reverse`.** For a tagged Bible and a passage, each English `<w>` word gets the original words behind it.
  The English verse is mapped to the TAHOT or TAGNT verse through the versification map; the nth use of a Strong's number in the English
  verse is paired with the nth use in the original (a Hebrew word's prefix numbers count too, so "In the beginning" finds the word with the
  prefix); a word with several numbers gets several originals. Each original gives its surface form, transliteration, lemma, grammar, the
  source's gloss and its 1-based place in the original verse (the Nestle-Aland reading; SBL-only words are not counted). Where no original text
  is installed for the book, or nothing matches, an installed Strong's lexicon gives the lemma, transliteration and gloss; failing that the
  number alone. English words with no number (supplied words, "and" folded into a Hebrew prefix) get nothing. One query reads the originals
  of a chapter. This is a number-for-number pairing, not a word alignment: it is exact for a one-to-one use of a number and a guess, in order,
  when a number is used several times in a verse or translated differently from the source; the person can see the order numbers and judge.
- **The view.** On a tagged Bible, interlinear draws each tagged English word, or the run one `<w>` covers, as a stack: the English on top in
  the verse's order (it is the stack's only real text, so copying, highlights and read aloud work on the English alone), and under it one
  cell for each original, drawn with CSS from `data-text` as the original-spine view is. A cell has the original (with its order number as a small
  subscript, a line of its own that can be turned off), then transliteration, lemma, Strong's number, grammar and the original's gloss, each a
  line the person can turn on or off (the choice is the one kept in `glossa.interlinear.lines`, which gains `original` and `order`; a
  saved choice without them reads as before). A Hebrew cell and its lines run right to left; the verse stays left to right. Words with no data
  keep their place with empty lines, so lines align. A click on a stack opens the Word tool. The lines bar shows only the lines that make
  sense for the kind in view.
- **The button.** The Interlinear button works on one tagged Bible as well as on a STEPBible original. With no original text installed for the
  book it still turns on (lexicon data) and offers "Get the Hebrew and Greek for word order and grammar". On a Bible without Strong's numbers it
  says so in one line and lists the installed tagged Bibles to switch to, and offers the STEPBible originals as before.
- **Not decided here.** A bottom pane of rows, a reader's edition that hides the helps for known words, and word actions (T109).

## Amendment, 18 December 2026 (T115b): more original texts, and the choice among them

Status stays Accepted. Clear Bible's MACULA Greek (SBLGNT and Nestle 1904) and MACULA Hebrew (Westminster Leningrad Codex) are offered as
downloads beside TAHOT and TAGNT, at a fixed commit of each repository. Both repositories are CC BY 4.0 (© Biblica, Inc); only the columns
whose own licence is clear are read (the licence words are in each item's `rights`, and the columns left out in its `about`): the UBS semantic
domains and Louw-Nida numbers ("used with permission"), the Septuagint equivalents and the Mandarin glosses are not imported. They are written
with the same `<w>` attributes as TAHOT and TAGNT and a `macula-1` version, which `Meta.Interlinear` treats as ready. Their prefixes carry no
Strong's number. The original text `bible.reverse` and the interlinear pane use for each testament can be chosen (`original_old`,
`original_new`; kept per Bible tab as `iloriginal`); with no choice the STEPBible text is used, as before.
