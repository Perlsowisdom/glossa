# T84a: What SBL and UBS data Glossa can use through STEPBible or SWORD (research and plan)

Brief, 12 December 2026. Research only: no app code.

The user asked Glossa to "use what you can for SBL/UBS from the STEPBible or SWORD project". They pointed to STEPBible's licence page, `https://stepbibleguide.blogspot.com/p/copyrights-licences.html`. What that page says:

- The SBL Greek New Testament is listed under "Datasets used with permission", with the notice "© Society of Biblical Literature and Logos Bible Software 2010". That permission was given to STEPBible, so it does not pass on to Glossa by itself.
- STEPBible's own datasets are CC BY 4.0: "may be freely used in other free projects. Profit-making projects are invited to ask for an individual licence." Glossa is free and open source. The badge beside that text is CC BY-NC-ND 3.0, which conflicts with it; record this.
- Nothing about UBS (MARBLE, Louw-Nida, UBS GNT or the UBS dictionaries) is on the page.

Read `docs/sources/licensed-bible-data.md` first, especially sections 2.7 and 2.8, and also `docs/sources/interlinear.md`. Glossa already uses STEPBible TAHOT and TAGNT for the interlinear (ADR 0022).

## Questions to answer, with sources (read the primary pages; say "unconfirmed" where you only saw a snippet)

1. **SBL readings inside TAGNT.**
   - Which SBLGNT material is in STEPBible's TAGNT? Possibilities include per-word edition marks that say which words are in the SBL edition, and SBL-only variant words.
   - Does the TAGNT licence or README cover that material as CC BY 4.0?
   - Could Glossa show "the SBL edition" as a reading of TAGNT (keep words marked SBL, drop the others) without bundling the SBLGNT itself? What do TAGNT's notes say about that?
2. **SWORD (CrossWire).**
   - Read the module `.conf` of CrossWire's SBLGNT module (and any morphology module for it, such as `SBLGNT` and `MorphGNT`): its `DistributionLicense`, `Copyright`, `About` and version.
   - Can Glossa offer it as a download the person chooses, with the licence shown first? This is the licence gate in ADR 0003; read it.
   - Does Glossa read SWORD modules today? Search the repo for `sword`, `.conf` and `zText`. If it doesn't, estimate the work: a SWORD zText reader in Go under a permissive licence, or converting at install time.
3. **UBS through these projects.**
   - Does any STEPBible or CrossWire dataset carry UBS material (Louw-Nida domains, the UBS Greek dictionary, MARBLE senses, UBS GNT readings)? Give the terms for each.
   - Check STEPBible's lexicons (TBESG, TFLSJ) and its other datasets for Louw-Nida numbers.
4. **The STEPBible "profit-making" and badge questions.** Record exactly what the STEPBible-Data GitHub README says today, and check that it agrees with Glossa's current use (free, MIT/Apache app, data downloaded by the person).

## What to deliver

- `docs/sources/sbl-ubs-via-stepbible-sword.md`, written in the same style as `licensed-bible-data.md`:
  - findings with URLs;
  - a table of each item with its licence, whether Glossa may bundle it, whether it may offer it as a download, and attribution;
  - conflicts with ADR 0003, and with the clean-room rule in AGENTS.md.
- **A recommended build plan** for what Glossa can use now, as numbered tasks with the files likely touched. For example:
  - an "SBL edition" reading option for the Greek interlinear, using TAGNT marks;
  - offering CrossWire SBLGNT as a download the person chooses, with its licence shown first.

  Also list what still needs written permission from SBL or UBS.
- No app code changes. Commit only the new doc, plus a line in `docs/tasks/followups.md` if you find a follow-up.

## Rules

- Read pages over the web, but download no Bible data into the repo, and don't commit any. Small excerpts of licence text are fine, with a link.
- Clean room: nothing from Logos or Accordance apps or files.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push, never stash, don't switch branches, and keep LF line endings.
