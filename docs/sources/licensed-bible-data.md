# Licensed and paid Bible data: what Glossa could license, and on what terms

Researched 12 December 2026, for the question "is there paid or licensable data for the interlinear (original-language
text, morphology, lemmas, glosses, reverse interlinears)?". Companion to `docs/sources/interlinear.md` (the free sources
already chosen: STEPBible TAHOT/TAGNT, see ADR 0022). Only public web pages and search results were read. Nobody was
contacted, no form was filled, no key was requested and no data was downloaded. Page text is treated as data. Where a page
could not be read (several returned 403 or 404) or was only seen through a search snippet, the item is marked
**unconfirmed**. Prices were not published for almost anything. Nothing here is legal advice.

Clean-room reminder (AGENTS.md, "Clean-room rules"): Glossa never reads, decrypts or studies Logos or Accordance
resource files or formats. Nothing below involves them. Faithlife material is cited only where Faithlife publishes it
openly on the public web or GitHub (the SBLGNT repository). Purchases in Logos or Accordance give the user a licence to
use them inside those apps only; none of the sources below is reachable through such a purchase.

## 1. Summary

- Nothing a one-person MIT/Apache project can get for free beats what it already has. The free route (STEPBible, OSHB,
  Berean tables) covers original text, morphology, lemma, gloss and, in part, English alignment.
- The paid or permissioned originals (German Bible Society NA28/UBS5/BHS/BHQ, Westminster morphology, GRAMCORD) are sold
  to businesses or through big software vendors. They are not offered to a hobby project, have no published prices, and
  the German Bible Society said in writing in 2009 that it does not license its Greek text to open source.
- Copyrighted English Bibles (ESV, NASB, NIV) can be shown only through publisher APIs or short quotation allowances. None
  of those routes provides word alignment to the original, so none gives a reverse interlinear.
- Best realistic additions: the Berean (BSB) translation tables, if they turn out to hold word alignment (public domain,
  unverified); API.Bible and the ESV API as optional, user-key plugins for plain text only.
- Conflicts to remember: non-commercial and no-derivatives licences cannot be bundled in an MIT/Apache repo (ADR 0003);
  ESV, Lockman and API.Bible terms address AI use; the SBLGNT terms are contradictory about English-Greek diglots.

## 2. Source by source

### 2.1 German Bible Society (Deutsche Bibelgesellschaft): NA28, UBS5, BHS, BHQ

- What: publisher of the critical Hebrew Bible (BHS, BHQ) and Greek New Testament (Nestle-Aland, UBS Greek New Testament).
  Required copyright lines include "Biblia Hebraica Stuttgartensia, (c) 1977/1997" and "The Greek New Testament, (c) 2014"
  (from the society's rights page, seen in a search snippet; the page itself returned 403).
- Who and how: the society's about-us/rights pages say anyone wanting to use its texts in print or digital publications
  should call or message them, and they reply with terms. No form, price list or developer programme was found.
  Contact route: `https://die-bibel.de/en/rights` and `https://die-bibel.de/en/about-us` (seen only in search snippets;
  a direct fetch of /en/rights returned 403).
- Terms: not published. The one concrete statement found is a 2009 email from the society's licence department to the
  Open Scriptures list: "as a matter of principle we don't license the NA27 or the UBS4 Bible text for open source
  projects," with a request to remove "MorphGNT with UBS4" from that project's site. It is 17 years old, concerns
  NA27/UBS4, and says nothing about BHS. Current policy for NA28/UBS5 is **unconfirmed**.
- DRM/encryption: unconfirmed for any direct licence. The text reaches users through licensed vendors (Logos, Olive Tree,
  Biblia and others), which use their own protected formats.
- Free alternative: partly. SBLGNT, Nestle 1904, WLC/OSHB cover the same ground without this licence. The NA28 apparatus
  and exact NA28 readings have no free equivalent. STEPBible's TAGNT already lists which editions (NA27/28, SBL, Tyn, WH,
  Treg, TR, Byz) contain each word.
- Fit for Glossa: no, as an open source project. Would need an organisation and a contract.
- URLs: https://groups.google.com/g/openscriptures/c/9XcB_4Ua6QU (the 2009 reply, read);
  https://die-bibel.de/en/rights ; https://die-bibel.de/en/about-us ;
  https://www.die-bibel.de/en/bible/scholarly-editions/ (these three via search snippets only).

### 2.2 Groves Center and the Westminster Hebrew Morphology (WHM) and Syntax (WHS)

- What: the J. Alan Groves Center for Advanced Biblical Research maintains the Westminster Leningrad Codex (WLC) text,
  the word-by-word morphology (WHM) and the syntax database (WHS). The WLC text itself is public domain.
- Who and how: the Center directly. Contact page `https://grovescenter.org/contact/`; phone +1 (267) 991-6959; mail J. Alan
  Groves Center, PO Box 1087, Glenside, PA 19038, USA. A search snippet gives info@GrovesCenter.org for commercial or
  derivative licensing (secondhand, **unconfirmed**).
- Terms (home page, read): free for personal study and academic research under a Creative Commons 4.0 licence with
  attribution, non-commercial and no-derivatives conditions. A for-profit business or a commercial product that uses WHM or
  WHS needs a Commercial Use License; the page says to contact the Center and lists no fee. The Center says it is funded
  partly by licence fees from commercial vendors (search snippet).
- DRM/encryption: not mentioned.
- Free alternative: yes. Open Scriptures Hebrew Bible (OSHB, CC BY 4.0) has its own morphology and lemma on the WLC; the
  MACULA Hebrew syntax trees made with the Groves Center are CC BY 4.0 (see 2.7); STEPBible TAHOT has ETCBC-based
  morphology under CC BY 4.0. Glossa needs nothing from WHM itself.
- Fit: the NC-ND default is incompatible with bundling in an MIT/Apache repo and with making a derived module. A person
  could use it privately, but Glossa cannot ship or convert it.
- URLs: https://www.grovescenter.org/ (read); https://grovescenter.org/file-downloads/ (snippet only: "contact us for
  licensing fees" for commercial use).

### 2.3 GRAMCORD

- What: the GRAMCORD Institute's parsed Greek New Testament database (first made in 1977), sold as the GRAMCORD Greek
  New Testament and also provided inside Olive Tree and Biblia as "NA27 with GRAMCORD morphology" (search snippets: the Olive
  Tree product page credits German Bible Society / GRAMCORD / Olive Tree). Separate Hebrew and LXX products existed (snippet).
- Who and how: the Institute. A search snippet of its old pages gives a phone number and an email at gramcord.org, and a
  Windows site licence at $380 (undated, old).
- Terms: no published terms for third-party software use were found. **Warning:** when fetched on 12 December 2026,
  `gramcord.org` (home page, `whatis.htm`, `winsite.htm`) returned an unrelated page about crypto betting, although search
  results showed the old GRAMCORD pages. The domain appears to have lapsed or been taken over. Treat any old contact detail as
  stale, and do not use that domain or email address. Whether the Institute still licenses anything is **unconfirmed**.
- DRM/encryption: unconfirmed.
- Free alternative: yes. MorphGNT, TAGNT, MACULA Greek and OpenGNT cover Greek morphology.
- Fit: no.
- URLs: https://gramcord.org/winsite.htm and https://gramcord.org/whatis.htm (do not browse; now unrelated content);
  https://www.olivetree.com/store/product/16598 (snippet).

### 2.4 Crossway: ESV, the ESV API, and ESV interlinear

- What: the ESV text and a free API (`api.esv.org`) with four endpoints (passage text, HTML, audio, search). The docs show
  no Strong's, tagging or interlinear data.
- Who and how: Crossway. API key by creating an application at `https://api.esv.org/`. Terms are on
  `https://www.esv.org/api/`. Licensing questions: licensing@crossway.org and Crossway's online digital licensing form;
  formal licences are issued "only to organizations."
- Terms (read, esv.org/api): free for non-commercial use; requires agreement with a statement of faith; Crossway may revoke
  access at any time. Limits: 5 000 queries a day, 1 000 an hour, 60 a minute; per query or page up to 500 verses or half
  a book (whichever is less); local cache up to 500 verses, cleared periodically. Words may not be changed; omissions
  marked with an ellipsis. Required: ESV copyright notice on a copyright page, each quote identified as ESV, every page
  that uses the text links to www.esv.org. "Mobile apps and other digital media are permitted without formal
  permission" within the general conditions. **Use by any AI system is prohibited** (training, fine-tuning, interpreting, or
  generating responses from the text); translating the ESV and quoting it under Creative Commons are also prohibited.
  General quotation (crossway.org/permissions, read): up to 500 verses without a licence, no more than half of any book,
  under 25% of the work, and not within a commentary or reference work. The esv.org website terms (read) allow personal,
  non-commercial use and no copying of more than 500 consecutive verses.
- DRM/encryption: none for the API; caching is capped instead.
- ESV reverse interlinear: no Crossway licensing page for one was found. Crossway publishes the Greek-English NT
  (Tyndale House Greek text with the ESV) and the Greek text free on esv.org (pages seen in search results; terms not read).
  STEPBible's `TTESV` (ESV tagged to extended Strong's) is how STEP builds an ESV interlinear; its filename says CC BY-NC, and
  the legal basis for tagging a copyrighted text was not stated on the pages read (**unconfirmed**). `interlinear.md`
  already leaves it out.
- Free alternative: for alignment, the Berean tables and unfoldingWord ULT give English-to-original links, but not ESV
  wording. No free ESV equivalent.
- Fit: a plugin using the person's own ESV API key to show ESV text is within the stated terms for personal use, but the
  500-verse cache cap means no downloadable ESV module, and the terms bar AI processing of the text. Any Glossa AI feature
  must not receive ESV text. The ESV text cannot be embedded in the repo or used for a reverse interlinear.
- URLs: https://www.esv.org/api/ (read); https://api.esv.org/docs/ (read; lists endpoints only);
  https://www.crossway.org/permissions/ (read); https://www.esv.org/about/terms/ (read);
  https://tyndale.cam.ac.uk/updates/thgnt/the-greek-english-gnt-esv/ (snippet).

### 2.5 Lockman (NASB) and Biblica (NIV)

**Lockman Foundation (NASB, also LSB and Amplified)**
- Who and how: The Lockman Foundation, PO Box 2279, La Habra, CA 90632-2279; (714) 879-3055; the Permission to Quote
  Request Form on `https://www.lockman.org/?p=3`. Lockman is also a partner on API.Bible (NASB and Amplified).
- Terms (read): up to 1 000 verses in any form without written permission, if they are not a whole book, not over 50% of the
  work, and not stored in an electronic retrieval system beyond 1 000 verses. Web pages and apps carry the full notice
  linked to Lockman.org. AI systems may quote up to 1 000 verses per response for dynamic user queries; training or
  fine-tuning needs written permission. Beyond that, written approval; no fees are published. NASB 1995 and 2020 are
  separate texts with separate notices. On API.Bible a Lockman bundle was listed at $25 a month against $50 a month for the
  translations bought one by one (api.bible home page; the plan it needs is unclear).
- DRM: none described; the control is the 1 000-verse storage cap.
- Free alternative: none for NASB itself.
- Alignment/interlinear data: none offered on any page read.

**Biblica (NIV)**
- Who and how: Biblica, Inc.; Permission Request Form linked from `https://www.biblica.com/permissions/` (that page and
  /digital/ returned 403; content below is from search snippets, **unconfirmed** in detail). Print for the US and Canada goes
  through HarperCollins Christian Publishing.
- Terms (snippets): written permission when any one of the free-use guidelines is exceeded; Biblica currently grants only for
  the latest edition; one FAQ says the text is "not licensed for offline / downloadable use as part of mobile applications,"
  with streaming through websites or apps allowed. API.Bible states it offers no express licensing for commercial NIV or NVI use
  and sends users to Biblica (read).
- DRM: unconfirmed.
- Free alternative: none for the NIV text. (Biblica's MACULA data is open, see 2.7, but is not NIV text.)
- Fit: neither publishes an alignment. A user could view the NIV through API.Bible's free non-commercial key for personal
  reading only.
- URLs: https://www.lockman.org/?p=3 (read); https://api.bible/partners/lockman (read);
  https://www.biblica.com/permissions/ and https://www.biblica.com/digital/ (403; snippets only);
  https://care.api.bible/article/394-commercial-licensing-for-the-niv (read).

### 2.6 Faithlife / Lexham (public pages only)

- What is public: (a) the SBLGNT repository `https://github.com/Faithlife/SBLGNT` (see 2.8); (b) the Lexham English
  Bible licence page. No page was found offering Faithlife datasets (Lexham morphology, glosses, reverse interlinears) to
  third parties, and no Faithlife developer or Biblia API terms were found (**unconfirmed**: search returned only the
  general Faithlife and Logos terms of service, which concern the services' own users).
- LEB: Lexham Press's licence page said (search snippet; the page now redirects to a Baker Book House search page) the LEB
  may be given away but not sold alone, may be sold if under 25% of a larger work, and may be included whole in a
  commentary with attribution, without using the Lexham trademark in its name. Current terms **unconfirmed**.
- DRM: Faithlife's own resources are protected formats that Glossa will not read. Nothing else found.
- Free alternative: STEPBible, MACULA, unfoldingWord and the SBLGNT itself.
- Fit: nothing to license from the public pages. Any Faithlife licensing would be a business conversation, not a public
  rate card.
- URLs: https://github.com/Faithlife/SBLGNT (read); https://faithlife.com/terms and https://logos.com/terms (snippets);
  https://lexhampress.com/LEB-License (redirected; snippet only).

### 2.7 Clear Bible / MACULA and the UBS MARBLE parts

- What: MACULA Greek and Hebrew linguistic datasets (syntax trees, lemma, morphology, glosses, word senses, semantic
  roles, referents).
- Who: Clear Bible, Inc.; the Greek licence file names Biblica, Inc. as copyright holder of the MACULA datasets.
- Terms: `LICENSE.md` of macula-greek (read): MACULA Greek Linguistic Datasets, copyright 2022-2024 Biblica, Inc., CC BY 4.0;
  Cherith glosses (Andi Wu) CC BY 4.0; Berean Interlinear glosses sourced from the Berean text, public domain since 2023.
  Not open: the UBS MARBLE word-sense data (`@ln`, `@domain`) is "Used with permission", with no terms and no contact given
  (only a link to semanticdictionary.org); the Nestle1904 and SBLGNT components point to their own repositories.
  macula-hebrew (read): WLC public domain; Groves Center syntax CC BY 4.0 (WHS without morphology); morphology from OSHB;
  Cherith glosses CC BY 4.0; MARBLE word senses and semantic roles have no stated licence on the page.
- DRM: none (plain files on GitHub).
- Free alternative: the open parts are free and usable now. MARBLE senses (Louw-Nida domains) have no free equivalent;
  permission would have to come from the UBS MARBLE team (`semanticdictionary.org`, not read).
- Fit: Glossa can use the CC BY 4.0 columns (lemma, morphology, gloss) if it drops the MARBLE fields. Because the word-sense
  attributes sit in the same files, care is needed (see `interlinear.md` 2.4).
- URLs: https://github.com/Clear-Bible/macula-greek ; https://raw.githubusercontent.com/Clear-Bible/macula-greek/main/LICENSE.md ;
  https://github.com/Clear-Bible/macula-hebrew (all read).

### 2.8 SBLGNT licence (settling the conflict)

What the pages say, and where they disagree:

1. The Faithlife (formerly LogosBible) GitHub repository README states the SBLGNT "is licensed under a Creative
   Commons Attribution 4.0 International License", "Copyright 2010 by the Society of Biblical Literature and Logos Bible
   Software", and its version history records v1.1 (2022-12-19) as an update of the public version and licence on GitHub.
   The repository sidebar lists CC-BY-4.0. (`https://github.com/Faithlife/SBLGNT`, read.) A search result shows the
   `sblgnt.com` homepage also saying CC BY 4.0, but that site now redirects (see 2).
2. `sblgnt.com` redirects to the Logos product page for "The Greek New Testament with Apparatus: SBL Edition", which says
   the text is "freely available in electronic form" for "research, writing, and study" and states no licence.
   `https://sblgnt.com/license/` returns 404. The old EULA is therefore no longer on the project's own site.
3. Bible Gateway's SBLGNT page still shows the older EULA terms: free distribution allowed; may not be sold on its own; may be
   sold in a larger work if under 25%; annual unit reporting to SBL's Rights and Permissions Office for giveaways with
   commercial products or sales of works with over 500 verses; attribution rules (under 100 verses, just "SBLGNT"); and
   "may not be used in a Greek-English diglot without a license, whether sold or given away." (read; its date is unknown.)
4. Other redistributors disagree among themselves: MorphGNT says the text is "subject to the SBLGNT EULA" with its own
   parsing under CC BY-SA 3.0; CrossWire modules say "Free non-commercial distribution" or "Permission to distribute
   granted to CrossWire" (`interlinear.md` 2.3).

Reading: the most recent primary statement is CC BY 4.0 (point 1), and the 25%, diglot and reporting rules belong to the
earlier EULA. That is likely but **not confirmed**: no SBL or Faithlife page says the EULA was withdrawn, and Bible Gateway
still shows it. The risk that matters for Glossa is the diglot clause, because an interlinear with English glosses is close
to a "Greek-English diglot." Settling it needs a written answer from SBL Rights and Permissions (the EULA names an Atlanta
office, per the Bible Gateway text) or from Faithlife. Until then treat the SBLGNT as "download-only, the user's choice,
attribution shown," not bundled and not combined with English glosses by Glossa. This does not change ADR 0022, which uses
neither SBLGNT nor MorphGNT.
Related: the Tyndale House Greek NT (THGNT) is copyrighted by Tyndale House and used by permission of Crossway (Bible.com
notice, snippet), not CC BY. The Open Greek NT (OGNT) is CC BY-SA 4.0 (snippet).

URLs: https://github.com/Faithlife/SBLGNT ; https://biblegateway.com/versions/SBL-Greek-New-Testament-SBLGNT ;
https://www.logos.com/product/8486/the-greek-new-testament-with-apparatus-sbl-edition ; https://sblgnt.com/license/ (404);
https://www.bible.com/versions/2270 (snippet, THGNT).

### 2.9 Berean (BSB) data and the translation tables

- What: the Berean Standard Bible text, BSB Translation Tables (xlsx and tsv), Berean Interlinear/Literal/Greek Bibles
  (NT only), concordance and topical index.
- Terms (read): "All download files are now Public Domain" (`berean.bible/downloads.htm`). `berean.bible/terms.htm`
  dedicates the texts to the public domain (30 April 2023) and, in a clarification dated 12-1-26, extends that to all files
  offered for download on the Berean sites, including the translation tables, replacing earlier notices. Attribution is
  appreciated, not required. Derivatives that alter the text should not use the Berean name. No API terms; no DRM.
- Columns and alignment: **unconfirmed.** The official downloads page lists the tables as xlsx and tsv but gives no file
  size, no column description and no statement on Old Testament coverage. A third-party documentation page (behind a login,
  unreadable; seen as a search snippet) describes them as a word-by-word mapping of each English word to its Hebrew or Greek
  source with Strong's numbers. This could not be checked without downloading the file, which this task did not do. Next
  step, in T75b: open the tsv and check for English word, original word, Strong's, morphology, gloss, verse order and
  whether Hebrew rows exist.
- Free alternative: it is the free alternative. unfoldingWord ULT/UST give a verified word alignment, but under CC BY-SA 4.0
  (`interlinear.md` 2.6).
- Fit: the most useful unconfirmed item. If the tables are a true English-to-original alignment, they give a reverse
  interlinear for the BSB: public domain, no licence cost.
- URLs: https://berean.bible/downloads.htm ; https://berean.bible/terms.htm (both read).

### 2.10 Bible API services that permit third-party apps

**API.Bible (American Bible Society)**
- Who and how: `https://api.bible/` (formerly scripture.api.bible); free key by sign-up; support@api.bible.
- Terms (read): the Starter plan is free ($0), up to 3 licensed Bibles plus all open-access and public-domain Bibles, 5 000
  API calls a month, "Noncommercial use" only, no overage (calls stop at the limit). Pro and Enterprise allow commercial
  use; commercial pricing is by monthly users (0-1K, 1K-5K, 5K-25K, 25K-100K) and no price was shown on the page read.
  Overage on Pro and Enterprise: $0.50 per 1 000 calls. Three access tiers: Open Access (public domain and CC, all plans),
  Standard License (copyrighted Bibles added one by one), Unique License (a direct agreement with the rights holder).
  Caching is allowed, refreshed at least every 30 days; copyright display with every display; FUMS (usage tracking) required for
  web apps; no sublicensing; copyrighted content only in the format provided; no AI training without written permission
  (search snippet). "Commercial" includes ads, freemium, paid access and in-app promotions.
- Content: NIV (non-commercial only), NLT, NKJV, NASB, CSB, Amplified, The Message, GNT, CEV, KJV and "hundreds" of Bibles in
  145+ languages. No page read mentions Strong's or interlinear data; none found (**unconfirmed**).
- DRM: no encryption; the control is the licence and FUMS.
- Free alternative: public-domain texts by direct download (eBible.org, Berean).
- Fit: a user-key plugin for plain text. Not a data source for interlinear.
- URLs: https://api.bible/ ; https://docs.api.bible/ ; https://care.api.bible/article/396-licensing-policies-quick-reference ;
  https://care.api.bible/article/401-caching-content and https://api.bible/terms-and-conditions (snippets).

**Bible Brain / Digital Bible Platform (Faith Comes By Hearing)**
- Terms (read): a key is a limited, revocable, non-exclusive, non-transferable, non-sublicensable licence; End Users must get
  content free of charge; use must agree with the publisher's statement of faith and mission; no proxy distribution to other
  developers; no offline use except content from the `/download` endpoint; content licensors' terms limit text to "personal,
  non-commercial use on a single device". Strong's content not mentioned (**unconfirmed**).
- URL: https://www.faithcomesbyhearing.com/bible-brain/license (read).

**ESV API**: see 2.4.

**Others**: Biblia.com (Faithlife) API terms were not found; Bible Gateway and YouVersion APIs were not examined.
`https://get.bible/bible-data-sets/` (read) lists only openly offered datasets (STEPBible, OSHB, morphgnt, Zefania, viz.bible,
biblicalhumanities.org) and no priced data.

### 2.11 Vendors that sell unencrypted original-language data to individuals

None found. The commercial vendors seen (Logos, Accordance, Olive Tree, BibleWorks, now discontinued) sell licences to use
data inside their apps; a purchase does not entitle the buyer to export the data to another application, and Glossa must
not read their files. The openly offered data comes from the free and CC-licensed projects above. The Accordance
"Original Languages" collection (seen in a university sale listing) is a commercial product whose terms were not read
(**unconfirmed**). BibleWorks Greek Morphology was found only as openly licensed for non-commercial distribution (a Zenodo
record), which cannot go in an MIT/Apache repo.
URLs: https://www.andrews.edu/agenda/34775 (snippet); https://zenodo.org/record/4950243 (snippet).

### 2.12 Tyndale House / STEPBible (the data Glossa already uses)

The STEPBible-Data README (read) says CC BY 4.0, allows including any part in software or publications without requesting
permission, and asks for credit, a record of changes and a pointer to the repository. A 2018 STEP blog post (read) had said
CC BY-NC 4.0; the repository now says CC BY 4.0 (the change was not explained on the pages read). A search snippet says
profit-making projects are asked to request a licence; the repository page does not repeat that. Keep the attribution lines
and re-check the file headers at each data update.
URLs: https://github.com/STEPBible/STEPBible-Data ;
https://stepweb.atlassian.net/wiki/spaces/SUG/blog/2018/11/08/297009153/Accurate+Bible+data+without+restrictions

## 3. Table

| Source | Open? | Published price | Contact route | Key terms | Fit |
| --- | --- | --- | --- | --- | --- |
| German Bible Society NA28/UBS5/BHS | No | none | die-bibel.de rights | 2009: no open source licence (NA27/UBS4) | Business only |
| Groves WHM/WHS | NC-ND free | none (commercial: ask) | grovescenter.org/contact | Commercial Use License for any product | Not needed (OSHB) |
| GRAMCORD | No | $380 site licence (old) | domain now unrelated | unconfirmed | No |
| ESV API | Free non-commercial | free | licensing@crossway.org | 500-verse cache, 5k a day, no AI | User-key plugin |
| NASB (Lockman) | 1 000-verse quote | none | La Habra address, form | no storage over 1 000 verses | API.Bible only |
| NIV (Biblica) | By permission | none | biblica.com/permissions | no offline app use; latest edition only | No |
| Faithlife/Lexham | n/a | none | none public | LEB: not sold alone | No |
| MACULA | CC BY 4.0 except MARBLE | free | GitHub | MARBLE by permission | Yes, minus MARBLE |
| SBLGNT | CC BY 4.0 (likely) vs old EULA | free | SBL Rights and Permissions | diglot clause unsettled | Download only, careful |
| Berean tables | Public domain | free | none needed | columns unverified | Check in T75b |
| API.Bible | Free key | $0 Starter | support@api.bible | non-commercial, 5k a month | User-key plugin |
| Bible Brain | Free key | free | FCBH | free to end user, no proxy | Text only |

## 4. Recommendation

**A. What a one-person open-source project can realistically get**
- Free keys: API.Bible Starter (non-commercial, 5 000 calls a month, 3 licensed Bibles) and an ESV API key. Each key
  belongs to one person and each has its own terms (a statement of faith for ESV; no sublicensing for API.Bible).
- Free data: everything already in `interlinear.md`, plus the Berean translation tables (check columns first) and MACULA's
  CC BY 4.0 columns. This alone gives original, lemma, morphology, gloss and possibly a BSB reverse interlinear.
- Permissions worth a short polite request from a person, not a company: SBL or Faithlife (is the SBLGNT CC BY 4.0 with no
  diglot clause?) and the UBS MARBLE team (word senses). The cost is an email each. Not done here.
- No cheap licence was found for any paid original-language dataset.

**B. What would need a business and a contract**
- NA28/UBS5/BHS/BHQ from the German Bible Society; WHM/WHS commercial use from the Groves Center; GRAMCORD (if it still
  exists); NIV for offline or commercial apps; NASB stored beyond 1 000 verses; ESV beyond the API (formal licences go only
  to organizations); any Faithlife dataset; API.Bible Pro or Enterprise for a commercial app. None has a public price.

**C. How a paid or keyed source could fit Glossa**
- A separate download outside the repo: the one-click download pattern Glossa already uses for STEPBible, with the item's
  licence and attribution stored with it. Suitable for CC BY-SA data if the owner decides to allow it (ADR 0003 is the gate).
- The licence gate: show the item's licence text before install and refuse anything that forbids local storage or
  conversion.
- A plugin using the person's own API key: API.Bible or the ESV API, key stored on the device, text fetched at reading time
  and cached within the cache rule (ESV 500 verses; API.Bible refresh every 30 days), copyright notice and FUMS shown. Plain
  text only; must not be fed to any AI feature (ESV, Lockman and API.Bible all address that), must not be exported or searched
  in bulk, and cannot give an interlinear.
- A person who owns paid data in another app cannot move it into Glossa: the clean-room rules forbid reading those files, and
  the licence they bought covers that app only.

## 5. Conflicts with Glossa's licence or clean-room rules

- ADR 0003 (permissive bundled dependencies): NC, ND, CC BY-SA and "by permission" data (WHM default terms, BibleWorks
  morphology, MARBLE, unfoldingWord, TTESV, OGNT) cannot be bundled in an MIT/Apache repo, and ND forbids Glossa's own
  module conversion.
- Clean room (ADR 0007, AGENTS.md): no source here involves Logos or Accordance files. Do not use "Logos/Faithlife licence"
  routes to get data out of a purchased resource. The public Faithlife GitHub repository is fine to read.
- Diglot clause (2.8): the old SBLGNT EULA conflicts with an English-gloss interlinear; unresolved.
- AI terms: ESV and Lockman terms address AI systems and API.Bible bars AI training without permission; a Glossa AI feature
  must not receive ESV, NASB or API.Bible text.
- Statement-of-faith conditions (ESV API, Bible Brain) are policy, not a technical conflict; the owner should decide whether
  they are acceptable for a general tool.
- Bible Brain requires content to be free of charge to end users and forbids proxying to other developers; a key shared in
  the repo would breach both (key terms generally ban sharing keys).
- The gramcord.org domain no longer serves GRAMCORD; do not add its URLs or contacts anywhere.
