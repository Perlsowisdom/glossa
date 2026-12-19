# T115b: More original texts for the interlinear, and pane fixes

## Why
The interlinear pane (T109, `frontend/src/document/ilpane.ts`) shows only the STEPBible texts (TAGNT is based on Nestle-Aland and
other editions, TAHOT on the Leningrad codex), and its Hebrew table sits against the left edge. Clear Bible's MACULA Greek and
Hebrew (github.com/Clear-Bible/macula-greek, macula-hebrew) give word-level morphology, lemma, Strong's and English glosses for the
SBL Greek New Testament, the Nestle 1904 and the Westminster Leningrad Codex.

## What to build
1. **Licence first.** Read the LICENSE (or license) file of each MACULA repository. Their top-level licence is reported as
   CC BY 4.0, but some parts are not: English glosses from other sources, SIL glosses, and semantic domains "used with
   permission". Import only the columns that are CC BY 4.0 (or public domain); leave out the rest and say which in the dataset's
   `about`. Quote the licence words in the dataset's `rights`, as `stepRights` does. If a repository isn't CC BY 4.0 at all, skip it
   and report.
2. **Datasets** in `internal/bible/repos/datasets.go` (add yours at the end of the list): MACULA Greek (SBLGNT), MACULA Greek
   (Nestle 1904) and MACULA Hebrew (WLC), installed as tagged original-language modules with the same `<w>` attributes TAHOT and
   TAGNT use (`docs/adr/0022-interlinear-display.md`, `docs/modules.md`), so the interlinear and pane work with them unchanged.
   Download from a fixed release or commit of the repository (not a moving branch) and check the size.
3. **Choosing the original text:** `originalModule` in `internal/bible/reverse.go` picks the installed STEPBible text. Let the
   person choose which installed original text the interlinear and the pane use for the Old and for the New Testament (a small
   choice in the pane's header; remember it per Bible tab like the other pane settings), defaulting to today's behaviour.
4. **Pane layout:** the Hebrew table must run right to left from the right edge (it now starts at the left); check the Greek still
   runs left to right. Keep text sizes and spacing as they are.

## Not yours
T115a changes the word matching in reverse.go (`matchOriginals`) and adds a Berean dataset; keep out of `matchOriginals`. Read and
write the shared notes file `C:\Users\perlj\Documents\Claude\Projects\Xegesis-wt\notes\swarm.md` (before you start, when you
decide an interface, and before you finish).

## Checks
Go tests for the datasets with small fixtures (a few verses of each) under testdata; no real network in tests. Frontend: vitest for
files you touch, `npx tsc --noEmit`. `gofmt -l`, `go vet ./...`. No e2e.
