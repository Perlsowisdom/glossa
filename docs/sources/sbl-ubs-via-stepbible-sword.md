# SBL and UBS data through STEPBible, CrossWire and the publishers' own open releases

Researched 12 December 2026 for T84a (brief: `docs/tasks/T84a-sbl-ubs-from-stepbible-sword.md`). Companion to
`docs/sources/licensed-bible-data.md` (sections 2.7 and 2.8) and `docs/sources/interlinear.md`. Public web pages, GitHub
files and CrossWire `.conf` files were read. Nobody was contacted and nothing was added to the repository. To count words,
the two TAGNT files and a few other STEPBible and UBS files were streamed through a counting command and thrown away; no
Bible data was kept. Page text is treated as data. Where an item was seen only in a search result it is marked
**unconfirmed**. Nothing here is legal advice.

Clean-room reminder (AGENTS.md, "Clean-room rules"): nothing below comes from Logos or Accordance apps or files. The
Faithlife repository named here is Faithlife's own public GitHub repository, which the clean-room rules allow reading.

## 1. Summary

- **The SBLGNT is now openly licensed by its owners.** `github.com/Faithlife/SBLGNT` carries a `LICENSE` file (GitHub
  reports `CC-BY-4.0`) and a README that says "The SBLGNT is licensed under a Creative Commons Attribution 4.0
  International License." Pull request 1, "Relicense as CC BY 4.0" ("Per internal discussions, make the SBLGNT freely
  available under a CC BY licence."), was merged on 9 January 2023, and the repository was last updated on 5 December
  2026. This settles the "likely but not confirmed" in `licensed-bible-data.md` 2.8 as far as a primary source can: the
  copyright holders themselves changed the licence. The old EULA (25% cap, diglot clause, reporting) is no longer on
  any owner page (`sblgnt.com/license/` still returns 404). A short written confirmation from SBL would still remove the
  last doubt about the diglot clause (section 6).
- **TAGNT already says which words are in the SBL edition.** Each of its 141,719 word rows has an `editions` column
  (for example `NA28+NA27+Tyn+SBL+WH+Treg+TR+Byz`). 96.6% of the words (136,943) list `SBL`. So Glossa can offer an "SBL
  edition" reading of the interlinear by keeping the words marked SBL. It is an approximation of the SBLGNT, not the
  SBLGNT text itself (section 2.1).
- **The exact SBLGNT text can be a one-click download.** From the Faithlife repository (CC BY 4.0, current), or from
  CrossWire (a SWORD module whose `.conf` still shows an old, narrower licence). Glossa already reads SWORD zText
  modules.
- **UBS has opened its Greek dictionary.** The United Bible Societies publish "UBS Dictionary of the Greek New Testament"
  (the revised Louw-Nida lexicon, with semantic domains) under CC BY-SA 4.0 at `github.com/ubsicap/ubs-open-license`
  (version 1.1, 2023). Each entry carries Strong's codes and Louw-Nida entry numbers, so it can be joined to TAGNT. This
  is the first usable UBS data Glossa has found. ShareAlike means ADR 0003 forbids bundling it and ADR 0022 says
  ShareAlike data needs the owner's decision and a new ADR. None of STEPBible's datasets or CrossWire's modules carries
  Louw-Nida or other UBS material.
- **Still closed:** the UBS Greek New Testament text and apparatus (UBS5) and Nestle-Aland (NA28): German Bible Society,
  no open licence (`licensed-bible-data.md` 2.1). MACULA's MARBLE word-sense fields: "used with permission".
- **A side finding in Glossa's own TAGNT import:** it keeps a word only if the Word Type contains a capital `N`, but about
  1,000 words that the `editions` column puts in NA27 or NA28 have a lower-case type (`no`, `ko`) and are dropped
  (section 2.1, follow-up in `docs/tasks/followups.md`).

## 2. Findings

### 2.1 SBL readings inside TAGNT

What the TAGNT file header says (the two files `TAGNT Mat-Jhn` and `TAGNT Act-Rev`, read from
`raw.githubusercontent.com/STEPBible/STEPBible-Data/master/Translators Amalgamated OT+NT/`):

- Title line: "All the words from standard Greek editions (NA27/28, TR, SBL, TH, Byz, WH, Treg) with translations, grammar,
  sources & variants that affect translation".
- Licence block: "Data created by www.STEPBible.org based on work at Tyndale House Cambridge (CC BY 4.0)". The licence "allows you
  to: Include any part of this data in software or publications and send it to AI servers without requesting
  permission", "Download the data and reformat it for your application", and asks you to "Attribute the data to Tyndale
  House and STEPBible.org, and include a link to STEPBible.github.io/STEPBible-Data as the source of this data" and "not
  post copies of this data file elsewhere, so that this remains the single up-to-date source".
- Field list, "Editions": "Byz=Byzantine based on RP 2005; NA27=Nestle-Aland 27th ed; NA28 2012 ...; TR= Scrivener's 1894;
  SBL= Holmes 2010; Treg= Tregelles 1879+Jongkind 2009; WH= Westcott+Hort 1881; Tyn= Tyndale House GNT 2017." It adds that
  editions with words in a different order are listed with the displacement ("moved »2: Treg").
- Word Type (first column, after `=`): `N` = Greek in Nestle-Aland, `K` = the Textus Receptus behind the KJV, `O` = other
  Greek in major editions. Capitals are differences that matter for translation, lower case ones are minor differences.
  SBL has no letter of its own in the type.
- "Spelling variants" column: per-edition spellings, for example `Tyn+WH: Δαυεὶδ ; +TR: Δαβὶδ ;`.
- The Greek column "comes from NA28 when available, then from TR or the Other edition that has the word", with punctuation
  from the Tyndale House GNT. English glosses are "Based on Berean Study Bible, with permission".

What the files contain, counted over both files (141,719 word rows):

| Count | Mat-Jhn | Act-Rev |
| --- | --- | --- |
| word rows | 66,931 | 74,788 |
| rows whose `editions` lists `SBL` | 64,220 | 72,723 |
| rows without `SBL` | 2,711 | 2,065 |
| rows that mention `SBL` in the spelling-variants column | 61 | 129 |
| rows listing NA27 or NA28 whose type has no capital `N` (for example `no`, `ko`) | 715 | 284 |

Findings:

1. **An "SBL edition" reading is possible from TAGNT alone.** Keep the rows whose `editions` column contains `SBL`.
   Words SBL has and NA does not (the SBL-only words) are in the file too: 398 and 259 rows have `SBL` but no capital `N`.
   Words in other editions only, such as TR-only words, are dropped. No download beyond TAGNT is needed.
2. **It is an approximation.** The Greek column uses NA28 spelling, accents and punctuation. Where SBL spells a word
   differently, only 190 rows say so in the spelling column. Word order differences are marked "moved" in the header's
   description; no `moved` marks were found in the `editions` column of either file, so how SBL word order is recorded is
   **unconfirmed**. The reading should be labelled "words of the SBL edition, in NA28 spelling (STEPBible)", not
   "SBLGNT text". The exact text is the download in 2.2.
3. **Licence.** The `editions` flags are part of the CC BY 4.0 file, and the file asks only for the attribution lines
   above. The STEPBible licence page lists the SBLGNT among "Datasets used with permission", with the notice "(c) Society of
   Biblical Literature and Logos Bible Software 2010" (read, URL below). That permission was STEPBible's, but it no longer
   matters for the flags: the SBLGNT itself is CC BY 4.0 (2.2), and the flags only record which words occur.
4. **Side finding, Glossa's NA import.** `internal/bible/step.go` (line 74) skips a Greek word unless the Word Type
   contains a capital `N`. Of the 1,000 rows (715 + 284) whose `editions` list NA27 or NA28 but whose type has no capital
   `N`, the Mat 3:6 example is `Mat.3.6#06=no`, English "River", editions `NA28+NA27+Tyn+SBL+WH+Treg`. Those words are in the
   Nestle-Aland text but are not imported. Only one row has a capital `N` and no NA edition. The brief for T75 chose "the
   words of the Nestle-Aland based editions"; the code does not match that for these rows. This was found by reading the
   code and the data, not by running Glossa. Whether to switch the rule to the `editions` column (NA27 or NA28 present) is
   the owner's choice and should be made together with the "SBL edition" option, because both need the same column.

### 2.2 The SBLGNT licence, from the owners' repository

- `https://github.com/Faithlife/SBLGNT` (read through GitHub's web and API pages): README "License" section with a CC BY 4.0
  badge, "The SBLGNT is licensed under a Creative Commons Attribution 4.0 International License", "Copyright 2010 by the
  Society of Biblical Literature and Logos Bible Software". Version history: v1.0 (2010-10-01), v1.1 (2022-12-19) "Update
  public version and license on github", v1.2 (2023-07-10) "Add Jn 7:53-8:11 (Pericope Adulterae)". `LICENSE` file:
  "Creative Commons Attribution 4.0 International", SPDX `CC-BY-4.0`.
- Recent commits (5 December 2026): "Correct outdated license link" (pointing to pull request 1) and "Delete link to sblgnt.com
  ... The site appears to be unavailable currently." So the owners know the old site is gone and have removed the link.
- Files: `data/sblgnt/text` (one `.txt` per book), `data/sblgnt/xml` (one `.xml` per book, for example `1Cor.xml`,
  342,330 bytes) and `data/sblgntapp` (the apparatus: folders `text` and `xml`). The README and `About.md` also say the text is "freely
  available in electronic form" for students, teachers, translators and scholars. Whether the licence file covers the
  apparatus folder as well as the text is **unconfirmed** (the licence is for the repository, and the README calls it "the
  SBLGNT").
- Where it conflicts: Bible Gateway still shows the 2010 EULA (`licensed-bible-data.md` 2.8 point 3); MorphGNT's README
  still links `sblgnt.com/license/` (404) and says the text is "subject to the SBLGNT EULA" (its repository was last
  updated on 21 January 2024, so it predates the change in practice); CrossWire's module `.conf` still says "Free
  non-commercial distribution" (2.3). All three copy the older terms. The primary source is the newest.
- ADR 0003 allows a bundled text that is "openly licensed, with the licence recorded", so CC BY 4.0 would not stop Glossa
  bundling the SBLGNT. It is still better as a download (reasons in section 5, task 3).

### 2.3 CrossWire modules (`.conf` files read from `crosswire.org/ftpmirror/pub/sword/raw/mods.d/`)

**`sblgnt.conf`** (module page: `https://crosswire.org/sword/modules/ModInfo.jsp?modName=SBLGNT`):

- `ModDrv=zText`, `CompressType=ZIP`, `BlockType=BOOK`, `SourceType=OSIS`, `OSISVersion=2.1.1`, `Versification=KJV`,
  `Encoding=UTF-8`, `Lang=grc`, `Font=SBL Greek`, `MinimumVersion=1.5.9`.
- `Version=1.3.1` (`SwordVersionDate=2013-07-18`; history: "Removed duplicate DistributionLicense", 1.3 "Updated sblgnt.xml,
  2011-01-05", 1.2 encoding fix, 1.0 "based on sblgnt.xml, 2010-10-28"). Install size 652.16 KB. No Strong's numbers, no morphology.
- `DistributionLicense=Copyrighted; Free non-commercial distribution`.
- `Copyright=Copyright 2010 Logos Bible Software and the Society of Biblical Literature`; `CopyrightHolder=Logos Bible Software and the Society of Biblical Literature`.
- `DistributionNotes=The full license for the SBLGNT, is available at http://www.sblgnt.com/`. `About` says "See SBLGNT.com
  for license details".
- So the module is a 2011-era text under the old terms. It is older than the 2022-2023 repository (v1.2 added John
  7:53-8:11, which this module has not), and its licence line is narrower than what the owners now say.

**`morphgnt.conf`** (module page `ModInfo.jsp?modName=MorphGNT`): `Version=2.0.1` (2022-08-06),
`Description=Morphologically Parsed Greek New Testament based on the SBLGNT`, zText, OSIS, `Versification=NRSV`, filters
`OSISMorph`, `OSISLemma`, `OSISStrongs`, `TextSource=https://github.com/morphgnt/sblgnt`,
`DistributionLicense=Copyrighted; Permission to distribute granted to CrossWire`, install size 1,388,384 bytes.
`About`: lemmatization and parsing "made available under a Creative Commons Attribution Share-Alike license. For
attribution purposes, please credit James Tauber"; SBLGNT text copyright 2010 Logos and SBL; "CrossWire has added Strong's
numbers on an automatic and experimental basis to some words." The MorphGNT GitHub README says the parsing is CC-BY-SA 3.0 and
the text is under the SBLGNT EULA (stale, see 2.2). The combination now reads as CC BY 4.0 text plus CC BY-SA 3.0 parsing
(**inference**, not stated by MorphGNT). The module is the only free source of SBL words with Strong's and parsing for the SBLGNT
text itself, but the licence line says the permission is CrossWire's, so Glossa's existing mapping (`RestrictedLicence`: read and
quote, no sharing) is the right treatment unless MorphGNT's licence is clarified.

**How Glossa would treat them today.** `internal/bible/sword_licence.go` maps `Copyrighted; Free non-commercial distribution`
to type `open_other`, clear; `Copyrighted; Permission to distribute granted to ...` to a restricted licence (read and quote, no
share). The person sees the `DistributionLicense`, `Copyright`, `CopyrightHolder` and `DistributionNotes` words in the item's
rights text before install (the licence gate, `docs/modules.md` SWORD section, ADR 0003). **Whether Glossa's "Get Bibles" list
already offers the CrossWire repository's SBLGNT and MorphGNT, and what the person is shown, was not run here.** That is a
check for the build task. Because the `.conf` says non-commercial and Glossa is free and the person chooses the download, this
is allowed by the module's own terms, but it shows the person a narrower licence than the owners now give.

**A search for UBS or Louw-Nida in CrossWire's `.conf` files** (all of `mods.d`): see 2.5.

### 2.4 Does Glossa read SWORD modules? Yes

Searches of the repository for `sword`, `.conf` and `zText` show a full reader: `internal/bible/sword` (`conf.go`, `text.go`,
`ld.go`, `v11n.go`, `english.go`), `internal/bible/sword_install.go` and `internal/bible/sword_licence.go`.
`docs/modules.md` ("SWORD modules") says it supports `RawText`, `RawText4`, `zText`, `zText4`, the commentary and dictionary
drivers, ZIP and BZIP2 compression, OSIS, ThML, GBF and TEI, in the KJV numbering and ten others (NRSV, MT, Leningrad, Synodal,
Vulg, Catholic and so on), and never installs a locked module (`CipherKey`). It was written from CrossWire's published
documentation, so ADR 0003's rule (no libsword, which is GPL) holds. **The SBLGNT module (zText, OSIS 2.1.1, KJV numbering) is
within what the reader supports, and so is MorphGNT (zText, OSIS, NRSV numbering). No new reader is needed. Installing them was not
run here** (research only): a short check is task 1 of the plan. Not supported and not needed: LZSS and XZ compression, general
books.

### 2.5 UBS material through STEPBible, CrossWire and UBS itself

| Where | What was checked | Result |
| --- | --- | --- |
| STEPBible-Data README | folders and text | no Louw-Nida, MARBLE or UBS dataset. "UBS" appears only for Bible reference abbreviations ("based on UBS") and Barthelemy's UBS committee for Hebrew variants |
| `TBESG` (Greek brief lexicon) | whole file searched for Louw, Nida, MARBLE, UBS | none. It is Abbott-Smith definitions with extended Strong's |
| `TFLSJ` (full LSJ, both files) | searched | none (Liddell-Scott-Jones, from Perseus) |
| `TAGNT` (both files) | searched | no Louw-Nida or UBS lines |
| `TIPNR` (proper nouns) | listed, not searched | not expected to have any; **unconfirmed** |
| STEPBible licence page | read | no UBS text. The only Bible Societies-like entry is Biblica, Inc. (NIV) |
| CrossWire `mods.d` (433 files) | searched each `.conf` for Louw, Nida, "United Bible Societies", UBS, MARBLE | see the note under the table |
| MACULA Greek | `LICENSE.md` read earlier (`licensed-bible-data.md` 2.7) | MARBLE `@ln`, `@domain`: "used with permission", no terms |
| **UBS open licence repository** | `github.com/ubsicap/ubs-open-license`: `README.md`, `LICENSE.md`, `dictionaries/greek` listing, first bytes of the English JSON and XML | **CC BY-SA 4.0**, see below |

CrossWire scan result: no module carries Louw-Nida numbers, semantic domains or UBS dictionaries. The matches were Bible translations published by or with United Bible Societies (for example Today's Persian Version, Pohnpeian and a Vietnamese Bible; `Permission to distribute granted to CrossWire`, non-commercial, unchanged content only) and a few modules that mention UBS in their text (the Studium Biblicum note says it is *not* affiliated with UBS). The Greek-related modules found are `sblgnt`, `sblgntapp` ("The Greek New Testament: SBL Edition, Apparatus", version 1.3, 294,729 bytes, same "Free non-commercial distribution" licence and copyright line as `sblgnt`), `morphgnt`, and `varapp` ("NT Manuscript Variant Apparatus", from laparola.net, `Creative Commons: CC0`, 994,913 bytes). The scan was made by a script over all 433 `.conf` files and the output of the parallel run was partly interleaved, so the list of translations is not exhaustive for UBS-published Bibles; the absence of Louw-Nida is solid, the exact UBS-Bible list is not.

**2.5a The UBS Dictionary of the Greek New Testament (found on UBS's own pages).**

- Pages read: `https://translation.bible/tools-resources/ubs-dictionary-of-the-greek-new-testament/`,
  `https://translation.bible/open-access-resources/`, and the repository `README.md` and `dictionaries/greek/README.md` on GitHub
  (repository pushed 2 December 2026; `LICENSE` reported by GitHub as `CC-BY-SA-4.0`).
- Terms: "released, in its entirety, under the Creative Commons Attribution-ShareAlike 4.0 International (CC BY-SA 4.0)
  license." Attribution always required; anyone who builds on it must credit UBS and release the result under a similar licence.
  The only contact on the page is `info@biblesocieties.org` (general).
- Copyright lines: "UBS Dictionary of New Testament Greek, (c) United Bible Societies, 2023. Adapted from Semantic Dictionary
  of Biblical Greek: (c) United Bible Societies 2018-2023, which is adapted from Greek-English Lexicon of the New Testament: Based
  on Semantic Domains, Eds. J P Louw, Eugene Albert Nida (c) United Bible Societies 1988, 1989." It is "a revised and
  reformatted edition" of Louw-Nida and contains "lexical analysis for each available entry, with definitions, glosses, all
  Scripture references, and lexical semantic domains". Scripture references were added by SIL (per the page).
- Files in `dictionaries/greek/JSON` and `/XML`, version 1.1, in English, Spanish, French, Portuguese and Chinese (simplified and
  traditional): the English dictionary is 15,952,696 bytes as JSON and 24,153,784 bytes as XML; a separate
  `UBSGreekNTDicLexicalDomains-v1.1-en` file (241,773 bytes JSON) holds the domain tree (for example domain 001 "Geographical
  Objects and Features", with sub-domains like 001001).
- Entry fields seen in the first bytes of the English JSON: `Lemma`, `StrongCodes` (for example `["G0002"]` for Aaron; empty for
  a few, such as the letter alpha), `BaseForms` with `PartsOfSpeech`, and per meaning `LEXEntryCode` ("93.1": the Louw-Nida
  number), `LEXDomains` and `LEXSubDomains` (codes and names), `LEXSenses` with `DefinitionShort`, `Glosses` and `Comments`, and
  `LEXReferences` (long numeric Scripture codes). Which Strong's edition the codes follow (plain or STEP-extended) and how the
  reference codes map to books and verses were not worked out here; both are tasks in the plan.
- The Hebrew counterpart (UBS Dictionary of Biblical Hebrew, version 0.9.4, 2026, "around 90% of all words found in the Old
  Testament") is under the same licence. The same repository holds a Paratext parallel passages database, Bible routes, a MARBLE
  image collection, Flora Fauna and Realia handbooks, and a Hebrew OT text-critical report; they were not examined beyond the
  README, and the image collection mixes sources ("All will need to carry their original (c) info").
- Not in the repository: the UBS Greek New Testament text, the UBS apparatus, the Nestle-Aland text, or any UBS5 readings.

### 2.6 STEPBible: "profit-making" and the badge

- **STEPBible-Data README** (`https://github.com/STEPBible/STEPBible-Data`, read 12 December 2026): "available to other projects
  under CC BY 4.0"; the licence section lets you include any part "in any software or publications" without requesting permission,
  make changes and record the differences, mirror it if kept up to date and linked back, and requires credit to "STEP Bible"
  linked to www.STEPBible.org. Created by Tyndale House Cambridge, curated by STEPBible.org (a UK charitable incorporated
  organisation). **It says nothing about profit-making or commercial use, and shows no licence badge.** It does not mention SBL
  or Louw-Nida.
- **STEPBible licence page** (`https://stepbibleguide.blogspot.com/p/copyrights-licences.html`): "These datasets may be freely
  used in other free projects." and "Profit-making projects are invited to ask for an individual licence." "This data may be freely
  distributed, with attribution to STEPBible.org and a link to STEPBible Data Repository." The page also lists "Datasets used with
  permission" (SBLGNT "(c) Society of Biblical Literature and Logos Bible Software 2010", Biblica, NASB, ESV and others) and says
  "Hundreds of datasets are kindly provided by CrossWire". A Creative Commons image sits beside the CC BY 4.0 entry without a text
  label; the brief says it is the CC BY-NC-ND 3.0 badge. That was **not confirmed from the page text** (images were not
  inspected). If it is, the blog page contradicts both the README and the data files.
- **Data file headers** (TAGNT, TBESG, TFLSJ, read): "(CC BY 4.0)", permission to include any part in software or publications
  "and send it to AI servers without requesting permission", reformat it for an application, attribute Tyndale House and
  STEPBible.org with a link to `STEPBible.github.io/STEPBible-Data`, and "please do not post copies of this data file elsewhere".
- **Does it fit Glossa's use?** Yes. Glossa is free, MIT or Apache-2.0, and the person downloads the files from STEPBible's
  GitHub on install and the download is deleted (`internal/bible/repos`), so nothing is bundled or re-posted. The "free
  projects" wording on the blog page fits; if Glossa ever charged money, the "profit-making projects are invited to ask" line
  would apply and the owner should ask first. Two small gaps in Glossa's current text: the attribution line for TAGNT in
  `internal/bible/repos/datasets.go` does not carry the link to `STEPBible.github.io/STEPBible-Data` that the file header
  asks for, and the stored `rights` quote predates the "send it to AI servers" wording (listed as a follow-up).

## 3. Table

Licence is as stated by the owner. "Bundle" means put in the Glossa repository or installer (ADR 0003). "Download" means the
person chooses it in "Get Bibles" and Glossa fetches it from the owner's site, with the licence shown first.

| Item | Licence (source) | Bundle? | Offer as download? | Attribution |
| --- | --- | --- | --- | --- |
| TAGNT `editions` marks (SBL edition reading) | CC BY 4.0 (TAGNT header) | No (header asks not to post copies); it is the data already downloaded | Yes, already offered | "Translators Amalgamated Greek NT (TAGNT), STEPBible.org, based on work at Tyndale House Cambridge, CC BY 4.0" plus the link to `STEPBible.github.io/STEPBible-Data`; add "SBL = Holmes 2010" if the SBL reading is named |
| SBLGNT text, from Faithlife GitHub | CC BY 4.0 (repository README and `LICENSE`, 2023, current) | Allowed by ADR 0003, but not recommended | Yes | "Copyright 2010 by the Society of Biblical Literature and Logos Bible Software", licence name and link, note of changes |
| SBLGNT apparatus (`data/sblgntapp`; CrossWire `sblgntapp` 1.3) | GitHub: probably CC BY 4.0, **unconfirmed** for this folder; CrossWire `.conf`: Free non-commercial distribution | No | Yes as a CrossWire module with its `.conf` words; GitHub copy after confirming | Same |
| CrossWire `varapp` (NT variant apparatus, laparola.net) | CC0 (`.conf`) | Allowed, not needed | Yes | Credit appreciated, not required |
| CrossWire SBLGNT module 1.3.1 | `.conf`: "Copyrighted; Free non-commercial distribution" (2013) | No | Yes, with the `.conf` licence words shown; the GitHub copy is current and fuller | "Copyright 2010 Logos Bible Software and the Society of Biblical Literature" |
| CrossWire MorphGNT module 2.0.1 | `.conf`: "Copyrighted; Permission to distribute granted to CrossWire"; parsing CC BY-SA (About) | No | Yes, as "read and quote only", licence words shown | Credit James Tauber; SBL copyright line |
| MorphGNT GitHub data (`morphgnt/sblgnt`) | Parsing CC BY-SA 3.0; text "subject to the SBLGNT EULA" (README, stale) | No (ShareAlike; ADR 0003) | Owner's decision (ADR 0022 wording) | Credit James Tauber |
| UBS Dictionary of the Greek NT v1.1 | CC BY-SA 4.0 (UBS pages and repository) | No (ShareAlike, ADR 0003) | Only after the owner's decision and a new ADR | "(c) United Bible Societies", Louw-Nida lines above, licence link, note of changes |
| UBS Dictionary of Biblical Hebrew v0.9.4 | CC BY-SA 4.0 (same) | No | Same as above, for the Old Testament | Same |
| STEPBible TBESG, TFLSJ | CC BY 4.0 (headers) | No | Yes, already offered (TBESG) | STEPBible lines; Abbott-Smith and Perseus (LSJ) noted in the files |
| MACULA MARBLE fields (`@ln`, `@domain`) | "Used with permission", no terms | No | No | n/a |
| UBS Greek NT text and apparatus (UBS5), NA28 | German Bible Society, no open licence | No | No | n/a |

## 4. Conflicts

- **ADR 0003 (permissive bundled dependencies).** The UBS dictionaries and MorphGNT parsing are ShareAlike, so they cannot be in
  the MIT or Apache repository. A person's own local copy (downloaded on their device and converted for their own use) is an
  adaptation kept private, so ShareAlike does not require Glossa to publish anything unless Glossa passes it on. Glossa's
  folder sync copies modules between one person's own devices (ADR 0013); whether that counts as "sharing" was not examined
  and should be settled with the licence record's `share` flag (the UBS item should not be shared with other people, only
  carried between the person's own devices, if at all). ADR 0022 says ShareAlike data is used only after an owner decision and
  a new ADR.
- **ADR 0022 (interlinear data is TAHOT and TAGNT only).** An "SBL edition" reading from the TAGNT `editions` column fits (no
  new data). Adding SBLGNT text, MorphGNT or the UBS dictionary extends the list and needs a new ADR or an amendment.
- **Clean room (AGENTS.md, ADR 0007).** No conflict: every source above is an open GitHub or CrossWire file or a public page. The
  UBS dictionary is the same Louw-Nida content that Logos and Accordance sell, so the build task must read only the UBS
  repository files and must not look at any Logos or Accordance copy to check them.
- **Old SBLGNT EULA (diglot clause).** The owners' CC BY 4.0 repository supersedes it in practice, but Bible Gateway and the
  CrossWire `.conf` still show it. A written statement from SBL is in section 6.
- **STEPBible blog badge** (2.6): possibly CC BY-NC-ND 3.0 on the guide page against CC BY 4.0 in the README and file headers. The
  files and README are the more specific and more recent sources. Record it; no change needed.

## 5. Recommended build plan

Order matters: tasks 1 and 2 are small and need no decision; 3 and 4 need the owner's choice; 5 is only possible after the UBS
decision. File names are likely places, found by searching the repository; they are not guaranteed.

1. **Check what "Get Bibles" does with CrossWire's SBLGNT and MorphGNT today (small, no code if it works).** Install both on a
   test profile, record what licence text the person sees, and whether the Greek shows correctly (accents, final sigma, the
   `OSISLemma` and `OSISMorph` data). Likely files: `internal/bible/sword_install.go`, `internal/bible/sword_licence.go`,
   `internal/bible/sword/text.go`, `internal/bible/sword_install_test.go` (add a test with a small made-up module, not the real
   SBLGNT). If the CrossWire licence line looks wrong to the person, show the owners' CC BY 4.0 note beside it in the item's
   `about`.
2. **"SBL edition" reading from TAGNT.** In the STEP importer, store each word's `editions` flags (a short attribute,
   for example only whether `SBL`, `NA27` or `NA28` and `TR` are present, to keep module size down) and let the Greek interlinear
   tab choose between "Nestle-Aland (NA27/28)" and "SBL (Holmes 2010)", labelled as STEPBible's marks in NA28 spelling.
   Likely files: `internal/bible/step.go` (the `N` test at line 74 and `stepFields`), `internal/bible/repos/datasets.go`
   (`stepRights`, the TAGNT `about` and `attribution`), `internal/bible/module.go` (`Meta`), the interlinear menu code in
   `frontend/src/` (where `Meta.Interlinear` is read) and `docs/adr/0022-interlinear-display.md` (amend). Installed TAGNT modules are
   `step-2`; a new importer version (`step-3`) offers "Reinstall" as ADR 0022 already describes. **Decide first** whether the NA
   rule becomes "editions contain NA27 or NA28" (restores about 1,000 dropped words, 2.1 finding 4). Include that fix in the
   same change.
3. **SBLGNT as a chosen download, from the owners' repository (CC BY 4.0).** Add a built-in item in `internal/bible/repos`
   (as TAGNT is) that fetches the book files `data/sblgnt/xml/*.xml` (or `text/*.txt`) from `raw.githubusercontent.com/Faithlife/SBLGNT`,
   with `licence.CreativeCommons` `CC-BY-4.0`, the copyright line above and the licence link, and installs it through the OSIS
   importer (`internal/bible/osis.go`) or a small plain-text importer. Prefer it to the CrossWire module: it is current (v1.2 with the
   Pericope Adulterae), has the right licence words and is a single source the owner controls. Not bundled: the licence allows
   bundling, but a download keeps the repository free of Bible text and matches STEPBible, and the XML schema should be
   checked first. **Unconfirmed:** the XML structure (the files use SBL's own `sblgnt.xml` schema in 2010; the schema was not read).
   Likely files: `internal/bible/repos/datasets.go`, `internal/bible/osis.go` or a new `sblgnt.go`, `docs/sources/` and the
   test fixtures. Keep the existing rule that Glossa does not combine SBLGNT with English glosses itself until SBL has answered
   the diglot question (section 6): the SBL text on its own is fine; showing it in a TAGNT interlinear is the existing
   reading in task 2, which uses TAGNT's own words, not SBL's text.
4. **(Needs an owner decision and an ADR.) SBL words with parsing and Strong's from MorphGNT.** If the owner wants the actual SBL
   spelling with grammar, use the CrossWire MorphGNT module as an ordinary download (restricted licence, read and quote
   only). Joining it to TAGNT or to TBESG by lemma is research, not a build step, and is left out.
5. **(Needs an owner decision and a new ADR, because ShareAlike.) UBS dictionary lookups, with Louw-Nida domains.** Download the
   English JSON (about 16 MB) and the domain file (about 0.24 MB) from `ubsicap/ubs-open-license` as a data item (not bundled), convert
   once at install into a Glossa lexicon module keyed by Strong's number (as the Strong's lexicons already are, `internal/bible/dict.go`,
   `entries.go`), and add the Louw-Nida entry number, domain and short definition to the Word tool's lookup (`lexicon.lookup`,
   `word.study`; `frontend/src/views/study.ts`). Record `CC BY-SA 4.0`, the three copyright lines and "converted by Glossa" in the
   item's licence; set `share` to false and keep it out of any export or share path. First work out the Strong's variant of
   `StrongCodes` against TAGNT's disambiguated numbers and the reference codes. Optional later: a "domain" line under each word in
   the interlinear (new ADR 0022 line) and a "words in this domain" search.
6. **Fix the attribution gaps** (links and "AI servers" wording, 2.6) in the same change as task 2.

Do not add: any UBS5, NA28 or MARBLE data from other sources, or any text from a Logos or Accordance product.

## 6. What still needs permission

- **SBL (Rights and Permissions) or Faithlife:** a one-paragraph written reply that the SBLGNT, including the apparatus, is CC BY 4.0
  and that the old Greek-English diglot rule no longer applies. Not strictly required (the repository's licence is the owners'
  own), but it would let Glossa show the SBLGNT text beside English glosses without doubt. Contact route: the repository's GitHub
  issues, or SBL Rights and Permissions via `https://www.sbl-site.org/`. Not sent here.
- **German Bible Society:** NA28 and UBS5 text and apparatus (no open licence; 2009 statement and today's unpublished terms, see
  `licensed-bible-data.md` 2.1). Open source is unlikely to be accepted.
- **UBS (info@biblesocieties.org):** (a) a statement of the terms for the MACULA `@ln` and domain fields, if Glossa ever wants
  MACULA's alignment of Louw-Nida to words; (b) the UBS5 text and apparatus; (c) whether UBS wants an app that converts and displays the
  CC BY-SA dictionary to show anything beyond the copyright lines. None is needed for task 5 as the licence is already given.
- **STEPBible (STEPBible@Gmail.com):** only if Glossa ever charges money, and to ask which of the blog badge and the README is
  right.

## 6a. What was built (T84b, 12 December 2026)

Plan items 2, 3 and 6 and the dropped-words fix are built. The importer is `step-3`: a Greek word is kept when `editions` lists NA27 or NA28
(about 1,000 words back; they are words NA27/28 print, including the double-bracketed Mark 16:9-20 and John 7:53-8:11, not apparatus
readings); a word the SBL edition lacks has `e="N"`, and a word only SBL has is a `<y>` element in the markup, not in the verse text. The
Greek interlinear has a choice between "Nestle-Aland (NA27/28)" and "SBL (Holmes 2010): words as STEPBible marks them, in NA28 spelling".
The SBLGNT is a download from Faithlife's repository (plain-text book files, CC BY 4.0, apparatus signs left out). A correction to 2.1:
the `editions` column does carry word-order marks, as `SBL»1` or `SBL«2` (the number of places moved); they are read as "has the word".
Not built: MorphGNT, the UBS dictionary, the SBL word order.

## 7. Follow-ups found (also in `docs/tasks/followups.md`)

- TAGNT import drops about 1,000 NA27/28 words with a lower-case Word Type (2.1, point 4).
- TAGNT attribution lacks the `STEPBible.github.io/STEPBible-Data` link; the stored rights quote is older than the header's (2.6).
- `licensed-bible-data.md` 2.8 still says the SBLGNT licence is unconfirmed; the Faithlife repository now settles it (2.2).
- Decide the UBS dictionary (ShareAlike) and write the ADR.

## URLs

- https://github.com/STEPBible/STEPBible-Data (README, `Translators Amalgamated OT+NT`, `Lexicons`, `Proper Nouns`)
- https://stepbibleguide.blogspot.com/p/copyrights-licences.html
- https://github.com/Faithlife/SBLGNT ; https://raw.githubusercontent.com/Faithlife/SBLGNT/master/README.md ;
  https://github.com/Faithlife/SBLGNT/pull/1 ; https://sblgnt.com/license/ (404)
- https://crosswire.org/ftpmirror/pub/sword/raw/mods.d/sblgnt.conf ; https://crosswire.org/ftpmirror/pub/sword/raw/mods.d/morphgnt.conf ;
  https://crosswire.org/sword/modules/ModInfo.jsp?modName=SBLGNT
- https://github.com/morphgnt/sblgnt
- https://github.com/ubsicap/ubs-open-license ; https://translation.bible/tools-resources/ubs-dictionary-of-the-greek-new-testament/ ;
  https://translation.bible/open-access-resources/
- Glossa: `internal/bible/step.go`, `internal/bible/repos/datasets.go`, `internal/bible/sword_licence.go`, `internal/bible/sword/`,
  `docs/modules.md`, `docs/adr/0003-permissive-licence.md`, `docs/adr/0022-interlinear-display.md`
