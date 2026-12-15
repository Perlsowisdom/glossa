# T106: Choose the order of Bible sources, and hide duplicates from the less preferred ones

Brief, 15 December 2026. From the user: "there are a number of duplicates in the get bibles. Will you let the user arrange their
hierarchy of source preferences, then hide any duplicates for the less preferred source. I think I want the free use bible api to
default to first, then crosswire, then step, then ebible.org."

## What to build

- **Source order.** The catalogue sources (`internal/bible/repos/service.go` `defaults()`: CrossWire, eBible.org, Free Use Bible
  API (`helloao`), and the STEPBible data source from `datasets.go`) get an order the user can change. Default order: Free Use Bible
  API, CrossWire, STEPBible, eBible.org (then any other data source). Keep the order in the repos state (`state.json`), so it is the
  same for the CLI, the local API and the app; an old state file without an order gets the default. Expose it through the existing
  `bible.sources` command (e.g. an `order` parameter: a list of source IDs; unknown IDs refused, missing ones appended in default
  order) and return the order in its reply. Document it where `bible.sources` is documented.
- **Duplicates.** The same translation offered by more than one source is shown once, from the most preferred source that has it.
  Match on a key built from the item: kind, base language (normalise `en`/`eng`/`en-US` to one form) and a normalised abbreviation
  (case-folded, punctuation and spaces removed, a leading language code stripped, so `engKJV`, `KJV`, `kjv` match); when an item has
  no abbreviation, use the normalised name. Be conservative: two items with different abbreviations are never merged, even if the
  names look alike. Do this in Go (a pure function with table tests using real-looking IDs from each source's testdata), applied
  where the catalogue list is returned (`bible.catalogue` or its equivalent), with an `all` / `include_duplicates` parameter that
  returns everything and marks hidden ones `duplicate_of: {source, id}`.
- **Get Bibles view** (`frontend/src/views/bibles.ts`): a "Sources" section (or a small "Source order" dialog from a button) listing
  the sources in order with Move up / Move down buttons (keyboard reachable, aria-labels "Move CrossWire up"), saving through
  `bible.sources`. Under the list of texts, a line "N duplicates hidden from less preferred sources · Show them" that toggles them
  in, each marked "Also in CrossWire" or similar. Each shown item already names its source; keep that.
- Installed Bibles are not touched: this only changes what Get Bibles offers.

## Files

`internal/bible/repos/` (service.go, catalogue.go, commands.go, a new `dedupe.go` + test), `frontend/src/views/bibles.ts`, a words
file for any new text with its test, `frontend/src/style.css` (append a section only). Update `docs/` where bible.sources or Get
Bibles is described.

## Checks and rules

- `gofmt -l`, `go vet ./internal/bible/...`, `go test ./internal/bible/...`; vitest for touched words files; `npx tsc --noEmit`;
  `npm run build` works. If an e2e file covers Get Bibles (grep `frontend/e2e` for `Get Bibles`), update and run only it.
- No network in tests. LF endings. Don't edit `docs/tasks/followups.md`; put leftovers in your report. Commit on your branch; don't
  push; don't commit `frontend/dist`.
