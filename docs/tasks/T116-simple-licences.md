# T116: Licences in four plain kinds

## Why
The user asked: "Is there any way to simplify the licenses for content and books?" Today a licence has a type (six of them), an
SPDX id, print and export limits, and commercial, share and store flags (`internal/licence/licence.go`), and the interface shows
them in several places (`frontend/src/licence.ts`, `licencewords.ts`, the import prompt, book details, the Bible catalogue, the
library filters). `Plain()` already gives four words but they don't say what you can do.

## The design
Every book, Bible and dataset shows one of four kinds, each with one sentence of what you may do:

| Kind | Covers | Sentence |
|---|---|---|
| **Free to use** | public domain, CC0, your own work | Use it any way you like. |
| **Open, with credit** | CC BY, CC BY-SA, other open licences that allow changes | Share and change it; credit the source (and keep the same licence, if it says so). |
| **Free to read** | CC BY-ND, CC BY-NC, CC BY-NC-ND, free-to-read texts from publishers | Read, quote and share it as it is; don't sell it or change it. |
| **Personal copy** | purchased books, anything with no stated licence | For you only; quotes are limited. |

- Conditions show as small tags after the kind, only when they apply: "credit", "same licence", "no changes", "not for sale",
  "quote limit N pages".
- The details (exact licence, rights holder, limits, the link) stay under a "Details" disclosure; nothing is lost.
- One place decides the kind: a `Kind()` method and its words in a new file `internal/licence/kinds.go`, with the frontend reading
  the kind from the API rather than working it out again. `Plain()` becomes the kind's name.
- The import prompt and the licence editor offer the four kinds first; choosing one applies today's `Defaults()` for the matching
  type, so nothing becomes looser than now. Existing records are not migrated: their kind is worked out when shown.
- The library and Bible catalogue filters use the four kinds.

## Rules
- **Never loosen what is allowed.** This changes how licences are shown and chosen, not what any licence permits: the print,
  export, share, store and assistant rules give the same answers for every existing record. Add a Go test that walks every type
  and flag combination and checks `Check()` and the assistant gate answer the same before and after.
- Don't change the stored `Licence` struct or its JSON; T117 adds an AI field to it after you.
- Bibles hidden in the catalogue because their licence can't be mapped (T100) stay hidden.
- Write `docs/adr/0028-licence-kinds.md`, **Accepted 18 December 2026**, quoting the user's question above, and add it to the ADR
  README.
- Write the kind names, their Go and API field names, and the tags to the shared notes file
  `C:\Users\perlj\Documents\Claude\Projects\Xegesis-wt\notes\swarm.md` as soon as you decide them; T117 builds on them.

## Checks
Go tests for `internal/licence` and what you touch; vitest for the frontend files you touch; `npx tsc --noEmit`; `gofmt -l`,
`go vet ./...`. No e2e.
