# 0028: Licences show as four plain kinds

Status: Accepted, 18 December 2026 (T116). The user's question: "Is there any way to simplify the licenses for content and books?"

## Context

A licence has a type (six of them), an SPDX id, print and export limits, and commercial, share and store flags. The interface showed
them in many places: the import prompt, book details, the Bible catalogue and the library filters. The four words `Plain()` gave
(Public domain, Free to share, Personal copy, My own work) did not say what a person may do.

## Decision

Every book, Bible and dataset shows one of four kinds, each with one sentence:

| Kind (id) | Covers | Sentence |
|---|---|---|
| **Free to use** (`free`) | public domain, CC0, your own work | Use it any way you like. |
| **Open, with credit** (`open`) | CC BY, CC BY-SA, other open licences that may be shared | Share and change it; credit the source (and keep the same licence, if it says so). |
| **Free to read** (`read`) | CC BY-ND, CC BY-NC, CC BY-NC-ND, a Creative Commons licence whose version is not named | Read, quote and share it as it is; don't sell it or change it. |
| **Personal copy** (`personal`) | purchased books, anything with no stated licence, an open licence that does not allow sharing | For you only; quotes are limited. |

- Conditions show as small tags after the kind, only when they apply: "credit", "same licence", "no changes", "not for sale",
  "quote limit N pages".
- The exact licence, rights holder, limits and link stay under "Details"; nothing is lost.
- One place decides: `Licence.Kind()` in `internal/licence/kinds.go`, with the kind's words and tags. The API sends it as
  `licence_kind` (`{kind, name, sentence, tags}`) on library items, installed Bibles and catalogue items, and the frontend reads it. `licence_name` and `Plain()` are now the kind's name.
- Choosing a kind (the import prompt, the licence editor) applies today's `Defaults()` for the matching type (`FromKind`), so nothing becomes looser. The stored `Licence` struct and its JSON do not change, and records are not migrated: the kind is worked out when shown.
- When a licence does not say enough, the narrower kind is shown (a Creative Commons licence with no version is Free to read), so a licence is never shown as giving more than it does.
- The kind only describes. What is allowed is still decided by the type, the flags and the limits (`Check()`, the assistant gate). A test walks every type, id, flag and limit combination and checks that the gate and `Check()` answer as before.

## Consequences

- The library and Bible catalogue filters use the four kinds (`bible.available` takes `licence_kind`).
- "My own work" is no longer a separate word; an own work shows as Free to use, and its type stays `own_work` in the details.
- T117 adds an AI rule to the licence and shows it as one more tag.
