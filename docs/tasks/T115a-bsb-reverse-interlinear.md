# T115a: A true reverse interlinear from the Berean Standard Bible tables

## Why
The user wants the interlinear "closer to Logos". Today's reverse interlinear (T108, `internal/bible/reverse.go`) pairs English
and original words by Strong's number order: the nth use of a number in the English verse goes with the nth in the original.
That guesses. The Berean Standard Bible (BSB) was dedicated to the public domain on 30 April 2023 (berean.bible/terms.htm), and
its translation tables map every English phrase of the BSB to the Hebrew or Greek word behind it: original word, its position in
the original verse, transliteration, Strong's, parsing and gloss. That is a real alignment.

## What to build
1. **Find the tables.** Read berean.bible/terms.htm and the download page (bereanbible.com / berean.bible) to find the official
   translation tables file (TSV or CSV preferred; xlsx only if nothing else) and confirm the public-domain statement covers it.
   Record the exact URL and the quoted terms in `docs/sources/` (a new file) and in the dataset's `rights`. If the tables turn out
   not to be public domain or openly licensed, stop and report; build nothing.
2. **A dataset** in `internal/bible/repos/datasets.go` (follow the STEPBible items): "Berean Standard Bible with original-language
   alignment" (abbr BSB). Installing it builds a normal English Bible module whose `<w>` words carry Strong's (`s`) and a new
   attribute with the original word's position in the verse (and the original word's details, so the reverse interlinear works
   without TAHOT or TAGNT installed). Document the attribute in `docs/modules.md` (Markup section). A new Go dependency only if
   it is permissive (MIT, BSD, Apache-2.0, ISC) and added to `THIRD-PARTY-NOTICES.md`; parse TSV/CSV with the standard library.
3. **Use the alignment** in `reverse.go`: when an English word carries the alignment attribute, use it, not the nth-use match;
   when it doesn't (KJV with Strong's and other tagged Bibles), keep today's match. The interlinear lines (`original`, `order`,
   and the rest in `frontend/src/interlinearwords.ts`) stay as they are; the "order" subscript now comes from the real position.
4. The licence of the installed module: public domain, from file, with the attribution the Berean terms request.

## Not yours
T115b changes `originalModule` in reverse.go, the interlinear pane and adds MACULA datasets; keep out of those. Both of you add
items to `datasets.go`: add yours at the end of the list to keep merges simple. Write any interface you add (the new `<w>`
attribute name and meaning) to the shared notes file `C:\Users\perlj\Documents\Claude\Projects\Xegesis-wt\notes\swarm.md`
as soon as you decide it, and read that file before you start and before you finish: other agents write there too.

## Checks
Go tests for what you touch, with a small fixture of the tables (a few verses of Genesis 1 and John 1) checked in under
testdata; no real network in tests. `gofmt -l`, `go vet ./...`. Frontend tests only if you touch the frontend. No e2e.
