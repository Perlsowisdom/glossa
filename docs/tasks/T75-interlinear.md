# T75: Interlinear Bible (research first, then build)

Brief, 10 December 2026. This is item F3 of `docs/tasks/user-bug-list-2026-12-09.md`: an interlinear reader. The user asked: "look at how other free Bible projects do it".

## Part 1: research (T75a)

Write `docs/sources/interlinear.md`. It covers how free and open Bible projects build interlinears, and which data Glossa may ship or download.

Cover at least:
- **Data sources**, for both Hebrew/Aramaic OT and Greek NT. For each, give what it contains (lemma, Strong's, morphology, gloss, word order, alignment to an English text), its licence, its size, and where it lives. Candidates:
  - STEPBible's TAHOT/TAGNT (Tyndale House, CC BY 4.0);
  - OpenScriptures' Hebrew Bible (morphhb, OSHB);
  - MorphGNT / SBLGNT (check SBLGNT's licence terms carefully);
  - Berean Interlinear / Berean Standard Bible data (check its public-domain status);
  - Clear Bible's macula-greek and macula-hebrew (licence);
  - the unfoldingWord ULT/UST alignment and the Greek and Hebrew texts (licence);
  - the CrossWire SWORD modules with Strong's and morphology (e.g. KJV with Strong's, OSHB, the SBLGNT module);
  - anything else free projects actually use.
- **How others show it:**
  - STEPBible (its interlinear options);
  - Bible Hub or other free sites (layout only; no data from sites without an open licence);
  - Xiphos/BibleTime (SWORD);
  - AndBible;
  - the unfoldingWord tools.

  Describe the layouts (word stacks: original, transliteration, Strong's, morphology, gloss; reverse interlinear; parallel with hover). Say which lines are optional and how they handle right-to-left Hebrew and word order.
- **What Glossa has already:**
  - the tagged-word support ("Show tagged words", Strong's lookups);
  - SWORD/OSIS import;
  - how modules carry lemma and morph today;
  - the licence gate.

  Read the code and the ADRs; don't guess.
- **A recommendation:**
  - which data to use, licensed for shipping or one-click download, with attribution text;
  - which layout to build first;
  - how it fits the Reader and Study panes;
  - the size cost;
  - what needs an ADR.

  Flag anything whose licence is unclear, and leave it out.

Facts only from public pages and licence files. Copy no code or data in this step. Name every URL you relied on.

## Part 2: build (T75b)

Written after the research is reviewed. Not part of this agent's work.
