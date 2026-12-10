# Interlinear Bibles: data, layouts and what Glossa has

Researched 10 December 2026 for T75a (brief: `docs/tasks/T75-interlinear.md`). Only public pages, licence files and
file headers were read; no archive was downloaded and no code or data was copied. Page text is treated as data. Every
URL relied on is listed at the end. Where a page could not be read or says nothing, this document says so.

## 1. Summary

- Glossa already installs STEPBible's TAHOT (Hebrew OT) and TAGNT (Greek NT) as modules. Each word is a `<w s m g>`
  element with Strong's number, morphology and English gloss, in original word order. The data for a first interlinear
  is therefore already on the user's disk after an install. Missing from the module: transliteration, lemma and
  a right-to-left layout.
- Recommended data: TAHOT and TAGNT (CC BY 4.0, STEPBible/Tyndale House), downloaded by the user, not bundled, because
  the files themselves ask that copies not be posted elsewhere. Optional later: OSHB (CC BY 4.0) for the Hebrew lemma.
- Recommended first layout: vertical word stacks (original, transliteration, gloss, with Strong's and morphology as
  optional lines), in original order, Hebrew running right to left, as a display mode of a tagged Bible tab.
- Needs an ADR: the display mode and its right-to-left rule, the extra `<w>` attributes (module format change), and
  any use of ShareAlike data (unfoldingWord) if that is ever wanted.

## 2. Data sources

Columns: contents, licence (as stated by the source), size, where it lives, and whether Glossa may ship it (inside the
app or on Glossa's own servers) or offer it as a one-click download from the publisher.

### 2.1 STEPBible TAHOT (Hebrew/Aramaic OT) and TAGNT (Greek NT)

- Contents, from the file headers. TAHOT: word-per-line Hebrew from the Leningrad Codex (with Qere/Ketiv, restored and
  LXX-added words marked), prefixes and suffixes split by `/`; a transliteration column; an English translation column
  that mirrors the split (`in/ beginning`); disambiguated extended Strong's numbers (`H9003/{H7225G}`), root marked in
  braces; ETCBC-based morphology (`HR/Ncfsa`); simple Strong's plus instance letter and alternative Strong's "to line up
  with other tagged Bibles"; a conjoin column; expanded tags that carry the lexical form and gloss. TAGNT: Greek word
  with transliteration in brackets, English gloss, `G0976=N-NSF` (Strong's with morphology), dictionary form and gloss,
  the editions that contain each word (NA27/28, SBL, Tyn, WH, Treg, TR, Byz), variants, a Spanish gloss, conjoin
  links, and simple Strong's with instance letters. Each verse also appears as an "interlinear" block (original line
  and translation line, plus a grammar line). Verse numbering follows the NRSV (English), with Hebrew numbers in
  brackets where they differ. No alignment to a named English Bible's words, except that the simple Strong's plus
  instance letters are designed to match other Strong's-tagged Bibles.
- Licence: CC BY 4.0, "Data created by www.STEPBible.org based on work at Tyndale House Cambridge". The file header
  allows including the data in software, downloading and reformatting it, and requires attribution to Tyndale House and
  STEPBible.org with a link to STEPBible.github.io/STEPBible-Data. It also says: "Please do not post copies of this data
  file elsewhere, so that this remains the single up-to-date source." The repository README asks users to "Refer others
  to this repository as the source" and welcomes up-to-date mirrors that link back. TAGNT notes its English "Based on
  Berean Study Bible, with permission" (the BSB is now public domain, see 2.5), and its Spanish and sub-meanings from the
  Marvel Bible Project (OpenGNT, see 2.8).
- Size: Glossa's `internal/bible/repos/datasets.go` records 70 208 913 bytes for the four TAHOT files and 30 128 964
  bytes for the two TAGNT files (about 100 MB of downloads). The installed module size was not measured here.
- Lives at: `https://github.com/STEPBible/STEPBible-Data`, folder `Translators Amalgamated OT+NT/`.
- Ship or download: download only. CC BY 4.0 would permit bundling, but the publisher asks that copies not be posted
  elsewhere, so Glossa keeps the one-click download from GitHub it already has (modules.md, "Open datasets"). Show the
  attribution line already stored with the item.
- Also in the repo and relevant: TBESG/TBESH brief lexicons (the code notes TBESH's definitions are Abridged BDB by
  Online Bible and need permission, so only glosses are kept), TEHMC/TEGMC morphology code expansions, TVTMS
  versification, TIPNR proper names. Not read in detail: TEHMC/TEGMC.

### 2.2 Open Scriptures Hebrew Bible (morphhb, OSHB)

- Contents: WLC text in OSIS XML. Each word has `lemma` (an augmented Strong's number with prefix parts, e.g. `c/m/6529`),
  `morph` (e.g. `HC/R/Ncmsc`) and a stable `id`. JSON conversion scripts exist (npm `morphhb`). No gloss, no
  transliteration. Aramaic is not mentioned on the page.
- Licence: lemma and morphology CC BY 4.0 ("Original work of the Open Scriptures Hebrew Bible available at
  https://github.com/openscriptures/morphhb"); the WLC text is public domain.
- Size: the SWORD module "OSHB" v2.1.4 is 3.12 MB (CrossWire page). The GitHub repo size was not shown.
- Ship or download: either. CC BY 4.0 permits bundling with the attribution line; the data gives no gloss, so it
  cannot fill an interlinear alone.

### 2.3 MorphGNT / SBLGNT

- Contents: one text file per NT book: reference, part of speech, parsing code, text with punctuation, word, normalised
  word, lemma. No Strong's, gloss or transliteration. The README says its codes are inherited from CCAT tagging and will
  be deprecated in a later major release.
- Licence is split and the SBLGNT part is conflicting:
  - MorphGNT parsing and lemmatisation: CC BY-SA 3.0 (the page links the 3.0 deed).
  - The SBLGNT text: the MorphGNT README says it is "subject to the SBLGNT EULA"; the Logos repository README and
    Wikipedia say CC BY 4.0, "Copyright 2010 by the Society of Biblical Literature and Logos Bible Software"; the
    CrossWire SBLGNT module says "Copyrighted; Free non-commercial distribution"; the CrossWire MorphGNT module says
    "Copyrighted; Permission to distribute granted to CrossWire". `sblgnt.com/license` returned 404.
- Size: CrossWire MorphGNT 1.32 MB; CrossWire SBLGNT 652 KB.
- Ship or download: unclear. Left out of the recommendation (see section 6).

### 2.4 Clear Bible MACULA Greek and MACULA Hebrew

- Contents: syntax trees and word-level TSV with lemma and morphology, English glosses (Greek: from the Berean Study
  Bible; Hebrew: Cherith glosses by Andi Wu), word senses and semantic roles. Greek is built on Nestle 1904 and a pinned
  SBLGNT commit; Hebrew on WLC with OSHB morphology. Formats: tei, nodes, lowfat, TSV. No Strong's or English-alignment
  mentioned on the pages read.
- Licence: MACULA's own datasets CC BY 4.0 ("MACULA Greek Linguistic Datasets, available at
  https://github.com/Clear-Bible/macula-greek/"). Hebrew: WLC public domain-style notice; Groves Center syntax CC BY 4.0;
  Cherith glosses CC BY 4.0; OSHB CC BY 4.0. But the word-sense data (UBS MARBLE, `@ln`, `@domain`) is "used with
  permission", not open, Nestle1904 and SBLGNT licences are "refer to the repository", and the Berean glosses'
  status for the data file is not stated (the Berean text itself is public domain, 2.5).
- Size: not shown on the pages read.
- Ship or download: unclear in parts (MARBLE fields are mixed into the same files). Left out.

### 2.5 Berean Standard Bible and its tables

- Contents: BSB text (several formats incl. USFM/USX), "BSB Translation Tables" (xlsx/tsv), the Berean Interlinear Bible
  (New Testament only, PDF and Word), Berean Literal Bible and Berean Greek Bible (NT only). A third-party page
  (unreadable here, login redirect) describes the tables as a word-by-word mapping of English words to Hebrew and Greek
  with Strong's numbers; that was not verified and the column layout, the word-order rule and whether the OT is covered
  were not confirmed. An undated SWORD mailing-list snippet says the tables then lacked OT equivalents; it is old.
- Licence: "The Berean Bible and Majority Bible texts are officially placed into the public domain as of April 30,
  2023." A later clarification on `berean.bible/terms.htm` (dated 12-1-26) says all files offered for download on the
  Berean sites (texts, ebooks, translation tables, study resources) are public domain and replace earlier notices;
  attribution is appreciated but not required (suggested credit names Bible Hub, Discovery Bible, OpenBible.com and the
  Berean Bible Translation Committee); modified derivatives are asked not to use the Berean name; derivatives may carry
  other publishers' copyright. An older 2018 note in OpenGNT says the Berean Interlinear was "Used by Permission", so
  the status changed in 2023-2026.
- Size: not shown. The BSB tables are an xlsx larger than 10 MB (a fetch was refused for exceeding that size), so at least
  that large.
- Ship or download: text and tables are public domain per the terms, so either is allowed; the structured tables are
  unverified, so treat as a candidate for the reverse interlinear (section 5) after the file is opened in T75b. The
  Interlinear itself is NT-only and PDF/Word, so it is not usable as data.

### 2.6 unfoldingWord (ULT, UST, UGNT, UHB)

- Contents: ULT/UST English in USFM 3 with word alignment to the original, written as `\zaln-s` milestones carrying
  `x-strong`, `x-occurrence(s)` and `x-ugnt`, with the aligned English words inside `\w`. UGNT is the Greek NT (based on
  the Bunning Heuristic Prototype text, "lexically tagged, morphologically parsed", USFM); UHB is the Hebrew OT based
  on OSHB 2.1 (USFM 3.0, versification of the ULT, joined words separated by U+2060). The alignment makes a true reverse
  interlinear possible for the whole Bible.
- Licence: CC BY-SA 4.0 for ULT, UGNT and UHB (their `LICENSE.md` files). Required credit for ULT: "The original work by
  unfoldingWord is available from unfoldingword.org/ult". Modified or translated copies must remove the unfoldingWord
  trademark, state the changes and stay under CC BY-SA. The UHB notes its base OSHB is CC BY 4.0.
- Size: not shown.
- Ship or download: ShareAlike with a trademark condition. A one-click download of the unmodified files is permitted;
  converting them into a Glossa module is a derivative (adaptation) that would have to be CC BY-SA 4.0 and say what
  changed. Not unclear, but not "permissive", so it needs an owner decision (ADR 0003 covers dependencies and bundled
  data being "openly licensed"). Not recommended for the first release.

### 2.7 CrossWire SWORD modules

- OSHB: Strong's-tagged WLC, "Creative Commons BY 4.0", 3.12 MB, v2.1.4.
- KJV (1769) with Strong's numbers and morphology and catchwords: DistributionLicense "GPL", 4.03 MB. Glossa's licence
  table maps GPL to `open_other`, sharing allowed. Usable as an English text tagged to Strong's for a reverse
  interlinear; download only.
- MorphGNT, SBLGNT: see 2.3. ASV: public domain, 3.33 MB; whether it has Strong's was not stated on its page. The
  `WEB` module page returned "No module found". STEPBible's forum post says ASV and WEB tagging was done by the
  CrossWordProject and the KJV and NASB tagging by CrossWire.
- Other CrossWire Hebrew and Greek texts (WHNU, Byz, TR, LXX with morphology) were only seen in the module list; their
  licences were not read and are left out.

### 2.8 Other projects seen

- OpenGNT (eliranwong): main files CC BY-SA 4.0 but it bundles sources with their own terms, including CC BY-NC-ND and
  non-commercial ones. Left out.
- STEPBible `Tagged-Bibles/TTESV` (translation tags for the ESV): filename says CC BY-NC, and the ESV text is
  copyrighted. Left out. This is how STEP's own ESV interlinear is made.
- BibleHub: layout only (section 3); no data used, its terms were not read.

## 3. How others lay it out

- **Word stacks, one stack per original word, in original order.** BibleHub (free site, layout only): each word is a
  vertical group of five lines: Strong's number (linked), transliteration (linked), original script, English gloss
  with supplied words in brackets, grammar code (linked). Stacks run top to bottom down the page in reading order, with
  the verse number at the first word of each verse. English is not reordered; articles with no English equivalent get a
  dash. Hyphens join bound words. The Hebrew line is set right to left within its stack.
- **STEPBible web app.** Display choices are "interleaved", columns, and "interlinear (and reverse interlinear)", in
  which words and phrases are aligned in columns so the reader sees how each original word is rendered. A cog under the
  Find bar lets you add any mix of English, original and transliteration lines; grammar can be layered on and
  colour-coded; Greek and Hebrew can be shown with or without pointing; hovering gives a Quick Lexicon, and clicking a
  word expands its grammar. Interlinear is marked "I" (Hebrew/Greek) or "S" (Septuagint) on a version. The STEP
  interlinears of English Bibles are made by tagging each English word or phrase to its Hebrew or Greek word, which is
  a reverse interlinear: the English text is the spine and the original sits under it. The help page does not say how
  right-to-left text is handled.
- **Xiphos (SWORD).** Turn on Show Strongs and Show Morphology from the module options; Strong's numbers and
  morphology letters then appear beneath the matching words. Hovering shows the definition in the preview pane, clicking
  opens the dictionary entry; searching uses `lemma:H6662`. The CrossWire front-end comparison table lists BibleTime as
  giving a "pseudo-interlinear" display and shows no interlinear entry for Xiphos or AndBible. A SWORD developer notes
  that when the Strong's number is emitted before the word, English and original no longer line up. Parallel view is
  a separate mode.
- **AndBible.** Nothing about interlinear display was found on the wiki pages read. It uses JSword to read SWORD modules,
  and the CrossWire table marks it "n/a" for on-mouse Strong's lookup. Treated as unknown.
- **unfoldingWord tools (translationCore).** These are alignment editors rather than readers: the English words are
  dragged onto the Greek or Hebrew words, and the result is stored as `\zaln` milestones in the USFM. The data they
  produce makes a reverse interlinear straightforward, but no reader layout was documented on the pages read.

Common choices that matter for Glossa:

- The lines are original, transliteration, gloss, Strong's and morphology. Original and gloss are always shown; the
  others are options in STEP and are always shown on BibleHub. Pointing and accents can be hidden (STEP).
- Right to left: BibleHub sets the Hebrew word right to left inside a vertical stack and lists stacks in logical order
  down the page. A wrapped horizontal layout needs the container itself to be right to left so that word one sits
  at the right; the pages read did not describe this for any project, so it is a design decision for Glossa.
- Word order: the original's order is kept; English glosses are not reordered. Only a reverse interlinear (English
  spine, original beneath) uses English order, and it needs an alignment: STEP's own tags, unfoldingWord's `zaln`, or
  the Strong's tags of a tagged English Bible.
- Hover versus stack: STEP, Xiphos and BibleHub link or hover each word to a lexicon; a "parallel with hover" layout
  (English text, original shown on hover) works on any module that carries `s` and `g`, as Glossa's `.w` spans already
  do.

## 4. What Glossa already has (read from the code and docs)

- **Modules.** `docs/modules.md`: one SQLite file per Bible; `verses.markup` holds `<w s="H7225 H853" m="…" g="…">word</w>`.
  A `strongs` table lists `(number, verse_id)`, used by `bible.search` with `strong`. Lexicon modules (`entries`) have
  `strong`, `lemma`, `translit`, `morph`, `gloss`.
- **Imports.** OSIS (`w lemma="strong:…"`, `morph`), USFM (`\w word|strong="H7225" x-morph="…"\w*`) and USX; SWORD
  reader in `internal/bible/sword` (RawText, zText, OSIS/ThML/GBF; locked modules are never installed); STEPBible
  reader `internal/bible/step.go`.
- **STEPBible items.** "Get Bibles" lists TAHOT, TAGNT, TBESG, TBESH and OpenBible cross-references from
  `internal/bible/repos/datasets.go`, each with its attribution line, CC BY 4.0 recorded as `creative_commons`,
  `LicenceClear` true, and the source's licence words kept in `rights`. They download from GitHub on install and the
  download is deleted. TAHOT is stored in English numbering (psalm titles as verse 0); TAGNT keeps only words whose
  edition letters include `N`. The importer keeps from each word: the word (with `/` and `\` removed), the main
  Strong's number without the extended letter, the morphology code and the English gloss. It drops: transliteration,
  the lemma and dictionary form, prefix and suffix tags, instance letters and variants.
- **Reader.** `frontend/src/markup.ts` draws a `<w>` as `span.w` with `data-strongs`, `data-morph`, `data-gloss`.
  Settings → Reading → "Show tagged words" marks them and a click looks the word up; with it off, Alt+click works.
  Tab and arrow keys move among `.w` words (`document/bible.ts`). The Study view (`views/study.ts`) looks up
  `lexicon.lookup` and `word.study` by Strong's number and groups occurrences by the words each translation tags.
  `bible.parallel` already shows modules side by side as table columns, aligned by verse.
- **Not present.** No interlinear view, no transliteration or lemma on words, and no right-to-left handling: a search
  of `frontend/src` for `rtl`/`dir=` found none, and the parallel cells use `lang: ""`.
- **Licence gate.** `internal/licence` holds the per-item licence (public domain, creative commons, open_other…,
  with attribution, share, print and export limits). `assistant.Gate` limits book text passed to AI tools, MCP and
  the local API (ADR 0011, 0019); the reader and export use the item's licence limits. An interlinear view of a CC BY 4.0
  module needs only the attribution line, which the reader already draws as a footer.
- **ADRs.** 0003: permissive licences; bundled texts and datasets must be public domain or openly licensed with the
  licence recorded. 0007: clean-room design from public sources, no commercial Bible software studied (this research
  used only free sites and open repositories). No ADR covers interlinear display.

## 5. Recommendation

1. **Data.** Use TAHOT and TAGNT, the data Glossa already offers. They are the only open source read here that gives, in
   one place, original word, transliteration, gloss, Strong's, morphology and original word order for both testaments,
   and Glossa's licence record and attribution already exist. Keep them as one-click downloads. Do not bundle them,
   because their headers ask that copies not be posted elsewhere. Attribution text to show:
   "Translators Amalgamated Hebrew OT / Greek NT (TAHOT / TAGNT), STEPBible.org, based on work at Tyndale House
   Cambridge, CC BY 4.0", with a link to `https://github.com/STEPBible/STEPBible-Data` (this matches the strings in
   `datasets.go`). Add the BSB credit for the TAGNT English glosses if the glosses are shown on their own.
2. **Importer change.** Keep transliteration and the lemma/dictionary form on each `<w>` (new attributes, for example
   `t` and `l`), and keep the prefix split so a Hebrew word can show `in/ beginning` as parts. This is a module format
   change; existing installs would need a reinstall, which the modules doc already allows (modules can be rebuilt).
3. **First layout.** Word stacks in original order, as BibleHub and STEP draw them: original, transliteration, gloss
   always available; Strong's, morphology and lemma as options; pointing optional. One verse per block, with the verse
   number at the first stack; Hebrew blocks right to left (container `dir="rtl"`, stacks flow from the right),
   Greek left to right. Clicking a stack opens the existing word study (Study pane) by its Strong's number.
4. **Fit with Reader and Study.** Reader mode: an "Interlinear" toggle on a Bible tab whose module has glossed words
   (the TAHOT/TAGNT tab), showing the original and gloss only, in the reading settings' font. Study mode: all lines,
   word-click into `views/study.ts`, and, as the second step, a parallel row under each verse from an English Bible.
   It is a view of the existing module, not a new module kind, so no new storage or sync.
5. **Second layout (later).** A reverse interlinear (English text with the original under it) by matching Strong's
   numbers and instance order against a Strong's-tagged English Bible (the CrossWire KJV, GPL, download only).
   TAHOT/TAGNT's simple-Strong's-plus-instance columns exist for this purpose. Berean's translation tables are a
   possible public-domain alignment for the whole Bible once their columns are verified.
6. **Size.** No new download for users who already have TAHOT/TAGNT (about 100 MB of source files, installed size not
   measured). Adding transliteration and lemma to the markup will grow the modules; measure in T75b before promising a
   figure. OSHB (3.12 MB) is the only small open Hebrew source and adds nothing TAHOT lacks except a second lemma.
7. **ADR needed.** One ADR, "Interlinear display": the view is a mode of a tagged Bible tab; added `<w>` attributes and
   the module format version; right-to-left rule and which fonts; which data is offered (TAHOT/TAGNT only; download, not
   bundle); and a statement on ShareAlike sources (unfoldingWord) if they are ever added. Update `docs/modules.md` and the
   markup table with the new attributes.

## 6. Left out (licence unclear or unsuitable)

- SBLGNT and MorphGNT: the same text is described as CC BY 4.0, under an EULA, "free non-commercial" and "permission
  to CrossWire", and the licence page was a 404; MorphGNT's morphology is CC BY-SA 3.0.
- MACULA Greek and Hebrew: MARBLE word senses are "used with permission", other sources are only referred to their own
  repositories, and the Berean-gloss data file's status is not stated.
- Berean Interlinear Bible: NT only, PDF/Word, older "used by permission" note; the BSB translation tables are
  promising but unverified and were not opened.
- OpenGNT: mixes non-commercial and no-derivatives sources.
- STEPBible TTESV: CC BY-NC and copyrighted ESV text.
- TBESH definitions (Abridged BDB, permission required) were already excluded by Glossa.
- unfoldingWord ULT/UST/UGNT/UHB: clearly CC BY-SA 4.0 with a trademark condition, so not unclear; held back
  because ShareAlike on a converted module needs an owner decision.
- AndBible and BibleTime interlinear behaviour: not found on the pages read.

## 7. URLs relied on

- https://github.com/STEPBible/STEPBible-Data and its README
  (https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master/README.md)
- https://github.com/STEPBible/STEPBible-Data/tree/master/Translators%20Amalgamated%20OT%2BNT (file list), and the
  first kilobytes of the TAGNT Mat-Jhn and TAHOT Gen-Deu files in that folder (headers and field descriptions)
- https://github.com/STEPBible/STEPBible-Data/tree/master/Tagged-Bibles and https://stepbible.github.io/STEPBible-Data/
- https://stepweb.atlassian.net/wiki/spaces/SUG/pages/9797667/Bible+Displays
- https://groups.google.com/g/stepbibleforum/c/HS3gFngZ9Qk
- https://github.com/openscriptures/morphhb and https://raw.githubusercontent.com/openscriptures/morphhb/master/LICENSE.md
- https://github.com/morphgnt/sblgnt and https://github.com/morphgnt/sblgnt/blob/master/README.md
- https://github.com/LogosBible/SBLGNT and https://raw.githubusercontent.com/LogosBible/SBLGNT/master/README.md
- https://en.wikipedia.org/wiki/SBL_Greek_New_Testament (and a failed fetch of https://sblgnt.com/license/)
- https://berean.bible/downloads.htm, https://berean.bible/licensing.htm, https://berean.bible/terms.htm,
  https://biblehub.com/downloads.htm
- https://github.com/Clear-Bible/macula-greek, https://github.com/Clear-Bible/macula-hebrew and their `LICENSE.md` /
  `README.md` on raw.githubusercontent.com
- https://git.door43.org/unfoldingWord/en_ult, https://git.door43.org/unfoldingWord/el-x-koine_ugnt,
  https://git.door43.org/unfoldingWord/hbo_uhb and the `LICENSE.md` of each (raw/branch/master), and
  https://resource-container.readthedocs.io/en/latest/ubxf.html (as reported by a search result)
- https://github.com/eliranwong/OpenGNT
- https://crosswire.org/sword/modules/ModDisp.jsp?modType=Bibles and ModInfo pages for OSHB, KJV, MorphGNT, SBLGNT, ASV
  (`https://crosswire.org/sword/modules/ModInfo.jsp?modName=<name>`); https://wiki.crosswire.org/Choosing_a_SWORD_program
- https://xiphos.org/manual/originallanguage.html and a search result describing the Xiphos manual
- https://github.com/AndBible/and-bible/wiki (no interlinear text found)
- https://biblehub.com/interlinear/genesis/1.htm and https://biblehub.com/interlinear/matthew/1.htm (layout only)
- Glossa: `docs/modules.md`, `docs/adr/0003-permissive-licence.md`, `docs/adr/0007-clean-room.md`,
  `internal/bible/step.go`, `internal/bible/repos/datasets.go`, `internal/licence/licence.go`,
  `frontend/src/markup.ts`, `frontend/src/markupwords.ts`, `frontend/src/document/bible.ts`,
  `frontend/src/views/study.ts`, `frontend/src/views/settings.ts`
